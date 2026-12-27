package telnetserver

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gliderlabs/ssh"
)

// Telnet protocol constants
const (
	IAC  byte = 255 // Interpret As Command
	DONT byte = 254
	DO   byte = 253
	WONT byte = 252
	WILL byte = 251
	SB   byte = 250 // Subnegotiation Begin
	SE   byte = 240 // Subnegotiation End

	OptBinary   byte = 0  // Binary transmission (RFC 856)
	OptEcho     byte = 1  // Echo option
	OptSGA      byte = 3  // Suppress Go Ahead
	OptTermType byte = 24 // Terminal Type (RFC 1091)
	OptNAWS     byte = 31 // Negotiate About Window Size
	OptLinemode byte = 34 // Linemode

	TermTypeIs   byte = 0 // IS sub-command: client sends its terminal type
	TermTypeSend byte = 1 // SEND sub-command: server requests terminal type
)

// telnetState tracks the IAC state machine
type telnetState int

const (
	stateData telnetState = iota
	stateIAC
	stateWill
	stateWont
	stateDo
	stateDont
	stateSB
	stateSBData
	stateSBIAC
)

// TelnetConn wraps a net.Conn with telnet protocol awareness.
// Read() strips IAC commands transparently; Write() escapes 0xFF bytes.
type TelnetConn struct {
	conn      net.Conn
	reader    *bufio.Reader
	pending   []byte        // raw input after a failed option reply
	writer    chan struct{} // one token while writing, including whole IAC replies
	replyWait chan struct{} // protected by riMu while waiting for the writer
	replying  bool          // protected by riMu, only a read-side reply can be interrupted

	width  int
	height int
	sizeMu sync.RWMutex // protects width/height

	winCh chan ssh.Window // sends window size changes to adapter

	// IAC state machine (persists across Read calls)
	state    telnetState
	sbOption byte   // option byte for current subnegotiation
	sbData   []byte // accumulated subnegotiation data
	lastCR   bool   // previous data byte was CR (for CR NUL stripping)

	// Binary transmission (RFC 856), per direction, on once the client asks
	// for it and we agree. Used only by the goroutine that reads.
	clientBinary bool // the client sends binary: a NUL after a CR is data
	serverBinary bool // the client takes what we send as binary

	closed int32 // atomic flag

	// TERM_TYPE negotiation (RFC 1091)
	termType     string
	termTypeMu   sync.RWMutex
	willTermType bool // true after client responds WILL TERM_TYPE
	// termTypeAnswered is set by WILL or WONT TERM_TYPE, and termTypeReported
	// once a non-empty IS <type> is accepted, so Negotiate knows when to stop
	// waiting.
	termTypeAnswered bool
	termTypeReported bool

	// Read interrupt: when the channel is closed, a goroutine sets a
	// short read deadline on the conn to unblock any pending Read().
	readInterrupt <-chan struct{}
	riMu          sync.Mutex

	// woken is set by Wake so the deadline error it causes is reported as
	// ErrWoken rather than a timeout.
	woken atomic.Bool
}

// NewTelnetConn wraps an existing net.Conn with telnet protocol handling.
func NewTelnetConn(conn net.Conn) *TelnetConn {
	return &TelnetConn{
		conn:   conn,
		writer: make(chan struct{}, 1),
		reader: bufio.NewReaderSize(conn, 256),
		width:  80,
		height: 25,
		winCh:  make(chan ssh.Window, 1),
		state:  stateData,
	}
}

// negotiationTimeout bounds each phase of Negotiate. A client normally
// answers within a round trip, so this is only reached by one that never
// answers at all, such as a raw TCP connection.
const negotiationTimeout = 2 * time.Second

