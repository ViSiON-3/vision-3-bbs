package configeditor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

func TestBRERegistrationPreservesCustomFieldsAndRejectsCollisions(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("doors.json", `[{"code":"OTHER","custom":7}]`)
	write("events.json", `{"events":[],"other":42}`)
	write("menus/v3/cfg/DOORSM.CFG", "[]")
	write("menus/v3/mnu/DOORSM.MNU", `{"PROMPT1":"original"}`)
	register := func() ([]breEdit, error) {
		return breRegistration(root, root, config.DoorConfig{Code: "BRE2"}, config.EventConfig{ID: "bre_exchange"})
	}
	edits, err := register()
	if err != nil {
		t.Fatal(err)
	}
	var doors []map[string]any
	if json.Unmarshal(edits[0].after, &doors) != nil || len(doors) != 2 || doors[0]["custom"] != float64(7) || doors[1]["code"] != "BRE2" {
		t.Fatal("lost custom door data")
	}
	for _, e := range edits[:3] {
		if err = e.replace(e.before, e.after); err != nil {
			t.Fatal(err)
		}
		if _, err = register(); err == nil {
			t.Fatalf("accepted collision in %s", e.path)
		}
		if err = e.replace(e.after, e.before); err != nil {
			t.Fatal(err)
		}
	}
	write("menus/v3/cfg/DOORSM.CFG", `[{"KEYS":"X b Y"}]`)
	if _, err = register(); err == nil {
		t.Fatal("accepted occupied B alias")
	}
	write("menus/v3/cfg/DOORSM.CFG", "[]")
	for _, name := range []string{"menus.d/v3/cfg/DOORSM.CFG", "menus.d/v3/mnu/DOORSM.MNU"} {
		write(name, "[]")
		if _, err = register(); err == nil {
			t.Fatalf("ignored %s", name)
		}
		if err = os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	write("doors.json", "[]")
	if edits[0].replace(edits[0].before, edits[0].after) == nil {
		t.Fatal("overwrote concurrent edit")
	}
}

func TestBREAutoInstallStagesResetAndRecoversFromEmulatorFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix DOSBox launcher")
	}
	root := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	const original = `[{"code":"OTHER","name":"Other","type":"native","commands":["other"]}]`
	write("configs/doors.json", original)
	write("configs/events.json", `{"events":[]}`)
	write("menus/v3/cfg/DOORSM.CFG", "[]")
	write("menus/v3/mnu/DOORSM.MNU", `{"PROMPT1":"original"}`)
	write("dosbox", "#!/bin/sh\nexit 1\n")
	write("v3bre", "#!/bin/sh\nexit 1\n")
	t.Setenv("PATH", root+":"+os.Getenv("PATH"))
	for _, file := range []string{"BRE.EXE", "BRE.OVR", "GAME/BRE.TXT"} {
		write("doors/bre/drive/2/"+file, "distribution")
	}
	base := filepath.Join(root, "doors/bre")
	game := filepath.Join(base, "drive/2")
	m, e := New(filepath.Join(root, "configs"))
	if e != nil {
		t.Fatal(e)
	}
	stale := *m.configs
	m.dirty = false
	m.bre = &breSetup{root: root, files: []breFile{
		{filepath.Join(game, "BBS.CFG"), []byte("local")},
		{filepath.Join(game, "BRNODES.DAT"), []byte("roster")},
		{filepath.Join(base, "board.json"), []byte("{}")},
	}}
	if err := m.installBRE(); err == nil {
		t.Fatal("accepted failed initialization")
	}
	if b, err := os.ReadFile(filepath.Join(root, "configs/doors.json")); err != nil || string(b) != original {
		t.Fatal("door registered on failure")
	}
	write("v3bre", `#!/bin/sh
set -eu
test "$1" = initialize
case "$PWD" in */.bre-init-*) ;; *) exit 1 ;; esac
cd drive/2
test -f GAME/BRE.TXT
mkdir BACKUP BULLETIN DATA
echo fresh > DATA/GAME.DAT
touch BRREG.DAT
`)
	if err := m.installBRE(); err != nil {
		t.Fatal(err)
	}
	if m.configs.Doors["BRE2"].ConfigOrder != 1 {
		t.Fatal("BRE should follow OTHER")
	}
	if err := saveDoorSnapshot(m.configPath, stale.Doors, &stale.doorSnapshot); err == nil {
		t.Fatal("stale door save allowed")
	}
	if err := saveRegistration(filepath.Join(m.configPath, "events.json"), stale.Events, &stale.eventSnapshot); err == nil {
		t.Fatal("stale event save allowed")
	}
	if err := saveDoorSnapshot(m.configPath, m.configs.Doors, &m.configs.doorSnapshot); err != nil {
		t.Fatal(err)
	}
	if err := saveRegistration(filepath.Join(m.configPath, "events.json"), m.configs.Events, &m.configs.eventSnapshot); err != nil {
		t.Fatal(err)
	}
	if m.configs.Doors["BRE2"].Commands[1] != "play" || len(m.configs.Events.Events) == 0 {
		t.Fatal("missing live editor registration")
	}
	if b, err := os.ReadFile(filepath.Join(game, "DATA/GAME.DAT")); err != nil || string(b) != "fresh\n" {
		t.Fatal("missing generated data")
	}
	if matches, _ := filepath.Glob(filepath.Join(base, ".bre-init-*")); len(matches) > 0 {
		t.Fatal("left staging tree")
	}
}

func TestBREGeneratedPickerDoesNotEditLegacyShortcut(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "menus/v3/cfg"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"menus/v3/cfg/MAIN.CFG": `[{"KEYS":"D","CMD":"RUN:DOORMENU"}]`, "doors.json": "[]", "events.json": `{"events":[]}`} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	edits, err := breRegistration(root, root, config.DoorConfig{Code: "BRE1"}, config.EventConfig{ID: "bre_exchange"})
	if err != nil || len(edits) != 2 {
		t.Fatalf("expected only door and event, got %d changes and %v", len(edits), err)
	}

	override := filepath.Join(root, "menus.d/v3/ansi/DOORSM.ANS")
	if err := os.MkdirAll(filepath.Dir(override), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(override, []byte("custom"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := breRegistration(root, root, config.DoorConfig{Code: "BRE1"}, config.EventConfig{ID: "bre_exchange"}); err == nil {
		t.Fatal("ignored effective DOORSM override")
	}
}
