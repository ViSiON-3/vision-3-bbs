package configeditor

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

// Every setting must have a screen field with its own label, help and range.
func TestScriptNetworkFieldsCoverSettings(t *testing.T) {
	fields := sysFieldsScriptNetwork(&config.ServerConfig{})
	if len(fields) != len(config.ScriptNetworkSettings) || len(scriptNetworkText) != len(fields) {
		t.Fatalf("%d fields, %d texts, %d settings", len(fields), len(scriptNetworkText), len(config.ScriptNetworkSettings))
	}
	seen := map[string]bool{}
	for i, f := range fields {
		s := config.ScriptNetworkSettings[i]
		if f.Label == "" || seen[f.Label] || f.Min != s.Min || f.Max != s.Max {
			t.Errorf("%s: field %q, range %d-%d", s.Key, f.Label, f.Min, f.Max)
		}
		seen[f.Label] = true
	}
}

// What the sysop types must come back from config.json as the limit in force,
// and looking through the screen must not write the defaults.
func TestScriptNetworkRoundTrip(t *testing.T) {
	cfg := config.ServerConfig{}
	fields := sysFieldsScriptNetwork(&cfg)
	for i, f := range fields {
		if err := f.Set(f.Get()); err != nil {
			t.Errorf("%s: confirming the default: %v", f.Label, err)
		}
		if v := *config.ScriptNetworkSettings[i].Value(&cfg.ScriptNetwork); v != 0 {
			t.Errorf("%s: confirming the default wrote %d", f.Label, v)
		}
	}
	for label, val := range map[string]string{"Timeout Secs": "10", "HTTP Reply KB": "512", "WS Connections": "2", "WS Queue": "8"} {
		if err := findField(t, fields, label).Set(val); err != nil {
			t.Errorf("%s = %s: %v", label, val, err)
		}
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	back, err := config.ParseServerConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	want := config.ScriptNetworkConfig{TimeoutSeconds: 10, HTTPResponseKB: 512, WSConnections: 2, WSQueue: 8}
	if back.ScriptNetwork != want {
		t.Errorf("read back %+v, want %+v", back.ScriptNetwork, want)
	}
	if got := findField(t, sysFieldsScriptNetwork(&back), "WS Queue").Get(); got != "8" {
		t.Errorf("WS Queue shows %s", got)
	}
}

// A combination that can't be used is refused with the reason, and leaves the
// settings alone.
func TestScriptNetworkRefusesCombinations(t *testing.T) {
	cfg := config.ServerConfig{}
	fields := sysFieldsScriptNetwork(&cfg)
	set := func(label, val, want string) {
		t.Helper()
		before := cfg.ScriptNetwork
		err := findField(t, fields, label).Set(val)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s = %s: %v, want %q", label, val, err, want)
		}
		if want != "" && cfg.ScriptNetwork != before {
			t.Errorf("%s = %s was refused but changed %+v to %+v", label, val, before, cfg.ScriptNetwork)
		}
	}
	set("Timeout Secs", "90", "over maxTimeoutSeconds (60)")
	set("Max Timeout", "120", "")
	set("Timeout Secs", "90", "")
	set("Max Timeout", "60", "timeoutSeconds (90) is over")
	set("WS Connections", "64", "over 256 MB")
	set("WS Queue", "16", "")
	set("WS Connections", "64", "")
}

// The editor shows a refusal on one line of 70 columns and cuts off the rest,
// which would hide the reason.
func TestScriptNetworkRefusalsFitTheLine(t *testing.T) {
	var highest, over config.ScriptNetworkConfig
	for _, s := range config.ScriptNetworkSettings {
		*s.Value(&highest) = s.Max
		*s.Value(&over) = 99999 // the most a field takes
	}
	highest.MaxTimeoutSeconds--
	problems := append(highest.Problems(), over.Problems()...)
	if want := 2 + len(config.ScriptNetworkSettings); len(problems) != want {
		t.Fatalf("%d problems, want %d", len(problems), want)
	}
	for _, p := range problems {
		if line := "Invalid: " + p.Text; len(line) > 70 {
			t.Errorf("%d columns: %s", len(line), line)
		}
	}
}

