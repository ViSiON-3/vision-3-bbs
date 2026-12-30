package interbbs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func (s syncer) oxSync(ctx context.Context) error {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	out := filepath.Join(s.cfg.Game, "OUTBOUND")
	if f := s.cfg.FTN; f != nil {
		if err := s.moveFTN(ctx, f.Inbound, filepath.Join(s.cfg.Game, "INBOUND"), true); err != nil {
			return err
		}
		if err := s.moveFTN(ctx, out, s.dir, false); err != nil {
			return err
		}
		return s.queueFTN(ctx)
	}
	if err := s.receive(ctx); err != nil {
		return err
	}
	if err := s.send(ctx, s.dir); err != nil {
		return err
	}
	return s.send(ctx, out)
}

func ironOx(ctx context.Context, action string) error {
	var c config
	data, err := os.ReadFile("ironox.json")
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &c); err != nil {
		return err
	}
	gameDir, err := filepath.Abs("drive/OX")
	if err != nil || !c.IronOx || c.InterLORD != nil || gameDir != c.Game || c.Boards[1] == "" {
		return errors.New("check ironox.json and drive/OX")
	}
	for _, name := range []string{"ONLINE.L0", "ONLINE.L1", "MAINT.L0"} {
		if _, err = os.Lstat(filepath.Join(c.Game, name)); !os.IsNotExist(err) {
			return fmt.Errorf("inspect Iron Ox lock %s", name)
		}
	}
	ready := func() bool {
		info, e := os.Stat(filepath.Join(c.Game, "NVDATA.DAT"))
		return e == nil && info.Size() > 0
	}
	if action == "play" {
		if !ready() {
			return errors.New("waiting for coordinator reset")
		}
		return oxPlay(ctx)
	}
	ctx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	if action == "sync" {
		return exchangeBoard(ctx, c)
	}
	transfer := exchangeBoard(ctx, c)
	day := time.Now().Format("2006-01-02")
	last, err := os.ReadFile("ironox-day")
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	daily := ready() && string(last) != day
	if daily {
		if err = oxMaintenance(ctx, "maint"); err != nil {
			return err
		}
	}
	in, err := os.ReadDir(filepath.Join(c.Game, "INBOUND"))
	if err != nil {
		return err
	}
	pending, err := filepath.Glob(filepath.Join(c.Game, "OUTD8A.*"))
	if err != nil {
		return err
	}
	// A daily recon can be due even when DOS has no explicit outgoing files.
	if !daily && len(in) == 0 && len(pending) == 0 {
		return transfer
	}
	if err = oxMaintenance(ctx, "planetary"); err != nil {
		return errors.Join(transfer, err)
	}
	if daily {
		if err = os.WriteFile("ironox-day", []byte(day), 0600); err != nil {
			return err
		}
	}
	if len(in) > 0 {
		recordImport("ironox")
	}
	return errors.Join(transfer, exchangeBoard(ctx, c))
}

func oxMaintenance(ctx context.Context, mode string) error {
	const log = "drive/OX/OX0.LOG"
	var offset int64
	if info, e := os.Stat(log); e == nil {
		offset = info.Size()
	} else if !os.IsNotExist(e) {
		return e
	}
	p, err := oxDOS(ctx, "disabled", "ironox "+mode)
	if err != nil {
		return err
	}
	if err = p.Wait(); err != nil {
		return err
	}
	raw, err := os.ReadFile(log)
	if err != nil || int64(len(raw)) <= offset || !strings.Contains(string(raw[offset:]), "Exiting door with errorlevel 10") {
		return fmt.Errorf("check OX0.LOG after %s", mode)
	}
	return nil
}

func oxPlay(ctx context.Context) error {
	name := strings.TrimSpace(os.Getenv("BBS_USERHANDLE"))
	if len(name) == 0 || len(name) > 30 || strings.IndexFunc(name, func(r rune) bool { return r < 32 || r > 126 }) >= 0 {
		return errors.New("use a printable DOS handle for Iron Ox")
	}
	minutes := int(pitMinutes(os.Getenv("BBS_TIMELEFT")))
	now := time.Now().Format("01/02/06")
	lines := []string{"COM1:", "38400", "8", "1", "38400", "Y", "Y", "Y", "Y", name, "Local", "", "", "", "30", "1", now, strconv.Itoa(minutes * 60), strconv.Itoa(minutes), "GR", "24", "N", "1", "1", "01/01/38", "1", "Z", "1", "0", "0", "0", "01/01/90", `C:\`, `C:\`, "Sysop", name, "00:00", "Y", "Y", "Y", "7", "0", now, "00:00", "00:00", "0", "0", "0", "0", "", "0", "0"}
	if err := os.WriteFile("drive/DOOR.SYS", []byte(strings.Join(lines, "\r\n")+"\r\n"), 0600); err != nil {
		return err
	}
	defer func() { _ = os.Remove("drive/DOOR.SYS") }()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(minutes)*time.Minute)
	defer cancel()
	return serialSession(ctx, `ox\ironox /n:0`, oxDOS, os.Getenv("BBS_CHARSET"))
}

func oxDOS(ctx context.Context, serial, command string) (*exec.Cmd, error) {
	bin, err := os.ReadFile("dosbox.path")
	if err != nil {
		return nil, err
	}
	cfg := "[sdl]\noutput=surface\n[dosbox]\nstartbanner=false\n[dos]\nshare=true\n[cpu]\ncycles=fixed 25000\n[mixer]\nnosound=true\n[serial]\nserial1=" + serial + "\n"
	if err = os.WriteFile("dos.conf", []byte(cfg), 0600); err != nil {
		return nil, err
	}
	args := []string{"-fastlaunch", "-conf", "dos.conf", "-c", "mount c drive", "-c", "c:", "-c", "config -securemode"}
	if serial == "disabled" {
		args = append(args, "-c", "cd ox")
	}
	args = append(args, "-c", command, "-c", "exit")
	p := exec.CommandContext(ctx, strings.TrimSpace(string(bin)), args...)
	p.Env = append(os.Environ(), "SDL_VIDEODRIVER=dummy", "SDL_AUDIODRIVER=dummy")
	return p, p.Start()
}
