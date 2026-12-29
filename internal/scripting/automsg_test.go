package scripting

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestAutoMessageLoginAndClear exercises the shipped script with a temporary data store.
func TestAutoMessageLoginAndClear(t *testing.T) {
	src, err := os.ReadFile("../../scripts/examples/automsg.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name              string
		level             int
		login             bool
		text, input, want string
	}{
		{"empty login skips pause", 50, true, "", "", ""},
		{"blank login skips pause", 50, true, "  ", "", "  "},
		{"sysop login stays read only", 255, true, "hello", "cy\r", "hello"},
		{"caller cannot clear", 50, false, "hello", "cy\r", "hello"},
		{"cancel keeps message", 255, false, "hello", "c\r\r", "hello"},
		{"confirm clears message", 255, false, "hello", "cy\r", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := newUserProviders(t)
			p.CurrentUser.AccessLevel = tc.level
			pauses := 0
			opts := harnessOpts{requestPause: func() { pauses++ }, providers: p, input: tc.input, maxRunTime: 2 * time.Second}
			if tc.login {
				opts.args = []string{"--login"}
			}
			h := newHarness(t, opts)
			if tc.text != "" {
				data, err := json.Marshal(map[string]any{"automsg": map[string]string{"text": tc.text}})
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(filepath.Join(h.dataDir, "test.json"), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			h.mustRun(string(src))
			if got := h.eval(`(v3.data.get("automsg") || {}).text || ""`).String(); got != tc.want {
				t.Errorf("stored %q, want %q", got, tc.want)
			}
			out := h.output()
			wantPause := (tc.login && tc.text == "hello") || (!tc.login && tc.level == 255)
			if (pauses == 1) != wantPause || pauses > 1 || strings.Contains(out, "[Press any key]") {
				t.Errorf("board pause requests = %d, want pause = %t, output %q", pauses, wantPause, out)
			}
			if strings.Contains(out, "     hello") || strings.Contains(out, "|C3") {
				t.Errorf("unexpected alignment or unexpanded color in %q", out)
			}
			if tc.login && strings.TrimSpace(tc.text) == "" && out != "" {
				t.Errorf("empty message displayed %q", out)
			}
			if tc.text == "hello" && !strings.Contains(out, "hello") {
				t.Error("missing message")
			}
			if (tc.login || tc.level < 255) && strings.Contains(out, "[C]") {
				t.Error("clear offered outside sysop editor")
			}
		})
	}
}
