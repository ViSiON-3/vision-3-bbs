package configeditor

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/interbbs"
	"github.com/ViSiON-3/vision-3-bbs/internal/jam"
)

func oxRoster(raw []byte, local string) (breftn.Roster, error) {
	r := breftn.Roster{Name: "Iron Ox", Addresses: map[int]string{}}
	addr, err := jam.ParseAddress(local)
	if err != nil {
		return r, err
	}
	var rows []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "//") {
			rows = append(rows, line)
		}
	}
	seen := map[string]bool{}
	for len(rows) >= 7 {
		id, e := strconv.Atoi(rows[0])
		a, parse := jam.ParseAddress(rows[2])
		if e != nil || id < 1 || id > 100 || r.Addresses[id] != "" || parse != nil || seen[a.String()] {
			return r, errors.New("invalid or duplicate OXNODES.DAT board or address")
		}
		seen[a.String()] = true
		r.Addresses[id] = a.String()
		if a.String() == addr.String() {
			r.Local = id
		}
		rows = rows[7:]
	}
	if len(rows) != 0 || r.Local == 0 || r.Addresses[1] == "" || len(seen) < 2 {
		return r, errors.New("expected seven lines per colony including board 1 and your FTN address")
	}
	return r, nil
}

func (m Model) loadOx(raw []byte, address string) error {
	w := m.bre
	roster, err := oxRoster(raw, address)
	if err != nil {
		return err
	}
	if err = m.configureMailer(roster); err != nil {
		return err
	}
	if len(w.config.FTN.Links) != len(roster.Addresses)-1 {
		return errors.New("configure authenticated direct binkd links to every other colony")
	}
	w.config.IronOx = true
	w.oxNodes = raw
	w.rosterPath = w.input.Value()
	w.field("directory", "doors/ironox")
	return nil
}

func (w *breSetup) previewOx() error {
	dir := strings.TrimSpace(w.input.Value())
	if dir == "" {
		return errors.New("enter the Iron Ox home directory")
	}
	base := brePath(w.root, dir)
	game := filepath.Join(base, "drive", "OX")
	c := w.config
	c.OxEngine = w.engine
	if w.engine == "rust" {
		game = filepath.Join(base, "colony")
	}
	c.Game = game
	c.Spool = filepath.Join(base, "spool")
	nodes := w.oxNodes
	if c.FTN == nil {
		for i := 1; i <= len(c.Boards); i++ {
			if c.Boards[i] == "" {
				return errors.New("number colonies consecutively")
			}
			nodes = fmt.Appendf(nodes, "%d\r\nColony %d\r\n1:999/%d\r\nNONE\r\nTown\r\nCA\r\nUSA\r\n\r\n", i, i, i)
		}
	}
	var raw []byte
	if w.engine == "rust" {
		raw = fmt.Appendf(nil, "MaxNodes 0\nTimeout 300\nLeagueID %d\nLeagueNum %d\nInbound INBOUND\nOutbound OUTBOUND\nFidoMail MAIL\n", w.board(), c.League)
	} else {
		var err error
		raw, err = os.ReadFile(filepath.Join(game, "IRONOX.SAM"))
		if err != nil {
			return err
		}
		if !bytes.Contains(raw, []byte("MaxNodes       10")) {
			return errors.New("expected Iron Ox 3.10 IRONOX.SAM")
		}
		raw = bytes.Replace(raw, []byte("MaxNodes       10"), []byte("MaxNodes 0"), 1)
		raw = fmt.Appendf(raw, "\r\nLeagueNum %d\r\nLeagueID %d\r\nOutbound C:\\OX\\OUTBOUND\r\nInbound C:\\OX\\INBOUND\r\nFidoMail C:\\OX\\MAIL\r\n", c.League, w.board())
	}
	local, err := breJSON(filepath.Join(base, "ironox.json"), c)
	if err != nil {
		return err
	}
	w.files = []breFile{{filepath.Join(game, "IRONOX.CFG"), raw}, {filepath.Join(game, "OXNODES.DAT"), nodes}, local}
	if _, err = breMissing(w.files); err != nil {
		return err
	}
	w.step = "review"
	return nil
}

// Rebuild with nasm -f bin testdata/oxreset.asm. Queue SYSOP, confirm,
// select zero protection turns, quit options and advance the reset prompts.
const oxKeys = "ba0d01b81c25cd21ba8101cd272efe0e3401751f2ec606340105601e0e1f8b363501ad85c0740a8936350189c1b405cd161f61cf373701731f7915731f6f1870190d1c791565127915300b0d1c71102039203920392039203920392039203920392039203920392039203920392039203920392039203920392039203920390000"