// Negotiate sends telnet option negotiations and waits for client responses.
// Phase 1: sends DO NAWS + DO TERM_TYPE and reads until the client has
// answered TERM_TYPE (WILL or WONT).
// Phase 2: if client responded WILL TERM_TYPE, sends SB TERM_TYPE SEND and
// reads until the IS <string> subnegotiation arrives.
// Each phase gives up after negotiationTimeout.
func (tc *TelnetConn) Negotiate() error {
	// Send telnet option negotiations:
	// IAC WILL ECHO       - server will echo input
	// IAC WILL SGA        - suppress go-ahead
	// IAC DO SGA          - client should suppress go-ahead
	// IAC DONT LINEMODE   - disable line mode
	// IAC DO NAWS         - request window size
	// IAC DO TERM_TYPE    - request terminal type
	negotiations := []byte{
		IAC, WILL, OptEcho,
		IAC, WILL, OptSGA,
		IAC, DO, OptSGA,
		IAC, DONT, OptLinemode,
		IAC, DO, OptNAWS,
		IAC, DO, OptTermType,
	}

	tc.writer <- struct{}{}
	_, err := tc.conn.Write(negotiations)
	<-tc.writer
	if err != nil {
		return fmt.Errorf("failed to send telnet negotiations: %w", err)
	}

	// Phase 1: wait for the client's answer to DO TERM_TYPE
	if err := tc.drainNegotiations(func() bool { return tc.termTypeAnswered }); err != nil {
		return err
	}

	// Phase 2: if client agreed to send terminal type, request it
	if tc.willTermType {
		termRequest := []byte{IAC, SB, OptTermType, TermTypeSend, IAC, SE}
		tc.writer <- struct{}{}
		_, err = tc.conn.Write(termRequest)
		<-tc.writer
		if err != nil {
			return fmt.Errorf("failed to send TERM_TYPE request: %w", err)
		}

		// Wait for the IS <string> subnegotiation response
		return tc.drainNegotiations(func() bool { return tc.termTypeReported })
	}

	return nil
}

// drainNegotiations reads and processes telnet negotiation responses until
// done reports true, then processes whatever else has already arrived. It
// gives up after negotiationTimeout or on a read error.
//
// It must keep reading until done rather than stop at the first pause: the
// client's replies can arrive in several packets on a real network, and
// stopping after the first one lost the terminal type, so a UTF-8 terminal
// was taken for a CP437 one and sent raw CP437 art.
func (tc *TelnetConn) drainNegotiations(done func() bool) error {
	deadline := time.Now().Add(negotiationTimeout)
	_ = tc.conn.SetReadDeadline(deadline)                       // best-effort negotiation deadline
	defer func() { _ = tc.conn.SetReadDeadline(time.Time{}) }() // best-effort negotiation deadline

	buf := make([]byte, 64)
	for !done() || tc.reader.Buffered() > 0 {
		n, err := tc.reader.Read(buf)
		if n > 0 {
			if replyErr := tc.processNegotiationUntil(buf[:n], deadline); replyErr != nil {
				return replyErr
			}
		}
		if err != nil {
			return nil // Timeout or error, done draining
		}
	}
	return nil
}

// processNegotiationBytes processes bytes during the initial negotiation drain.
func (tc *TelnetConn) processNegotiationBytes(data []byte) {
	_ = tc.processNegotiationUntil(data, time.Now().Add(negotiationTimeout))
}

