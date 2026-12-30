package configeditor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/interbbs"
)

func (m Model) installPit() (err error) {
	if m.dirty {
		return errors.New("save pending configuration changes first")
	}
	w := m.bre
	base := filepath.Join(w.root, "doors", "pit")
	exe := filepath.Join(w.root, "v3interbbs")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if _, err = exec.LookPath(exe); err != nil {
		return err
	}
	var files map[string][]byte
	address := w.input.Value()
	switch w.step {
	case "pitHost":
		if _, err = exec.LookPath("dosbox-x"); err != nil {
			return err
		}
		for _, file := range []string{"PIT.EXE", "PITNODE.LST"} {
			if _, err = os.Stat(filepath.Join(base, "drive", "PIT4", file)); err != nil {
				return err
			}
		}
		files, err = interbbs.PitFiles(address, nil)
	case "pitNative":
		files, err = interbbs.NativePitFiles(base, address)
	case "pitJoin":
		invite, e := os.ReadFile(brePath(w.root, address))
		if e != nil {
			return e
		}
		files, err = interbbs.PitFiles("", invite)
	default:
		return errors.New("unknown Pit setup option")
	}
	if err != nil {
		return err
	}
	if w.step != "pitJoin" {
		// The invitation endpoint doubles as the host listener.
		listener, e := net.Listen("tcp", address)
		if e != nil {
			return fmt.Errorf("cannot listen on %s: %w", address, e)
		}
		if err = listener.Close(); err != nil {
			return err
		}
	}
	d := config.DoorConfig{Code: "PIT", Name: "The Pit", Type: "native", Commands: []string{exe, "pit", "play"}, WorkingDirectory: "doors/pit"}
	for _, cat := range m.configs.Server.DoorCategories {
		if cat.Code == "GAMES" {
			d.Category = "GAMES"
		}
	}
	var doors []json.RawMessage
	edit, err := changeBRE(filepath.Join(m.configPath, "doors.json"), &doors, func() error { return appendBRE(&doors, "code", d.Code, d) })
	if err != nil {
		return err
	}
	if !bytes.Equal(edit.before, m.configs.doorSnapshot) {
		return errors.New("doors changed on disk, reload before installing")
	}
	if err = os.MkdirAll(base, 0700); err != nil {
		return err
	}
	files["doors.before.json"] = edit.before
	var created []string
	defer func() {
		if err != nil {
			for _, p := range created {
				err = errors.Join(err, os.Remove(p))
			}
		}
	}()
	for name, data := range files {
		p := filepath.Join(base, name)
		if err = publishBRE(breFile{p, data}); err != nil {
			return err
		}
		created = append(created, p)
	}
	if err = edit.replace(edit.before, edit.after); err != nil {
		return err
	}
	if m.configs.Doors == nil {
		m.configs.Doors = make(map[string]config.DoorConfig)
	}
	d.ConfigOrder = len(doors) - 1
	m.configs.Doors[d.Code] = d
	m.configs.doorSnapshot = edit.after
	return nil
}
