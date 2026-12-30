package scripting

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/coder/websocket"
)

// newWSServer starts a loopback server that hands each WebSocket to serve and
// closes it normally afterwards.
func newWSServer(t *testing.T, serve func(context.Context, *websocket.Conn, *http.Request)) *httptest.Server {
	t.Helper()
	return newServer(t, func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		serve(r.Context(), c, r)
		_ = c.Close(websocket.StatusNormalClosure, "bye")
	})
}

// wsHarness is a harness whose script global ws is connected to srv.
func wsHarness(t *testing.T, srv *httptest.Server) *scriptHarness {
	t.Helper()
	h := newHarness(t, harnessOpts{allowedHosts: allow(srv.URL)})
	h.eval(`var url = "` + strings.Replace(srv.URL, "http", "ws", 1) + `"; var ws = v3.ws.connect(url);`)
	return h
}

func echo(ctx context.Context, c *websocket.Conn, _ *http.Request) {
	for {
		kind, data, err := c.Read(ctx)
		if err != nil {
			return
		}
		if err := c.Write(ctx, kind, data); err != nil {
			return
		}
	}
}

// waitEnded waits for the server's end of a connection to reach the script's.
func (h *scriptHarness) waitEnded() {
	h.t.Helper()
	select {
	case <-h.eng.sockets[len(h.eng.sockets)-1].done:
	case <-time.After(5 * time.Second):
		h.t.Fatal("the connection did not end")
	}
}

// A recv that times out must leave the connection usable: cancelling the
// read under it would close it.
func TestWSEchoAfterTimeout(t *testing.T) {
	h := wsHarness(t, newWSServer(t, echo))
	for _, wait := range []string{"0", "30"} {
		if v := h.eval(`ws.recv(` + wait + `)`); v.String() != "null" {
			t.Fatalf("recv(%s) with nothing sent = %v", wait, v)
		}
	}
	if got := h.eval(`ws.send("½ hi"); ws.recv() + " " + ws.open`).String(); got != "½ hi true" {
		t.Errorf("echo = %q", got)
	}
	if got := h.eval(`ws.close(); ws.close(); ws.open + " " + ws.recv() + " " + ws.closeCode`).String(); got != "false null 0" {
		t.Errorf("after close = %q", got)
	}
	if msg, code := h.thrown(`ws.send("x")`); code != "closed" {
		t.Errorf("send after close threw %q, code %q", msg, code)
	}
}

// Messages sent just before the server closed must still reach the script,
// more of them than the queue holds, and a while (ws.open) loop must end.
func TestWSDrainsBeforeClose(t *testing.T) {
	n := testLimits.WSQueue * 3
	h := wsHarness(t, newWSServer(t, func(ctx context.Context, c *websocket.Conn, _ *http.Request) {
		for i := range n {
			if err := c.Write(ctx, websocket.MessageText, fmt.Appendf(nil, "%d", i)); err != nil {
				return
			}
		}
	}))
	time.Sleep(50 * time.Millisecond) // let the queue fill
	got := h.eval(`var want = 0, bad = 0;
		while (ws.open) { var m = ws.recv(2000); if (m !== null && Number(m) !== want++) bad++; }
		want + " " + bad + " " + ws.closeCode + " " + ws.closeReason`).String()
	if want := fmt.Sprintf("%d 0 1000 bye", n); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A connection that failed says so once, inside a while (ws.open) loop too,
// rather than looking like a normal close.
func TestWSFailureIsThrownOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		serve func(context.Context, *websocket.Conn, *http.Request)
		want  string
	}{
		"oversized": {func(ctx context.Context, c *websocket.Conn, _ *http.Request) {
			_ = c.Write(ctx, websocket.MessageText, make([]byte, testLimits.WSMessageBytes+1))
			_, _, _ = c.Read(ctx)
		}, "256 KB limit"},
		"binary": {func(ctx context.Context, c *websocket.Conn, _ *http.Request) {
			_ = c.Write(ctx, websocket.MessageBinary, []byte{1})
			_, _, _ = c.Read(ctx)
		}, "binary message"},
		"dropped": {func(_ context.Context, c *websocket.Conn, _ *http.Request) { _ = c.CloseNow() }, "recv"},
	} {
		t.Run(name, func(t *testing.T) {
			h := wsHarness(t, newWSServer(t, tc.serve))
			h.waitEnded()
			if !h.eval(`ws.open`).ToBoolean() {
				t.Error("ws.open is false before the failure was reported")
			}
			if msg, code := h.thrown(`ws.recv(1000)`); code != "network" || !strings.Contains(msg, tc.want) {
				t.Errorf("recv threw %q, code %q", msg, code)
			}
			if got := h.eval(`ws.open + " " + ws.recv(0) + " " + ws.closeCode`).String(); got != "false null 1006" {
				t.Errorf("afterwards = %q", got)
			}
		})
	}
}