func (w *breSetup) stageOx(game, bin string) ([]breFile, error) {
	if w.engine == "rust" {
		if e := os.MkdirAll(game, 0700); e != nil {
			return nil, e
		}
	}
	entries, err := os.ReadDir(game)
	if err != nil {
		return nil, err
	}
	for _, item := range entries {
		name := strings.ToUpper(item.Name())
		if item.Type()&os.ModeSymlink != 0 || strings.HasSuffix(name, ".DAT") && name != "OXNODES.DAT" || strings.HasPrefix(name, "OUTD8A.") || name == "LC.KEY" || name == "ONLINE.L0" || name == "MAINT.L0" || name == "USERS.IDX" {
			return nil, fmt.Errorf("fresh Iron Ox distribution required, found %s", name)
		}
	}
	files := w.files
	if w.engine == "rust" {
		assets, e := oxAssets(filepath.Dir(game), game)
		if e != nil {
			return nil, e
		}
		files = append(files, assets...)
	} else {
		for _, file := range []string{"IRONOX.EXE", "TEXT.OVR"} {
			if st, e := os.Stat(filepath.Join(game, file)); e != nil || !st.Mode().IsRegular() {
				return nil, fmt.Errorf("missing %s", file)
			}
		}
	}
	for _, dir := range []string{"INBOUND", "OUTBOUND", "MAIL"} {
		path := filepath.Join(game, dir)
		if err = os.MkdirAll(path, 0700); err != nil {
			return nil, err
		}
		if files, e := os.ReadDir(path); e != nil || len(files) != 0 {
			return nil, fmt.Errorf("expected empty %s", dir)
		}
	}
	if w.board() != 1 {
		return files, nil
	}
	stage, err := os.MkdirTemp("", "oxreset-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	dest := filepath.Join(stage, "drive", "OX")
	if err = os.CopyFS(dest, os.DirFS(game)); err != nil {
		return nil, err
	}
	for _, f := range files {
		if filepath.Dir(f.path) != game {
			continue
		}
		if err = os.WriteFile(filepath.Join(dest, filepath.Base(f.path)), f.data, 0600); err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	if w.engine == "rust" {
		cmd := exec.CommandContext(ctx, bin, "/RESET")
		cmd.Dir = dest
		cmd.Stdin = strings.NewReader("Sysop\rYEY0\rQ   ")
		if err = cmd.Run(); err != nil {
			return nil, fmt.Errorf("native Iron Ox reset: %w", err)
		}
	} else if err = resetOxDOS(ctx, stage, dest, bin, w.engine); err != nil {
		return nil, err
	}
	names := []string{"LC.KEY", "NVDATA.DAT", "DRONE.DAT", "MAP.DAT", "NEWS001.DAT", "NLDATA.DAT", "PSTAT.DAT", "VDATA.DAT"}
	if w.engine != "rust" {
		names = append(names, "USERS.IDX")
	}
	for id := range w.config.Boards {
		if id != 1 {
			names = append(names, fmt.Sprintf("OUTD8A.%02X", id))
		}
	}

	for _, name := range names {
		if w.engine == "dosemu2" {
			name = strings.ToLower(name)
		}
		data, e := os.ReadFile(filepath.Join(dest, name))
		if e != nil {
			return nil, e
		}
		files = append(files, breFile{filepath.Join(game, name), data})
	}
	return files, nil
}

func resetOxDOS(ctx context.Context, stage, dest, bin, engine string) error {
	encoded := oxKeys
	// DOSEMU2 needs input over a longer interval during world generation.
	// Rebuild with nasm -DDOSEMU -f bin testdata/oxreset.asm.
	if engine == "dosemu2" {
		encoded = "ba0d01b81c25cd21ba4102cd272efe0e3401751f2ec60634010a601e0e1f8b363501ad85c0740a8936350189c1b405cd161f61cf373701731f7915731f6f1870190d1c791565127915300b0d1c7110" + strings.Repeat("2039", 120) + "0000"
	}
	keys, err := hex.DecodeString(encoded)
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(stage, "drive", "INIT.COM"), keys, 0600); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(stage, "guest"), []byte("[dosbox]\nstartbanner=false\n[cpu]\ncycles=fixed 55000\n[mixer]\nnosound=true\n[sdl]\noutput=surface\n"), 0600); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	lock, state := "MAINT.L0", "USERS.IDX"
	var cmd interface{ Wait() error }
	if engine == "dosemu2" {
		lock, state = "maint.l0", "users.idx"
		cmd, err = interbbs.StartOxDosemu(ctx, stage, bin, "reset")
		if err != nil {
			return err
		}
	} else {
		dos := exec.CommandContext(ctx, bin, "-fastlaunch", "-conf", "guest", "-c", "mount c drive", "-c", "c:", "-c", "config -securemode", "-c", "cd ox", "-c", `c:\init`, "-c", "ironox reset", "-c", "exit")
		cmd = dos
		dos.Dir = stage
		dos.Env = append(os.Environ(), "SDL_VIDEODRIVER=dummy", "SDL_AUDIODRIVER=dummy")
		if err = dos.Start(); err != nil {
			return err
		}
	}
	// RESET releases MAINT before it creates the caller index. Wait for
	// both before stopping the interactive session in the staging tree.
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	ready := func() bool {
		_, e := os.Stat(filepath.Join(dest, lock))
		info, err := os.Stat(filepath.Join(dest, state))
		return err == nil && info.Size() > 0 && os.IsNotExist(e)
	}
	for {
		select {
		case err := <-done:
			if ctx.Err() != nil {
				return fmt.Errorf("cannot reset Iron Ox: %w", ctx.Err())
			}
			if err != nil {
				return fmt.Errorf("cannot reset Iron Ox: %w", err)
			}
			if !ready() {
				return errors.New("emulator exited before Iron Ox reset completed")
			}
			return nil
		case <-tick.C:
			if ready() {
				cancel()
				if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
					var exit *exec.ExitError
					if !errors.As(err, &exit) {
						return err
					}
				}
				return nil
			}
		}
	}
}

func oxAssets(base, game string) ([]breFile, error) {
	dir := filepath.Join(base, "data")
	entries, e := os.ReadDir(dir)
	if e != nil {
		return nil, e
	}
	var files []breFile
	title := false
	for _, entry := range entries {
		n := entry.Name()
		if !entry.Type().IsRegular() {
			continue
		}
		switch filepath.Ext(n) {
		case ".ASC", ".ANS", ".RIP", ".TXT", ".DOC", ".ICN", ".ZIP":
		default:
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			return nil, err
		}
		files = append(files, breFile{filepath.Join(game, n), data})
		title = title || n == "IRONOX.ANS"
	}
	if !title {
		return nil, errors.New("expected native Iron Ox data/IRONOX.ANS")
	}
	return files, nil
}
