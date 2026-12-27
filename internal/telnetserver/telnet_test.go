package telnetserver

import (
	"bytes"
	"io"
	"net"
	"testing"
	"time"
)

// fakeAddr is a stub net.Addr for the in-memory connection.
type fakeAddr struct{}

func (fakeAddr) Network() string { return "tcp" }
func (fakeAddr) String() string  { return "127.0.0.1:0" }

// fakeConn is a deterministic net.Conn backed by a fixed read buffer and a
// capture buffer for writes. Deadline setters are no-ops.
type fakeConn struct {
	r *bytes.Reader
	w bytes.Buffer
}

func newFakeConn(in []byte) *fakeConn { return &fakeConn{r: bytes.NewReader(in)} }

func (f *fakeConn) Read(p []byte) (int, error)         { return f.r.Read(p) }
func (f *fakeConn) Write(p []byte) (int, error)        { return f.w.Write(p) }
func (f *fakeConn) Close() error                       { return nil }
func (f *fakeConn) LocalAddr() net.Addr                { return fakeAddr{} }
func (f *fakeConn) RemoteAddr() net.Addr               { return fakeAddr{} }
func (f *fakeConn) SetDeadline(t time.Time) error      { return nil }
func (f *fakeConn) SetReadDeadline(t time.Time) error  { return nil }
func (f *fakeConn) SetWriteDeadline(t time.Time) error { return nil }

// drainRead reads the telnet connection to EOF, returning the decoded payload.
func drainRead(t *testing.T, tc *TelnetConn) []byte {
	t.Helper()
	var out []byte
	buf := make([]byte, 64)
	for {
		n, err := tc.Read(buf)
		out = append(out, buf[:n]...)
		if err != nil {
			if err != io.EOF {
				t.Fatalf("Read returned unexpected error: %v", err)
			}
			return out
		}
	}
}

func TestRead_StripsIACNegotiation(t *testing.T) {
	// IAC DO NAWS, then "hello", then IAC WILL ECHO — only "hello" should surface.
	in := []byte{IAC, DO, OptNAWS}
	in = append(in, []byte("hello")...)
	in = append(in, IAC, WILL, OptEcho)

	tc := NewTelnetConn(newFakeConn(in))
	got := drainRead(t, tc)
	if string(got) != "hello" {
		t.Errorf("decoded payload = %q, want %q", got, "hello")
	}
}

func TestRead_StripsCRNUL(t *testing.T) {
	// NVT clients send Enter as CR NUL; the NUL must not reach the application.
	// A NUL not preceded by CR is passed through untouched.
	in := []byte{'a', '\r', 0x00, 'b', 0x00, 'c', '\r', '\n'}
	tc := NewTelnetConn(newFakeConn(in))
	got := drainRead(t, tc)
	want := []byte{'a', '\r', 'b', 0x00, 'c', '\r', '\n'}
	if !bytes.Equal(got, want) {
		t.Errorf("decoded payload = %q, want %q", got, want)
	}
}

func TestRead_CRNULNotStrippedAcrossIAC(t *testing.T) {
	// Only a NUL directly after the CR is stripped. An escaped 0xFF (IAC IAC)
	// or a telnet command between them means the NUL is real data.
	for _, mid := range [][]byte{{IAC, IAC}, {IAC, 241 /* NOP */}} {
		in := append(append([]byte{'\r'}, mid...), 0x00)
		got := drainRead(t, NewTelnetConn(newFakeConn(in)))
		want := []byte{'\r'}
		if mid[1] == IAC {
			want = append(want, 0xFF)
		}
		want = append(want, 0x00)
		if !bytes.Equal(got, want) {
			t.Errorf("input %q: decoded payload = %q, want %q", in, got, want)
		}
	}
}

func TestRead_StripsCRNULAcrossReads(t *testing.T) {
	// CR and NUL arriving in separate Read calls must still be collapsed.
	tc := NewTelnetConn(newFakeConn([]byte{'\r', 0x00, 'x'}))
	buf := make([]byte, 1)
	var out []byte
	for {
		n, err := tc.Read(buf)
		out = append(out, buf[:n]...)
		if err != nil {
			break
		}
	}
	if want := []byte{'\r', 'x'}; !bytes.Equal(out, want) {
		t.Errorf("decoded payload = %q, want %q", out, want)
	}
}

