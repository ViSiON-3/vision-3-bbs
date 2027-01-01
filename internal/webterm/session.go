package webterm

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"time"

	"github.com/coder/websocket"

	"github.com/ViSiON-3/vision-3-bbs/internal/telnetclient"
	"github.com/ViSiON-3/vision-3-bbs/internal/telnetserver"
)

const (
	// The page draws a fixed VGA text screen.
	screenWidth  = 80
	screenHeight = 25

	// termType has the board send UTF-8 and load the VGA palette, which is
	// what xterm.js draws from.
	termType = "xterm-256color"

	// maxMessage bounds one message from the page, which sends keystrokes and
	// splits pastes into smaller pieces than this.
	maxMessage = 4096
	// maxTypeahead is how many messages wait while the board is not reading.
	maxTypeahead = 256
)

// Timings of a call. Variables so a test can shorten them.
var (
	pingInterval = 30 * time.Second
	pingTimeout  = 15 * time.Second
	writeTimeout = 30 * time.Second
)

// Session is a caller on the web terminal. It is a telnet session underneath,
// but a type of its own so the board can tell the two apart.
type Session struct {
	*telnetserver.TelnetSessionAdapter
}

// addrConn is a connection that reports the caller's addresses. A bare
// net.Pipe calls itself "pipe", which the ACS takes for a local caller.
type addrConn struct {
	net.Conn
	remote, local net.Addr
}

func (c addrConn) RemoteAddr() net.Addr { return c.remote }
func (c addrConn) LocalAddr() net.Addr  { return c.local }

// runCall carries one call between ws and handler until either side ends it.
//
// The session reads from a pipe rather than from ws itself, because the
// session layer interrupts reads with deadlines and a deadline missed on a
// websocket closes it. telnetclient answers the telnet negotiation on the
// browser's behalf.
func runCall(ctx context.Context, ws *websocket.Conn, remote, local net.Addr, handler func(*Session)) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	boardEnd, browserEnd := net.Pipe()
	browser := telnetclient.NewConn(browserEnd, telnetclient.Options{
		TermType: termType, Width: screenWidth, Height: screenHeight,
	})
	hangUp := func() {
		cancel()
		_ = browserEnd.Close() // the board's next read or write fails
	}

	outputDone := make(chan struct{})
	go func() {
		defer close(outputDone)
		defer hangUp()
		copyOutput(ctx, ws, browser)
	}()

	typed := make(chan []byte, maxTypeahead)
	go func() {
		defer hangUp()
		readKeys(ctx, ws, typed)
	}()
	go func() {
		for {
			select {
			case p := <-typed:
				if _, err := browser.Write(p); err != nil {
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		defer hangUp()
		keepAlive(ctx, ws)
	}()

	tc := telnetserver.NewTelnetConn(addrConn{Conn: boardEnd, remote: remote, local: local})
	defer func() {
		if r := recover(); r != nil {
			slog.Error("web terminal panic", "remote", remote.String(), "panic", r)
		}
		_ = tc.Close() // best-effort close on teardown
		<-outputDone   // the goodbye screen is still on its way out
		_ = ws.Close(websocket.StatusNormalClosure, "")
	}()

	if err := tc.Negotiate(); err != nil {
		slog.Error("web terminal negotiation failed", "remote", remote.String(), "error", err)
		return
	}
	tc.DetectTerminalSize()
	adapter := telnetserver.NewTelnetSessionAdapter(tc)
	defer func() { _ = adapter.Close() }() // ends the session context
	handler(&Session{TelnetSessionAdapter: adapter})
}

// copyOutput sends the board's output to the page until the board hangs up.
func copyOutput(ctx context.Context, ws *websocket.Conn, board io.Reader) {
	buf := make([]byte, 16*1024)
	for {
		n, err := board.Read(buf)
		if n > 0 {
			wctx, cancel := context.WithTimeout(ctx, writeTimeout)
			werr := ws.Write(wctx, websocket.MessageBinary, buf[:n])
			cancel()
			if werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// readKeys queues what the caller types. It never waits for the board, since
// pongs and the browser's close arrive through the same reads.
func readKeys(ctx context.Context, ws *websocket.Conn, typed chan<- []byte) {
	for {
		_, p, err := ws.Read(ctx)
		if err != nil {
			return
		}
		select {
		case typed <- p:
		default:
			_ = ws.Close(websocket.StatusPolicyViolation, "too much typed ahead")
			return
		}
	}
}

// keepAlive returns once the browser stops answering, so a laptop lid closed
// mid-call does not hold a node. It also keeps proxies from timing out a
// quiet call.
func keepAlive(ctx context.Context, ws *websocket.Conn) {
	t := time.NewTicker(pingInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		pctx, cancel := context.WithTimeout(ctx, pingTimeout)
		err := ws.Ping(pctx)
		cancel()
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				slog.Info("web terminal browser stopped answering", "error", err)
			}
			return
		}
	}
}
