package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/keystore"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/leaf"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func lord(mode string) error {
	if e := os.Mkdir("lord.lock", 0700); e != nil {
		return e
	}
	defer func() { _ = os.Remove("lord.lock") }()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	game = "LORD"
	if mode == "lord-play" {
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
	if mode == "lord-sync" {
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
	raw, e = os.ReadFile("drive/LORD/IL/INTRLORD.CFG")
	if e != nil {
		return s, e
	}
	for _, line := range []string{"League " + c.InterLORD.Tag, "ThisBBSAddress " + c.InterLORD.Addresses[s.board], `InboundDir C:\FD\INBOUND\`, `NetMailDir C:\FD\NETMAIL\`} {
		if !strings.Contains("\n"+strings.ReplaceAll(string(raw), "\r", "")+"\n", "\n"+line+"\n") {
			return s, fmt.Errorf("INTRLORD.CFG requires %s", line)
		}
	}
	raw, e = os.ReadFile("drive/LORD/IL/INTERBBS.CFG")
	if e != nil {
		return s, e
	}
	if e = validateLordRoster(raw, c.InterLORD); e != nil {
		return s, e
	}
	return s, os.MkdirAll(s.dir, 0700)
}

func lordMaintenance(ctx context.Context, mode string) error {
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

// Preserve the coordinator's file order: the first link routes all traffic.
func validateLordRoster(raw []byte, l *protocol.InterLORD) error {
	seen := map[int]bool{}
	var address string
	for _, line := range strings.Split(string(raw), "\n") {
		line, _, _ = strings.Cut(line, ";")
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "use_wagon_wheel":
			if !strings.EqualFold(fields[1], "true") {
				return errors.New("Inter-LORD requires wagon-wheel routing")
			}
		case "linkwith":
			address = fields[1]
		case "linknumber":
			id, err := strconv.Atoi(fields[1])
			if err != nil || address == "" || seen[id] || l.Addresses[id] != address || len(seen) == 0 && id != l.HubBoard {
				return fmt.Errorf("check Inter-LORD roster at %s", line)
			}
			seen[id] = true
			address = ""
		}
	}
	if len(seen) != len(l.Addresses) || address != "" {
		return errors.New("INTERBBS.CFG roster mismatch")
	}
	return nil
}
