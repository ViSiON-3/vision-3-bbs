package interbbs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/leaf"
)

var game string

func dispatch(mode string) (result error) {
	switch mode {
	case "sre-host", "sre-play":
		return runShared("sre", mode[4:])
	case "pit-host":
		return runShared("pit", "host")
	case "pit-play":
		return runShared("pit", "play")
	}
	if mode == "gw-status" || mode == "ox-status" || mode == "fe-status" || mode == "bre-status" || mode == "lord-status" {
		name := "bre"
		if mode == "fe-status" {
			name = "fe"
		}
		if mode == "ox-status" {
			name = "ironox"
		}
		if mode == "gw-status" {
			name = "globalwar"
		}
		if mode == "lord-status" {
			name = "interlord"
		}
		lines, err := Status(".", name)
		for _, line := range lines {
			fmt.Println(line)
		}
		return err
	}
	var slot time.Time
	name, lock, adapter := "bre", "cycle.lock", bre
	switch mode {
	case "fe-play", "fe-cycle", "fe-sync", "fe-initialize":
		name = "fe"
		adapter = func(ctx context.Context, action string) error { return realm("fe").run(ctx, action, slot) }
		mode = strings.TrimPrefix(mode, "fe-")
	case "gw-play", "gw-cycle", "gw-sync":
		name, lock, adapter = "globalwar", "globalwar.lock", globalWar
		mode = strings.TrimPrefix(mode, "gw-")
	case "ox-play", "ox-cycle", "ox-sync":
		name, lock, adapter = "ironox", "ironox.lock", ironOx
		mode = strings.TrimPrefix(mode, "ox-")
	case "lord-play", "lord-cycle", "lord-sync":
		name, lock, adapter = "lord", "lord.lock", lord
	case "play", "cycle", "initialize", "bre-sync":
	default:
		return run(mode)
	}
	action := strings.TrimPrefix(strings.TrimPrefix(mode, "lord-"), "bre-")
	// The BBS hangs up the entire door process group on disconnect.
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()
	if name == "fe" && action == "cycle" {
		var e error
		slot, e = falconSlot(ctx)
		if e != nil || slot.IsZero() {
			return e
		}
	}
	release, err := reserve(lock)
	if err != nil {
		if action == "cycle" && errors.Is(err, os.ErrExist) {
			slog.Warn("busy game, cycle deferred", "game", name)
			return nil
		}
		return fmt.Errorf("%s busy or interrupted: %w", name, err)
	}
	defer release()
	if action == "cycle" {
		defer func() { recordCycle(name, result) }()
	}
	return adapter(ctx, action)
}

// realm selects the DOS command and maintenance profile shared by BRE and FE.
type realm string

