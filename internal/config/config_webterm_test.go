package config

import (
	"os"
	"path/filepath"
	"testing"
)

// A board set up before the web terminal existed must not open a new public
// port on upgrade, and one that only turns it on must get a loopback listener.
func TestWebTerminalDefaults(t *testing.T) {
	for _, tt := range []struct {
		json    string
		enabled bool
	}{
		{`{}`, false},
		{`{"webTerminal": {"enabled": true}}`, true},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(tt.json), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadServerConfig(dir)
		if err != nil {
			t.Fatal(err)
		}
		w := cfg.WebTerminal
		if w.Enabled != tt.enabled || w.Host != "127.0.0.1" || w.Port != 8023 || len(w.TrustedProxies) != 0 {
			t.Errorf("%s: web terminal = %+v", tt.json, w)
		}
	}
}
