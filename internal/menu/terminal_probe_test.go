package menu

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/session"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

func TestTerminalProbePreservesCallerInputAndWritesOnlyThisNodesCapabilities(t *testing.T) {
	const cursor = "\x1b[1;1R"
	s := newTestSession("A\x1b[A\x1b[=67;84;101;114;109;1;332;9cRIPSCRIP030001" + cursor +
		"b\x1b[<0;1;2;3;4;5;6;7;8;99c\x1b[=3;16;8n\x1b[=1;1-n\x1b[=7;100;1n" + cursor + "c")
	defer resetSessionIH(s)
	caps := ProbeTerminalCapabilities(s, time.Second)
	if strings.Count(s.out.String(), "\x1b[H\x1b[6n") != 2 {
		t.Fatal("both requests must fit a one-row terminal")
	}
	if s.out.String() != identifyTerminal+queryCTerm {
		t.Fatalf("queries %q", s.out.String())
	}
	for _, want := range []byte("A\x1b[Abc") {
		got, err := getSessionIH(s).ReadByteUntil(nil)
		if err != nil || got != want {
			t.Fatalf("read %q, %v, want %q", got, err, want)
		}
	}
	ctx := newTestDoorCtx()
	ctx.NodeNumber = 2
	ctx.Executor.SessionRegistry = session.NewSessionRegistry()
	ctx.Executor.SessionRegistry.Register(&session.BbsSession{NodeID: 2, Capabilities: caps})
	_, keys := readDoorDropIni(t, ctx, "")
	for key, want := range map[string]string{
		"TYPE": "ansi", "CTERM": "1.332.9", "RIP": "3.00", "DOORWAY": "1", "SIXEL": "1", "PPM": "1", "JXL": "1", "SNDFILE": "1", "MOUSE": "2", "CELL_WIDTH": "8", "CELL_HEIGHT": "16", "FONTS_LOADABLE": "1", "BRIGHT_BG": "1", "PALETTE": "1", "PALETTE_EXT": "1", "FONT_SELECT": "1", "KEYS_EVDEV": "1",
	} {
		if got := keys["TERM_"+key]; got != want {
			t.Errorf("%s=%q, want %q", key, got, want)
		}
	}
	ctx.NodeNumber = 1
	_, keys = readDoorDropIni(t, ctx, "")
	if keys["TERM_CTERM"] != "" || keys["TERM_RIP"] != "" {
		t.Fatal("other node inherited capabilities")
	}
}

func TestTerminalProbeDoesNotGuessExtensions(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		want        session.TerminalCapabilities
	}{
		{"standard DA", "\x1b[?62;1;4cRIPSCRIP015410\x1b[1;1R", session.TerminalCapabilities{Sixel: true, RIP: "1.54"}},
		{"class four is not Sixel", "\x1b[?4;1c\x1b[1;1R", session.TerminalCapabilities{}},
		{"older CTerm", "\x1b[=67;84;101;114;109;1;315c\x1b[1;1R\x1b[<0;4;7c\x1b[=1;0-n\x1b[=7;100;0n\x1b[1;1R", session.TerminalCapabilities{CTerm: "1.315", JXL: session.ProbeNo, Sound: session.ProbeNo, Sixel: true, Mouse: 1}},
		{"invalid version", "RIPSCRIP0X0001\x1b[=67;84;101;114;109;1c\x1b[1;1R", session.TerminalCapabilities{}},
		{"disconnect", "", session.TerminalCapabilities{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestSession(tc.reply)
			defer sessionTypeAhead.Delete(s)
			got := ProbeTerminalCapabilities(s, time.Second)
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			if tc.want.CTerm == "" && s.out.String() != identifyTerminal {
				t.Fatal("sent private queries without CTerm identification")
			}
		})
	}
}

func TestTerminalProbeSilentClientReturnsToLogin(t *testing.T) {
	s := newTestSession("")
	s.hold = make(chan struct{})
	defer close(s.hold)
	if got := ProbeTerminalCapabilities(s, 20*time.Millisecond); got != (session.TerminalCapabilities{}) {
		t.Fatalf("silent terminal reported %+v", got)
	}
	if _, ok := sessionInputHandlers.Load(s); ok {
		t.Fatal("probe reader still registered")
	}
}