func (tc *TelnetConn) processNegotiationUntil(data []byte, deadline time.Time) error {
	for i := 0; i < len(data); i++ {
		b := data[i]
		switch tc.state {
		case stateData:
			if b == IAC {
				tc.state = stateIAC
			}
			// Ignore non-IAC data during negotiation drain

		case stateIAC:
			switch b {
			case IAC:
				tc.state = stateData // Escaped 0xFF
			case WILL, WONT, DO, DONT:
				switch b {
				case WILL:
					tc.state = stateWill
				case WONT:
					tc.state = stateWont
				case DO:
					tc.state = stateDo
				default:
					tc.state = stateDont
				}
			case SB:
				tc.state = stateSB
			default:
				tc.state = stateData // Unknown command, consume
			}

		case stateWill, stateWont, stateDo, stateDont:
			// Consume the option byte
			slog.Debug("telnet negotiation", "cmd", tc.state, "option", b)
			if b == OptTermType && (tc.state == stateWill || tc.state == stateWont) {
				tc.willTermType = tc.state == stateWill
				tc.termTypeAnswered = true
			}
			if b == OptBinary {
				if err := tc.answerBinary(tc.state, deadline); err != nil {
					tc.state = stateData
					return err
				}
			}
			tc.state = stateData

		case stateSB:
			tc.sbOption = b
			tc.sbData = tc.sbData[:0]
			tc.state = stateSBData

		case stateSBData:
			if b == IAC {
				tc.state = stateSBIAC
			} else if len(tc.sbData) < 256 {
				tc.sbData = append(tc.sbData, b)
			}
			// else: silently discard excess subnegotiation data

		case stateSBIAC:
			switch b {
			case SE:
				// End of subnegotiation
				tc.handleSubnegotiation()
				tc.state = stateData
			case IAC:
				// Escaped 0xFF in subnegotiation data, capped like the
				// other subnegotiation bytes
				if len(tc.sbData) < 256 {
					tc.sbData = append(tc.sbData, IAC)
				}
				tc.state = stateSBData
			default:
				// Unexpected, treat as end of subnegotiation
				tc.state = stateData
			}
		}
	}
	return nil
}

// answerBinary agrees to the client's request to turn binary transmission on
// or off. Left unanswered, a client such as SyncTERM keeps treating the
// connection as text, and pads or drops bytes after each CR in a file
// transfer. Only a change is answered, so the two sides can't loop (RFC 854).
func (tc *TelnetConn) answerBinary(state telnetState, deadline time.Time) error {
	on := state == stateWill || state == stateDo
	mode, yes, no := &tc.clientBinary, DO, DONT
	if state == stateDo || state == stateDont {
		mode, yes, no = &tc.serverBinary, WILL, WONT
	}
	if *mode == on {
		return nil
	}
	reply := no
	if on {
		reply = yes
	} else {
		// The peer has already stopped binary transmission, even if
		// cancellation prevents us from acknowledging the change.
		*mode = false
	}
	if err := tc.writeBinaryReply(reply, deadline); err != nil {
		return err
	}
	*mode = on
	return nil
}

// The lock wait and socket write share one budget. Only install a write
// deadline while owning the writer, so cancellation cannot truncate output
// from a concurrent file transfer.
func (tc *TelnetConn) writeBinaryReply(reply byte, deadline time.Time) error {
	tc.riMu.Lock()
	if err := tc.replyCanceledLocked(); err != nil {
		tc.riMu.Unlock()
		return err
	}
	wait := make(chan struct{})
	tc.replyWait = wait
	tc.riMu.Unlock()

	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	acquired := false
	select {
	case <-wait:
	case <-timer.C:
	case tc.writer <- struct{}{}:
		acquired = true
		defer func() { <-tc.writer }()
	}
	tc.riMu.Lock()
	tc.replyWait = nil
	if err := tc.replyCanceledLocked(); err != nil {
		tc.riMu.Unlock()
		return err
	}
	if !acquired {
		tc.riMu.Unlock()
		return os.ErrDeadlineExceeded
	}
	if err := tc.conn.SetWriteDeadline(deadline); err != nil {
		tc.riMu.Unlock()
		return err
	}
	tc.replying = true
	tc.riMu.Unlock()
	n, err := tc.conn.Write([]byte{IAC, reply, OptBinary})
	tc.riMu.Lock()
	tc.replying = false
	clearErr := tc.conn.SetWriteDeadline(time.Time{})
	tc.riMu.Unlock()
	// A partial IAC would consume the next writer's data as an option.
	if n != 3 {
		if n > 0 {
			_ = tc.Close()
		}
		if err == nil {
			return io.ErrShortWrite
		}
	}
	if err != nil {
		return err
	}
	return clearErr
}