func TestRead_UnescapesDoubledIAC(t *testing.T) {
	// 0xFF in the data stream arrives doubled (IAC IAC) and must decode to one 0xFF.
	in := []byte{'a', IAC, IAC, 'b'}
	tc := NewTelnetConn(newFakeConn(in))
	got := drainRead(t, tc)
	want := []byte{'a', 0xFF, 'b'}
	if !bytes.Equal(got, want) {
		t.Errorf("decoded payload = %v, want %v", got, want)
	}
}

func TestRead_ConsumesUnknownIACCommand(t *testing.T) {
	// IAC followed by a non-option command byte (e.g. AYT=246) is consumed silently.
	in := []byte{'x', IAC, 246, 'y'}
	tc := NewTelnetConn(newFakeConn(in))
	got := drainRead(t, tc)
	if string(got) != "xy" {
		t.Errorf("decoded payload = %q, want %q", got, "xy")
	}
}

func TestRead_NAWSSetsWindowSize(t *testing.T) {
	// IAC SB NAWS <w hi><w lo><h hi><h lo> IAC SE; 70x24 is within BBS limits.
	in := []byte{IAC, SB, OptNAWS, 0, 70, 0, 24, IAC, SE}
	in = append(in, []byte("data")...)
	tc := NewTelnetConn(newFakeConn(in))

	got := drainRead(t, tc)
	if string(got) != "data" {
		t.Errorf("decoded payload = %q, want %q", got, "data")
	}
	w, h := tc.WindowSize()
	if w != 70 || h != 24 {
		t.Errorf("WindowSize() = %dx%d, want 70x24", w, h)
	}
}

func TestRead_NAWSCapsOversizeDimensions(t *testing.T) {
	// Width 0x00FF (255) carries a 0xFF that must be doubled inside the SB; the
	// width passes through so wide terminals get hard-wrapped art, while the
	// height is capped to the BBS maximum of 25.
	in := []byte{IAC, SB, OptNAWS, 0x00, IAC, IAC, 0x00, 100, IAC, SE}
	tc := NewTelnetConn(newFakeConn(in))
	drainRead(t, tc)
	w, h := tc.WindowSize()
	if w != 255 || h != 25 {
		t.Errorf("WindowSize() = %dx%d, want 255x25 (height capped)", w, h)
	}
}

func TestRead_TermTypeSubnegotiation(t *testing.T) {
	// IAC SB TERMTYPE IS "VT100" IAC SE -> TermType() lowercased.
	in := []byte{IAC, SB, OptTermType, TermTypeIs}
	in = append(in, []byte("VT100")...)
	in = append(in, IAC, SE)
	tc := NewTelnetConn(newFakeConn(in))
	drainRead(t, tc)
	if got := tc.TermType(); got != "vt100" {
		t.Errorf("TermType() = %q, want %q", got, "vt100")
	}
}

func TestTermType_DefaultsToAnsi(t *testing.T) {
	tc := NewTelnetConn(newFakeConn(nil))
	if got := tc.TermType(); got != "ansi" {
		t.Errorf("TermType() = %q, want %q", got, "ansi")
	}
}

func TestWindowSize_Defaults(t *testing.T) {
	tc := NewTelnetConn(newFakeConn(nil))
	if w, h := tc.WindowSize(); w != 80 || h != 25 {
		t.Errorf("default WindowSize() = %dx%d, want 80x25", w, h)
	}
}

func TestWrite_EscapesIAC(t *testing.T) {
	fc := newFakeConn(nil)
	tc := NewTelnetConn(fc)

	n, err := tc.Write([]byte{'a', 0xFF, 'b'})
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if n != 3 {
		t.Errorf("Write returned n=%d, want 3 (original byte count)", n)
	}
	want := []byte{'a', IAC, IAC, 'b'}
	if !bytes.Equal(fc.w.Bytes(), want) {
		t.Errorf("written bytes = %v, want %v", fc.w.Bytes(), want)
	}
}

