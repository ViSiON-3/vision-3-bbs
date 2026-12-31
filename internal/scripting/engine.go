// Package scripting runs Vision/3 (V3) scripts: JavaScript programs, executed
// in the embedded goja interpreter, that act as doors inside a caller's
// session. NewEngine builds a per-session Engine and exposes the BBS to the
// script through a global v3 object (console I/O, ANSI display, session and
// user details, message and file areas, node list, sandboxed file access and
// persistent data); Engine.Run executes a script file. The menu package's
// V3 script door handler is the caller.
package scripting

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/jsutil"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/dop251/goja"
)

// Engine is the Vision/3 scripting runtime for a single BBS session.
// Each user running a V3 script gets their own Engine instance with an
// isolated goja.Runtime, session I/O, and sandboxed file access.
type Engine struct {
	vm        *goja.Runtime
	session   *SessionContext
	cfg       ScriptConfig
	net       config.ScriptNetworkLimits // from cfg.Network
	providers *Providers
	ctx       context.Context
	cancel    context.CancelFunc

	// Borrowed input is requested on demand; normal doors read ahead.
	// inputBuf holds parsed leftovers.
	inputBuf []byte
	// utf8Pending holds the leading bytes of a UTF-8 character whose
	// remaining bytes have not arrived yet (UTF-8 sessions only).
	utf8Pending  []byte
	rawInputCh   chan readResult
	readRequests chan struct{}
	readPending  bool
	readerOnce   sync.Once
	copierDone   chan struct{} // closed when the copier goroutine exits
	// stopCopier, closed by Close, tells the read-ahead copier to stop
	// offering input. A chunk it has read but can no longer deliver is left
	// in heldInput, which only Close reads, after copierDone.
	stopCopier chan struct{}
	heldInput  []byte
	closeOnce  sync.Once
	// crTrailer is set when the last key read was a CR that ended its
	// chunk: Enter sent as CR LF or CR NUL can be split across reads, and
	// the LF or NUL at the start of the next chunk is part of that Enter,
	// not a key of its own.
	crTrailer bool
	// answer and answered record v3.prompt.answer (see prompt.go).
	answer   any
	answered bool
	// keyName is the name of the last special key parseInput consumed
	// ("UP", "PGDN", ...; see keys.go), or "" when it consumed none.
	// readNamedKey clears it before each read.
	keyName string
	// holdEscape, set while readNamedKey reads, makes parseInput return
	// an unfinished escape sequence's ESC on its own and keep the rest,
	// so readNamedKey can wait for the remaining bytes.
	holdEscape bool
	// sockets are the WebSocket connections the script has opened.
	sockets []*scriptSocket
}

// readResult carries data or an error from the reader goroutine.
type readResult struct {
	data []byte
	err  error
}

// defaultMaxRunTime is the wall-clock limit for a script whose
// ScriptConfig.MaxRunTime is zero.
const defaultMaxRunTime = 30 * time.Minute

// NewEngine creates a new V3 scripting engine for the given session and
// registers the v3 API namespaces in a fresh goja runtime. The engine's
// context is ctx limited to cfg.MaxRunTime (30 minutes when zero, no limit
// when negative); when it ends, running JavaScript is interrupted. providers may be nil for
// console-only scripts; namespaces whose backing manager is nil (user,
// message, file, nodes) are simply not registered. The caller must Close the
// engine when the script finishes.
func NewEngine(ctx context.Context, session *SessionContext, cfg ScriptConfig, providers *Providers) *Engine {
	var cancel context.CancelFunc
	switch {
	case cfg.MaxRunTime < 0:
		ctx, cancel = context.WithCancel(ctx)
	case cfg.MaxRunTime == 0:
		ctx, cancel = context.WithTimeout(ctx, defaultMaxRunTime)
	default:
		ctx, cancel = context.WithTimeout(ctx, cfg.MaxRunTime)
	}
	if providers == nil {
		providers = &Providers{}
	}
	eng := &Engine{
		vm:        goja.New(),
		session:   session,
		cfg:       cfg,
		net:       cfg.Network.Limits(),
		providers: providers,
		ctx:       ctx,
		cancel:    cancel,
	}

	// Halt JS execution on context cancellation.
	go eng.watchContext()

	// Register V3 API namespaces.
	v3 := eng.vm.NewObject()
	registerConsole(v3, eng)
	registerSession(v3, eng)
	registerPrompt(v3, eng)
	if cfg.Menu != nil {
		registerMenu(v3, eng)
	}
	if providers.UserMgr != nil && providers.CurrentUser != nil {
		registerUser(v3, eng)
		registerUsers(v3, eng)
	}
	if providers.MessageMgr != nil {
		registerMessage(v3, eng)
	}
	if providers.FileMgr != nil {
		registerFile(v3, eng)
	}
	registerData(v3, eng)
	registerAnsi(v3, eng)
	registerUtil(v3, eng)
	registerFS(v3, eng)
	registerHTTP(v3, eng)
	registerWS(v3, eng)
	if providers.SessionRegistry != nil {
		registerNodes(v3, eng)
	}
	jsutil.Set(eng.vm, "v3", v3)

	// Register top-level helpers.
	eng.registerGlobals()

	return eng
}