// handleSubnegotiation processes a completed subnegotiation.
func (tc *TelnetConn) handleSubnegotiation() {
	switch tc.sbOption {
	case OptNAWS:
		if len(tc.sbData) < 4 {
			return
		}
		width := int(tc.sbData[0])<<8 | int(tc.sbData[1])
		height := int(tc.sbData[2])<<8 | int(tc.sbData[3])

		slog.Info("telnet NAWS", "width", width, "height", height)

		// Validate and cap dimensions
		if width <= 0 || height <= 0 || width > 255 || height > 255 {
			slog.Warn("telnet NAWS invalid dimensions; using defaults", "width", width, "height", height)
			width = 80
			height = 25
		}
		// Width is passed through so art can be hard-wrapped for terminals
		// wider than 80 columns (ansi.FitArtToWidth); capping it here would
		// leave such a terminal autowrapping 80-column art in the wrong place.
		if height > 25 {
			height = 25
		}

		tc.setWindowSize(width, height)

	case OptTermType:
		// sbData[0] is TermTypeIs (0); terminal type string follows
		if len(tc.sbData) >= 1 && tc.sbData[0] == TermTypeIs {
			t := strings.ToLower(strings.TrimSpace(string(tc.sbData[1:])))
			if t != "" {
				tc.termTypeMu.Lock()
				tc.termType = t
				tc.termTypeMu.Unlock()
				tc.termTypeReported = true
				slog.Info("telnet terminal type", "term", t)
			}
		}
	}
}

// TermType returns the terminal type string reported by the client via TERM_TYPE
// negotiation (RFC 1091). Returns "ansi" if no type was negotiated.
func (tc *TelnetConn) TermType() string {
	tc.termTypeMu.RLock()
	t := tc.termType
	tc.termTypeMu.RUnlock()
	if t == "" {
		return "ansi"
	}
	return t
}

// SetReadInterrupt sets a channel that, when closed, causes any blocked Read()
// to return io.EOF without consuming data. This works by setting a past read
// deadline on the underlying connection to unblock the blocked read syscall.
// Pass nil to clear the interrupt and reset the deadline.
func (tc *TelnetConn) SetReadInterrupt(ch <-chan struct{}) {
	tc.riMu.Lock()
	tc.readInterrupt = ch
	tc.riMu.Unlock()

	if ch == nil {
		// Clear any deadline set by a previous interrupt
		_ = tc.conn.SetReadDeadline(time.Time{}) // best-effort negotiation deadline
		return
	}

	// Watch for the interrupt and unblock the read when it fires
	go func(ch <-chan struct{}) {
		<-ch
		// Set the deadline under riMu so a wake cannot clear it between its
		// fired-check and its own SetReadDeadline.
		tc.riMu.Lock()
		if tc.readInterrupt == ch {
			tc.cancelReplyLocked()
			_ = tc.conn.SetReadDeadline(time.Now()) // best-effort negotiation deadline
		}
		tc.riMu.Unlock()
	}(ch)
}

// The interrupt channel can be installed after Read starts. Signal the
// active wait instead of selecting on an earlier channel.
func (tc *TelnetConn) cancelReplyLocked() {
	if tc.replyWait != nil {
		close(tc.replyWait)
		tc.replyWait = nil
	}
	if tc.replying {
		_ = tc.conn.SetWriteDeadline(time.Now())
	}
}

func (tc *TelnetConn) replyCanceledLocked() error {
	select {
	case <-tc.readInterrupt:
		return io.EOF
	default:
	}
	if tc.woken.Load() {
		return ErrWoken
	}
	return nil
}

// ErrWoken is returned by Read when Wake cut a blocked read short. No data
// was consumed; the caller may read again.
var ErrWoken = errors.New("telnet: read woken")

// Wake makes a blocked Read return ErrWoken, using the same past-deadline
// mechanism as SetReadInterrupt.
func (tc *TelnetConn) Wake() {
	tc.riMu.Lock()
	defer tc.riMu.Unlock()
	tc.woken.Store(true)
	tc.cancelReplyLocked()
	_ = tc.conn.SetReadDeadline(time.Now()) // best-effort wake
}