func TestWrite_FastPathNoIAC(t *testing.T) {
	fc := newFakeConn(nil)
	tc := NewTelnetConn(fc)
	n, err := tc.Write([]byte("plain"))
	if err != nil || n != 5 {
		t.Fatalf("Write = (%d, %v), want (5, nil)", n, err)
	}
	if fc.w.String() != "plain" {
		t.Errorf("written = %q, want %q", fc.w.String(), "plain")
	}
}

func TestWrite_Empty(t *testing.T) {
	fc := newFakeConn(nil)
	tc := NewTelnetConn(fc)
	n, err := tc.Write(nil)
	if n != 0 || err != nil {
		t.Errorf("Write(nil) = (%d, %v), want (0, nil)", n, err)
	}
	if fc.w.Len() != 0 {
		t.Errorf("expected no bytes written, got %d", fc.w.Len())
	}
}

func TestProcessNegotiationBytes_DetectsWillTermType(t *testing.T) {
	tc := NewTelnetConn(newFakeConn(nil))
	tc.processNegotiationBytes([]byte{IAC, WILL, OptTermType})
	if !tc.willTermType {
		t.Error("expected willTermType=true after IAC WILL TERMTYPE")
	}
}

func TestNegotiate_SendsExpectedOptions(t *testing.T) {
	server, client := net.Pipe()
	tc := NewTelnetConn(server)
	t.Cleanup(func() { _ = tc.Close(); _ = client.Close() })

	done := make(chan error, 1)
	go func() { done <- tc.Negotiate() }()

	expected := []byte{
		IAC, WILL, OptEcho,
		IAC, WILL, OptSGA,
		IAC, DO, OptSGA,
		IAC, DONT, OptLinemode,
		IAC, DO, OptNAWS,
		IAC, DO, OptTermType,
	}
	got := make([]byte, len(expected))
	if _, err := io.ReadFull(client, got); err != nil {
		t.Fatalf("reading negotiation bytes: %v", err)
	}
	if !bytes.Equal(got, expected) {
		t.Errorf("negotiation bytes = %v, want %v", got, expected)
	}

	// Close the client so Negotiate's drain returns promptly instead of waiting
	// out the 500ms deadline.
	client.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Negotiate returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Negotiate did not return after client close")
	}
}

func TestClose_Idempotent(t *testing.T) {
	tc := NewTelnetConn(newFakeConn(nil))
	if err := tc.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	// Second close must not panic (would double-close winCh) and returns nil.
	if err := tc.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
}

func TestAddrs_Delegate(t *testing.T) {
	tc := NewTelnetConn(newFakeConn(nil))
	if got := tc.RemoteAddr().String(); got != "127.0.0.1:0" {
		t.Errorf("RemoteAddr = %q, want 127.0.0.1:0", got)
	}
	if got := tc.LocalAddr().Network(); got != "tcp" {
		t.Errorf("LocalAddr network = %q, want tcp", got)
	}
}

