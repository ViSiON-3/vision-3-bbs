package configeditor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/configmerge"
	"github.com/ViSiON-3/vision-3-bbs/internal/menuset"
)

type breEdit struct {
	path          string
	before, after []byte
}

func changeBRE(path string, v any, change func() error) (breEdit, error) {
	var edit breEdit
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return edit, fmt.Errorf("expected regular file %s", path)
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return edit, err
	}
	if err = json.Unmarshal(old, v); err != nil {
		return edit, err
	}
	if err = change(); err != nil {
		return edit, err
	}
	out, err := json.MarshalIndent(v, "", "  ")
	return breEdit{path, old, append(out, '\n')}, err
}

func appendBRE(rows *[]json.RawMessage, key, value string, record any) error {
	for _, row := range *rows {
		var obj map[string]any
		if err := json.Unmarshal(row, &obj); err != nil {
			return err
		}
		for k, v := range obj {
			if !strings.EqualFold(k, key) {
				continue
			}
			values := []string{fmt.Sprint(v)}
			if key == "KEYS" {
				values = strings.Fields(values[0])
			}
			for _, token := range values {
				if strings.EqualFold(token, value) {
					return fmt.Errorf("%s %s already used", key, value)
				}
			}
		}
	}
	b, err := json.Marshal(record)
	if err == nil {
		*rows = append(*rows, b)
	}
	return err
}

func breRegistration(root, configs string, d config.DoorConfig, event config.EventConfig) ([]breEdit, error) {
	var doors, keys []json.RawMessage
	var events, prompt map[string]json.RawMessage
	menu := filepath.Join(root, "menus", "v3")
	a, err := changeBRE(filepath.Join(configs, "doors.json"), &doors, func() error { return appendBRE(&doors, "code", d.Code, d) })
	if err != nil {
		return nil, err
	}
	b, err := changeBRE(filepath.Join(configs, "events.json"), &events, func() error {
		var rows []json.RawMessage
		if e := json.Unmarshal(events["events"], &rows); e != nil {
			return e
		}
		if e := appendBRE(&rows, "id", event.ID, event); e != nil {
			return e
		}
		raw, e := json.Marshal(rows)
		events["events"] = raw
		return e
	})
	if err != nil {
		return nil, err
	}
	// The generated picker reads doors.json and needs no static shortcut.
	set := menuset.FromPath(menu)
	mainPath, layer, found, e := set.Locate("cfg", "MAIN.CFG")
	if e != nil {
		return nil, e
	}
	if found {
		data, e := os.ReadFile(mainPath)
		if e != nil {
			return nil, e
		}
		var rows []struct{ KEYS, CMD string }
		if e = json.Unmarshal(data, &rows); e != nil {
			return nil, e
		}
		for _, row := range rows {
			cmd := set.EffectiveCommand(layer, "MAIN", strings.ToUpper(strings.TrimSpace(row.KEYS)), strings.ToUpper(strings.TrimSpace(row.CMD)))
			if cmd == "RUN:DOORMENU" {
				return []breEdit{a, b}, nil
			}
		}
	}
	for _, file := range []string{"cfg/DOORSM.CFG", "mnu/DOORSM.MNU", "ansi/DOORSM.ANS", "bar/DOORSM.BAR"} {
		path := filepath.Join(root, "menus.d", "v3", file)
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			return nil, fmt.Errorf("check menu override %s before installing door", path)
		}
	}
	key, title := "B", "Barren Realms Elite"
	if strings.HasPrefix(d.Code, "GWAR") {
		key, title = "G", d.Name
	}
	if strings.HasPrefix(d.Code, "FE") {
		key, title = "F", d.Name
	}
	if strings.HasPrefix(d.Code, "OX") {
		key, title = "O", d.Name
	}
	if strings.HasPrefix(d.Code, "LORD") {
		key, title = "L", d.Name
	}
	c, err := changeBRE(filepath.Join(menu, "cfg", "DOORSM.CFG"), &keys, func() error {
		return appendBRE(&keys, "KEYS", key, map[string]any{"KEYS": key, "CMD": "DOOR:" + d.Code, "ACS": "*", "HIDDEN": false, "NODE_ACTIVITY": d.Name})
	})
	if err != nil {
		return nil, err
	}
	f, err := changeBRE(filepath.Join(menu, "mnu", "DOORSM.MNU"), &prompt, func() error {
		var s string
		if e := json.Unmarshal(prompt["PROMPT1"], &s); e != nil {
			return e
		}
		raw, e := json.Marshal("|15[" + key + "] |11" + title + "  " + s)
		prompt["PROMPT1"] = raw
		return e
	})
	return []breEdit{a, b, c, f}, err
}