func bre(ctx context.Context, mode string) error { return realm("bre").run(ctx, mode, time.Time{}) }
func (r realm) run(ctx context.Context, mode string, slot time.Time) error {
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	if mode == "initialize" && !strings.HasPrefix(filepath.Base(wd), ".bre-init-") {
		return errors.New("initialization requires isolated wizard staging")
	}
	raw, err := os.ReadFile("board.json")
	if err != nil {
		return err
	}
	var cfg config
	if err = json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	if cfg.GlobalWar || cfg.FalconsEye != (r == "fe") || cfg.IronOx || cfg.InterLORD != nil {
		return errors.New("wrong game configuration")
	}
	if mode == "sync" {
		ctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		return exchangeBoard(ctx, cfg)
	}
	game = filepath.Base(cfg.Game)
	n, err := strconv.Atoi(game)
	if err != nil || n < 1 || n > 255 || strconv.Itoa(n) != game || cfg.Boards[n] == "" {
		return errors.New("invalid game directory")
	}
	if mode != "initialize" && filepath.Join(wd, "drive", game) != cfg.Game {
		// macOS may resolve /tmp to /private/tmp for a scheduled process.
		local, e := os.Stat(filepath.Join(wd, "drive", game))
		target, other := os.Stat(cfg.Game)
		if !filepath.IsAbs(cfg.Game) || e != nil || other != nil || !os.SameFile(local, target) {
			return errors.New("wrong game path")
		}
	}
	play := mode == "play"
	if mode == "initialize" {
		ctx, stop := context.WithTimeout(ctx, 15*time.Second)
		defer stop()
		return r.initialize(ctx)
	}
	if _, err = os.Stat(filepath.Join(cfg.Game, "DATA", "GAME.DAT")); err != nil {
		return err
	}
	var e error
	if _, e = os.Stat("drive/" + game + "/INUSE.FLG"); !os.IsNotExist(e) {
		return errors.New("game in use or interrupted; inspect INUSE.FLG")
	}
	if play {
		id, err := strconv.ParseUint(os.Getenv("BBS_USERID"), 10, 32)
		if err != nil || id == 0 {
			return errors.New("required BBS user ID missing")
		}
		name := "V" + strconv.FormatUint(id, 36)
		mins, _ := strconv.Atoi(os.Getenv("BBS_TIMELEFT"))
		if mins <= 0 {
			return errors.New("no time left")
		}
		if r == "fe" {
			if e = os.WriteFile("needs-recon", nil, 0600); e != nil {
				return e
			}
		}
		if e = os.WriteFile("needs-export", nil, 0600); e != nil {
			return e
		}
		return r.door(ctx, name, min(mins, 30))
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	slog.Info("cycle start")
	transportErr := syncGame(ctx)
	process := r.maintenance
	if r == "fe" {
		process = falconExporter(slot, process)
	}
	return r.cycle(ctx, transportErr, process)
}

func transientExchange(err error) bool {
	var request *url.Error
	return errors.As(err, &request) || errors.Is(err, leaf.ErrBREQueueFull)
}

func (r realm) cycle(ctx context.Context, transportErr error, process func(context.Context, string) error) error {
	// Only network outages and queue backpressure permit offline processing. Local staging, trust
	// and configuration errors still require intervention.
	if transportErr != nil {
		if ctx.Err() != nil || !transientExchange(transportErr) {
			return transportErr
		}
		if _, err := os.Lstat(filepath.Join("drive", game, "INUSE.FLG")); !os.IsNotExist(err) {
			return transportErr
		}
		slog.Warn("exchange deferred, processing local game", "game", r, "error", transportErr)
	}
	day := time.Now().Format("2006-01-02")
	last, e := os.ReadFile("last-day")
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	in, e := os.ReadDir("drive/" + game + "/IN")
	if e != nil {
		return e
	}
	_, pending := os.Stat("needs-export")
	if pending != nil && !os.IsNotExist(pending) {
		return pending
	}
	if string(last) == day && len(in) == 0 && os.IsNotExist(pending) {
		return transportErr
	}
	if r == "fe" {
		if e = archiveFalcon(filepath.Join("drive", game, "IN"), "fe-packets"); e != nil {
			return e
		}
	}
	// Retain the export request if an import succeeds but its reply fails.
	if e = os.WriteFile("needs-export", nil, 0600); e != nil {
		return e
	}
	if r == "fe" {
		_, recon := os.Stat("needs-recon")
		if recon != nil && !os.IsNotExist(recon) {
			return recon
		}
		if string(last) != day || recon == nil {
			if e = process(ctx, "recon"); e != nil {
				return e
			}
			if recon == nil {
				if e = os.Remove("needs-recon"); e != nil {
					return e
				}
			}
		}
	}
	if string(last) != day {
		if e = process(ctx, "planetary"); e != nil {
			return e
		}
		if len(in) > 0 {
			recordImport(string(r))
		}
		if e = os.WriteFile("last-day", []byte(day), 0600); e != nil {
			return e
		}
	} else {
		if e = process(ctx, "inbound"); e != nil {
			return e
		}
		if len(in) > 0 {
			recordImport(string(r))
		}
		if e = process(ctx, "outbound"); e != nil {
			return e
		}
	}
	if transportErr != nil {
		return transportErr
	}
	if e = syncGame(ctx); e != nil {
		return e
	}
	if e = os.Remove("needs-export"); e != nil {
		return e
	}
	slog.Info("cycle complete")
	return nil
}

// Share the cycle deadline so cancellation unwinds the game reservation.
func syncGame(ctx context.Context) error {
	return exchange(ctx, "board.json")
}

func dos(ctx context.Context, serial, command string) (*exec.Cmd, error) {
	cfg := "[cpu]\ncpu_cycles=60000\n[serial]\nserial1=" + serial + "\n"
	if e := os.WriteFile("dos.conf", []byte(cfg), 0600); e != nil {
		return nil, e
	}
	bin, err := os.ReadFile("dosbox.path")
	if err != nil {
		return nil, err
	}
	p := exec.CommandContext(ctx, strings.TrimSpace(string(bin)), "-conf", "dos.conf", "-c", "mount c drive", "-c", "c:", "-c", "config -securemode", "-c", "cd "+game, "-c", command, "-c", "exit")
	p.Env = append(os.Environ(), "SDL_VIDEODRIVER=dummy", "SDL_AUDIODRIVER=dummy")
	p.Stderr = io.Discard
	return p, p.Start()
}
func (r realm) maintenance(ctx context.Context, mode string) error {
	slog.Info("maintenance", "game", r, "mode", mode)
	prefix := ""
	if mode == "reset" {
		prefix = "init.com\r\n"
	}
	if e := os.WriteFile("drive/"+game+"/CYCLE.BAT", []byte(prefix+string(r)+" "+mode+" /detailed\r\nif errorlevel 1 goto fail\r\necho done > c:\\DONE\r\n:fail\r\nexit\r\n"), 0600); e != nil {
		return e
	}
	if e := os.Remove("drive/DONE"); e != nil && !os.IsNotExist(e) {
		return e
	}
	p, e := dos(ctx, "disabled", "cycle")
	if e != nil {
		return e
	}
	if e = p.Wait(); e != nil {
		return e
	}
	if _, e = os.Stat("drive/DONE"); e != nil {
		return fmt.Errorf("%s failed: %w", mode, e)
	}
	return nil
}
func (r realm) door(ctx context.Context, name string, mins int) error {
	drop := fmt.Sprintf("%s\r\n1\r\n1\r\n24\r\n38400\r\n1\r\n%d\r\n%s\r\n", name, mins, name)
	if e := os.WriteFile("drive/"+game+"/DOORFILE.SR", []byte(drop), 0600); e != nil {
		return e
	}
	return serialDoor(ctx, string(r))
}

func serialDoor(ctx context.Context, command string) error {
	return serialSession(ctx, command, dos, "cp437")
}
func serialSession(ctx context.Context, command string, start func(context.Context, string, string) (*exec.Cmd, error), charset string) error {
	l, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		return e
	}
	defer func() { _ = l.Close() }()
	p, e := start(ctx, fmt.Sprintf("nullmodem server:127.0.0.1 port:%d transparent:1 rxdelay:2", l.Addr().(*net.TCPAddr).Port), command)
	if e != nil {
		return e
	}
	_ = l.SetDeadline(time.Now().Add(5 * time.Second))
	stop := context.AfterFunc(ctx, func() { _ = l.Close() })
	c, e := l.AcceptTCP()
	stop()
	if e != nil {
		_ = p.Process.Kill()
		_ = p.Wait()
		return e
	}
	defer func() { _ = c.Close() }()
	_ = l.Close()
	input, output := pitStreams(charset, os.Stdin, c)
	go func() { _, _ = io.Copy(c, input); _ = c.CloseWrite() }()
	_, _ = io.Copy(os.Stdout, output)
	return p.Wait()
}

