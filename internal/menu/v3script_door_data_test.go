//go:build !windows

package menu

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A script door keeps its data in the folder its record names.
func TestV3ScriptDoorDataFolder(t *testing.T) {
	var scripts string
	_, err := runScriptDoor(t, `v3.data.set("k", 1);`, func(ctx *DoorCtx, _ *scriptDoorSession) {
		scripts = filepath.Dir(ctx.Config.WorkingDirectory)
		ctx.Config.DataFolder = "Vote"
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(scripts, "door-data", "vote", "door.json")); err != nil {
		t.Error(err)
	}
}

// A data folder that can't be used stops the door, rather than letting it
// write among the shared data.
func TestV3ScriptDoorBadDataFolder(t *testing.T) {
	s, err := runScriptDoor(t, `v3.console.write("RAN");`, func(ctx *DoorCtx, _ *scriptDoorSession) {
		ctx.Config.DataFolder = "../data"
	})
	if err == nil || !strings.Contains(err.Error(), "data folder") {
		t.Errorf("err = %v, want one about the data folder", err)
	}
	s.checkReleased(t)
}
