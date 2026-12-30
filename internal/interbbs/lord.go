package interbbs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/keystore"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/leaf"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func lord(ctx context.Context, mode string) error {
	game = "LORD"
	if mode == "play" {
		minutes, _ := strconv.Atoi(os.Getenv("BBS_TIMELEFT"))
		return playLord(ctx, os.Getenv("BBS_USERHANDLE"), minutes)
	}
	s, e := lordBoard()
	if e != nil {
		return e
	}
	ctx, stop := context.WithTimeout(ctx, 3*time.Minute)
	defer stop()
	e = s.lordSync(ctx)
	if mode == "sync" {
		return e
	}
	if e != nil {
		return s.lordDrain(ctx, e, lordMaintenance)
	}
	// The first caller of the day can already have run maintenance inside
	// the IGM. Forcing MAINTAIN twice advances the tournament twice.
	const dateFile = "drive/LORD/IL/MAINDATE.DAT"
	last, e := os.ReadFile(dateFile)
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	day := time.Now().Format("01/02/06")
	if strings.TrimSpace(string(last)) != day {
		if e = lordMaintenance(ctx, "maintain"); e != nil {
			return e
		}
		updated, err := os.ReadFile(dateFile)
		if err != nil || strings.TrimSpace(string(updated)) != day {
			return errors.New("check Inter-LORD MAINT000.LOG and DOS date")
		}
	} else {
		for _, op := range []struct{ dir, mode string }{{"drive/FD/INBOUND", "inbound"}, {"drive/LORD/IL/OUT", "outbound"}} {
			entries, err := os.ReadDir(op.dir)
			if err != nil && (op.mode != "outbound" || !os.IsNotExist(err)) {
				return err
			}
			if len(entries) == 0 {
				continue
			}
			if e = lordMaintenance(ctx, op.mode); e != nil {
				return e
			}
			if e = s.lordSend(ctx); e != nil {
				return e
			}
		}
		return nil
	}
	return s.lordSend(ctx)
}

// Free inbound names so peers can advance their queues. A full maintenance
// or outbound pass could overwrite exports still waiting for transport.
func (s syncer) lordDrain(ctx context.Context, pending error, run func(context.Context, string) error) error {
	if !errors.Is(pending, leaf.ErrBREQueueFull) && !errors.Is(pending, errLordQueued) {
		return pending
	}
	files, err := os.ReadDir(filepath.Join(s.cfg.Game, "FD", "INBOUND"))
	if err == nil && len(files) > 0 {
		err = run(ctx, "inbound")
	}
	return errors.Join(pending, err)
}

func lordDrop(name string, minutes int) ([]byte, error) {
	if minutes < 1 || minutes > 10080 || len(name) == 0 || len(name) > 25 || strings.TrimSpace(name) != name {
		return nil, errors.New("invalid LORD caller or time")
	}
	for _, c := range name {
		if c < 32 || c > 126 || c == '`' {
			return nil, errors.New("unsupported LORD handle")
		}
	}
	now := time.Now().Format("01/02/06")
	lines := []string{"COM1:", "38400", "8", "1", "38400", "Y", "Y", "Y", "Y", name, "Local", "", "", "", "30", "1", now, strconv.Itoa(minutes * 60), strconv.Itoa(minutes), "GR", "24", "N", "1", "1", "01/01/38", "1", "Z", "1", "0", "0", "0", "01/01/90", `C:\LORD`, `C:\LORD`, "Sysop", name, "00:00", "Y", "Y", "Y", "7", "0", now, "00:00", "00:00", "0", "0", "0", "0", "", "0", "0"}
	return []byte(strings.Join(lines, "\r\n") + "\r\n"), nil
}