// The wizard mounts only the disposable, freshly populated staging tree.
// INIT.COM queues Enter, Escape and N (decline coordinator league reset).
// Rebuild with nasm -f bin testdata/reset.asm and compare with the bytes here.
func (r realm) initialize(ctx context.Context) error {
	dir := filepath.Join("drive", game)
	if _, err := os.Lstat(filepath.Join(dir, "DATA")); !os.IsNotExist(err) {
		return errors.New("refusing reset of existing data")
	}
	keys := []byte{0xba, 0xd, 0x1, 0xb8, 0x1c, 0x25, 0xcd, 0x21, 0xba, 0x3f, 0x1, 0xcd, 0x27, 0x2e, 0xfe, 0xe, 0x34, 0x1, 0x75, 0x1f, 0x2e, 0xc6, 0x6, 0x34, 0x1, 0x6, 0x60, 0x1e, 0xe, 0x1f, 0x8b, 0x36, 0x35, 0x1, 0xad, 0x85, 0xc0, 0x74, 0xa, 0x89, 0x36, 0x35, 0x1, 0x89, 0xc1, 0xb4, 0x5, 0xcd, 0x16, 0x1f, 0x61, 0xcf, 0x11, 0x37, 0x1, 0xd, 0x1c, 0x1b, 0x1, 0x6e, 0x31, 0x0, 0x0}
	// FE asks for reset confirmation before the editor. Keep the final
	// No response so installation cannot reset the rest of a league.
	if r == "fe" {
		keys[len(keys)-8], keys[len(keys)-7] = 'y', 0x15
	}
	if err := os.WriteFile(filepath.Join(dir, "INIT.COM"), keys, 0600); err != nil {
		return err
	}
	if err := r.maintenance(ctx, "reset"); err != nil {
		return err
	}
	info, err := os.Stat(filepath.Join(dir, "DATA", "GAME.DAT"))
	if err != nil || info.Size() == 0 {
		return fmt.Errorf("%s did not create GAME.DAT", r)
	}
	return nil
}