// Run loads and executes the main script file.
func (eng *Engine) Run(scriptPath string) error {
	if !filepath.IsAbs(scriptPath) {
		scriptPath = filepath.Join(eng.cfg.WorkingDir, scriptPath)
	}

	data, err := os.ReadFile(scriptPath)
	if err != nil {
		return fmt.Errorf("reading script %s: %w", scriptPath, err)
	}

	slog.Info("running V3 script", "path", scriptPath, "node", eng.session.NodeNumber)

	_, err = eng.vm.RunScript(scriptPath, string(data))
	if err != nil {
		if code, ok := exitStatus(err); ok {
			if code != 0 {
				slog.Info("V3 script exited with non-zero code",
					"path", scriptPath, "node", eng.session.NodeNumber, "code", code)
			}
			return nil
		}
		if eng.ctx.Err() != nil {
			if eng.ctx.Err() == context.DeadlineExceeded {
				return ErrTimeout
			}
			return ErrDisconnect
		}
		return fmt.Errorf("script error: %w", err)
	}
	return nil
}

// Close stops the engine's I/O goroutines and returns the input the script
// read from the session but never consumed, oldest first: keys the caller
// typed ahead for whatever follows the script. The caller should hand them to
// the session's next reader so they are not lost.
//
// When the session takes input on demand and can take it back (ReturnInput,
// as a borrowed InputHandler does), Close returns the bytes to it itself and
// returns nil.
//
// The copier goroutine stops only once its blocked session Read returns, so
// the caller must close the session's read interrupt (SetReadInterrupt)
// before calling Close. A session without one cannot be stopped: Close gives
// up waiting after two seconds, and a key the copier reads after that is
// lost. Close may be called more than once; later calls return nil.
func (eng *Engine) Close() []byte {
	var unread []byte
	eng.closeOnce.Do(func() { unread = eng.close() })
	return unread
}

// close does the work of Close, once.
func (eng *Engine) close() []byte {
	defer eng.cancel()
	eng.closeSockets()
	if eng.readRequests != nil {
		eng.cancel() // stops the demand reader between requests
	}
	if eng.stopCopier != nil {
		close(eng.stopCopier)
	}
	// Wait for the copier goroutine to exit so it stops reading from the
	// session, and so everything it read is in rawInputCh or heldInput.
	stopped := false
	if eng.copierDone != nil {
		select {
		case <-eng.copierDone:
			stopped = true
		case <-time.After(2 * time.Second):
			slog.Warn("V3 script copier goroutine did not exit within 2s; proceeding with cleanup")
		}
	}

	// Everything the script did not consume, oldest first: the start of a
	// partial UTF-8 character, the rest of the last chunk it parsed, the
	// chunks still queued, then the one the copier held when it stopped.
	unread := append(append([]byte(nil), eng.utf8Pending...), eng.inputBuf...)
	eng.inputBuf, eng.utf8Pending = nil, nil
	if eng.rawInputCh != nil {
	drain:
		for {
			select {
			case result := <-eng.rawInputCh:
				unread = append(unread, result.data...)
			default:
				break drain
			}
		}
	}
	if stopped {
		unread = append(unread, eng.heldInput...)
		eng.heldInput = nil
	}
	// The rest of an Enter the script has already read is not the next
	// prompt's key.
	if eng.crTrailer && len(unread) > 0 && (unread[0] == '\n' || unread[0] == 0x00) {
		unread = unread[1:]
		eng.crTrailer = false
	}
	if len(unread) > 0 {
		eng.crTrailer = false
	}
	if len(unread) == 0 {
		// An Enter whose LF or NUL has not arrived yet is the next
		// reader's to finish. A borrowed handler is told here; otherwise
		// the caller asks EnterTrailerPending.
		if eng.crTrailer && eng.readRequests != nil && stopped {
			if owner, ok := eng.session.Session.(interface{ ExpectEnterTrailer() }); ok {
				owner.ExpectEnterTrailer()
				eng.crTrailer = false
			}
		}
		return nil
	}

	// A getkey timeout can leave a requested read in flight. Once it has
	// stopped, a borrowed handler takes its input back before its owner
	// resumes; while it may still be reading, the handler is not ours to use.
	if eng.readRequests != nil {
		if owner, ok := eng.session.Session.(interface{ ReturnInput([]byte) }); ok {
			if stopped {
				owner.ReturnInput(unread)
			}
			return nil
		}
	}
	return unread
}