func playLord(ctx context.Context, name string, minutes int) error {
	drop, e := lordDrop(name, minutes)
	if e != nil {
		return e
	}
	raw, e := os.ReadFile("drive/LORD/NODE1.DAT")
	if e != nil {
		return e
	}
	if e = validateLordNode(raw); e != nil {
		return e
	}
	if _, e = os.Stat("drive/BNU.COM"); e != nil {
		return e
	}
	const path = "drive/LORD/DOOR.SYS"
	if e = os.WriteFile(path, drop, 0600); e != nil {
		return e
	}
	defer func() { _ = os.Remove(path) }()
	if e = os.WriteFile("drive/LORD/V3PLAY.BAT", []byte("@echo off\r\npath c:\\;c:\\lord;c:\\lord\\il\r\nc:\\bnu.com\r\ncall start.bat 1\r\nexit\r\n"), 0600); e != nil {
		return e
	}
	ctx, stop := context.WithTimeout(ctx, time.Duration(minutes)*time.Minute)
	defer stop()
	return serialDoor(ctx, "v3play")
}

func lordBoard() (syncer, error) {
	var s syncer
	c := &s.cfg
	raw, e := os.ReadFile("lord.json")
	if e != nil {
		return s, e
	}
	if e = json.Unmarshal(raw, c); e != nil {
		return s, e
	}
	if c.InterLORD == nil || c.InterLORD.Validate() != nil || c.Season < 1 || c.League < 1 || c.League > 999 {
		return s, errors.New("invalid Inter-LORD league")
	}
	c.Game, e = filepath.Abs("drive")
	if e != nil {
		return s, e
	}
	transport := "ftn"
	if f := c.FTN; f != nil {
		if c.Hub != "" || !filepath.IsAbs(f.Inbound) || !filepath.IsAbs(f.Outbound) || c.InterLORD.Addresses[f.Board] == "" {
			return s, errors.New("invalid FTN configuration")
		}
		s.board = f.Board
	} else {
		if e = protocol.ValidateBREHub(c.Hub); e != nil {
			return s, e
		}
		if _, e = os.Stat(c.Key); e != nil {
			return s, e
		}
		key, _, err := keystore.Load(c.Key)
		if err != nil {
			return s, err
		}
		s.board = c.Board(key.NodeID())
		if s.board == 0 || c.InterLORD.Addresses[s.board] == "" {
			return s, errors.New("node not listed")
		}
		transport = c.Network + "-" + key.NodeID()
		s.client = leaf.New(leaf.Config{Network: c.Network, Keystore: key, HubURL: c.Hub, HubPubKeyB64: c.Pin})
	}
	s.dir, e = filepath.Abs(filepath.Join("lord-spool", fmt.Sprintf("%s-%s-%d-%d-%d", transport, c.InterLORD.Tag, c.League, c.Season, s.board)))
	if e != nil {
		return s, e
	}
	roster, board, err := readLeague(c.Game)
	if err != nil {
		return s, err
	}
	if board != s.board || roster.Tag != c.InterLORD.Tag || roster.HubBoard != c.InterLORD.HubBoard || !maps.Equal(roster.Addresses, c.InterLORD.Addresses) {
		return s, errors.New("Inter-LORD installation differs from league assignment")
	}
	return s, os.MkdirAll(s.dir, 0700)
}

func lordMaintenance(ctx context.Context, mode string) error {
	incoming, _ := os.ReadDir("drive/FD/INBOUND")
	const marker = "drive/LORD/IL/V3DONE"
	if e := os.Remove(marker); e != nil && !os.IsNotExist(e) {
		return e
	}
	game = `LORD\IL`
	bat := "@echo off\r\npath c:\\;c:\\lord;c:\\lord\\il\r\nmaintain " + mode + "\r\nif errorlevel 1 goto fail\r\necho done > V3DONE\r\n:fail\r\nexit\r\n"
	if e := os.WriteFile("drive/LORD/IL/V3MAINT.BAT", []byte(bat), 0600); e != nil {
		return e
	}
	p, e := dos(ctx, "disabled", "v3maint")
	if e != nil {
		return e
	}
	if e = p.Wait(); e != nil {
		return e
	}
	if _, e = os.Stat(marker); e != nil {
		return fmt.Errorf("Inter-LORD %s failed: %w", mode, e)
	}
	if len(incoming) > 0 && mode != "outbound" {
		recordImport("lord")
	}
	return nil
}

