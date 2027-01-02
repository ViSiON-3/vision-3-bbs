package webterm

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func admitAll(net.Addr) (bool, string) { return true, "" }
func releaseNone(net.Addr)             {}

const testTimeout = 20 * time.Second

// serve starts a web terminal on loopback and returns its URL.
func serve(t *testing.T, cfg Config) (string, *Server) {
	t.Helper()
	cfg.Port = 1 // unused, the test server picks its own
	if cfg.Admit == nil {
		cfg.Admit = admitAll
	}
	if cfg.Release == nil {
		cfg.Release = releaseNone
	}
	s, err := NewServer(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewUnstartedServer(s.http.Handler)
	ts.Config.BaseContext = s.http.BaseContext
	ts.Start()
	t.Cleanup(func() { _ = s.Close(); ts.Close() })
	return ts.URL, s
}

func dial(t *testing.T, url string, h http.Header) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	t.Cleanup(cancel)
	ws, resp, err := websocket.Dial(ctx, url+"/ws", &websocket.DialOptions{HTTPHeader: h})
	if err == nil {
		t.Cleanup(func() { _ = ws.CloseNow() })
	}
	return ws, resp, err
}

// readUntil collects output until it contains want, or the call ends.
func readUntil(t *testing.T, ws *websocket.Conn, want []byte) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()
	var got []byte
	for {
		_, p, err := ws.Read(ctx)
		got = append(got, p...)
		if bytes.Contains(got, want) {
			return got
		}
		if err != nil {
			t.Fatalf("call ended (%v) without %q; got %q", err, want, got)
		}
	}
}

func typeKeys(t *testing.T, ws *websocket.Conn, p []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()
	if err := ws.Write(ctx, websocket.MessageBinary, p); err != nil {
		t.Fatal(err)
	}
}

