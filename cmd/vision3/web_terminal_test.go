package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/webterm"
)

// The web terminal is as public as telnet, so the limits that keep bots off
// telnet must turn them away here too, by the address the proxy vouches for.
func TestWebTerminalAppliesConnectionLimits(t *testing.T) {
	const caller = "198.51.100.7"
	blocked := &IPList{ips: map[string]bool{caller: true}}
	for _, tt := range []struct {
		name  string
		setup func(*ConnectionTracker)
		want  string // part of the refusal; "" when the call gets through
	}{
		{"no limits", func(*ConnectionTracker) {}, ""},
		{"blocklist", func(ct *ConnectionTracker) { ct.blocklist = blocked }, "IP address is blocked"},
		{"max nodes", func(ct *ConnectionTracker) { ct.maxNodes = 1; ct.AddConnection(addr("192.0.2.1")) }, "maximum nodes reached"},
		{"per IP", func(ct *ConnectionTracker) { ct.maxConnectionsPerIP = 1; ct.AddConnection(addr(caller)) }, "maximum connections per IP"},
		{"rate", func(ct *ConnectionTracker) { ct.SetConnRateLimit(true, 1, 10, 90) }, "connection rate limit exceeded"},
		{"someone else is blocked", func(ct *ConnectionTracker) { ct.blocklist = &IPList{ips: map[string]bool{"192.0.2.1": true}} }, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ct := newRateTracker()
			tt.setup(ct)
			probe, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			port := probe.Addr().(*net.TCPAddr).Port
			_ = probe.Close()

			srv, err := webterm.NewServer(webTerminalConfig(
				config.WebTerminalConfig{Host: "127.0.0.1", Port: port, TrustedProxies: []string{"127.0.0.1"}}, ct,
				func(s *webterm.Session) { _, _ = fmt.Fprintf(s, "session for %s", extractIP(s.RemoteAddr())) }))
			if err != nil {
				t.Fatal(err)
			}
			go func() { _ = srv.ListenAndServe() }()
			defer func() { _ = srv.Close() }()

			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			var ws *websocket.Conn
			for ws == nil {
				ws, _, err = websocket.Dial(ctx, fmt.Sprintf("ws://127.0.0.1:%d/ws", port),
					&websocket.DialOptions{HTTPHeader: http.Header{"X-Forwarded-For": {caller}}})
				if ctx.Err() != nil {
					t.Fatal(err)
				}
				time.Sleep(5 * time.Millisecond) // until it listens
			}
			defer func() { _ = ws.CloseNow() }()
			var out strings.Builder
			for {
				_, p, err := ws.Read(ctx)
				out.Write(p)
				if err != nil {
					break
				}
			}
			want := tt.want
			if want == "" {
				want = "session for " + caller
			}
			if !strings.Contains(out.String(), want) {
				t.Errorf("caller saw %q, want %q", out.String(), want)
			}
			if tt.want != "" && strings.Contains(out.String(), "session for") {
				t.Error("a refused caller reached the session handler")
			}
		})
	}
}
