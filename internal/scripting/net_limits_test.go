package scripting

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/coder/websocket"
)

// Each HTTP limit the sysop sets applies at its boundary, in place of the
// default, and a script can't ask for more.
func TestHTTPConfiguredLimits(t *testing.T) {
	var oversized atomic.Bool
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			<-r.Context().Done()
			return
		}
		body, _ := io.ReadAll(r.Body)
		if len(body) > 2048 {
			oversized.Store(true)
		}
		if r.URL.Path == "/over" {
			body = append(body, 'x')
		}
		_, _ = w.Write(body)
	})
	h := newHarness(t, harnessOpts{allowedHosts: allow(srv.URL), network: config.ScriptNetworkConfig{
		TimeoutSeconds: 1, MaxTimeoutSeconds: 2, HTTPRequestKB: 2, HTTPResponseKB: 2}})
	h.eval(`var base = "` + srv.URL + `", kb2 = new Array(2049).join("x");`)
	if n := h.eval(`v3.http.post(base, kb2, {timeout: 2000}).body.length`).ToInteger(); n != 2048 {
		t.Errorf("a request and response at the limit returned %d bytes", n)
	}
	for stmt, want := range map[string]string{
		`v3.http.post(base, kb2 + "x")`:                        "body is 2049 bytes, over the 2 KB limit",
		`v3.http.post(base + "/over", kb2)`:                    "the response is over the 2 KB limit",
		`v3.http.get(base, {timeout: 2001})`:                   "timeout must be 1 to 2000",
		`v3.ws.connect("ws" + base.slice(4), {timeout: 2001})`: "timeout must be 1 to 2000",
	} {
		if msg, _ := h.thrown(stmt); !strings.Contains(msg, want) {
			t.Errorf("%s threw %q, want %q", stmt, msg, want)
		}
	}
	if oversized.Load() {
		t.Error("a request over the limit reached the server")
	}
	start := time.Now()
	if msg, code := h.thrown(`v3.http.get(base + "/slow")`); code != "timeout" || !strings.Contains(msg, "within 1s") {
		t.Errorf("a slow answer threw %q, code %q", msg, code)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("the default timeout of 1 s took %s", d)
	}
}

func TestWSConfiguredLimits(t *testing.T) {
	srv := newWSServer(t, func(ctx context.Context, c *websocket.Conn, r *http.Request) {
		if r.URL.Path == "/big" {
			_ = c.Write(ctx, websocket.MessageText, make([]byte, 1025))
		}
		echo(ctx, c, r)
	})
	h := newHarness(t, harnessOpts{allowedHosts: allow(srv.URL), network: config.ScriptNetworkConfig{
		WSConnections: 2, WSMessageKB: 1, WSQueue: 3}})
	h.eval(`var url = "` + strings.Replace(srv.URL, "http", "ws", 1) + `", kb = new Array(1025).join("x");
		var ws = v3.ws.connect(url), other = v3.ws.connect(url);`)
	if n := cap(h.eng.sockets[0].msgs); n != 3 {
		t.Errorf("the queue holds %d messages, want 3", n)
	}
	if msg, _ := h.thrown(`v3.ws.connect(url)`); !strings.Contains(msg, "2 connections") {
		t.Errorf("a third connection threw %q", msg)
	}
	// Only now: the oversized message ends this connection, which frees its place.
	h.eval(`other.close(); var big = v3.ws.connect(url + "/big");`)
	if n := h.eval(`ws.send(kb); ws.recv(5000).length`).ToInteger(); n != 1024 {
		t.Errorf("a message at the limit came back with %d bytes", n)
	}
	for stmt, want := range map[string]string{
		`ws.send(kb + "x")`: "1 KB limit",
		`big.recv(5000)`:    "a message is over the 1 KB limit",
	} {
		if msg, _ := h.thrown(stmt); !strings.Contains(msg, want) {
			t.Errorf("%s threw %q, want %q", stmt, msg, want)
		}
	}
}

// A server that stops reading holds up a send for the time the sysop set.
func TestWSConfiguredSendTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := newWSServer(t, func(context.Context, *websocket.Conn, *http.Request) { <-release })
	t.Cleanup(func() { close(release) })
	h := newHarness(t, harnessOpts{allowedHosts: allow(srv.URL), network: config.ScriptNetworkConfig{
		WSSendTimeoutSeconds: 1, WSMessageKB: 16384, WSQueue: 1}})
	// Built here: joining 8 MB in JavaScript takes minutes on a slow machine.
	if err := h.eng.vm.Set("mb8", strings.Repeat("x", 8<<20)); err != nil {
		t.Fatal(err)
	}
	msg, code := h.thrown(`var ws = v3.ws.connect("` + strings.Replace(srv.URL, "http", "ws", 1) + `");
		for (var i = 0; i < 8; i++) ws.send(mb8);`)
	if code != "timeout" || !strings.Contains(msg, "within 1s") {
		t.Errorf("threw %q, code %q", msg, code)
	}
}

// A connection the server closed still holds what the script has not read, so
// it counts until that is read or dropped: otherwise the limits would not
// bound a script's memory.
func TestWSUnreadMessagesCount(t *testing.T) {
	srv := newWSServer(t, func(ctx context.Context, c *websocket.Conn, _ *http.Request) {
		_ = c.Write(ctx, websocket.MessageText, []byte("hi"))
	})
	h := newHarness(t, harnessOpts{allowedHosts: allow(srv.URL), network: config.ScriptNetworkConfig{WSConnections: 1}})
	h.eval(`var url = "` + strings.Replace(srv.URL, "http", "ws", 1) + `"; var ws = v3.ws.connect(url);`)
	for _, free := range []string{`ws.recv()`, `ws.close()`} {
		h.waitEnded()
		if msg, _ := h.thrown(`v3.ws.connect(url)`); !strings.Contains(msg, "unread messages") {
			t.Errorf("with a message unread, connect threw %q", msg)
		}
		h.eval(free + `; ws = v3.ws.connect(url)`)
	}
}