func validateLordNode(raw []byte) error {
	lines := "\n" + strings.ToUpper(strings.ReplaceAll(string(raw), "\r", "")) + "\n"
	for _, v := range []string{"OPEN", "FOSSIL", "LOCKBAUD 38400", "COMPORT 1", "BBSTYPE DOORSYS", `BBSDROP C:\LORD\`} {
		if !strings.Contains(lines, "\n"+v+"\n") {
			return fmt.Errorf("LORD node 1 requires %s", v)
		}
	}
	return nil
}

// InspectLORD validates an installed DOS door without running any executables
// or modifying the coordinator's files. It returns the local board number.
func InspectLORD(base string) (*protocol.InterLORD, int, error) {
	drive := filepath.Join(base, "drive")
	for _, file := range []string{"BNU.COM", "PKZIP.EXE", "PKUNZIP.EXE", "LORD/START.BAT", "LORD/LORD.OVR", "LORD/IL/MAINTAIN.EXE", "LORD/IL/INTRLORD.EXE", "LORD/IL/IGMINFO.DAT"} {
		path := filepath.Join(drive, file)
		info, err := os.Stat(path)
		if err != nil {
			return nil, 0, err
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return nil, 0, fmt.Errorf("check %s", path)
		}
	}
	for _, dir := range []string{"NETMAIL", "INBOUND"} {
		path := filepath.Join(drive, "FD", dir)
		if st, err := os.Stat(path); err != nil || !st.IsDir() {
			return nil, 0, fmt.Errorf("missing directory %s", path)
		}
	}
	raw, err := os.ReadFile(filepath.Join(drive, "LORD", "NODE1.DAT"))
	if err != nil {
		return nil, 0, err
	}
	if err = validateLordNode(raw); err != nil {
		return nil, 0, err
	}
	return readLeague(drive)
}

func readLeague(drive string) (*protocol.InterLORD, int, error) {
	dir := filepath.Join(drive, "LORD", "IL")
	raw, err := os.ReadFile(filepath.Join(dir, "INTRLORD.CFG"))
	if err != nil {
		return nil, 0, err
	}
	fields := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r", ""), "\n") {
		key, value, _ := strings.Cut(line, " ")
		switch key {
		case "League", "ThisBBSAddress", "InboundDir", "NetMailDir":
			if _, exists := fields[key]; exists {
				return nil, 0, fmt.Errorf("duplicate %s", key)
			}
			fields[key] = value
		}
	}
	if fields["InboundDir"] != `C:\FD\INBOUND\` || fields["NetMailDir"] != `C:\FD\NETMAIL\` {
		return nil, 0, errors.New("check INTRLORD.CFG InboundDir and NetMailDir")
	}
	raw, err = os.ReadFile(filepath.Join(dir, "INTERBBS.CFG"))
	if err != nil {
		return nil, 0, err
	}
	l, err := parseRoster(raw, fields["League"])
	if err != nil {
		return nil, 0, err
	}
	for id, a := range l.Addresses {
		if a == fields["ThisBBSAddress"] {
			return l, id, nil
		}
	}
	return nil, 0, errors.New("ThisBBSAddress missing from INTERBBS.CFG")
}

// The coordinator's first link routes all traffic.
func parseRoster(raw []byte, tag string) (*protocol.InterLORD, error) {
	l := &protocol.InterLORD{Tag: tag, Addresses: map[int]string{}}
	var address string
	for _, line := range strings.Split(string(raw), "\n") {
		line, _, _ = strings.Cut(line, ";")
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		switch strings.ToLower(f[0]) {
		case "use_wagon_wheel":
			if len(f) < 2 || !strings.EqualFold(f[1], "true") {
				return nil, errors.New("Inter-LORD requires wagon-wheel routing")
			}
		case "linkwith":
			if len(f) < 2 || address != "" {
				return nil, errors.New("invalid LinkWith pair")
			}
			address = f[1]
		case "linknumber":
			if len(f) < 2 {
				return nil, errors.New("missing LinkNumber")
			}
			id, err := strconv.Atoi(f[1])
			if err != nil || address == "" || l.Addresses[id] != "" {
				return nil, fmt.Errorf("check Inter-LORD roster at %s", line)
			}
			if len(l.Addresses) == 0 {
				l.HubBoard = id
			}
			l.Addresses[id] = address
			address = ""
		}
	}
	if address != "" {
		return nil, errors.New("missing LinkNumber")
	}
	return l, l.Validate()
}
