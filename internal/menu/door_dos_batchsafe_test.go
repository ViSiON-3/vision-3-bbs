//go:build !windows

package menu

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

func TestDOSBatchSafeDropsBatchSyntax(t *testing.T) {
	got := dosBatchSafe("Rev & del *.*|x>y<z ^%PATH%\"\r\nexitemu")
	if got != "Rev  del *.*xyz PATHexitemu" {
		t.Fatalf("got %q", got)
	}
	if dosBatchSafe("Some Caller") != "Some Caller" {
		t.Fatal("plain handle changed")
	}
}

// batchLines writes EXTERNAL.BAT for the given commands and substitutions
// and returns its lines.
func batchLines(t *testing.T, workDir string, cmds []string, subs map[string]string) []string {
	t.Helper()
	ctx := &DoorCtx{
		Config:     config.DoorConfig{Commands: cmds, WorkingDirectory: workDir},
		NodeNumStr: "1",
		Subs:       subs,
	}
	path := filepath.Join(t.TempDir(), "EXTERNAL.BAT")
	if err := writeBatchFile(ctx, path); err != nil {
		t.Fatalf("writeBatchFile: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(string(data), "\r\n")
}

func hasLine(lines []string, want string) bool {
	for _, l := range lines {
		if l == want {
			return true
		}
	}
	return false
}

func TestDOSBatchCallerValueCannotBeAnIFCommand(t *testing.T) {
	lines := batchLines(t, "", []string{
		"IF {USERHANDLE}==Neo ECHO allowed",
		"if exist {REALNAME} ECHO found",
		"FOR %%A IN ({REALNAME}) DO ECHO %%A",
		"DOOR.EXE {USERHANDLE}",
	}, map[string]string{"{USERHANDLE}": "a==a DEL", "{REALNAME}": "x) DO DEL (y"})
	for _, want := range []string{
		"IF a__a_DEL==Neo ECHO allowed",
		"if exist x__DO_DEL__y ECHO found",
		"FOR %%A IN (x__DO_DEL__y) DO ECHO %%A",
		"DOOR.EXE a==a DEL",
	} {
		if !hasLine(lines, want) {
			t.Errorf("missing line %q in %q", want, lines)
		}
	}
}

func TestDOSBatchKeepsTrustedValues(t *testing.T) {
	lines := batchLines(t, `C:\GAMES\A&B`, []string{"DOOR.EXE {STARTUPDIR} {USERHANDLE}"},
		map[string]string{"{STARTUPDIR}": `C:\GAMES\A&B`, "{USERHANDLE}": "Rev & del"})
	if !hasLine(lines, `cd "C:\GAMES\A&B"`) || !hasLine(lines, `DOOR.EXE C:\GAMES\A&B Rev  del`) {
		t.Fatalf("got %q", lines)
	}
}

// IF or FOR inside an argument is not the line's command.
func TestDOSBatchIFInArgumentKeepsName(t *testing.T) {
	lines := batchLines(t, "", []string{
		`DOOR.EXE /MODE=FOR "{REALNAME}"`,
		`@if {REALNAME}==x ECHO y`,
	}, map[string]string{"{REALNAME}": "Some Caller"})
	if !hasLine(lines, `DOOR.EXE /MODE=FOR "Some Caller"`) || !hasLine(lines, `@if Some_Caller==x ECHO y`) {
		t.Fatalf("got %q", lines)
	}
}

func TestDOSBatchExpandsOnlyTemplateTokens(t *testing.T) {
	// Cross-references expose recursive expansion in either map iteration order.
	lines := batchLines(t, "", []string{
		"DOOR.EXE {USERHANDLE} {REALNAME} {LEVEL} {NODE} {UNKNOWN}",
		"IF {USERHANDLE}==x ECHO {REALNAME}",
	}, map[string]string{
		"{USERHANDLE}": "{REALNAME}",
		"{REALNAME}":   "{USERHANDLE}",
		"{LEVEL}":      "42",
	})
	for _, want := range []string{
		"DOOR.EXE {REALNAME} {USERHANDLE} 42 1 {UNKNOWN}",
		"IF {REALNAME}==x ECHO {USERHANDLE}",
	} {
		if !hasLine(lines, want) {
			t.Errorf("missing line %q in %q", want, lines)
		}
	}
}

func TestDOSBatchKeepsPlaceholderHandle(t *testing.T) {
	lines := batchLines(t, "", []string{"DOOR.EXE {USERHANDLE} {LEVEL} {USERHANDLE}"}, map[string]string{
		"{USERHANDLE}": "{LEVEL}",
		"{LEVEL}":      "42",
	})
	if !hasLine(lines, "DOOR.EXE {LEVEL} 42 {LEVEL}") {
		t.Fatalf("unexpected expansion: %q", lines)
	}
}
