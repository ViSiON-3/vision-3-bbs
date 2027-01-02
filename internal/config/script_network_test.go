package config

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A board that never heard of scriptNetwork must keep the limits VPL scripts
// had before they could be set.
func TestScriptNetworkDefaults(t *testing.T) {
	want := ScriptNetworkLimits{
		Timeout: 15 * time.Second, MaxTimeout: 60 * time.Second, WSSendTimeout: 15 * time.Second,
		HTTPRequestBytes: 1 << 20, HTTPResponseBytes: 4 << 20,
		WSConnections: 4, WSMessageBytes: 256 << 10, WSQueue: 32,
	}
	for _, src := range []string{`{}`, `{"scriptNetwork":{}}`, `{"scriptNetwork":{"wsQueue":0}}`} {
		cfg, err := ParseServerConfig([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.ScriptNetwork.Limits(); got != want {
			t.Errorf("%s: limits = %+v, want %+v", src, got, want)
		}
		if p := cfg.ScriptNetwork.Problems(); p != nil {
			t.Errorf("%s: problems = %+v", src, p)
		}
	}
	// Saving such a board's config must not write the defaults into it, which
	// would hold it to them if they ever change.
	out, err := json.Marshal(ServerConfig{})
	if err != nil || strings.Contains(string(out), "scriptNetwork") {
		t.Errorf("an unset scriptNetwork is saved: %s, %v", out, err)
	}
}

// The template shows a new board the same limits an upgraded one has.
func TestScriptNetworkTemplate(t *testing.T) {
	data, err := os.ReadFile("../../templates/configs/config.json")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseServerConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range ScriptNetworkSettings {
		if got := *s.Value(&cfg.ScriptNetwork); got != s.Default {
			t.Errorf("template %s = %d, want the default %d", s.Key, got, s.Default)
		}
	}
}

func TestScriptNetworkRanges(t *testing.T) {
	for _, s := range ScriptNetworkSettings {
		for _, tc := range []struct {
			value int
			ok    bool
		}{{s.Min, true}, {s.Max, true}, {s.Max + 1, false}, {-1, false}} {
			// Settings that would otherwise break a combination.
			c := ScriptNetworkConfig{MaxTimeoutSeconds: 300, WSConnections: 1, WSQueue: 1, WSMessageKB: 1}
			*s.Value(&c) = tc.value
			if s.Key == "maxTimeoutSeconds" {
				c.TimeoutSeconds = 1
			}
			force, problems := c.InForce(), c.Problems()
			want := tc.value
			if !tc.ok {
				want = s.Default
			}
			if got := *s.Value(&force); got != want || (len(problems) == 0) != tc.ok {
				t.Errorf("%s = %d: %d in force, want %d; problems %+v", s.Key, tc.value, got, want, problems)
			}
			if !tc.ok && (problems[0].Setting != s.Key || !strings.Contains(problems[0].Text, "must be")) {
				t.Errorf("%s = %d explained as %+v", s.Key, tc.value, problems[0])
			}
		}
	}
}

func TestScriptNetworkCombinations(t *testing.T) {
	for name, tc := range map[string]struct {
		cfg     ScriptNetworkConfig
		problem string // in the text, "" for none
		want    ScriptNetworkConfig
	}{
		"default timeout follows a lower maximum": {
			ScriptNetworkConfig{MaxTimeoutSeconds: 5}, "",
			ScriptNetworkConfig{TimeoutSeconds: 5, MaxTimeoutSeconds: 5}},
		"timeout at the maximum": {
			ScriptNetworkConfig{TimeoutSeconds: 20, MaxTimeoutSeconds: 20}, "",
			ScriptNetworkConfig{TimeoutSeconds: 20, MaxTimeoutSeconds: 20}},
		"timeout over the maximum": {
			ScriptNetworkConfig{TimeoutSeconds: 21, MaxTimeoutSeconds: 20}, "timeoutSeconds (21) is over maxTimeoutSeconds (20)",
			ScriptNetworkConfig{TimeoutSeconds: 20, MaxTimeoutSeconds: 20}},
		"memory at the cap": {
			ScriptNetworkConfig{WSConnections: 32}, "",
			ScriptNetworkConfig{WSConnections: 32}},
		"memory over the cap": {
			ScriptNetworkConfig{WSConnections: 33}, "over 256 MB",
			ScriptNetworkConfig{}},
		"everything at its highest": {
			ScriptNetworkConfig{WSConnections: 64, WSQueue: 1024, WSMessageKB: 16384}, "= 1048576 MB",
			ScriptNetworkConfig{}},
	} {
		problems := tc.cfg.Problems()
		if tc.problem == "" && problems != nil || tc.problem != "" && (len(problems) != 1 || !strings.Contains(problems[0].Text, tc.problem)) {
			t.Errorf("%s: problems = %+v, want %q", name, problems, tc.problem)
		}
		if got := tc.cfg.InForce(); got != tc.want.InForce() {
			t.Errorf("%s: in force %+v, want %+v", name, got, tc.want.InForce())
		}
	}
}

// A value that isn't a whole number must not stop the board, or be lost from
// the file when something else is saved.
func TestScriptNetworkUnusableValues(t *testing.T) {
	for _, value := range []string{`1.5`, `"30"`, `9223372036854775808`, `true`, `null`, `[1, 2]`, `{"a": 1}`} {
		cfg, err := ParseServerConfig([]byte(`{"boardName":"Mine","scriptNetwork":{"wsQueue":` + value + `,"WSCONNECTIONS":2}}`))
		if err != nil || cfg.BoardName != "Mine" {
			t.Errorf("%s: board %q, %v", value, cfg.BoardName, err)
			continue
		}
		if l := cfg.ScriptNetwork.Limits(); l.WSQueue != 32 || l.WSConnections != 2 {
			t.Errorf("%s: limits = %+v", value, l)
		}
		compact := strings.ReplaceAll(value, " ", "")
		want := "wsQueue is " + compact + ", must be a whole number, 1-1024"
		if p := cfg.ScriptNetwork.Problems(); len(p) != 1 || p[0].Setting != "wsQueue" || p[0].Text != want || p[0].Using != "the default, 32" {
			t.Errorf("%s: problems = %+v", value, p)
		}
		out, err := json.Marshal(cfg)
		if err != nil || !strings.Contains(string(out), `"scriptNetwork":{"wsConnections":2,"wsQueue":`+compact+`}`) {
			t.Errorf("%s: saved as %s, %v", value, out, err)
		}
		cfg.ScriptNetwork.WSQueue = 8
		if p := cfg.ScriptNetwork.Problems(); p != nil {
			t.Errorf("%s: still wrong once corrected: %+v", value, p)
		}
	}
	long := ScriptNetworkConfig{}
	if err := json.Unmarshal([]byte(`{"wsQueue":"`+strings.Repeat("9", 500)+`"}`), &long); err != nil {
		t.Fatal(err)
	}
	if p := long.Problems(); len(p) != 1 || len(p[0].Text) > 80 {
		t.Errorf("a long value is reported as %+v", p)
	}
}

// A scriptNetwork that isn't an object must not stop the board. The sysop is
// told, and the file keeps what they wrote until a setting is set.
func TestScriptNetworkUnusableBlock(t *testing.T) {
	defaults := ScriptNetworkConfig{}.Limits()
	for _, block := range []string{`[]`, `[1, 2]`, `"off"`, `5`, `false`, `null`} {
		dir := t.TempDir()
		data := `{"boardName":"Mine","scriptNetwork":` + block + `}`
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadServerConfig(dir)
		if err != nil || cfg.BoardName != "Mine" {
			t.Errorf("%s: board %q, %v", block, cfg.BoardName, err)
			continue
		}
		if l := cfg.ScriptNetwork.Limits(); l != defaults {
			t.Errorf("%s: limits = %+v", block, l)
		}
		compact := strings.ReplaceAll(block, " ", "")
		if p := cfg.ScriptNetwork.Problems(); len(p) != 1 || p[0].Setting != "scriptNetwork" ||
			!strings.Contains(p[0].Text, "is "+compact+", ") || p[0].Using != "the defaults for all settings" {
			t.Errorf("%s: problems = %+v", block, p)
		}
		out, err := json.Marshal(cfg)
		if err != nil || !strings.Contains(string(out), `"scriptNetwork":`+compact) {
			t.Errorf("%s: saved as %s, %v", block, out, err)
		}
		cfg.ScriptNetwork.WSQueue = 8
		out, err = json.Marshal(cfg.ScriptNetwork)
		if p := cfg.ScriptNetwork.Problems(); p != nil || err != nil || string(out) != `{"wsQueue":8}` {
			t.Errorf("%s: once a setting is set, problems %+v, saved as %s, %v", block, p, out, err)
		}
	}
	for _, quiet := range []string{`{}`, `{"scriptNetwork":{}}`, `{"scriptNetwork":{"wsQueue":0}}`} {
		cfg, err := ParseServerConfig([]byte(quiet))
		if p := cfg.ScriptNetwork.Problems(); err != nil || p != nil {
			t.Errorf("%s: %v, problems %+v", quiet, err, p)
		}
	}
}

// The sysop must be told the timeout in force, which a lower maximum caps.
func TestScriptNetworkReportsTimeoutInForce(t *testing.T) {
	for _, value := range []string{`999`, `"999"`} {
		var c ScriptNetworkConfig
		if err := json.Unmarshal([]byte(`{"timeoutSeconds":`+value+`,"maxTimeoutSeconds":5}`), &c); err != nil {
			t.Fatal(err)
		}
		p := c.Problems()
		if got := c.Limits().Timeout; got != 5*time.Second || len(p) != 1 || p[0].Using != "5, the most maxTimeoutSeconds allows" {
			t.Errorf("%s: timeout %s, problems %+v", value, got, p)
		}
	}
}

// A bad limit must not cost the board its other settings, and the log must
// say what to fix.
func TestLoadServerConfigScriptNetworkProblem(t *testing.T) {
	dir := t.TempDir()
	src := `{"boardName":"Mine","scriptNetwork":{"wsQueue":-5,"wsConnections":2}}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	cfg, err := LoadServerConfig(dir)
	if err != nil || cfg.BoardName != "Mine" {
		t.Fatalf("LoadServerConfig = %q, %v", cfg.BoardName, err)
	}
	if l := cfg.ScriptNetwork.Limits(); l.WSQueue != 32 || l.WSConnections != 2 {
		t.Errorf("limits = %+v", l)
	}
	if cfg.ScriptNetwork.WSQueue != -5 {
		t.Errorf("the value to fix was replaced by %d", cfg.ScriptNetwork.WSQueue)
	}
	if !strings.Contains(log.String(), "wsQueue is -5, must be 1-1024") {
		t.Errorf("log = %s", log.String())
	}
}