// clearWakeDeadline removes the past deadline a wake set. The check and the
// clear happen under riMu, so a fired read interrupt keeps its own deadline.
func (tc *TelnetConn) clearWakeDeadline() {
	tc.riMu.Lock()
	defer tc.riMu.Unlock()
	if tc.readInterrupt != nil {
		select {
		case <-tc.readInterrupt:
			return
		default:
		}
	}
	_ = tc.conn.SetReadDeadline(time.Time{}) // best-effort wake
}

// clearWake drops a wake that arrived after Read had already returned data,
// so its past deadline does not fail the next read.
func (tc *TelnetConn) clearWake() {
	if tc.woken.Swap(false) {
		tc.clearWakeDeadline()
	}
}

func (tc *TelnetConn) readInterrupted() bool {
	tc.riMu.Lock()
	defer tc.riMu.Unlock()
	select {
	case <-tc.readInterrupt:
		return true
	default:
		return false
	}
}

// Read reads data from the telnet connection, stripping IAC commands transparently.
func (tc *TelnetConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	written := 0
	for written == 0 {
		if tc.readInterrupted() {
			return 0, io.EOF
		}
		buf := make([]byte, len(p))
		var n int
		var err error
		if len(tc.pending) > 0 {
			n = copy(buf, tc.pending)
			tc.pending = tc.pending[n:]
			if len(tc.pending) == 0 {
				tc.pending = nil
			}
		} else {
			n, err = tc.reader.Read(buf)
		}

		// Process bytes through state machine
		for i := 0; i < n && written < len(p); i++ {
			b := buf[i]
			switch tc.state {
			case stateData:
				if b == IAC {
					// Anything but a NUL directly after the CR ends the CR NUL
					// pair, including a telnet command or an escaped 0xFF.
					tc.lastCR = false
					tc.state = stateIAC
				} else if tc.lastCR && b == 0x00 && !tc.clientBinary {
					// RFC 854: NVT clients send Enter as CR NUL. Drop the
					// NUL so it doesn't surface as a phantom keypress. A
					// client sending binary means the NUL, and a ZMODEM
					// upload fails its CRC without it.
					tc.lastCR = false
				} else {
					tc.lastCR = b == '\r'
					p[written] = b
					written++
				}

			case stateIAC:
				switch b {
				case IAC:
					// Escaped 0xFF - output as literal byte
					p[written] = 0xFF
					written++
					tc.state = stateData
				case WILL:
					tc.state = stateWill
				case WONT:
					tc.state = stateWont
				case DO:
					tc.state = stateDo
				case DONT:
					tc.state = stateDont
				case SB:
					tc.state = stateSB
				default:
					// Other IAC commands (BRK, IP, AYT, etc.) - consume
					tc.state = stateData
				}

			case stateWill, stateWont, stateDo, stateDont:
				// Consume the option byte and return to data state
				if b == OptBinary {
					if replyErr := tc.answerBinary(tc.state, time.Now().Add(time.Second)); replyErr != nil {
						tc.state = stateData
						// These bytes have left the socket but still need IAC
						// parsing, possibly by the next session reader.
						if i+1 < n {
							tc.pending = append(buf[i+1:n], tc.pending...)
						}
						if tc.readInterrupted() {
							return written, io.EOF
						}
						if replyErr == ErrWoken || errors.Is(replyErr, os.ErrDeadlineExceeded) && tc.woken.Load() {
							tc.clearWake()
							if written > 0 {
								return written, nil
							}
							return 0, ErrWoken
						}
						return written, replyErr
					}
				}
				tc.state = stateData

			case stateSB:
				tc.sbOption = b
				tc.sbData = tc.sbData[:0]
				tc.state = stateSBData

			case stateSBData:
				if b == IAC {
					tc.state = stateSBIAC
				} else if len(tc.sbData) < 256 {
					tc.sbData = append(tc.sbData, b)
				}

			case stateSBIAC:
				switch b {
				case SE:
					tc.handleSubnegotiation()
					tc.state = stateData
				case IAC:
					if len(tc.sbData) < 256 {
						tc.sbData = append(tc.sbData, IAC)
					}
					tc.state = stateSBData
				default:
					tc.state = stateData
				}
			}
		}

		if err != nil {
			if tc.readInterrupted() {
				if written > 0 {
					return written, nil
				}
				return 0, io.EOF
			}

			if tc.woken.Swap(false) {
				var ne net.Error
				if errors.As(err, &ne) && ne.Timeout() {
					tc.clearWakeDeadline()
					if written > 0 {
						return written, nil
					}
					return 0, ErrWoken
				}
			}

			if written > 0 {
				return written, nil // Return data we have, error on next call
			}
			return 0, err
		}
	}

	return written, nil
}