func TestWSConnectRefusals(t *testing.T) {
	var elsewhere atomic.Int32
	other := newServer(t, func(http.ResponseWriter, *http.Request) { elsewhere.Add(1) })
	var auth atomic.Value
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		auth.Store(r.Header.Get("Authorization"))
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, other.URL, http.StatusFound)
		}
	})
	h := newHarness(t, harnessOpts{allowedHosts: []config.AllowedHost{
		{URL: srv.URL, Headers: map[string]string{"Authorization": "s3cret"}}}})
	ws := func(s *httptest.Server) string { return strings.Replace(s.URL, "http", "ws", 1) }
	for _, tc := range []struct{ args, code, want string }{
		{`"` + ws(other) + `"`, "not_allowed", "allowed_hosts"},
		{`"` + strings.Replace(srv.URL, "http", "wss", 1) + `"`, "not_allowed", "allowed_hosts"},
		{`"` + srv.URL + `"`, "undefined", "ws://"},
		{`"` + ws(srv) + `"`, "network", "status 200"},
		{`"` + ws(srv) + `/redirect"`, "network", "status 302"},
		{`"` + ws(srv) + `", {headers: {"sec-websocket-key": "x"}}`, "undefined", "cannot set"},
	} {
		msg, code := h.thrown(`v3.ws.connect(` + tc.args + `)`)
		if code != tc.code || !strings.Contains(msg, tc.want) || strings.Contains(msg, "s3cret") {
			t.Errorf("connect(%s) threw %q, code %q", tc.args, msg, code)
		}
	}
	if auth.Load() != "s3cret" || elsewhere.Load() != 0 {
		t.Errorf("Authorization %q; %d requests elsewhere", auth.Load(), elsewhere.Load())
	}
}

// Closing a connection makes room for another.
func TestWSLimits(t *testing.T) {
	h := wsHarness(t, newWSServer(t, echo))
	for range testLimits.WSConnections - 1 {
		h.eval(`v3.ws.connect(url)`)
	}
	if msg, _ := h.thrown(`v3.ws.connect(url)`); !strings.Contains(msg, "4 connections") {
		t.Errorf("a connection too many threw %q", msg)
	}
	for stmt, want := range map[string]string{
		`ws.send({})`: "must be a string",
		`ws.send(new Array(256*1024+2).join("x"))`: "256 KB limit",
	} {
		if msg, _ := h.thrown(stmt); !strings.Contains(msg, want) {
			t.Errorf("%s threw %q", stmt, msg)
		}
	}
	h.eval(`ws.close()`)
	h.waitFirstEnded()
	h.eval(`v3.ws.connect(url).close()`)
}

// waitFirstEnded waits for the goroutine of the script's first connection.
func (h *scriptHarness) waitFirstEnded() {
	h.t.Helper()
	select {
	case <-h.eng.sockets[0].done:
	case <-time.After(5 * time.Second):
		h.t.Fatal("close did not end the connection")
	}
}

// A hang-up during recv ends the script, and closing the engine ends the
// connections it left open: the server sees them go.
func TestWSStopsWithScript(t *testing.T) {
	arrived, gone := make(chan struct{}, 2), make(chan struct{}, 2)
	srv := newWSServer(t, func(ctx context.Context, c *websocket.Conn, _ *http.Request) {
		arrived <- struct{}{}
		_, _, _ = c.Read(ctx)
		gone <- struct{}{}
	})
	ctx, hangUp := context.WithCancel(context.Background())
	defer hangUp()
	h := newHarness(t, harnessOpts{ctx: ctx, allowedHosts: allow(srv.URL)})
	go func() {
		<-arrived
		<-arrived
		hangUp()
	}()
	url := strings.Replace(srv.URL, "http", "ws", 1)
	err := h.run(`var a = v3.ws.connect("` + url + `"), b = v3.ws.connect("` + url + `");
		try { a.recv(); } catch (e) {} while (true) {}`)
	if !errors.Is(err, ErrDisconnect) {
		t.Errorf("Run = %v, want ErrDisconnect", err)
	}
	sockets := h.eng.sockets
	h.disconnect()
	h.eng.Close()
	for i, s := range sockets {
		if !s.ended() {
			t.Errorf("connection %d outlived the engine", i)
		}
		select {
		case <-gone:
		case <-time.After(5 * time.Second):
			t.Fatal("the server still has a connection")
		}
	}
}

