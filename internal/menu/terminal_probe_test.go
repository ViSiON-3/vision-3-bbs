package menu

import (
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/session"
)

func TestTerminalProbePreservesCallerInputAndWritesOnlyThisNodesCapabilities(t *testing.T) {
	const cursor = "\x1b[1;1R"
	s := newTestSession("A\x1b[A\x1b[=67;84;101;114;109;1;332;9cRIPSCRIP030001" + cursor +
		"b\x1b[<0;1;2;3;4;5;6;7;8;99c\x1b[=3;16;8n\x1b[=1;1-n\x1b[=7;100;1n" + cursor + "c")
	defer resetSessionIH(s)
	caps := ProbeTerminalCapabilities(s, time.Second)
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
		{"standard DA", "\x1b[?62;1;4cRIPSCRIP015410\x1b[2;3R", session.TerminalCapabilities{Sixel: true, RIP: "1.54"}},
		{"class four is not Sixel", "\x1b[?4;1c\x1b[1;1R", session.TerminalCapabilities{}},
		{"older CTerm", "\x1b[=67;84;101;114;109;1;315c\x1b[1;1R\x1b[<0;4;7c\x1b[=1;0-n\x1b[=7;100;0n\x1b[1;1R", session.TerminalCapabilities{CTerm: "1.315", Sixel: true, Mouse: 1}},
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
