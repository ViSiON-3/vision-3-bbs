package interbbs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

func oxFile(c config, name string) string {
	if c.OxEngine == "dosemu2" {
		name = strings.ToLower(name)
	}
	return filepath.Join(c.Game, name)
}

func oxLinux(ctx context.Context, c config, mode string) (*OxProcess, error) {
	raw, e := os.ReadFile("dosemu.path")
	if e != nil {
		return nil, e
	}
	return StartOxDosemu(ctx, filepath.Dir(filepath.Dir(c.Game)), strings.TrimSpace(string(raw)), mode)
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
	dir := "drive/OX"
	switch c.OxEngine {
	case "rust":
		dir = "colony"
	case "", "dosemu2":
	default:
		return errors.New("unknown Iron Ox engine")
	}
	gameDir, err := filepath.Abs(dir)
	if err != nil || !c.IronOx || c.InterLORD != nil || gameDir != c.Game || c.Boards[1] == "" {
		return errors.New("check ironox.json and the selected engine directory")
	}
	for _, name := range []string{"ONLINE.L0", "ONLINE.L1", "MAINT.L0"} {
		if _, err = os.Lstat(oxFile(c, name)); !os.IsNotExist(err) {
			return fmt.Errorf("inspect Iron Ox lock %s", name)
		}
	}
	ready := func() bool {
		info, e := os.Stat(oxFile(c, "NVDATA.DAT"))
		return e == nil && info.Size() > 0
	}
	if action == "play" {
		if !ready() {
			return errors.New("waiting for coordinator reset")
		}
		return oxPlay(ctx, c)
	}
	timeout := 50 * time.Second
	if c.OxEngine == "dosemu2" {
		timeout = 220 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if action == "sync" {
		return exchangeBoard(ctx, c)
	}
	// PLANETARY can consume a staged packet before its receipt is durable.
	if err := exchangeBoard(ctx, c); err != nil {
		return err
	}
	day := time.Now().Format("2006-01-02")
	last, err := os.ReadFile("ironox-day")
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	daily := ready() && string(last) != day
	if daily {
		if err = oxMaintenance(ctx, c, "maint", false); err != nil {
			return err
		}
	}
	in, err := os.ReadDir(filepath.Join(c.Game, "INBOUND"))
	if err != nil {
		return err
	}
	pending, err := filepath.Glob(oxFile(c, "OUTD8A.*"))
	if err != nil {
		return err
	}
	// A daily recon can be due even when DOS has no explicit outgoing files.
	if !daily && len(in) == 0 && len(pending) == 0 {
		return nil
	}
	if err = oxMaintenance(ctx, c, "planetary", daily); err != nil {
		return err
	}
	if daily {
		if err = os.WriteFile("ironox-day", []byte(day), 0600); err != nil {
			return err
		}
	}
	if len(in) > 0 {
		recordImport("ironox")
	}
	return exchangeBoard(ctx, c)
}

func oxMaintenance(ctx context.Context, c config, mode string, recon bool) error {
	log := oxFile(c, "OX0.LOG")
	var offset int64
	if info, e := os.Stat(log); e == nil {
		offset = info.Size()
	} else if !os.IsNotExist(e) {
		return e
	}
	if c.OxEngine == "rust" {
		args := []string{"/" + strings.ToUpper(mode)}
		if recon {
			args = append([]string{"/RECON"}, args...)
		}
		cmd := nativeOx(ctx, c.Game, args...)
		if err := cmd.Run(); err != nil {
			return err
		}
	} else {
		var p interface{ Wait() error }
		var err error
		if c.OxEngine == "dosemu2" {
			p, err = oxLinux(ctx, c, mode)
		} else {
			p, err = oxDOS(ctx, "disabled", "ironox "+mode)
		}
		if err != nil {
			return err
		}
		if err = p.Wait(); err != nil {
			return err
		}
	}
	raw, err := os.ReadFile(log)
	if err != nil || int64(len(raw)) <= offset || !strings.Contains(string(raw[offset:]), "Exiting door with errorlevel 10") {
		return fmt.Errorf("check OX0.LOG after %s", mode)
	}
	return nil
}

func oxPlay(ctx context.Context, c config) error {
	name := strings.TrimSpace(os.Getenv("BBS_USERHANDLE"))
	if len(name) == 0 || len(name) > 30 || strings.IndexFunc(name, func(r rune) bool { return r < 32 || r > 126 }) >= 0 {
		return errors.New("use a printable DOS handle for Iron Ox")
	}
	minutes := int(pitMinutes(os.Getenv("BBS_TIMELEFT")))
	now := time.Now().Format("01/02/06")
	lines := []string{"COM1:", "38400", "8", "1", "38400", "Y", "Y", "Y", "Y", name, "Local", "", "", "", "30", "1", now, strconv.Itoa(minutes * 60), strconv.Itoa(minutes), "GR", "24", "N", "1", "1", "01/01/38", "1", "Z", "1", "0", "0", "0", "01/01/90", `C:\`, `C:\`, "Sysop", name, "00:00", "Y", "Y", "Y", "7", "0", now, "00:00", "00:00", "0", "0", "0", "0", "", "0", "0"}
	drop := filepath.Join(filepath.Dir(c.Game), "DOOR.SYS")
	f, err := os.OpenFile(drop, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(drop) }()
	_, err = f.WriteString(strings.Join(lines, "\r\n") + "\r\n")
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(minutes)*time.Minute)
	defer cancel()
	if c.OxEngine == "rust" {
		return nativeOxPlay(ctx, c.Game, drop)
	}
	if c.OxEngine == "dosemu2" {
		p, e := oxLinux(ctx, c, "play")
		if e != nil {
			return e
		}
		return p.Wait()
	}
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

func nativeOx(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, filepath.Join(filepath.Dir(dir), "ironox"), args...)
	cmd.Dir = dir
	for _, v := range cmd.Environ() {
		if !strings.HasPrefix(v, "BBSDEV_DRP=") && !strings.HasPrefix(v, "DOORDROP_INI=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	return cmd
}

func nativeOxPlay(ctx context.Context, dir, drop string) error {
	cmd := nativeOx(ctx, dir, "/SILENT", drop)
	input, e := cmd.StdinPipe()
	if e != nil {
		return e
	}
	output, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return e
	}
	in, out := pitStreams(os.Getenv("BBS_CHARSET"), os.Stdin, output)
	go func() { _, _ = io.Copy(input, in); _ = input.Close() }()
	_, copyErr := io.Copy(os.Stdout, out)
	err := cmd.Wait()
	// OpenDoors returns the original DOS success code for text drop files.
	if cmd.ProcessState.ExitCode() == 10 {
		err = nil
	}
	return errors.Join(copyErr, err)
}