// Write writes data to the telnet connection, escaping any 0xFF bytes as IAC IAC.
func (tc *TelnetConn) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	tc.writer <- struct{}{}
	defer func() { <-tc.writer }()

	// Fast path: no 0xFF bytes, write directly
	if !bytes.Contains(p, []byte{0xFF}) {
		return tc.conn.Write(p)
	}

	// Slow path: escape 0xFF bytes
	var escaped []byte
	for _, b := range p {
		if b == 0xFF {
			escaped = append(escaped, IAC, IAC)
		} else {
			escaped = append(escaped, b)
		}
	}

	n, err := tc.conn.Write(escaped)
	if err != nil {
		return 0, err
	}

	// Return the original byte count, not the escaped count
	if n >= len(escaped) {
		return len(p), nil
	}
	// Partial write - estimate original bytes written
	return len(p), nil
}

// Close closes the telnet connection.
func (tc *TelnetConn) Close() error {
	if atomic.CompareAndSwapInt32(&tc.closed, 0, 1) {
		// Under sizeMu, so setWindowSize never sends on a closed channel.
		tc.sizeMu.Lock()
		close(tc.winCh)
		tc.sizeMu.Unlock()
		return tc.conn.Close()
	}
	return nil
}

// RemoteAddr returns the remote network address.
func (tc *TelnetConn) RemoteAddr() net.Addr {
	return tc.conn.RemoteAddr()
}

// LocalAddr returns the local network address.
func (tc *TelnetConn) LocalAddr() net.Addr {
	return tc.conn.LocalAddr()
}

// setWindowSize records the terminal size and queues it for the session
// adapter. The queue holds one size and always the latest: an unread older
// size is replaced rather than the new one dropped. NAWS arrives during
// negotiation, before the cursor-report probe finds the usable height (one
// row less under a status line); with the NAWS size still queued, the probe's
// size used to be dropped and the adapter then applied the stale NAWS height
// to the session.
func (tc *TelnetConn) setWindowSize(width, height int) {
	tc.sizeMu.Lock()
	defer tc.sizeMu.Unlock()
	tc.width, tc.height = width, height
	// Close closes winCh under sizeMu, so this check holds until we're done.
	if atomic.LoadInt32(&tc.closed) != 0 {
		return
	}
	select {
	case <-tc.winCh: // drop an unread, now stale size
	default:
	}
	select {
	case tc.winCh <- ssh.Window{Width: width, Height: height}:
	default:
	}
}

// WindowSize returns the current terminal dimensions.
func (tc *TelnetConn) WindowSize() (width, height int) {
	tc.sizeMu.RLock()
	defer tc.sizeMu.RUnlock()
	return tc.width, tc.height
}

// DetectTerminalSize performs terminal size detection using ANSI cursor position
// reporting (CPR) as the primary method, with NAWS fallback and 80x25 defaults.
// CPR is the most reliable method because it detects the actual usable area,
// accounting for status bars (e.g., SyncTerm's status row steals one row from NAWS).
func (tc *TelnetConn) DetectTerminalSize() (width, height int, method string) {
	// Step 1: Try ANSI cursor position reporting (CPR)
	w, h, err := tc.detectViaCursorPositioning()
	if err == nil && w > 0 && h > 0 {
		tc.setWindowSize(w, h)

		slog.Info("telnet terminal size detected via ANSI CPR", "width", w, "height", h)
		return w, h, "ANSI"
	}
	if err != nil {
		slog.Debug("telnet ANSI CPR detection failed", "error", err)
	}

	// Step 2: Fall back to NAWS values (already populated by Negotiate)
	tc.sizeMu.RLock()
	nawsW, nawsH := tc.width, tc.height
	tc.sizeMu.RUnlock()

	if nawsW > 0 && nawsH > 0 && nawsH <= 25 {
		slog.Info("telnet terminal size via NAWS", "width", nawsW, "height", nawsH)
		return nawsW, nawsH, "NAWS"
	}

	// Step 3: Safe defaults
	tc.setWindowSize(80, 25)

	slog.Info("telnet terminal size using defaults", "width", 80, "height", 25)
	return 80, 25, "DEFAULT"
}