// A server that never acknowledges a close must not hold the caller for the
// library's own ten seconds.
func TestWSCloseDoesNotHang(t *testing.T) {
	release := make(chan struct{})
	srv := newWSServer(t, func(context.Context, *websocket.Conn, *http.Request) { <-release })
	t.Cleanup(func() { close(release) })
	h := wsHarness(t, srv)
	start := time.Now()
	h.eval(`ws.close()`)
	if d := time.Since(start); d > wsCloseWait+2*time.Second {
		t.Errorf("close took %s", d)
	}
}

// dialUnread connects to srv without starting the connection's reader, for a
// test that decides when it runs.
func (h *scriptHarness) dialUnread(srv *httptest.Server) *scriptSocket {
	h.t.Helper()
	ctx, trace := traceConn(h.t.Context())
	conn, _, err := websocket.Dial(ctx, srv.URL, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	s := &scriptSocket{eng: h.eng, conn: conn, raw: trace.conn, msgs: make(chan string, testLimits.WSQueue), done: make(chan struct{})}
	s.ctx, s.cancel = context.WithCancel(h.eng.ctx)
	return s
}

// The same must hold when the closing handshake starts before the reader does:
// then only closing the connection ends it, and the reader with it.
func TestWSCloseBeforeReaderStarts(t *testing.T) {
	release := make(chan struct{})
	srv := newWSServer(t, func(context.Context, *websocket.Conn, *http.Request) { <-release })
	t.Cleanup(func() { close(release) })
	s := newHarness(t, harnessOpts{}).dialUnread(srv)
	go func() {
		time.Sleep(200 * time.Millisecond)
		s.read()
	}()
	start := time.Now()
	s.close()
	select {
	case <-s.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the reader did not end")
	}
	if d := time.Since(start); d > wsCloseWait+time.Second {
		t.Errorf("the connection took %s to end", d)
	}
}

// Closing a connection the server has already closed, as a script tidying up
// does, must not lose the server's reason.
func TestWSCloseKeepsServerReason(t *testing.T) {
	h := wsHarness(t, newWSServer(t, func(context.Context, *websocket.Conn, *http.Request) {}))
	h.waitEnded()
	if got := h.eval(`ws.close(); ws.open + " " + ws.closeCode + " " + ws.closeReason`).String(); got != "false 1000 bye" {
		t.Errorf("after close = %q", got)
	}
}

// A script that keeps a closed connection must not keep the messages it never
// received, though it can still receive them until it calls close.
func TestWSCloseReleasesMessages(t *testing.T) {
	t.Run("server closed", func(t *testing.T) {
		h := wsHarness(t, newWSServer(t, func(ctx context.Context, c *websocket.Conn, _ *http.Request) {
			for _, m := range []string{"one", "two", "three"} {
				_ = c.Write(ctx, websocket.MessageText, []byte(m))
			}
		}))
		h.waitEnded()
		s := h.eng.sockets[0]
		if got := h.eval(`ws.recv()`).String(); got != "one" || len(s.msgs) != 2 {
			t.Fatalf("recv after the server closed = %q, %d waiting", got, len(s.msgs))
		}
		if got := h.eval(`ws.close(); ws.open + " " + ws.recv() + " " + ws.closeCode`).String(); got != "false null 1000" {
			t.Errorf("after close = %q", got)
		}
		if n := len(s.msgs); n != 0 {
			t.Errorf("%d messages kept after close", n)
		}
	})
	// The reader has a message in hand when close is called, and queues it
	// only after the server has acknowledged the close.
	t.Run("late message", func(t *testing.T) {
		s := newHarness(t, harnessOpts{}).dialUnread(newWSServer(t, echo))
		msgs := s.msgs
		go func() {
			time.Sleep(200 * time.Millisecond)
			msgs <- "late"
			s.read()
		}()
		s.close()
		if !s.ended() || s.msgs != nil {
			t.Errorf("close returned with the reader ended %v, %d messages kept", s.ended(), len(s.msgs))
		}
	})
	// The reader is adding messages when close is called.
	t.Run("while receiving", func(t *testing.T) {
		srv := newWSServer(t, func(ctx context.Context, c *websocket.Conn, _ *http.Request) {
			ctx = c.CloseRead(ctx)
			for c.Write(ctx, websocket.MessageText, []byte("x")) == nil {
			}
		})
		h := wsHarness(t, srv)
		for i := range 30 {
			h.eval(`ws.recv(); ws.close()`)
			s := h.eng.sockets[len(h.eng.sockets)-1]
			if !s.ended() || len(s.msgs) != 0 {
				t.Fatalf("close %d: reader ended %v, %d messages kept", i, s.ended(), len(s.msgs))
			}
			h.eval(`ws = v3.ws.connect(url)`)
		}
	})
}