// Bad values from a hand-edited file are shown as they are, and can be put
// right one at a time.
func TestScriptNetworkRepairsHandEdits(t *testing.T) {
	cfg := config.ServerConfig{ScriptNetwork: config.ScriptNetworkConfig{
		TimeoutSeconds: 999, WSConnections: 64, WSQueue: 1024, WSMessageKB: 16384}}
	fields := sysFieldsScriptNetwork(&cfg)
	if got := findField(t, fields, "Timeout Secs").Get(); got != "999" {
		t.Errorf("Timeout Secs shows %s, want the value to correct", got)
	}
	for _, step := range [][2]string{{"WS Message KB", "256"}, {"WS Queue", "32"}, {"WS Connections", "4"}, {"Timeout Secs", "20"}} {
		if err := findField(t, fields, step[0]).Set(step[1]); err != nil {
			t.Errorf("%s = %s: %v", step[0], step[1], err)
		}
	}
	if p := cfg.ScriptNetwork.Problems(); p != nil {
		t.Errorf("still wrong: %+v", p)
	}
}

// With a combination already over its limit, a step towards a fix is taken and
// one that makes it worse is refused.
func TestScriptNetworkRefusesWorse(t *testing.T) {
	cfg := config.ServerConfig{ScriptNetwork: config.ScriptNetworkConfig{
		TimeoutSeconds: 90, MaxTimeoutSeconds: 60, WSConnections: 32, WSQueue: 64, WSMessageKB: 256}}
	fields := sysFieldsScriptNetwork(&cfg)
	for _, step := range []struct{ label, val, want string }{
		{"Timeout Secs", "100", "timeoutSeconds (100) is over"},
		{"Max Timeout", "50", "over maxTimeoutSeconds (50)"},
		{"Timeout Secs", "80", ""},
		{"Max Timeout", "70", ""},
		{"Max Timeout", "80", ""},
		{"WS Connections", "33", "over 256 MB"},
		{"WS Message KB", "512", "over 256 MB"},
		{"WS Queue", "48", ""},
		{"WS Queue", "32", ""},
	} {
		before := cfg.ScriptNetwork
		err := findField(t, fields, step.label).Set(step.val)
		if step.want == "" && err != nil || step.want != "" && (err == nil || !strings.Contains(err.Error(), step.want)) {
			t.Errorf("%s = %s: %v, want %q", step.label, step.val, err, step.want)
		}
		if step.want != "" && cfg.ScriptNetwork != before {
			t.Errorf("%s = %s was refused but changed the settings", step.label, step.val)
		}
	}
	if p := cfg.ScriptNetwork.Problems(); p != nil {
		t.Errorf("still wrong: %+v", p)
	}
}

// A value that isn't a number shows the one in force, and confirming that
// corrects the file.
func TestScriptNetworkRepairsNonNumber(t *testing.T) {
	cfg, err := config.ParseServerConfig([]byte(`{"scriptNetwork":{"wsQueue":"30"}}`))
	if err != nil {
		t.Fatal(err)
	}
	f := findField(t, sysFieldsScriptNetwork(&cfg), "WS Queue")
	if got := f.Get(); got != "32" {
		t.Errorf("WS Queue shows %s, want the 32 in force", got)
	}
	if err := f.Set("32"); err != nil || cfg.ScriptNetwork.WSQueue != 32 || cfg.ScriptNetwork.Problems() != nil {
		t.Errorf("confirming it: %v, %+v", err, cfg.ScriptNetwork)
	}
}

// With a block that isn't an object, confirming the value a field shows
// corrects the file too.
func TestScriptNetworkRepairsBlock(t *testing.T) {
	cfg, err := config.ParseServerConfig([]byte(`{"scriptNetwork":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	f := findField(t, sysFieldsScriptNetwork(&cfg), "WS Queue")
	if err := f.Set(f.Get()); err != nil || cfg.ScriptNetwork.WSQueue != 32 || cfg.ScriptNetwork.Problems() != nil {
		t.Errorf("confirming it: %v, %+v", err, cfg.ScriptNetwork)
	}
}