// ExpectEnterTrailer tells the engine that the session's previous reader
// took the CR of an Enter whose LF or NUL had not arrived, so a leading LF
// or NUL in the first input the engine reads belongs to that Enter and is
// dropped. Call it before Run.
func (eng *Engine) ExpectEnterTrailer() { eng.crTrailer = true }

// EnterTrailerPending reports, after Close, whether the script took the CR
// of an Enter whose LF or NUL had not arrived when it ended, and no borrowed
// handler was told. The session's next reader should then drop a leading LF
// or NUL.
func (eng *Engine) EnterTrailerPending() bool { return eng.crTrailer }

// watchContext monitors the context and interrupts the JS runtime on cancellation.
func (eng *Engine) watchContext() {
	<-eng.ctx.Done()
	eng.vm.Interrupt(ErrTerminated)
}

// registerGlobals adds top-level convenience functions (exit, sleep, etc.).
func (eng *Engine) registerGlobals() {
	jsutil.Set(eng.vm, "exit", func(call goja.FunctionCall) goja.Value {
		code := 0
		if len(call.Arguments) > 0 {
			code = int(call.Arguments[0].ToInteger())
		}
		// Interrupt rather than throw: goja delivers an interrupt as an
		// uncatchable *goja.InterruptedError at the next instruction
		// boundary, so try/catch cannot swallow exit() and Run can tell a
		// clean exit apart from a script error. Returning undefined lets the
		// runtime reach that boundary.
		eng.vm.Interrupt(exitCode{code: code})
		return goja.Undefined()
	})
}

// --- I/O helpers ---

// writeRaw writes script text to the session in the session's encoding
// (terminalio.WriteProcessedBytes). A UTF-8 session gets the UTF-8 bytes. A
// CP437 session gets each character's CP437 byte (½ U+00BD -> 0xAB), and a
// character CP437 lacks becomes '?' on its own without affecting the rest.
// ANSI escape sequences pass through untouched in both.
func (eng *Engine) writeRaw(s string) {
	if s == "" {
		return
	}
	if err := terminalio.WriteProcessedBytes(eng.session.Session, []byte(s), eng.session.OutputMode); err != nil {
		eng.cancel()
	}
}

// writeBytes writes bytes to the session without any encoding conversion.
// The caller has already put them in the session's encoding.
func (eng *Engine) writeBytes(b []byte) {
	if len(b) == 0 {
		return
	}
	if _, err := eng.session.Session.Write(b); err != nil {
		eng.cancel()
	}
}

// startReader starts the goroutine that feeds the engine's input channel from
// the session. It reads ahead of the script, up to the channel's capacity;
// Close returns whatever the script has not consumed by then.
func (eng *Engine) startReader() {
	if source, ok := eng.session.Session.(interface{ InputOnDemand() bool }); ok && source.InputOnDemand() {
		eng.startDemandReader()
		return
	}

	eng.readerOnce.Do(func() {
		eng.rawInputCh = make(chan readResult, 4)
		eng.copierDone = make(chan struct{})
		eng.stopCopier = make(chan struct{})

		// Copier: session -> channel. Each chunk it reads is either
		// delivered to rawInputCh or, once Close has asked it to stop, left
		// in heldInput, so no key it took from the session is dropped.
		// offer reports whether the copier may go on.
		offer := func(r readResult) bool {
			select {
			case eng.rawInputCh <- r:
				return true
			case <-eng.stopCopier:
				eng.heldInput = r.data
				return false
			}
		}
		go func() {
			defer close(eng.copierDone)
			for {
				buf := make([]byte, 256)
				n, err := eng.session.Session.Read(buf)
				// A Read can return bytes with its error. The bytes go first,
				// on their own, so readKeyEcho, which stops at an error,
				// still sees them, and Close can return them if it does not.
				if n > 0 && !offer(readResult{data: buf[:n]}) {
					return
				}
				if err != nil {
					if !offer(readResult{err: err}) {
						return
					}
					eng.cancel() // signal context so CPU-bound scripts stop on disconnect
					return
				}
			}
		}()
	})
}

