package interbbs

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/creack/pty"
	"golang.org/x/term"
)

// StartOxDosemu launches a fixed Iron Ox operation on an isolated C drive.
// The caller owns the returned command and must wait for it.
func StartOxDosemu(ctx context.Context, base, bin, mode string) (*OxProcess, error) {
	if runtime.GOOS != "linux" || !filepath.IsAbs(bin) {
		return nil, errors.New("use an absolute DOSEMU2 binary path on Linux")
	}
	return startOxPTY(ctx, base, bin, mode, os.Stdin, os.Stdout)
}

// OxProcess owns the emulator and its terminal output stream.
type OxProcess struct {
	cmd     *exec.Cmd
	drained <-chan struct{}
}

// Wait reaps the emulator and allows the terminal to flush its last output.
func (p *OxProcess) Wait() error {
	err := p.cmd.Wait()
	select {
	case <-p.drained:
		return err
	case <-time.After(2 * time.Second):
		return errors.Join(err, errors.New("timed out draining DOS terminal"))
	}
}

func startOxPTY(ctx context.Context, base, bin, mode string, stdin io.Reader, stdout io.Writer) (*OxProcess, error) {
	drive := filepath.Join(base, "drive")
	// The 3.10 startup screen can block before it opens COM1. Queue
	// one local BIOS space, never a keystroke on the caller's stream.
	// Rebuild with nasm -DTAP -f bin ../configeditor/testdata/oxreset.asm.
	const tap = "ba0d01b81c25cd21ba3b01cd272efe0e3401751f2ec60634010a601e0e1f8b363501ad85c0740a8936350189c1b405cd161f61cf37370120390000"
	body := "@echo off\r\nC:\r\n"
	if mode != "reset" {
		code, err := hex.DecodeString(tap)
		if err != nil {
			return nil, err
		}
		if err = os.WriteFile(filepath.Join(drive, "V3TAP.COM"), code, 0600); err != nil {
			return nil, err
		}
		body += "C:\\V3TAP.COM\r\n"
	}
	switch mode {
	case "play":
		body += "echo V3OXREADY>COM1\r\nOX\\IRONOX /n:0\r\n"
	case "reset":
		body += "cd \\OX\r\nC:\\INIT.COM\r\nIRONOX RESET\r\n"
	case "maint", "planetary":
		body += "cd \\OX\r\nIRONOX " + strings.ToUpper(mode) + "\r\n"
	default:
		return nil, errors.New("invalid Iron Ox operation")
	}
	return startDOSPTY(ctx, base, drive, bin, body, mode == "play", false, stdin, stdout)
}

func startDOSPTY(ctx context.Context, base, drive, bin, body string, play, interpret bool, stdin io.Reader, stdout io.Writer) (*OxProcess, error) {
	if e := os.WriteFile(filepath.Join(drive, "V3OX.BAT"), []byte(body+"D:\\DOSEMU\\EXITEMU\r\n"), 0600); e != nil {
		return nil, e
	}
	rc := filepath.Join(base, "dosemurc")
	var settings []byte
	if play {
		settings = []byte("$_com1 = \"virtual\"\n")
	}
	// Turbo Pascal CRT calibration overflows under DOSEMU2's JIT.
	if interpret {
		settings = append(settings, []byte("$_cpu_vm = \"emulated\"\n$_cpuemu = (1)\n")...)
	}
	if e := os.WriteFile(rc, settings, 0600); e != nil {
		return nil, e
	}
	args := []string{"-t", "-f", rc, "--Fdrive_c", drive, "-E", `C:\V3OX.BAT`, "-o", filepath.Join(base, "dosemu.log")}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = drive
	cmd.Env = append(os.Environ(), "DOSEMU_QUIET=1", "TERM=xterm")
	master, e := pty.StartWithSize(cmd, &pty.Winsize{Rows: 25, Cols: 80})
	if e != nil {
		return nil, e
	}
	if _, e = term.MakeRaw(int(master.Fd())); e != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = master.Close()
		return nil, e
	}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		defer func() { _ = master.Close() }()
		if !play {
			_, _ = io.Copy(io.Discard, master)
			return
		}
		// Drop boot diagnostics and keep callers away from the DOS prompt.
		reader := bufio.NewReader(master)
		for {
			line, err := reader.ReadSlice('\n')
			if err != nil {
				return
			}
			if bytes.Contains(line, []byte("V3OXREADY")) {
				break
			}
		}
		input, output := pitStreams(os.Getenv("BBS_CHARSET"), stdin, reader)
		go func() { _, _ = io.Copy(oxTTY{master}, input) }()
		_, _ = io.Copy(stdout, output)
	}()
	return &OxProcess{cmd, drained}, nil
}

type oxTTY struct{ io.Writer }

func (w oxTTY) Write(data []byte) (int, error) {
	// Ctrl-C and Ctrl-^ can escape the batch file or the emulator.
	filtered := bytes.ReplaceAll(bytes.ReplaceAll(data, []byte{3}, nil), []byte{30}, nil)
	if _, err := w.Writer.Write(filtered); err != nil {
		return 0, err
	}
	return len(data), nil
}
