package interbbs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
)

// SREFiles prepares credentials for a reset host galaxy or a guest with only an invitation.
func SREFiles(base, address string, invite []byte, native bool) (map[string][]byte, error) {
	if address != "" {
		if err := checkSRE(base, native); err != nil {
			return nil, err
		}
	}
	return sharedFiles("sre", address, invite, native)
}

func checkSRE(base string, native bool) error {
	game := filepath.Join(base, "game")
	for _, file := range []string{"DATA/SYSTEM.II", "DATA/GALAXY.II", "DATA/EMPIRE.II"} {
		info, err := os.Stat(filepath.Join(game, file))
		if err != nil {
			return fmt.Errorf("reset SRE first: %w", err)
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("invalid SRE file %s", file)
		}
	}
	if native {
		path, err := filepath.Abs(filepath.Join(base, "sre-native"))
		if err != nil {
			return err
		}
		_, err = exec.LookPath(path)
		return err
	}
	if _, err := exec.LookPath("dosbox-x"); err != nil {
		return err
	}
	info, err := os.Stat(filepath.Join(game, "SRE.EXE"))
	if err == nil && !info.Mode().IsRegular() {
		return errors.New("invalid SRE.EXE")
	}
	return err
}

func (h *pitHub) scheduleSRE(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if err := h.maintainSRE(ctx, time.Now()); err != nil && ctx.Err() == nil {
			slog.Error("SRE maintenance failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Reserve the same slot as gameplay, including the disconnected caller's grace period.
func (h *pitHub) maintainSRE(ctx context.Context, now time.Time) error {
	h.mu.Lock()
	if h.nodes[0] != nil || h.maintaining {
		h.mu.Unlock()
		return nil
	}
	h.maintaining = true
	h.mu.Unlock()
	defer func() { h.mu.Lock(); h.maintaining = false; h.mu.Unlock() }()
	day := now.Format(time.DateOnly)
	last, err := os.ReadFile("maintenance.date")
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if string(last) == day {
		return nil
	}
	run, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if err = runGalaxy(run, h.native, nil, 0, now); err != nil {
		return err
	}
	slog.Info("SRE daily maintenance completed", "date", day)
	return atomicfile.WriteFile("maintenance.date", []byte(day), 0600)
}

func sreMarker() (string, error) {
	entries, err := os.ReadDir("game")
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), "INUSE.SR") {
			return filepath.Join("game", entry.Name()), nil
		}
	}
	return "", nil
}

func runGalaxy(ctx context.Context, native bool, s *pitSession, minutes int, now time.Time) error {
	// SRE accepts only late 1979 through early December 1999.
	guest := now.AddDate(-44, 0, 0)
	if date := guest.Format(time.DateOnly); date < "1979-12-25" || date > "1999-12-11" {
		return errors.New("date outside SRE calendar")
	}
	marker, err := sreMarker()
	if err != nil {
		return err
	}
	if marker != "" {
		return errors.New("galaxy already in use, check INUSE.SR")
	}
	if s != nil {
		drop := fmt.Sprintf("%s\r\n1\r\n1\r\n25\r\n38400\r\n1\r\n%d\r\n%s\r\n", s.name, minutes, s.name)
		if err := atomicfile.WriteFile("game/DOORFILE.SR", []byte(drop), 0600); err != nil {
			return err
		}
	}
	// The host owns this directory exclusively. Forced exits bypass SRE's
	// normal cleanup. Never remove a marker that predates this launch.
	defer func() {
		if ctx.Err() != nil {
			path, err := sreMarker()
			if err == nil && path != "" {
				err = os.Remove(path)
			}
			if err != nil && !os.IsNotExist(err) {
				slog.Warn("release SRE session", "error", err)
			}
		}
	}()
	if native {
		return nativeGalaxy(ctx, s)
	}
	return dosGalaxy(ctx, s, guest)
}

type galaxyOutput struct{ session *pitSession }

func (w galaxyOutput) Write(b []byte) (int, error) { w.session.output(b); return len(b), nil }

func (s *pitSession) connectGalaxy(conn net.Conn) {
	s.mu.Lock()
	s.serial = conn
	s.mu.Unlock()
}

func nativeGalaxy(ctx context.Context, s *pitSession) error {
	path, err := filepath.Abs("sre-native")
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, path)
	cmd.Dir = "game"
	// The reconstruction freezes time even when SRE_CLOCK is present but empty.
	for _, v := range os.Environ() {
		key, _, _ := strings.Cut(v, "=")
		if !strings.EqualFold(key, "SRE_CLOCK") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "SRE_DIR=.", "SRE_CHARSET=cp437", "SRE_DATE_SHIFT=44")
	if s == nil {
		cmd.Args = append(cmd.Args, "maintenance")
		return cmd.Run()
	}
	a, b := net.Pipe()
	defer func() { _ = a.Close(); _ = b.Close() }()
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	cmd.Stdout = galaxyOutput{s}
	if err = cmd.Start(); err != nil {
		return err
	}
	s.connectGalaxy(a)
	go func() { _, _ = io.Copy(in, b); _ = in.Close() }()
	return cmd.Wait()
}

func dosGalaxy(ctx context.Context, s *pitSession, guest time.Time) (result error) {
	dir, err := os.MkdirTemp(".", "sre-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	cfg := filepath.Join(dir, "host.conf")
	conf := "[sdl]\noutput=surface\n[dosbox]\nstartbanner=false\n[cpu]\ncycles=fixed 40000\n[mixer]\nnosound=true\n"
	var ln *net.TCPListener
	if s != nil {
		ln, err = net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			return err
		}
		defer func() { _ = ln.Close() }()
		conf += fmt.Sprintf("[serial]\nserial1=nullmodem server:127.0.0.1 port:%d transparent:1 rxdelay:2\n", ln.Addr().(*net.TCPAddr).Port)
	}
	if err = os.WriteFile(cfg, []byte(conf), 0600); err != nil {
		return err
	}
	args := []string{"-fastlaunch", "-conf", cfg, "-c", "mount c game", "-c", "mount d " + filepath.Base(dir), "-c", "c:", "-c", "config -securemode", "-c", "date " + guest.Format("01/02/2006")}
	if s == nil {
		if err = os.WriteFile(filepath.Join(dir, "DAILY.BAT"), []byte("@echo off\r\nsre maintenance\r\nif errorlevel 1 goto done\r\necho ok>D:\\OK.TXT\r\n:done\r\nexit\r\n"), 0600); err != nil {
			return err
		}
		args = append(args, "-c", "d:\\daily.bat")
	} else {
		args = append(args, "-c", "sre", "-c", "exit")
	}
	cmd := exec.CommandContext(ctx, "dosbox-x", args...)
	cmd.Env = append(os.Environ(), "SDL_VIDEODRIVER=dummy", "SDL_AUDIODRIVER=dummy")
	if s == nil {
		if err = cmd.Run(); err != nil {
			return err
		}
		_, err = os.Stat(filepath.Join(dir, "OK.TXT"))
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	// Serial EOF can precede process exit. Allow normal shutdown, but
	// bound the time a stalled emulator can hold the galaxy after EOF.
	defer func() {
		if result != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return
		}
		timer := time.AfterFunc(5*time.Second, func() { _ = cmd.Process.Kill() })
		defer timer.Stop()
		result = cmd.Wait()
	}()
	_ = ln.SetDeadline(time.Now().Add(10 * time.Second))
	conn, err := ln.Accept()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	context.AfterFunc(ctx, func() { _ = conn.Close() })
	s.connectGalaxy(conn)
	_, err = io.Copy(galaxyOutput{s}, conn)
	return err
}