// startDemandReader starts a demand-driven reader. It never takes another key until
// readKeyEcho asks for one, so borrowed session input stays with its owner.
func (eng *Engine) startDemandReader() {
	eng.readerOnce.Do(func() {
		eng.rawInputCh = make(chan readResult, 1)
		eng.readRequests = make(chan struct{}, 1)
		eng.copierDone = make(chan struct{})
		go func() {
			defer close(eng.copierDone)
			for {
				select {
				case <-eng.ctx.Done():
					return
				case <-eng.readRequests:
				}
				buf := make([]byte, 256)
				n, err := eng.session.Session.Read(buf)
				select {
				case eng.rawInputCh <- readResult{data: buf[:n], err: err}:
				case <-eng.ctx.Done():
					// Keep the result available for Close to return to its owner.
					eng.rawInputCh <- readResult{data: buf[:n], err: err}
					return
				}
				if err != nil {
					return
				}
			}
		}()
	})
}

// readKey reads a single key from the session with optional timeout.
// Timeout of 0 means block indefinitely. See readKeyEcho for how keys are
// decoded.
func (eng *Engine) readKey(timeout time.Duration) (string, error) {
	key, _, err := eng.readKeyEcho(timeout)
	return key, err
}

// readKeyEcho reads a single key and also returns the bytes that echo it in
// the session's encoding. Timeout of 0 means block indefinitely.
//
// V3 scripts work with Unicode strings, so a typed character >= 0x80 is
// decoded per the session's output mode (ansi.DecodeExtendedKey): on a CP437
// session its byte maps through ansi.Cp437ToUnicode and the echo is that same
// byte; on a UTF-8 session the bytes of one character are assembled, across
// several reads if need be, and the echo is the UTF-8 sequence. Malformed
// UTF-8 and unmapped bytes are dropped. Every other key is returned as
// parseInput yields it ("" for a discarded escape sequence) and echoes as
// itself. Buffered leftovers go through parseInput too, so an escape sequence
// or CR LF arriving in the same read as earlier keys is still one key.
func (eng *Engine) readKeyEcho(timeout time.Duration) (string, []byte, error) {
	var timer <-chan time.Time
	if timeout > 0 {
		timer = time.After(timeout)
	}

	for {
		var data []byte
		if len(eng.inputBuf) > 0 {
			data, eng.inputBuf = eng.inputBuf, nil
		} else {
			eng.startReader()
			if eng.readRequests != nil && !eng.readPending {
				eng.readRequests <- struct{}{}
				eng.readPending = true
			}
			select {
			case result := <-eng.rawInputCh:
				eng.readPending = false
				if result.err != nil {
					eng.cancel()
					return "", nil, ErrDisconnect
				}
				if len(result.data) == 0 {
					return "", nil, nil
				}
				data = result.data
				// The LF or NUL of an Enter split across two reads.
				if eng.crTrailer {
					eng.crTrailer = false
					if data[0] == '\n' || data[0] == 0x00 {
						if data = data[1:]; len(data) == 0 {
							continue
						}
					}
				}
			case <-timer:
				return "", nil, nil
			case <-eng.ctx.Done():
				return "", nil, ErrTerminated
			}
		}

		key := eng.parseInput(data)
		if len(key) != 1 || key[0] < 0x80 {
			// Any other key abandons a partial UTF-8 character, so its
			// stray lead bytes cannot absorb the next character's bytes.
			eng.utf8Pending = nil
			return key, []byte(key), nil
		}
		var char, echo []byte
		char, echo, eng.utf8Pending = ansi.DecodeExtendedKey(nil, eng.session.OutputMode, key[0], eng.utf8Pending)
		if len(char) > 0 {
			return string(char), echo, nil
		}
		// An incomplete UTF-8 sequence or a dropped byte: keep reading.
	}
}

