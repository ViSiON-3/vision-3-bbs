package menu

import (
	"regexp"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/editor/testterm"
)

// brightSGR matches an SGR sequence holding an aixterm bright colour (90-97,
// 100-107). Terminals of the DOS era don't know them: some leave the colour
// as it was, mTelnet beta 8 prints an error in the middle of the screen.
var brightSGR = regexp.MustCompile(`\x1b\[(?:\d+;)*(?:9[0-7]|10[0-7])(?:;\d+)*m`)

func wantDOSColours(t *testing.T, out string) {
	t.Helper()
	if got := brightSGR.FindAllString(out, -1); len(got) > 0 {
		t.Errorf("sent colours a DOS terminal doesn't know: %q", got)
	}
}

// shownFg is the foreground c shows, bold being bright as on a DOS terminal:
// bold 33 is 93.
func shownFg(c testterm.Cell) int {
	if c.Bold && c.Fg >= 30 && c.Fg <= 37 {
		return c.Fg + 60
	}
	return c.Fg
}

// Each DOS colour is sent the way DOS terminals take it: a bright one as bold
// plus the normal colour. A normal colour after a bright one is not bold.
func TestColorCodeToAnsiIsDOSColours(t *testing.T) {
	dosToANSI := [8]int{0, 4, 2, 6, 1, 5, 3, 7}
	tt := testterm.New(80, 24)
	for code := 255; code >= 0; code-- { // bright before normal
		seq := colorCodeToAnsi(code)
		wantDOSColours(t, seq)
		_, _ = tt.Write([]byte(seq)) // never fails
		pen := tt.Pen()
		if want := 30 + dosToANSI[code%8]; pen.Fg != want || pen.Bold != (code%16 > 7) {
			t.Errorf("colour %d: pen %+v, want foreground %d, bold %v", code, pen, want, code%16 > 7)
		}
		if want := 40 + dosToANSI[code/16%8]; pen.Bg != want {
			t.Errorf("colour %d: background %d, want %d", code, pen.Bg, want)
		}
	}
}

func TestYesNoPromptDOSColours(t *testing.T) {
	env := newMenuEnv(t)
	ts := newTestSession("\x1b[C\r")
	if _, err := env.e.PromptYesNo(ts, newTestTerminal(ts), "Continue?", ansi.OutputModeCP437, 1, 80, 24, false); err != nil {
		t.Fatal(err)
	}
	wantDOSColours(t, ts.output())
}

// The two newscan pickers: one area tagged and highlighted, then left, so the
// bar, the check mark and the row without the bar are all drawn.
func TestNewscanPickersDOSColours(t *testing.T) {
	const grey, white, cyan = "\x1b[0;37m", "\x1b[1;37;46m", "\x1b[1;36m"
	for _, cmd := range []string{"FILENEWSCANCONFIG", "NEWSCANCONFIG"} {
		t.Run(cmd, func(t *testing.T) {
			env := newMsgEnv(t)
			r := env.runCmd(cmd, env.sysop, "", " \x1b[Bq")
			if r.err != nil {
				t.Fatal(r.err)
			}
			wantDOSColours(t, r.raw)
			if !strings.Contains(r.raw, white+" > ") {
				t.Errorf("no highlighted row in bright white on cyan: %q", r.raw)
			}
			// Past the bright check mark the plain row is grey again, not bold.
			if !regexp.MustCompile(regexp.QuoteMeta(cyan) + `[^\x1b]+` + regexp.QuoteMeta(grey+"]")).MatchString(r.raw) {
				t.Errorf("no plain row with a bright check mark: %q", r.raw)
			}
		})
	}
}