func TestTerminalProbeKeepsModifiedF3AndAcceptsLateRIP(t *testing.T) {
	const fence = "\x1b[1;1R"
	const f3 = "\x1b[1;2R"
	const da = "\x1b[=67;84;101;114;109;2;0c"
	for _, tc := range []struct {
		name, input, keys, rip string
		jxl                    bool
	}{
		{"during extended queries", f3 + da + fence + "RIPSCRIP030001\x1b[=1;1-n" + fence + "x", f3 + "x", "3.00", true},
		{"after last report", fence + "RIPSCRIP015410y", "y", "1.54", false},
		{"unrelated fragments", "RIPS" + "\x1b[?1;2c" + "CRIP015410" + fence, "RIPSCRIP015410", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestSession(tc.input)
			defer resetSessionIH(s)
			got := ProbeTerminalCapabilities(s, time.Second)
			if got.RIP != tc.rip || (got.JXL == session.ProbeYes) != tc.jxl {
				t.Fatalf("capabilities %+v", got)
			}
			for _, want := range []byte(tc.keys) {
				b, err := getSessionIH(s).ReadByteUntil(nil)
				if err != nil || b != want {
					t.Fatalf("got %q, %v, want %q", b, err, want)
				}
			}
		})
	}
}

func TestTerminalProbeExpiredDeadlineSendsNoQueries(t *testing.T) {
	s := newTestSession("")
	ProbeTerminalCapabilities(s, 0)
	if s.out.Len() != 0 {
		t.Fatal("sent terminal queries after deadline")
	}
}

func TestDoorDropIniSuppressesGraphicsOnlyForEmulatedDOSScreen(t *testing.T) {
	ctx := newTestDoorCtx()
	ctx.NodeNumber = 1
	ctx.Executor.SessionRegistry = session.NewSessionRegistry()
	ctx.Executor.SessionRegistry.Register(&session.BbsSession{NodeID: 1, Capabilities: session.TerminalCapabilities{RIP: "1.54", Sixel: true}})
	ctx.Config.IsDOS = true
	_, keys := readDoorDropIni(t, ctx, "")
	if keys["TERM_RIP"] != "" || keys["TERM_SIXEL"] != "" {
		t.Fatal("emulated DOS screen advertised graphics")
	}
	ctx.baseCOM1Virtual = true
	_, keys = readDoorDropIni(t, ctx, "")
	if keys["TERM_RIP"] != "1.54" || keys["TERM_SIXEL"] != "1" {
		t.Fatal("serial door lost graphics")
	}
}

func TestDoorDropIniDistinguishesNegativeRepliesFromSilence(t *testing.T) {
	const fence = "\x1b[1;1R"
	const identify = "\x1b[=67;84;101;114;109;2;0c" + fence
	for _, tc := range []struct{ name, reply, jxl, sound string }{
		{"both unavailable", "\x1b[=1;0-n\x1b[=7;100;0n", "0", "0"},
		{"only JPEG XL replied", "\x1b[=1;0-n", "0", ""},
		{"only sound replied", "\x1b[=7;100;0n", "", "0"},
		{"mixed replies", "\x1b[=1;1-n\x1b[=7;100;0n", "1", "0"},
		{"invalid replies", "\x1b[=1;2-n\x1b[=7;100;2n", "", ""},
		{"attribute list only", "\x1b[<0;1;2c", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestSession(identify + tc.reply + fence)
			defer sessionTypeAhead.Delete(s)
			ctx := newTestDoorCtx()
			ctx.NodeNumber = 1
			ctx.Executor.SessionRegistry = session.NewSessionRegistry()
			ctx.Executor.SessionRegistry.Register(&session.BbsSession{NodeID: 1, Capabilities: ProbeTerminalCapabilities(s, time.Second)})
			_, keys := readDoorDropIni(t, ctx, "")
			for key, want := range map[string]string{"TERM_JXL": tc.jxl, "TERM_SNDFILE": tc.sound, "TERM_SIXEL": ""} {
				if got, ok := keys[key]; got != want || ok != (want != "") {
					t.Errorf("%s=%q (present=%v), want %q", key, got, ok, want)
				}
			}
		})
	}
}

