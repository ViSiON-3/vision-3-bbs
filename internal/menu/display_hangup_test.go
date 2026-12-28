package menu

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

func TestDisplayHangupStopsLoginAndMenuBeforeSuffix(t *testing.T) {
	e := &MenuExecutor{MenuSetPath: t.TempDir()}
	dir := filepath.Join(e.MenuSetPath, "ansi")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "MAIN.ANS"), []byte("Bye@HANGUP@hidden"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []ansi.OutputMode{ansi.OutputModeCP437, ansi.OutputModeUTF8} {
		ts := newTestSession("")
		c := &cmdCtx{e: e, terminal: newTestTerminal(ts), outputMode: mode, termWidth: 80, termHeight: 24}
		_, action, err := runLoginDisplayFile(c, "MAIN.ANS")
		if action != "LOGOFF" || !errors.Is(err, io.EOF) || ts.output() != "Bye" {
			t.Errorf("login: %q %v %q", action, err, ts.output())
		}
		ts = newTestSession("")
		st := runLoopState{e: e, terminal: newTestTerminal(ts), s: ts, currentMenuName: "MAIN", userManager: &user.UserMgr{}, outputMode: mode, termWidth: 80, termHeight: 24}
		res, err := st.renderMenuAnsi()
		if err != nil || ts.output() != "" {
			t.Fatalf("screen displayed before access checks: %v %q", err, ts.output())
		}
		if err := st.displayMenuScreen(res, &MenuRecord{ClrScrBefore: true}); !errors.Is(err, io.EOF) || ts.output() != ansi.ClearScreen()+"Bye" {
			t.Errorf("menu: %v %q", err, ts.output())
		}
	}
}

func TestFileViewerTreatsHangupAsText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "upload.txt")
	const text = "before@HANGUP@after"
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
	ts := newTestSession("\r")
	defer resetSessionIH(ts)
	e := &MenuExecutor{}
	e.SetStrings(config.StringsConfig{FileViewingHeader: "Viewing %s", FileEndOfFile: "<END>", FilePausePrompt: "Pause"})
	e.displayTextWithPaging(ts, newTestTerminal(ts), nil, path, "upload.txt", ansi.OutputModeUTF8, 24)
	if out := ts.output(); !strings.Contains(out, text) || !strings.Contains(out, "<END>") {
		t.Errorf("viewer stopped early: %q", out)
	}
}

func TestRumorCannotHangUpDisplayFile(t *testing.T) {
	e := &MenuExecutor{}
	e.SetServerConfig(config.ServerConfig{DataDir: t.TempDir()})
	if err := saveRumorsData(e.dataDir(), &rumorsData{Rumors: []RumorRecord{{ID: 1, Text: "@HANGUP@"}}}); err != nil {
		t.Fatal(err)
	}
	ts := newTestSession("")
	err := e.writeDisplayFile(newTestTerminal(ts), "TEST.ANS", "TEST.ANS", []byte("@RR@ still here"), ansi.OutputModeUTF8, 80, 24, false)
	if err != nil || ts.output() != "@HANGUP@ still here" {
		t.Fatalf("rumor: %v %q", err, ts.output())
	}
}

func TestHiddenRegionAndStringIncludeCannotHangUp(t *testing.T) {
	e := &MenuExecutor{MenuSetPath: t.TempDir()}
	dir := filepath.Join(e.MenuSetPath, "ansi")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	const art = "A{{S255}}@HANGUP@{{/}}B"
	if err := os.WriteFile(filepath.Join(dir, "MAIN.ANS"), []byte(art), 0644); err != nil {
		t.Fatal(err)
	}
	ts := newTestSession("")
	st := runLoopState{e: e, terminal: newTestTerminal(ts), s: ts, currentUser: &user.User{AccessLevel: 10}, currentMenuName: "MAIN", userManager: &user.UserMgr{}, outputMode: ansi.OutputModeUTF8, termWidth: 80, termHeight: 24}
	res, err := st.renderMenuAnsi()
	if err != nil || string(res.DisplayBytes) != "A        B" {
		t.Fatalf("hidden region: %v %q", err, res.DisplayBytes)
	}
	if err := e.writeString(st.terminal, st.outputMode, "%MAIN.ANS next"); err != nil || !strings.Contains(ts.output(), art+"next") {
		t.Fatalf("string include: %v %q", err, ts.output())
	}
}

func TestDisplayHangupUsesWholeFileEncoding(t *testing.T) {
	ts := newTestSession("")
	e := &MenuExecutor{}
	err := e.writeDisplayFile(newTestTerminal(ts), "TEST.ANS", "TEST.ANS", []byte("\xdb\xb2@HANGUP@\xb3"), ansi.OutputModeUTF8, 80, 24, false)
	if !errors.Is(err, io.EOF) || ts.output() != "█▓" {
		t.Fatalf("prefix: %v %q", err, ts.output())
	}
}

func TestDisplayHangupSkipsLogoffMessageThroughDispatch(t *testing.T) {
	e := &MenuExecutor{MenuSetPath: t.TempDir(), RunRegistry: map[string]RunnableFunc{"EXIT": runImmediateLogoffCommand}}
	dir := filepath.Join(e.MenuSetPath, "ansi")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "GOODBYE.ANS"), []byte("Bye@HANGUP@hidden"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, auto := range []bool{false, true} {
		ts := newTestSession("")
		st := runLoopState{e: e, s: ts, terminal: newTestTerminal(ts), currentMenuName: "MAIN", outputMode: ansi.OutputModeUTF8, termWidth: 80, termHeight: 24}
		var err error
		if auto {
			_, _, err = st.runAutoRunCommands([]CommandRecord{{Keys: "~~", Command: "RUN:EXIT"}})
		} else {
			_, _, err = st.dispatchMatchedAction("RUN:EXIT", "", "")
		}
		if !errors.Is(err, io.EOF) || ts.output() != "Bye" {
			t.Fatalf("autorun %t: %v %q", auto, err, ts.output())
		}
	}
}
