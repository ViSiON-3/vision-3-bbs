package ftn

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBinkdLogPath(t *testing.T) {
	root := t.TempDir()
	conf := filepath.Join(root, "binkd.conf")
	abs := filepath.Join(root, "elsewhere", "binkd.log")
	for name, c := range map[string]struct{ conf, want string }{
		"absolute":               {"loglevel 4\nlog " + abs + "\nconlog 4\n", abs},
		"relative":               {"log data/logs/binkd.log\n", filepath.Join(root, "data", "logs", "binkd.log")},
		"any case":               {"  LOG\t" + abs + "\r\n", abs},
		"quoted":                 {`log "` + abs + `"` + "\n", abs},
		"quoted, with a space":   {`log "data/my logs/binkd.log" # ours` + "\n", filepath.Join(root, "data", "my logs", "binkd.log")},
		"quotes inside the word": {`log data/"my logs"/binkd.log` + "\n", filepath.Join(root, "data", "my logs", "binkd.log")},
		"escaped space":          {`log data/my\ logs/binkd.log` + "\n", filepath.Join(root, "data", "my logs", "binkd.log")},
		"last of two":            {"log old.log\nlog " + abs + "\n", abs},
		"commented":              {"# log " + abs + "\nloglevel 4\n", ""},
		"no path":                {"log\n", ""},
	} {
		if err := os.WriteFile(conf, []byte(c.conf), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := BinkdLogPath(conf, root); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	if got := BinkdLogPath(filepath.Join(root, "missing.conf"), root); got != "" {
		t.Errorf("no binkd.conf: %q", got)
	}
}