func TestTerminalReportsReachMenusACSAndDropfileWithoutLeakingIntoLogin(t *testing.T) {
	const fence = "\x1b[1;1R"
	s := newTestSession("a\x1b[=67;84;101;114;109;2;0c\x1b[?0u" + fence +
		"b\x1b[?67;1$y\x1b[?2;0;640;384S\x1b_SyncTERM:VER;SyncTERM 2.0b\x1b\\\x1bP1$r1$~\x1b\\\x1b[=1;0-n" + fence + "c")
	s.ctx = &testCtx{Context: context.Background()}
	defer resetSessionIH(s)
	caps := ProbeTerminalCapabilities(s, time.Second)
	ctx := newTestDoorCtx()
	ctx.NodeNumber = 3
	ctx.Executor.SessionRegistry = session.NewSessionRegistry()
	ctx.Executor.SessionRegistry.Register(&session.BbsSession{NodeID: 3, Capabilities: caps})
	_, keys := readDoorDropIni(t, ctx, "")
	prompt := ctx.Executor.sessionPlaceholders(s, nil, nil, 3, "MAIN", time.Now(), "", false)
	for key, want := range map[string]string{"TERM_NAME": "SyncTERM 2.0b", "TERM_PIXEL_COLS": "640", "TERM_PIXEL_ROWS": "384", "TERM_STATUS_CONTROL": "1", "TERM_BACKSPACE": "8", "TERM_KEYS_KITTY": "1", "TERM_JXL": "0"} {
		if keys[key] != want || prompt["|"+key] != want {
			t.Errorf("%s door=%q prompt=%q want %q", key, keys[key], prompt["|"+key], want)
		}
	}
	for expr, want := range map[string]bool{"TERMINAL=keys_kitty": true, "TERMINAL=status_control": true, "TERMINAL=cterm": true, "TERMINAL=jxl": false, "TERMINAL=sixel": false} {
		if got := checkACS(expr, &user.User{AccessLevel: 20}, s, nil, time.Now()); got != want {
			t.Errorf("%s=%t", expr, got)
		}
	}
	for _, b := range []byte("abc") {
		if got, err := getSessionIH(s).ReadByteUntil(nil); got != b || err != nil {
			t.Fatalf("got %q, %v want %q", got, err, b)
		}
	}
}

func TestTerminalReportsRejectUntrustedNamesAndFailedQueries(t *testing.T) {
	var caps session.TerminalCapabilities
	for _, r := range []string{"\x1b_SyncTERM:VER;Bad|15Name\x1b\\", "\x1bP0$r\x1b\\", "\x1b[?2;1;99;99S", "\x1b[?67;0$y"} {
		if !consumeTerminalReply(&caps, []byte(r), true) {
			t.Errorf("unconsumed reply %q", r)
		}
	}
	if len(caps.Fields()) != 0 {
		t.Fatal(caps)
	}
	if !consumeTerminalReply(&caps, []byte("\x1b[?67;2$y"), true) || caps.Backspace != 127 {
		t.Fatal(caps)
	}
}

func TestTerminalInfoShowsReportsFromCallingNode(t *testing.T) {
	s := newTestSession("\r\r")
	defer resetSessionIH(s)
	ctx := newTestDoorCtx()
	ctx.Executor.SessionRegistry = session.NewSessionRegistry()
	ctx.Executor.SessionRegistry.Register(&session.BbsSession{NodeID: 2, Capabilities: session.TerminalCapabilities{Name: "SyncTERM", PixelCols: 640, PixelRows: 384}})
	_, _, err := runTerminalInfo(&cmdCtx{e: ctx.Executor, s: s, terminal: newTestTerminal(s), termWidth: 80, termHeight: 30, nodeNumber: 2}, "")
	if err != nil || !strings.Contains(s.output(), "SyncTERM") || !strings.Contains(s.output(), "640") {
		t.Fatalf("screen %q: %v", s.output(), err)
	}
}

// slowSession answers each round of queries one round trip after it is sent.
type slowSession struct {
	*testSession
	roundTrip time.Duration
	replies   []string
	sent      chan string
	hungUp    chan struct{}
	unread    string
}

func (s *slowSession) Write(p []byte) (int, error) {
	if len(s.replies) > 0 {
		reply := s.replies[0]
		s.replies = s.replies[1:]
		time.AfterFunc(s.roundTrip, func() { s.sent <- reply })
	}
	return s.testSession.Write(p)
}

func (s *slowSession) Read(p []byte) (int, error) {
	if s.unread == "" {
		select {
		case s.unread = <-s.sent:
		case <-s.hungUp:
			return 0, io.EOF
		}
	}
	n := copy(p, s.unread)
	s.unread = s.unread[n:]
	return n, nil
}

func TestTerminalReportsOnSlowConnectionStayOutOfLogin(t *testing.T) {
	const fence = "\x1b[1;1R"
	const timeout = 300 * time.Millisecond
	s := &slowSession{testSession: newTestSession(""), roundTrip: timeout * 2 / 3, sent: make(chan string, 2), hungUp: make(chan struct{}), replies: []string{
		"\x1b[=67;84;101;114;109;1;326c" + fence,
		"\x1b[<0;1;2;4c\x1b_SyncTERM:VER;SyncTERM 1.9\x1b\\\x1bP1$r0$~\x1b\\" + fence + "x",
	}}
	defer resetSessionIH(s)
	defer close(s.hungUp)
	caps := ProbeTerminalCapabilities(s, timeout)
	if caps.Name != "SyncTERM 1.9" || !caps.Sixel || !caps.StatusControl {
		t.Fatalf("second round lost: %+v", caps)
	}
	if b, err := getSessionIH(s).ReadByteUntil(nil); b != 'x' || err != nil {
		t.Fatalf("login read %q, %v; want the caller's x", b, err)
	}
}
