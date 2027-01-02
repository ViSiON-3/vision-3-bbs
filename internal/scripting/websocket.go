package scripting

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/jsutil"
	"github.com/coder/websocket"
	"github.com/dop251/goja"
)

// scriptSocket is one WebSocket connection a script opened with
// v3.ws.connect. A goroutine reads it into msgs, because the library closes a
// connection when a read is cancelled: a recv that times out must stop
// waiting without stopping the read.
type scriptSocket struct {
	eng    *Engine
	conn   *websocket.Conn
	raw    net.Conn // what conn runs over
	origin string
	ctx    context.Context
	cancel context.CancelFunc

	// msgs holds the messages not yet received by the script. When it is full
	// the goroutine stops reading, so the server has to wait. close drops it.
	msgs chan string
	// done is closed when the goroutine ends. readErr says why, and is not
	// written after that.
	done    chan struct{}
	readErr error

	// closed is set when the script called close, closedHere when that is what
	// ended the connection, and failed when a failure has been thrown to the
	// script. Only the script's goroutine uses them.
	closed, closedHere, failed bool
}

// errBinaryMessage ends a connection whose server sent a binary message.
const errBinaryMessage = netReason("the server sent a binary message, which is not supported")

// scriptWSClient opens WebSocket connections. It does not follow redirects, for
// the reason scriptTransport gives.
var scriptWSClient = &http.Client{
	Transport:     scriptTransport,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// registerWS creates the v3.ws object, which opens WebSocket connections to
// the servers in ScriptConfig.AllowedHosts.
func registerWS(v3 *goja.Object, eng *Engine) {
	obj := eng.vm.NewObject()

	// connect(url, opts) — returns a connection object.
	jsutil.Set(obj, "connect", func(call goja.FunctionCall) goja.Value {
		return eng.wsConnect(call.Argument(0), call.Argument(1))
	})

	jsutil.Set(v3, "ws", obj)
}

// wsConnect opens a connection and returns its script object.
func (eng *Engine) wsConnect(rawURL, opts goja.Value) goja.Value {
	const call = "v3.ws.connect"
	target, origin, secret := eng.allowedTarget(call, rawURL, webSocketSchemes)
	o := eng.netOptions(call, opts, secret)

	// Connections that have ended no longer need closing, and count only while
	// they hold messages: the limits are what bounds a script's queues.
	eng.sockets = slices.DeleteFunc(eng.sockets, func(s *scriptSocket) bool {
		return s.ended() && len(s.msgs) == 0
	})
	if len(eng.sockets) >= eng.net.WSConnections {
		panic(eng.vm.NewGoError(fmt.Errorf("%s: %d connections are open or hold unread messages, the most one script may have", call, eng.net.WSConnections)))
	}

	eng.startReader() // a hang-up is noticed by reading the session
	dialCtx, cancelDial := context.WithTimeout(eng.ctx, o.timeout)
	defer cancelDial()
	dialCtx, trace := traceConn(dialCtx)
	conn, resp, err := websocket.Dial(dialCtx, target.String(), &websocket.DialOptions{
		HTTPClient: scriptWSClient,
		HTTPHeader: o.headers,
	})
	if err != nil {
		if errors.Is(err, websocket.ErrBadStatus) && resp != nil {
			err = netReason(fmt.Sprintf("the server answered with status %d, not a WebSocket", resp.StatusCode))
		}
		eng.throwNet(call, origin, o.timeout, trace.conn != nil, err)
	}
	conn.SetReadLimit(int64(eng.net.WSMessageBytes))
	slog.Info("V3 script WebSocket opened", "node", eng.session.NodeNumber, "host", origin)

	s := &scriptSocket{
		eng: eng, conn: conn, raw: trace.conn, origin: origin,
		msgs: make(chan string, eng.net.WSQueue),
		done: make(chan struct{}),
	}
	s.ctx, s.cancel = context.WithCancel(eng.ctx)
	eng.sockets = append(eng.sockets, s)
	go s.read()
	return s.object()
}

// read queues incoming messages until the connection ends.
func (s *scriptSocket) read() {
	defer close(s.done)
	defer s.cancel()
	for {
		kind, data, err := s.conn.Read(s.ctx)
		if err == nil && kind != websocket.MessageText {
			err = errBinaryMessage
		}
		if err != nil {
			s.readErr = err
			_ = s.conn.CloseNow() // already over, or not worth a handshake
			return
		}
		select {
		case s.msgs <- string(data):
		case <-s.ctx.Done():
			s.readErr = s.ctx.Err()
			_ = s.conn.CloseNow() // the script is finished with it
			return
		}
	}
}

// ended reports whether the connection is over. Messages may still be queued.
func (s *scriptSocket) ended() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

// failure returns why an ended connection failed, or nil when either side
// closed it.
func (s *scriptSocket) failure() error {
	if s.closed || websocket.CloseStatus(s.readErr) != -1 {
		return nil
	}
	if errors.Is(s.readErr, websocket.ErrMessageTooBig) {
		return netReason(fmt.Sprintf("a message is over the %s limit", formatBytes(s.eng.net.WSMessageBytes)))
	}
	return s.readErr
}

// open reports whether recv may still have something to say: a message, or a
// failure it has not thrown yet.
func (s *scriptSocket) open() bool {
	if s.closed || s.failed {
		return false
	}
	return !s.ended() || len(s.msgs) > 0 || s.failure() != nil
}

// recv returns the next message, or null when none came within timeout or the
// connection was closed. timeout nil waits as long as it takes.
func (s *scriptSocket) recv(timeout *time.Duration) goja.Value {
	if s.closed || s.failed {
		return goja.Null()
	}
	// Queued messages come first, even after the connection has ended.
	select {
	case msg := <-s.msgs:
		return s.eng.vm.ToValue(msg)
	default:
	}
	var expired <-chan time.Time
	if timeout != nil {
		timer := time.NewTimer(*timeout)
		defer timer.Stop()
		expired = timer.C
	}
	select {
	case msg := <-s.msgs:
		return s.eng.vm.ToValue(msg)
	case <-expired:
		return goja.Null()
	case <-s.eng.ctx.Done():
		panic(s.eng.vm.NewGoError(ErrTerminated))
	case <-s.done:
	}
	// The last message may have been queued just before the end.
	select {
	case msg := <-s.msgs:
		return s.eng.vm.ToValue(msg)
	default:
	}
	if err := s.failure(); err != nil {
		s.failed = true
		s.eng.throwNet("recv", s.origin, 0, true, err)
	}
	return goja.Null()
}

// send sends one text message.
func (s *scriptSocket) send(v goja.Value) {
	const call = "send"
	vm := s.eng.vm
	text, err := textArg(call, "message", v)
	if err == nil {
		err = checkBytes(call, "message", len(text), s.eng.net.WSMessageBytes)
	}
	if err != nil {
		panic(vm.NewGoError(err))
	}
	if s.closed || s.ended() {
		panic(s.eng.netError(netCodeClosed, fmt.Errorf("%s: the connection to %s is closed", call, s.origin)))
	}
	ctx, cancel := context.WithTimeout(s.eng.ctx, s.eng.net.WSSendTimeout)
	defer cancel()
	if err := s.conn.Write(ctx, websocket.MessageText, []byte(text)); err != nil {
		s.eng.throwNet(call, s.origin, s.eng.net.WSSendTimeout, true, err)
	}
}

// close ends the connection, giving the server up to wsCloseWait to
// acknowledge it. Messages not yet received are dropped.
func (s *scriptSocket) close() {
	if s.closed {
		return
	}
	s.closed = true
	if !s.ended() {
		s.closedHere = true
		s.closeHandshake()
	}
	// The script may keep the object, which must not keep the messages. The
	// reader can still be adding one until it is done.
	<-s.done
	s.msgs = nil
}

// closeHandshake closes a connection that is still up and stops its reader.
func (s *scriptSocket) closeHandshake() {
	acked := make(chan struct{})
	go func() {
		defer close(acked)
		_ = s.conn.Close(websocket.StatusNormalClosure, "") // best effort; it is over either way
	}()
	timer := time.NewTimer(wsCloseWait)
	defer timer.Stop()
	// Taking messages keeps read going, so it can see the acknowledgement.
	for waiting := true; waiting; {
		select {
		case <-s.msgs:
		case <-acked:
			waiting = false
		case <-timer.C:
			waiting = false
		case <-s.eng.ctx.Done():
			waiting = false
		}
	}
	s.cancel()
	// The library gives the handshake its own deadlines and has no way to cut
	// them short, so end it by closing the connection under it.
	_ = s.raw.Close() // closed already when the server acknowledged
	<-acked
}

// object builds the script object for the connection.
func (s *scriptSocket) object() goja.Value {
	vm := s.eng.vm
	obj := vm.NewObject()
	jsutil.Set(obj, "send", func(call goja.FunctionCall) goja.Value {
		s.send(call.Argument(0))
		return goja.Undefined()
	})
	jsutil.Set(obj, "recv", func(call goja.FunctionCall) goja.Value {
		if isNullish(call.Argument(0)) {
			return s.recv(nil)
		}
		ms := min(max(call.Argument(0).ToInteger(), 0), time.Hour.Milliseconds())
		timeout := time.Duration(ms) * time.Millisecond
		return s.recv(&timeout)
	})
	jsutil.Set(obj, "close", func(goja.FunctionCall) goja.Value {
		s.close()
		return goja.Undefined()
	})
	getter := func(name string, get func() any) {
		jsutil.DefineAccessor(obj, name, vm.ToValue(func(goja.FunctionCall) goja.Value {
			return vm.ToValue(get())
		}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	}
	getter("open", func() any { return s.open() })
	// The server's close code and reason: 0 and "" until it has closed the
	// connection, 1006 when it went without saying why.
	getter("closeCode", func() any {
		var ce websocket.CloseError
		switch {
		case !s.ended() || s.closedHere:
			return 0
		case errors.As(s.readErr, &ce):
			return int(ce.Code)
		}
		return int(websocket.StatusAbnormalClosure)
	})
	getter("closeReason", func() any {
		var ce websocket.CloseError
		if s.ended() && !s.closedHere && errors.As(s.readErr, &ce) {
			return ce.Reason
		}
		return ""
	})
	return obj
}

// closeSockets ends every connection the script left open and waits briefly
// for their goroutines, so nothing outlives the script.
func (eng *Engine) closeSockets() {
	for _, s := range eng.sockets {
		s.cancel()
	}
	timeout := time.After(2 * time.Second)
	for _, s := range eng.sockets {
		select {
		case <-s.done:
		case <-timeout:
			slog.Warn("V3 script WebSocket did not close within 2s", "node", eng.session.NodeNumber, "host", s.origin)
			return
		}
	}
	eng.sockets = nil
}