// readLine reads a line of input with echo and basic editing. maxLen counts
// characters, not bytes, and backspace removes one whole character.
func (eng *Engine) readLine(maxLen int, opts lineOpts) (string, error) {
	var buf []byte
	for {
		key, echo, err := eng.readKeyEcho(0)
		if err != nil {
			return string(buf), err
		}
		if len(key) == 0 {
			continue
		}

		ch := key[0]
		switch ch {
		case '\r', '\n':
			eng.writeRaw("\r\n")
			result := string(buf)
			if opts.upper {
				result = toUpperASCII(result)
			}
			return result, nil
		case '\x08', '\x7f': // Backspace, DEL
			if len(buf) > 0 {
				buf = ansi.BackspaceRune(buf)
				if !opts.noEcho {
					eng.writeRaw("\x08 \x08")
				}
			}
		case '\x1b': // ESC — abort
			return "", nil
		default:
			if opts.numberOnly && (ch < '0' || ch > '9') {
				continue
			}
			if utf8.RuneCount(buf) >= maxLen {
				continue
			}
			if ch >= 0x80 {
				// A decoded non-ASCII character: store it as UTF-8 and
				// echo the bytes the caller typed. They are already in the
				// session's encoding, so there is nothing to gain from
				// re-encoding key through writeRaw.
				buf = append(buf, key...)
				if !opts.noEcho {
					eng.writeBytes(echo)
				}
				continue
			}
			if opts.upper && ch >= 'a' && ch <= 'z' {
				ch = ch - 32
			}
			buf = append(buf, ch)
			if !opts.noEcho {
				eng.writeRaw(string(ch))
			}
		}
	}
}

// lineOpts controls readLine behavior.
type lineOpts struct {
	noEcho     bool
	upper      bool
	numberOnly bool
}

// parseInput translates raw input bytes (potentially ANSI escape sequences) to key strings.
func (eng *Engine) parseInput(data []byte) string {
	if len(data) == 0 {
		return ""
	}

	consumed := 1
	// The raw byte, not string(data[0]), which would convert the byte to a
	// rune (0xA9 -> "©", C2 A9). readKeyEcho decodes bytes >= 0x80.
	result := string(data[:1])

	if data[0] == 0x1b && eng.holdEscape && escapePending(data) {
		consumed = 1
	} else if data[0] == 0x1b && len(data) > 1 {
		switch {
		case data[1] == '[' && len(data) > 2:
			// CSI sequences (arrow keys etc.): getkey discards them,
			// readkey reports their name
			consumed = skipCSI(data)
			eng.keyName = csiKeyName(data[:consumed])
			result = ""
		case data[1] == 'O' && len(data) > 2:
			// SS3: arrows in application cursor mode, and F1-F4
			consumed = 3
			eng.keyName = ss3KeyName(data[2])
			result = ""
		case eng.holdEscape:
			// readkey: ESC and another key at once is Esc, then that
			// key, as the editor reads it (the key is put back)
			eng.keyName = "ESC"
			result = ""
		default:
			// getkey: ESC and another key at once is Alt plus that key,
			// and both go
			consumed = 2
			result = ""
		}
	} else if data[0] == '\r' {
		if len(data) > 1 && data[1] == '\n' {
			consumed = 2
		}
		// A CR that ends the chunk may have its LF or NUL in the next one.
		eng.crTrailer = len(data) == 1
		result = "\r"
	} else if data[0] == '\n' {
		result = "\r"
	}

	if consumed < len(data) {
		eng.inputBuf = append(eng.inputBuf, data[consumed:]...)
	}
	return result
}

// skipCSI finds the end of a CSI escape sequence starting at data[0]=ESC.
func skipCSI(data []byte) int {
	for i := 2; i < len(data); i++ {
		if data[i] >= 0x40 && data[i] <= 0x7E {
			return i + 1
		}
	}
	return len(data)
}

// exitStatus reports whether err is the interrupt raised by a clean exit()
// call, and if so the exit code the script passed. Other interrupts (context
// timeout, disconnect) are not clean exits.
func exitStatus(err error) (int, bool) {
	var ie *goja.InterruptedError
	if !errors.As(err, &ie) {
		return 0, false
	}
	ec, ok := ie.Value().(exitCode)
	if !ok {
		return 0, false
	}
	return ec.code, true
}

func toUpperASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		}
	}
	return string(b)
}