func TestSetReadInterrupt_UnblocksRead(t *testing.T) {
	// net.Pipe honors read deadlines, so it can exercise the interrupt path that
	// fakeConn (non-blocking) cannot.
	server, client := net.Pipe()
	tc := NewTelnetConn(server)
	t.Cleanup(func() { _ = tc.Close(); _ = client.Close() })

	type result struct {
		n   int
		err error
	}
	res := make(chan result, 1)
	go func() {
		b := make([]byte, 8)
		n, err := tc.Read(b)
		res <- result{n, err}
	}()

	time.Sleep(100 * time.Millisecond) // let the Read block on the pipe

	ch := make(chan struct{})
	tc.SetReadInterrupt(ch)
	close(ch)

	select {
	case r := <-res:
		if r.err != io.EOF {
			t.Errorf("Read err = %v, want io.EOF", r.err)
		}
		if r.n != 0 {
			t.Errorf("Read n = %d, want 0", r.n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Read was not interrupted")
	}
}

func TestRead_BinaryKeepsCRNUL(t *testing.T) {
	// A client sending binary means the NUL after a CR: dropping it broke the
	// CRC of a ZMODEM upload. Once it turns binary off, CR NUL is Enter again.
	in := []byte{IAC, WILL, OptBinary, '\r', 0x00, 'a', IAC, WONT, OptBinary, '\r', 0x00, 'b'}
	fc := newFakeConn(in)
	if got, want := drainRead(t, NewTelnetConn(fc)), []byte{'\r', 0x00, 'a', '\r', 'b'}; !bytes.Equal(got, want) {
		t.Errorf("decoded payload = %q, want %q", got, want)
	}
	if got, want := fc.w.Bytes(), []byte{IAC, DO, OptBinary, IAC, DONT, OptBinary}; !bytes.Equal(got, want) {
		t.Errorf("replies = %v, want %v", got, want)
	}
}

func TestBinaryAnsweredOncePerChange(t *testing.T) {
	// Repeats are not answered, or two sides confirming each other would loop.
	// The request normally arrives with the opening negotiation.
	in := []byte{IAC, DO, OptBinary, IAC, DO, OptBinary, IAC, WILL, OptBinary, IAC, WILL, OptBinary, IAC, DONT, OptBinary, IAC, DONT, OptBinary}
	want := []byte{IAC, WILL, OptBinary, IAC, DO, OptBinary, IAC, WONT, OptBinary}

	fc := newFakeConn(in)
	NewTelnetConn(fc).processNegotiationBytes(in)
	if got := fc.w.Bytes(); !bytes.Equal(got, want) {
		t.Errorf("replies while negotiating = %v, want %v", got, want)
	}
	fc = newFakeConn(in)
	drainRead(t, NewTelnetConn(fc))
	if got := fc.w.Bytes(); !bytes.Equal(got, want) {
		t.Errorf("replies while reading = %v, want %v", got, want)
	}
}

func TestBinaryRefusalNotAnswered(t *testing.T) {
	// Binary starts off, so a client declining it needs no reply.
	fc := newFakeConn([]byte{IAC, WONT, OptBinary, IAC, DONT, OptBinary})
	drainRead(t, NewTelnetConn(fc))
	if fc.w.Len() != 0 {
		t.Errorf("replies = %v, want none", fc.w.Bytes())
	}
}

type observedWriteConn struct {
	net.Conn
	started chan struct{}
}

func (c *observedWriteConn) Write(p []byte) (int, error) {
	select {
	case c.started <- struct{}{}:
	default:
	}
	return c.Conn.Write(p)
}

func TestBinaryReplyInterruptReleasesReader(t *testing.T) {
	for _, busy := range []bool{false, true} {
		name := "stalled reply"
		if busy {
			name = "contended writer"
		}
		t.Run(name, func(t *testing.T) {
			server, peer := net.Pipe()
			defer peer.Close()
			defer server.Close()
			observed := &observedWriteConn{server, make(chan struct{}, 1)}
			tc := NewTelnetConn(observed)
			_ = peer.SetDeadline(time.Now().Add(4 * time.Second))
			interrupt := make(chan struct{})
			tc.SetReadInterrupt(interrupt)
			if busy {
				go func() { _, _ = tc.Write([]byte("busy")) }()
				// Reading one byte leaves the writer holding the lock for the rest.
				if _, err := io.ReadFull(peer, make([]byte, 1)); err != nil {
					t.Fatal(err)
				}
			}
			done := make(chan error, 1)
			go func() { _, err := tc.Read(make([]byte, 3)); done <- err }()
			if _, err := peer.Write([]byte{IAC, WILL, OptBinary}); err != nil {
				t.Fatal(err)
			}
			if !busy {
				select {
				case <-observed.started:
				case <-time.After(time.Second):
					t.Fatal("no binary reply")
				}
			}
			close(interrupt)
			select {
			case err := <-done:
				if err != io.EOF {
					t.Fatalf("interrupt returned %v, want EOF", err)
				}
			case <-time.After(time.Second):
				t.Fatal("binary negotiation blocked transfer cleanup")
			}
			tc.SetReadInterrupt(nil)
			if busy {
				rest := make([]byte, 3)
				if _, err := io.ReadFull(peer, rest); err != nil || string(rest) != "usy" {
					t.Fatalf("concurrent output %q: %v", rest, err)
				}
			}
			go func() { _, err := tc.Write([]byte("ok")); done <- err }()
			buf := make([]byte, 2)
			if _, err := io.ReadFull(peer, buf); err != nil || string(buf) != "ok" {
				t.Fatalf("output after interrupt %q: %v", buf, err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestBinaryReplyCannotStallNegotiationDrain(t *testing.T) {
	server, peer := net.Pipe()
	defer server.Close()
	defer peer.Close()
	tc := NewTelnetConn(server)
	done := make(chan error, 1)
	go func() { done <- tc.drainNegotiations(func() bool { return false }) }()
	if _, err := peer.Write([]byte{IAC, WILL, OptBinary}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil || tc.clientBinary {
			t.Fatalf("failed reply changed mode or returned success: %v", err)
		}
	case <-time.After(negotiationTimeout + 500*time.Millisecond):
		t.Fatal("binary reply outlived negotiation timeout")
	}
}

type failedReplyConn struct{ *fakeConn }

func (c failedReplyConn) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestBinaryReplyFailurePreservesDataAndError(t *testing.T) {
	tc := NewTelnetConn(failedReplyConn{newFakeConn([]byte{'x', IAC, WILL, OptBinary, 'y', IAC, IAC})})
	buf := make([]byte, 8)
	n, err := tc.Read(buf)
	if string(buf[:n]) != "x" || err != io.ErrClosedPipe {
		t.Errorf("prefix %q, error %v", buf[:n], err)
	}
	if tc.clientBinary {
		t.Error("failed negotiation enabled binary")
	}
	if got := drainRead(t, tc); !bytes.Equal(got, []byte{'y', IAC}) {
		t.Errorf("suffix %q", got)
	}
}

func TestInterruptedBinaryDisableKeepsBufferedText(t *testing.T) {
	server, peer := net.Pipe()
	defer server.Close()
	defer peer.Close()
	observed := &observedWriteConn{server, make(chan struct{}, 1)}
	tc := NewTelnetConn(observed)
	tc.clientBinary = true
	interrupt := make(chan struct{})
	tc.SetReadInterrupt(interrupt)
	done := make(chan error, 1)
	go func() { _, err := tc.Read(make([]byte, 16)); done <- err }()
	if _, err := peer.Write([]byte{IAC, WONT, OptBinary, 'a', '\r', 0, 'b'}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-observed.started:
	case <-time.After(time.Second):
		t.Fatal("missing reply")
	}
	close(interrupt)
	if err := <-done; err != io.EOF {
		t.Fatal(err)
	}
	if tc.clientBinary {
		t.Error("WONT left binary enabled")
	}
	tc.SetReadInterrupt(nil)
	_ = peer.Close()
	if got := drainRead(t, tc); string(got) != "a\rb" {
		t.Errorf("buffered text %q", got)
	}
}

func TestBinaryReplyWakeAndLateInterrupt(t *testing.T) {
	for _, busy := range []bool{false, true} {
		for _, wake := range []bool{false, true} {
			server, peer := net.Pipe()
			observed := &observedWriteConn{server, make(chan struct{}, 1)}
			tc := NewTelnetConn(observed)
			if busy {
				tc.writer <- struct{}{}
			}
			done := make(chan error, 1)
			go func() { _, err := tc.Read(make([]byte, 3)); done <- err }()
			if _, err := peer.Write([]byte{IAC, WILL, OptBinary}); err != nil {
				t.Fatal(err)
			}
			if !busy {
				select {
				case <-observed.started:
				case <-time.After(time.Second):
					t.Fatal("reply never started")
				}
			} else {
				deadline := time.Now().Add(time.Second)
				for {
					tc.riMu.Lock()
					waiting := tc.replyWait != nil
					tc.riMu.Unlock()
					if waiting {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("reader did not wait for writer")
					}
					time.Sleep(time.Millisecond)
				}
			}
			want := io.EOF
			if wake {
				tc.Wake()
				want = ErrWoken
			} else {
				ch := make(chan struct{})
				tc.SetReadInterrupt(ch)
				close(ch)
			}
			select {
			case err := <-done:
				if err != want {
					t.Errorf("busy=%v wake=%v: got %v, want %v", busy, wake, err, want)
				}
			case <-time.After(500 * time.Millisecond):
				t.Errorf("busy=%v wake=%v: reader remained blocked", busy, wake)
			}
			_ = peer.Close()
			_ = server.Close()
			if busy {
				<-tc.writer
			}
		}
	}
}