// detectViaCursorPositioning uses ANSI escape sequences to detect actual usable
// terminal size. Moves cursor to far bottom-right (clamped by terminal), queries
// position, and parses the response. This detects status bars in SyncTerm etc.
func (tc *TelnetConn) detectViaCursorPositioning() (width, height int, err error) {
	// Ensure cursor is restored even on panic
	defer func() {
		if r := recover(); r != nil {
			tc.writer <- struct{}{}
			_, _ = tc.conn.Write([]byte("\033[u")) // best-effort cursor restore
			<-tc.writer
		}
	}()

	// Send: save cursor, move to 999;999 (clamped to actual size), query position
	query := []byte("\033[s\033[999;999H\033[6n")
	tc.writer <- struct{}{}
	_, err = tc.conn.Write(query)
	<-tc.writer
	if err != nil {
		return 0, 0, fmt.Errorf("failed to send CPR query: %w", err)
	}

	// Read response with timeout — collect bytes until we find ESC[row;colR
	var allData []byte
	deadline := time.Now().Add(3 * time.Second)
	cprPattern := regexp.MustCompile(`\033\[(\d+);(\d+)R`)

	for time.Now().Before(deadline) {
		if tc.reader.Buffered() > 0 {
			buf := make([]byte, tc.reader.Buffered())
			n, readErr := tc.reader.Read(buf)
			if readErr == nil && n > 0 {
				allData = append(allData, buf[:n]...)
			}
		} else {
			// Short read deadline to avoid blocking
			_ = tc.conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond)) // best-effort negotiation deadline
			buf := make([]byte, 32)
			n, readErr := tc.reader.Read(buf)
			_ = tc.conn.SetReadDeadline(time.Time{}) // best-effort negotiation deadline

			if n > 0 {
				allData = append(allData, buf[:n]...)
			}

			if readErr != nil {
				if netErr, ok := readErr.(net.Error); ok && netErr.Timeout() {
					// Expected timeout, continue
				} else {
					break
				}
			}
		}

		// Check for complete CPR response
		if cprPattern.Match(allData) {
			break
		}

		time.Sleep(50 * time.Millisecond)
	}

	// Restore cursor position
	tc.writer <- struct{}{}
	_, _ = tc.conn.Write([]byte("\033[u")) // best-effort cursor restore
	<-tc.writer

	// Process any telnet IAC commands that were in the raw response
	tc.processNegotiationBytes(allData)

	// Parse CPR response: ESC[row;colR
	if len(allData) == 0 {
		return 0, 0, fmt.Errorf("no CPR response received")
	}

	matches := cprPattern.FindStringSubmatch(string(allData))
	if len(matches) != 3 {
		return 0, 0, fmt.Errorf("no valid CPR response found in %d bytes", len(allData))
	}

	var rows, cols int
	_, _ = fmt.Sscanf(matches[1], "%d", &rows) // regex guarantees digits
	_, _ = fmt.Sscanf(matches[2], "%d", &cols) // regex guarantees digits

	// Apply BBS-compatible limits. Width is only bounded like NAWS; see
	// handleSubnegotiation for why it is not capped at 80.
	if cols > 255 {
		cols = 255
	}
	if rows > 25 {
		rows = 25
	}
	if cols < 20 {
		cols = 80
	}
	if rows < 10 {
		rows = 25
	}

	return cols, rows, nil
}
