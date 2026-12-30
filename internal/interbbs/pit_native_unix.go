//go:build darwin || linux

package interbbs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func pitSockets() (net.Conn, *os.File, error) {
	syscall.ForkLock.RLock()
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err == nil {
		syscall.CloseOnExec(pair[0])
		syscall.CloseOnExec(pair[1])
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return nil, nil, err
	}
	host := os.NewFile(uintptr(pair[0]), "host")
	game := os.NewFile(uintptr(pair[1]), "game")
	conn, err := net.FileConn(host)
	_ = host.Close()
	if err != nil {
		_ = game.Close()
		return nil, nil, err
	}
	return conn, game, nil
}

func (s *pitSession) launchNative(ctx context.Context, node, minutes int) error {
	base, err := os.Getwd()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(base, "caller")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	// ExtraFiles starts at descriptor 3. OpenDoors accepts a raw socket in DOOR.SYS.
	drop := bytes.Replace(pitDrop(s.name, node, minutes), []byte("COM1:"), []byte("COM0:SOCKET3"), 1)
	if err = os.WriteFile(filepath.Join(dir, "DOOR.SYS"), drop, 0600); err != nil {
		return err
	}
	conn, game, err := pitSockets()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	// OpenDoors limits the path including DOOR.SYS and its terminator to 60 bytes.
	cmd := exec.CommandContext(ctx, filepath.Join(base, "native", "pit"), fmt.Sprintf("/NODE=%d", node), "/PATH="+filepath.Join("..", filepath.Base(dir)), "/NOMUSIC")
	cmd.Dir = filepath.Join(base, "native")
	cmd.ExtraFiles = []*os.File{game}
	cmd.Env = append(os.Environ(), "OPENDOORS_LOCAL_DISPLAY=off", "DOORDROP_INI=", "BBSDEV_DRP=")
	cmd.Stderr = os.Stderr
	err = cmd.Start()
	_ = game.Close()
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.serial = conn
	s.mu.Unlock()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	buf := make([]byte, 4096)
	for {
		n, e := conn.Read(buf)
		if n > 0 {
			s.output(buf[:n])
		}
		if e != nil {
			if e != io.EOF {
				_ = cmd.Process.Kill()
				return errors.Join(e, cmd.Wait())
			}
			return cmd.Wait()
		}
	}
}
