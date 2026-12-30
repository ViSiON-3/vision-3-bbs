//go:build !windows

package interbbs

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A caller can disconnect while the emulator is still connecting to the
// serial bridge. Only the launcher owns cycle.lock.
func TestHangupReleasesLauncherLockAndPreservesGameFlag(t *testing.T) {
	if os.Getenv("V3_TEST_HANGUP_CHILD") == "1" {
		if dispatch("play") == nil {
			t.Fatal("expected interrupted door")
		}
		return
	}
	t.Chdir(t.TempDir())
	base, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "drive", "1")
	if err = os.MkdirAll(filepath.Join(dir, "DATA"), 0700); err != nil {
		t.Fatal(err)
	}
	cfg := config{Game: dir}
	cfg.Boards = map[int]string{1: "local"}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for file, body := range map[string]string{
		"board.json": string(data), "drive/1/DATA/GAME.DAT": "fixture",
		"dosbox.path": filepath.Join(base, "emulator"),
		"emulator":    "#!/bin/sh\necho busy > drive/1/INUSE.FLG\nkill -HUP $PPID\nexec sleep 1\n",
	} {
		if err = os.WriteFile(file, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestHangupReleasesLauncherLockAndPreservesGameFlag$")
	cmd.Env = append(os.Environ(), "V3_TEST_HANGUP_CHILD=1", "BBS_USERID=1", "BBS_TIMELEFT=10")
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("hangup: %v %s", e, out)
	}
	if _, e := os.Stat("cycle.lock"); !os.IsNotExist(e) {
		t.Fatal("left launcher locked")
	}
	if _, e := os.Stat(filepath.Join(dir, "INUSE.FLG")); e != nil {
		t.Fatal("removed game flag", e)
	}
}
