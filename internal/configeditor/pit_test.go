package configeditor

import (
	"errors"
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
		if m.installPit() == nil {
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
