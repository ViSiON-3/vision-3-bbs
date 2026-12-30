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
	raw, err := os.ReadFile(filepath.Join(game, "IRONOX.SAM"))
	if err != nil {
		return err
	}
	if !bytes.Contains(raw, []byte("MaxNodes       10")) {
		return errors.New("expected Iron Ox 3.10 IRONOX.SAM")
	}
	raw = bytes.Replace(raw, []byte("MaxNodes       10"), []byte("MaxNodes 0"), 1)
	raw = fmt.Appendf(raw, "\r\nLeagueNum %d\r\nLeagueID %d\r\nOutbound C:\\OX\\OUTBOUND\r\nInbound C:\\OX\\INBOUND\r\nFidoMail C:\\OX\\MAIL\r\n", c.League, w.board())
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
	for _, file := range []string{"IRONOX.EXE", "TEXT.OVR"} {
		if st, e := os.Stat(filepath.Join(game, file)); e != nil || !st.Mode().IsRegular() {
			return nil, fmt.Errorf("missing %s", file)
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
		return w.files, nil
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
	for _, f := range w.files[:2] {
		if err = os.WriteFile(filepath.Join(dest, filepath.Base(f.path)), f.data, 0600); err != nil {
			return nil, err
		}
	}
	keys, err := hex.DecodeString(oxKeys)
	if err != nil {
		return nil, err
	}
	if err = os.WriteFile(filepath.Join(stage, "drive", "INIT.COM"), keys, 0600); err != nil {
		return nil, err
	}
	if err = os.WriteFile(filepath.Join(stage, "guest"), []byte("[dosbox]\nstartbanner=false\n[cpu]\ncycles=fixed 55000\n[mixer]\nnosound=true\n[sdl]\noutput=surface\n"), 0600); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-fastlaunch", "-conf", "guest", "-c", "mount c drive", "-c", "c:", "-c", "config -securemode", "-c", "cd ox", "-c", `c:\init`, "-c", "ironox reset", "-c", "exit")
	cmd.Dir = stage
	cmd.Env = append(os.Environ(), "SDL_VIDEODRIVER=dummy", "SDL_AUDIODRIVER=dummy")
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	// RESET remains interactive after releasing its maintenance lock.
	for {
		time.Sleep(250 * time.Millisecond)
		_, e := os.Stat(filepath.Join(dest, "MAINT.L0"))
		info, ready := os.Stat(filepath.Join(dest, "NVDATA.DAT"))
		if ready == nil && info.Size() > 0 && os.IsNotExist(e) {
			break
		}
		if ctx.Err() != nil {
			_ = cmd.Wait()
			return nil, errors.New("timed out staging Iron Ox reset")
		}
	}
	cancel()
	_ = cmd.Wait()
	names := []string{"LC.KEY", "NVDATA.DAT", "DRONE.DAT", "MAP.DAT", "NEWS001.DAT", "NLDATA.DAT", "PSTAT.DAT", "USERS.IDX", "VDATA.DAT"}
	for id := range w.config.Boards {
		if id != 1 {
			names = append(names, fmt.Sprintf("OUTD8A.%02X", id))
		}
	}
	files := w.files
	for _, name := range names {
		data, e := os.ReadFile(filepath.Join(dest, name))
		if e != nil {
			return nil, e
		}
		files = append(files, breFile{filepath.Join(game, name), data})
	}
	return files, nil
}