func (e breEdit) replace(old, next []byte) error {
	f, err := os.CreateTemp(filepath.Dir(e.path), ".bre-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(next)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	lock, err := configmerge.Lock(e.path)
	if err != nil {
		return err
	}
	defer lock.Release()
	current, err := os.ReadFile(e.path)
	if err != nil || !bytes.Equal(old, current) {
		return fmt.Errorf("file changed: %s", e.path)
	}
	info, err := os.Stat(e.path)
	if err != nil {
		return err
	}
	if err = os.Chmod(f.Name(), info.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(f.Name(), e.path)
}

// Run RESET only against a private copy of the distribution. Never mount the
// installed game, even when an earlier setup appears incomplete.
func (w *breSetup) stageBRE(base, game, exe string) (string, error) {
	stage, err := os.MkdirTemp(base, ".bre-init-")
	if err != nil {
		return "", err
	}
	dest := filepath.Join(stage, "drive", filepath.Base(game))
	for _, dir := range []string{"IN", "NET", "OUTBOUND"} {
		if err = os.MkdirAll(filepath.Join(dest, dir), 0700); err != nil {
			return stage, err
		}
	}
	for _, name := range []string{"board.json", "dosbox.path", w.config.DOSName() + ".EXE", w.config.DOSName() + ".OVR", "BBS.CFG", w.config.RosterName(), "GAME"} {
		src, to := game, dest
		if name == "board.json" || name == "dosbox.path" {
			src, to = base, stage
		}
		from := filepath.Join(src, name)
		if name == "GAME" {
			err = os.CopyFS(filepath.Join(to, name), os.DirFS(from))
		} else {
			var b []byte
			b, err = os.ReadFile(from)
			if err == nil {
				err = os.WriteFile(filepath.Join(to, name), b, 0600)
			}
		}
		if err != nil {
			return stage, err
		}
	}
	route := filepath.Join(game, "ROUTE.CFG")
	if data, e := os.ReadFile(route); e == nil {
		if err = os.WriteFile(filepath.Join(dest, "ROUTE.CFG"), data, 0600); err != nil {
			return stage, err
		}
	} else if !os.IsNotExist(e) {
		return stage, e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	args := []string{"initialize"}
	if filepath.Base(exe) == "v3interbbs" {
		args = []string{strings.ToLower(w.config.DOSName()), "initialize"}
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = stage
	if data, e := cmd.CombinedOutput(); e != nil {
		return stage, fmt.Errorf("game initialization failed: %s %w", strings.TrimSpace(string(data)), e)
	}
	return stage, nil
}

func (m *Model) installBRE() (err error) {
	w := m.bre
	if m.dirty {
		return errors.New("save pending configuration changes first")
	}
	if runtime.GOOS == "windows" {
		return errors.New("automatic installation requires Unix")
	}
	base := filepath.Dir(w.files[len(w.files)-1].path)
	game := filepath.Dir(w.files[0].path)
	exe := filepath.Join(w.root, "v3interbbs")
	shared := true
	if _, e := os.Stat(exe); os.IsNotExist(e) && !w.fe && !w.lord && !w.ox && !w.gw {
		exe = filepath.Join(w.root, "v3bre")
		shared = false
	}
	if _, e := exec.LookPath(exe); e != nil {
		return e
	}
	emulator, err := exec.LookPath("dosbox")
	if w.ox || w.gw {
		emulator, err = exec.LookPath("dosbox-x")
	}
	if w.engine == "rust" {
		emulator, err = exec.LookPath(filepath.Join(base, "ironox"))
	} else if w.engine == "dosemu2" {
		if runtime.GOOS != "linux" {
			return errors.New("select DOSEMU2 on Linux only")
		}
		emulator = m.configs.Server.DosemuPath
		if emulator == "" {
			emulator = "/usr/libexec/dosemu2/dosemu2.bin"
		}
		if !filepath.IsAbs(emulator) {
			return errors.New("use an absolute DOSEMU2 binary path")
		}
		emulator, err = exec.LookPath(emulator)
	} else if w.lord || w.ox || w.gw {
		if raw, e := os.ReadFile(filepath.Join(base, "dosbox.path")); e == nil {
			bin := strings.TrimSpace(string(raw))
			if !filepath.IsAbs(bin) {
				return errors.New("dosbox.path requires an absolute path")
			}
			_, err = exec.LookPath(bin)
			emulator = string(raw)
		} else if !os.IsNotExist(e) {
			return e
		}
	}
	if err != nil {
		return err
	}
	if !filepath.IsAbs(emulator) {
		emulator, err = filepath.Abs(emulator)
		if err != nil {
			return err
		}
	}
	rel, err := filepath.Rel(w.root, base)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return errors.New("use a directory below the BBS root")
	}
	door := config.DoorConfig{Code: "BRE" + filepath.Base(game), Name: "Barren Realms Elite", Type: "native", Commands: []string{exe, "play"}, WorkingDirectory: rel, SingleInstance: true}
	for _, category := range m.configs.Server.DoorCategories {
		if category.Code == "GAMES" {
			door.Category = "GAMES"
			break
		}
	}
	event := config.EventConfig{ID: "bre_exchange", Name: "BRE exchange and daily maintenance", Command: exe, Args: []string{"cycle"}, WorkingDirectory: base, Enabled: true, Schedule: "* * * * *", TimeoutSeconds: 55}
	lockName := "cycle.lock"
	if w.gw {
		door.SingleInstance = false
		lockName = "globalwar.lock"
		door.Code, door.Name = fmt.Sprintf("GWAR%d", w.board()), "Global War"
		event.ID, event.Name = "globalwar_exchange", "Global War exchange"
		door.Commands = []string{exe, "globalwar", "play"}
		event.Args = []string{"globalwar", "cycle"}
	} else if w.lord {
		lockName = "lord.lock"
		door.Code, door.Name = fmt.Sprintf("LORD%d", w.board()), "Legend of the Red Dragon"
		event.ID, event.Name = "interlord_exchange", "Inter-LORD exchange and daily maintenance"
		event.Schedule, event.TimeoutSeconds = "*/5 * * * *", 240
		door.Commands = []string{exe, "interlord", "play"}
		event.Args = []string{"interlord", "cycle"}
	} else if w.ox {
		// The installation lock covers both play and maintenance. Door codes
		// alone can collide across independent leagues on the same host.
		door.SingleInstance = false
		lockName = "ironox.lock"
		if w.engine == "dosemu2" {
			event.TimeoutSeconds = 230
		}
		door.Code, door.Name = fmt.Sprintf("OX%d", w.board()), "Iron Ox"
		event.ID, event.Name = "ironox_exchange", "Iron Ox exchange and daily maintenance"
		door.Commands = []string{exe, "ironox", "play"}
		event.Args = []string{"ironox", "cycle"}
	} else if w.fe {
		door.SingleInstance = false
		door.Code, door.Name = fmt.Sprintf("FE%d", w.board()), "Falcon's Eye"
		event.ID, event.Name = "fe_exchange", "Falcon's Eye exchange and daily maintenance"
		door.Commands = []string{exe, "fe", "play"}
		event.Args = []string{"fe", "cycle"}
		event.TimeoutSeconds = 90
	} else if shared {
		door.Commands = []string{exe, "bre", "play"}
		event.Args = []string{"bre", "cycle"}
	}
	edits, err := breRegistration(w.root, m.configPath, door, event)
	if err != nil {
		return err
	}
	if !bytes.Equal(edits[0].before, m.configs.doorSnapshot) || !bytes.Equal(edits[1].before, m.configs.eventSnapshot) {
		return errors.New("doors or events changed on disk, reload before installing")
	}
	var existing []json.RawMessage
	if err = json.Unmarshal(edits[0].before, &existing); err != nil {
		return err
	}
	door.ConfigOrder = len(existing)
	lock := filepath.Join(base, lockName)
	if err = os.Mkdir(lock, 0700); err != nil {
		return err
	}
	defer func() { _ = os.Remove(lock) }()
	var names []string
	if !w.lord && !w.ox && !w.gw {
		names = []string{"BRREG.DAT", "COORD.KEY", "BACKUP", "BULLETIN", "DATA"}
		if w.fe {
			names[0] = "FEREG.DAT"
		}
		for _, name := range names {
			if _, e := os.Lstat(filepath.Join(game, name)); !os.IsNotExist(e) {
				return fmt.Errorf("requires fresh game distribution: %s", name)
			}
		}
		for _, dir := range []string{"IN", "NET", "OUTBOUND"} {
			entries, e := os.ReadDir(filepath.Join(game, dir))
			if len(entries) > 0 || e != nil && !os.IsNotExist(e) {
				return fmt.Errorf("expected empty %s", dir)
			}
		}
	}
	files := w.files
	if w.ox {
		files, err = w.stageOx(game, strings.TrimSpace(emulator))
		if err != nil {
			return err
		}
	} else if w.gw {
		if err = os.Mkdir(game, 0700); err != nil {
			return err
		}
		defer func() {
			if err != nil {
				_ = os.Remove(game)
			}
		}()
	} else if err = saveBRE(files); err != nil {
		return err
	}
	if w.engine != "rust" {
		pathName := "dosbox.path"
		if w.engine == "dosemu2" {
			pathName = "dosemu.path"
		}
		path := breFile{filepath.Join(base, pathName), []byte(emulator)}
		if w.ox || w.gw {
			files = append(files, path)
		} else if err = saveBRE([]breFile{path}); err != nil {
			return err
		}
	}
	if w.ox || w.gw {
		var published []breFile
		defer func() {
			if err == nil {
				return
			}
			for i := len(published) - 1; i >= 0; i-- {
				f := published[i]
				// Preserve files edited since publication.
				missing, e := breMissing([]breFile{f})
				if e == nil && len(missing) == 0 {
					e = os.Remove(f.path)
				}
				err = errors.Join(err, e)
			}
		}()
		pending, e := breMissing(files)
		if e != nil {
			return e
		}
		for _, f := range pending {
			if err = publishBRE(f); err != nil {
				return err
			}
			published = append(published, f)
		}
	}
	var dest string
	if !w.lord && !w.ox && !w.gw {
		stage, err := w.stageBRE(base, game, exe)
		if stage != "" {
			defer func() { _ = os.RemoveAll(stage) }()
		}
		if err != nil {
			return err
		}
		dest = filepath.Join(stage, "drive", filepath.Base(game))
	}
	backup, err := os.MkdirTemp(base, "before-install-")
	if err != nil {
		return err
	}
	for _, e := range edits {
		if err = os.WriteFile(filepath.Join(backup, filepath.Base(e.path)), e.before, 0600); err != nil {
			return err
		}
	}
	var moved []string
	var applied []breEdit
	defer func() {
		if err == nil {
			return
		}
		for i := len(applied) - 1; i >= 0; i-- {
			e := applied[i]
			err = errors.Join(err, e.replace(e.after, e.before))
		}
		for _, name := range moved {
			err = errors.Join(err, os.Rename(filepath.Join(game, name), filepath.Join(dest, name)))
		}
	}()
	for _, name := range names {
		from := filepath.Join(dest, name)
		if name == "COORD.KEY" && filepath.Base(game) != "1" {
			continue
		}
		to := filepath.Join(game, name)
		if _, e := os.Lstat(to); !os.IsNotExist(e) {
			return fmt.Errorf("existing %s", name)
		}
		if err = os.Rename(from, to); err != nil {
			return err
		}
		moved = append(moved, name)
	}
	for _, e := range edits {
		if err = e.replace(e.before, e.after); err != nil {
			return err
		}
		applied = append(applied, e)
	}
	if m.configs.Doors == nil {
		m.configs.Doors = make(map[string]config.DoorConfig)
	}
	m.configs.doorSnapshot = edits[0].after
	m.configs.eventSnapshot = edits[1].after
	m.configs.Doors[door.Code] = door
	m.configs.Events.Events = append(m.configs.Events.Events, event)
	return nil
}
