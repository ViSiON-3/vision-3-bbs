package configeditor

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPitWizardRegistersHostAndJoinWithoutReplacingDoorsOrInvites(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix executable fixtures")
	}
	board := func(host bool) (Model, string) {
		root := t.TempDir()
		for _, name := range []string{"configs/doors.json", "v3interbbs", "dosbox-x", "doors/pit/drive/PIT4/PIT.EXE", "doors/pit/drive/PIT4/PITNODE.LST"} {
			if !host && name != "configs/doors.json" && name != "v3interbbs" {
				continue
			}
			p := filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
				t.Fatal(err)
			}
			data := "[]"
			if name == "configs/doors.json" {
				data = `[{"code":"ZZZ","name":"Existing","type":"native","commands":["game"]}]`
			}
			if err := os.WriteFile(p, []byte(data), 0700); err != nil {
				t.Fatal(err)
			}
		}
		m, err := New(filepath.Join(root, "configs"))
		if err != nil {
			t.Fatal(err)
		}
		m.dirty = false
		return press(t, m, "7", "3", "p"), root
	}
	host, root := board(true)
	t.Setenv("PATH", root)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	host = press(t, host, "h")
	host.bre.input.SetValue(listener.Addr().String())
	host = press(t, host, "enter")
	if host.bre.problem == "" || host.bre.step != "pitHost" {
		t.Fatal("registered an occupied address")
	}
	if _, err = os.Stat(filepath.Join(root, "doors", "pit", "host.json")); !os.IsNotExist(err) {
		t.Fatal("credentials published before bind check")
	}
	if err = listener.Close(); err != nil {
		t.Fatal(err)
	}
	host = press(t, host, "enter")
	wantScreen(t, host, "The Pit registered", "invite2.json")
	for _, file := range []string{"invite2.json", "invite3.json"} {
		m, dir := board(false)
		path := filepath.Join(root, "doors", "pit", file)
		m = press(t, m, "j", path, "enter")
		wantScreen(t, m, "The Pit registered")
		door := m.configs.Doors["PIT"]
		if door.ConfigOrder != 1 || door.SingleInstance || len(door.Commands) != 3 || door.Commands[1] != "pit" || door.Commands[2] != "play" {
			t.Fatalf("bad registration %+v", door)
		}
		p := filepath.Join(dir, "doors", "pit", "play.json")
		info, err := os.Stat(p)
		if err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatal("missing private credential", err)
		}
		m.bre.field("pitJoin", path)
		if m.installShared() == nil {
			t.Fatal("duplicate installation allowed")
		}
	}
}

func TestPublishBRERollsBackOnlyNewLinkWhenDirectorySyncFails(t *testing.T) {
	file := breFile{filepath.Join(t.TempDir(), "play.json"), []byte("original")}
	failure := errors.New("directory sync failed")
	if err := publishBRESynced(file, func(string) error { return failure }); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if err := publishBRE(file); err != nil {
		t.Fatal("cannot retry publication", err)
	}
	file.data = []byte("replacement")
	if err := publishBRE(file); err == nil {
		t.Fatal("overwrote existing file")
	}
	if b, err := os.ReadFile(file.path); err != nil || string(b) != "original" {
		t.Fatal(string(b), err)
	}
}

func TestNativePitWizardRequiresThreeActiveDoorSysNodes(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("native PIT host")
	}
	m, dir := newDiskModel(t)
	m.splashActive = false
	root := filepath.Dir(dir)
	game := filepath.Join(root, "doors", "pit", "native")
	if err := os.MkdirAll(filepath.Join(game, "CONFIG"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path string, b []byte) {
		t.Helper()
		if err := os.WriteFile(path, b, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "v3interbbs"), []byte("fixture"))
	write(filepath.Join(game, "pit"), []byte("fixture"))
	write(filepath.Join(dir, "doors.json"), []byte("[]"))
	m.configs.doorSnapshot = []byte("[]")
	m = press(t, m, "7", "3", "p", "n")
	wantScreen(t, m, "CONTROL", "nodes 1-3")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	m.bre.input.SetValue(ln.Addr().String())
	if err = ln.Close(); err != nil {
		t.Fatal(err)
	}
	nodes := make([]byte, 7025)
	copy(nodes, "PITNOD\x90\x01\x00\x03")
	cfg := make([]byte, 341)
	copy(cfg, "PITCFG\x9f\x01")
	test := func(want string) {
		t.Helper()
		write(filepath.Join(game, "PITNODE.LST"), nodes)
		write(filepath.Join(game, "CONFIG", "DEFAULT.CFG"), cfg)
		m = press(t, m, "enter")
		wantScreen(t, m, want)
	}
	test("enable multiline")
	nodes[8] = 1
	for i := 1; i <= 3; i++ {
		if i == 3 {
			test("node 3")
		}
		copy(nodes[11+i*14:], "\x01DEFAULT.CFG")
	}
	cfg[0x56] = 9
	test("DOOR.SYS in CONTROL")
	cfg[0x56] = 0
	copy(cfg[0x59:], "%N")
	test("drop path to %P")
	copy(cfg[0x59:], "%P")
	test("The Pit registered")
	raw, err := os.ReadFile(filepath.Join(root, "doors", "pit", "host.json"))
	var host struct{ Native bool }
	if err != nil || json.Unmarshal(raw, &host) != nil || !host.Native {
		t.Fatal("missing native host selection", err)
	}
}

func TestSREWizardRequiresResetAndGuestsNeedOnlyInvite(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix executable fixtures")
	}
	for _, key := range []string{"n", "h"} {
		var invite string
		for i := 1; i <= 3; i++ {
			root := t.TempDir()
			write := func(name string) {
				t.Helper()
				path := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("[]"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			write("configs/doors.json")
			write("v3interbbs")
			m, err := New(filepath.Join(root, "configs"))
			if err != nil {
				t.Fatal(err)
			}
			m.dirty = false
			m = press(t, m, "7", "3", "s")
			wantScreen(t, m, "Solar Realms Elite", "daily maintenance")
			if i == 1 {
				t.Setenv("PATH", root)
				write("dosbox-x")
				write("doors/sre/sre-native")
				write("doors/sre/game/SRE.EXE")
				l, e := net.Listen("tcp", "127.0.0.1:0")
				if e != nil {
					t.Fatal(e)
				}
				m = press(t, m, key)
				m.bre.input.SetValue(l.Addr().String())
				_ = l.Close()
				m = press(t, m, "enter")
				if m.bre.problem == "" {
					t.Fatal("installed without a reset")
				}
				for _, f := range []string{"SYSTEM", "GALAXY", "EMPIRE"} {
					write("doors/sre/game/DATA/" + f + ".II")
				}
				invite = filepath.Join(root, "doors/sre")
			} else {
				m = press(t, m, "j")
				m.bre.input.SetValue(filepath.Join(invite, fmt.Sprintf("invite%d.json", i)))
			}
			m = press(t, m, "enter")
			wantScreen(t, m, "Solar Realms Elite registered")
			d := m.configs.Doors["SRE"]
			if d.WorkingDirectory != "doors/sre" || len(d.Commands) != 3 || d.Commands[1] != "sre" || d.Commands[2] != "play" {
				t.Fatalf("wrong SRE door: %+v", d)
			}
		}
	}
}
