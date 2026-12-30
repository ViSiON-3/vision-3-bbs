package interbbs

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func pitDrop(name string, node, minutes int) []byte {
	now := time.Now().Format("01/02/06")
	n := strconv.Itoa(node)
	lines := []string{"COM1:", "38400", "8", n, "38400", "Y", "Y", "Y", "Y", name, "Local", "", "", "", "30", "1", now, strconv.Itoa(minutes * 60), strconv.Itoa(minutes), "GR", "24", "N", n, "1", "01/01/38", "1", "Z", "1", "0", "0", "0", "01/01/90", "C:\\", "C:\\", "Sysop", name, "00:00", "Y", "Y", "Y", "7", "0", now, "00:00", "00:00", "0", "0", "0", "0", "", "0", "0"}
	return []byte(strings.Join(lines, "\r\n") + "\r\n")
}

func (s *pitSession) launch(ctx context.Context, entry chan struct{}, node, minutes int) error {
	// Concurrent PIT startup can stall before the multiline menu.
	select {
	case entry <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	entered := false
	defer func() {
		if !entered {
			<-entry
		}
	}()
	dir, e := os.MkdirTemp(".", "caller")
	if e != nil {
		return e
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if e = os.WriteFile(filepath.Join(dir, "DOOR.SYS"), pitDrop(s.name, node, minutes), 0600); e != nil {
		return e
	}
	ln, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		return e
	}
	defer func() { _ = ln.Close() }()
	cfg := filepath.Join(dir, "pit.conf")
	conf := fmt.Sprintf(`[sdl]
output=surface
[dosbox]
startbanner=false
[dos]
share=true
[cpu]
cycles=fixed 25000
[mixer]
nosound=true
[serial]
serial1=nullmodem server:127.0.0.1 port:%d transparent:1 rxdelay:2
`, ln.Addr().(*net.TCPAddr).Port)
	if e = os.WriteFile(cfg, []byte(conf), 0600); e != nil {
		return e
	}
	cmd := exec.CommandContext(ctx, "dosbox-x", "-fastlaunch", "-conf", cfg, "-c", "mount c "+filepath.Base(dir), "-c", "mount d drive", "-c", "d:", "-c", "config -securemode", "-c", "cd pit4", "-c", fmt.Sprintf("pit /node=%d", node), "-c", "exit")
	cmd.Env = append(os.Environ(), "SDL_VIDEODRIVER=dummy", "SDL_AUDIODRIVER=dummy")
	if e = cmd.Start(); e != nil {
		return e
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	_ = ln.SetDeadline(time.Now().Add(10 * time.Second))
	conn, e := ln.Accept()
	if e != nil {
		return e
	}
	_ = ln.Close()
	defer func() { _ = conn.Close() }()
	context.AfterFunc(ctx, func() { _ = conn.Close() })
	s.mu.Lock()
	s.serial = conn
	s.mu.Unlock()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Minute))
	var banner []byte
	buf := make([]byte, 4096)
	for {
		n, e := conn.Read(buf)
		if n > 0 {
			s.output(buf[:n])
			if !entered {
				banner = append(banner, buf[:n]...)
				if bytes.Contains(banner, []byte("Multiline Chat/Arena")) {
					entered = true
					<-entry
					_ = conn.SetReadDeadline(time.Time{})
				}
				banner = banner[max(0, len(banner)-64):]
			}
		}
		if e != nil {
			if e == io.EOF {
				return nil
			}
			return e
		}
	}
}