func wait(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(testTimeout):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func TestCallIsASession(t *testing.T) {
	// 0xFF is telnet's escape byte, and a bare CR is padded on the way in.
	keys := []byte{'a', 0xFF, '\r', 0xFE, 'z'}
	type report struct {
		term          string
		width, height int
		remote        net.Addr
		keys          []byte
	}
	got := make(chan report, 1)
	url, _ := serve(t, Config{SessionHandler: func(s *Session) {
		pty, _, _ := s.Pty()
		_, _ = s.Write([]byte("ready"))
		r := report{term: pty.Term, width: pty.Window.Width, height: pty.Window.Height, remote: s.RemoteAddr(), keys: make([]byte, len(keys))}
		_, _ = io.ReadFull(s, r.keys)
		got <- r
		_, _ = s.Write([]byte{0xFF, 'b', 'y', 'e'})
	}})
	ws, _, err := dial(t, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out := readUntil(t, ws, []byte("ready")); bytes.IndexByte(out, 0xFF) >= 0 {
		t.Errorf("telnet negotiation reached the browser: %q", out)
	}
	typeKeys(t, ws, keys)
	r := <-got
	if r.term != termType || r.width != 80 || r.height != 25 {
		t.Errorf("session is %s %dx%d", r.term, r.width, r.height)
	}
	if !bytes.Equal(r.keys, keys) {
		t.Errorf("keys = %x, want %x", r.keys, keys)
	}
	// "pipe" here would make every caller a local one to the ACS.
	if r.remote.Network() != "tcp" || !strings.HasPrefix(r.remote.String(), "127.0.0.1:") {
		t.Errorf("remote address = %s %s", r.remote.Network(), r.remote)
	}
	// The last thing written arrives although the handler has returned.
	readUntil(t, ws, []byte{0xFF, 'b', 'y', 'e'})
}

func TestReadInterruptKeepsTheCall(t *testing.T) {
	url, _ := serve(t, Config{SessionHandler: func(s *Session) {
		stop := make(chan struct{})
		s.SetReadInterrupt(stop)
		time.AfterFunc(50*time.Millisecond, func() { close(stop) })
		if _, err := s.Read(make([]byte, 8)); !errors.Is(err, io.EOF) {
			t.Errorf("interrupted read = %v, want EOF", err)
		}
		s.SetReadInterrupt(nil)
		_, _ = s.Write([]byte("door over"))
		p := make([]byte, 8)
		n, err := s.Read(p)
		if err != nil {
			t.Errorf("read after the interrupt: %v", err)
		}
		_, _ = s.Write(append([]byte("got "), p[:n]...))
	}})
	ws, _, err := dial(t, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	readUntil(t, ws, []byte("door over"))
	typeKeys(t, ws, []byte("x"))
	readUntil(t, ws, []byte("got x"))
}

func TestClosedBrowserEndsTheSession(t *testing.T) {
	started, ended, released := make(chan struct{}), make(chan struct{}), make(chan struct{})
	url, _ := serve(t, Config{
		Release: func(net.Addr) { close(released) },
		SessionHandler: func(s *Session) {
			close(started)
			_, _ = io.Copy(io.Discard, s)
			close(ended)
		},
	})
	ws, _, err := dial(t, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	wait(t, started, "the session")
	_ = ws.CloseNow()
	wait(t, ended, "the session to end")
	wait(t, released, "the connection to be released")
}

func TestDeadBrowserEndsTheSession(t *testing.T) {
	oldInterval, oldTimeout := pingInterval, pingTimeout
	pingInterval, pingTimeout = 50*time.Millisecond, 200*time.Millisecond
	released := make(chan struct{})
	t.Cleanup(func() { pingInterval, pingTimeout = oldInterval, oldTimeout })
	url, _ := serve(t, Config{
		Release:        func(net.Addr) { close(released) },
		SessionHandler: func(s *Session) { _, _ = io.Copy(io.Discard, s) },
	})
	// A client that never reads never answers a ping, like one whose network
	// has gone away without closing the connection.
	if _, _, err := dial(t, url, nil); err != nil {
		t.Fatal(err)
	}
	wait(t, released, "the node to be freed")
}

func TestCloseHangsUp(t *testing.T) {
	started, ended := make(chan struct{}), make(chan struct{})
	url, srv := serve(t, Config{SessionHandler: func(s *Session) {
		close(started)
		_, _ = io.Copy(io.Discard, s)
		close(ended)
	}})
	if _, _, err := dial(t, url, nil); err != nil {
		t.Fatal(err)
	}
	wait(t, started, "the session")
	_ = srv.Close()
	wait(t, ended, "the session to end")
}

func TestRefusedCallerHearsWhyAndGetsNoSession(t *testing.T) {
	url, _ := serve(t, Config{
		Admit:          func(net.Addr) (bool, string) { return false, "IP address is blocked" },
		Release:        func(net.Addr) { t.Error("released a call that was never admitted") },
		SessionHandler: func(*Session) { t.Error("a refused caller got a session") },
	})
	ws, _, err := dial(t, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	readUntil(t, ws, []byte("Connection rejected: IP address is blocked"))
}

func TestOrigin(t *testing.T) {
	url, _ := serve(t, Config{AllowedOrigins: []string{"bbs.example.com"}, SessionHandler: func(*Session) {}})
	host := strings.TrimPrefix(url, "http://")
	for origin, ok := range map[string]bool{
		"http://" + host:               true,
		"https://bbs.example.com":      true,
		"https://evil.example":         false,
		"https://bbs.example.com.evil": false,
		"null":                         false,
	} {
		_, resp, err := dial(t, url, http.Header{"Origin": {origin}})
		if (err == nil) != ok {
			t.Errorf("Origin %s: err = %v, want accepted = %v", origin, err, ok)
		}
		if !ok && resp != nil && resp.StatusCode != http.StatusForbidden {
			t.Errorf("Origin %s: status %d, want 403", origin, resp.StatusCode)
		}
	}
}

func TestCallThroughUnlistedProxyIsRefused(t *testing.T) {
	url, _ := serve(t, Config{SessionHandler: func(*Session) { t.Error("session started") }})
	_, resp, err := dial(t, url, xff("198.51.100.7"))
	if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("dial = %v, %v; want 403", resp, err)
	}
}

func TestPageIsSelfContained(t *testing.T) {
	url, _ := serve(t, Config{SessionHandler: func(*Session) {}})
	for _, path := range []string{"/", "/term.js", "/term.css", "/vendor/xterm.js", "/vendor/xterm.css",
		"/vendor/addon-webgl.js", "/vendor/WebPlus_IBM_VGA_8x16.woff", "/vendor/LICENSE-xterm.txt"} {
		resp, err := http.Get(url + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s: status %d", path, resp.StatusCode)
		}
		if resp.Header.Get("X-Frame-Options") != "DENY" || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Errorf("%s can be framed by another site", path)
		}
		if path == "/" && bytes.Contains(body, []byte("//")) {
			t.Error("the page loads something from another host")
		}
	}
}

func TestListenAndServe(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()
	s, err := NewServer(Config{Host: "127.0.0.1", Port: port, Admit: admitAll, Release: releaseNone, SessionHandler: func(*Session) {}})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.ListenAndServe() }()
	_ = s.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("ListenAndServe after Close = %v, want nil", err)
		}
	case <-time.After(testTimeout):
		t.Fatal("server did not stop")
	}
	if _, err := NewServer(Config{Port: 8023}); err == nil {
		t.Error("NewServer accepted a config without hooks")
	}
}
