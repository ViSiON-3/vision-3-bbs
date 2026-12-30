package config

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestScriptDataFolder: blank is the shared folder, a usable name is folded to
// lower case so two spellings can't be two folders on one system and one on
// another, and anything that could leave the parent directory is refused.
func TestScriptDataFolder(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "  ": "", "voting": "voting", " Voting ": "voting", "poll_2-b": "poll_2-b",
		strings.Repeat("a", 32): strings.Repeat("a", 32),
	} {
		got, err := DoorConfig{DataFolder: in}.ScriptDataFolder()
		if err != nil || got != want {
			t.Errorf("ScriptDataFolder(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{
		"..", ".", "../data", "a/b", `a\b`, "/etc", "C:", "a b", "a.b", "-a", "_a", "é",
		"con", "NUL", "com1", "LPT9", strings.Repeat("a", 33),
	} {
		if got, err := (DoorConfig{DataFolder: in}).ScriptDataFolder(); err == nil {
			t.Errorf("ScriptDataFolder(%q) = %q, want an error", in, got)
		}
	}
}

// TestDataFolderJSON checks the doors.json key, and that a door without one
// saves without it.
func TestDataFolderJSON(t *testing.T) {
	var d DoorConfig
	if err := json.Unmarshal([]byte(`{"code":"VOTE","data_folder":"vote"}`), &d); err != nil {
		t.Fatal(err)
	}
	if d.DataFolder != "vote" {
		t.Errorf("DataFolder = %q, want vote", d.DataFolder)
	}
	out, err := json.Marshal(DoorConfig{Code: "VOTE"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "data_folder") {
		t.Errorf("unset data folder was saved: %s", out)
	}
}
