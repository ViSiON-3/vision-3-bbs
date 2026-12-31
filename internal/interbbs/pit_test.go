package interbbs

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestPitCannotAuthenticateAsAnotherBoard(t *testing.T) {
	for _, s := range []string{"host", "127.0.0.1:0", ":1", "0.0.0.0:80", ""} {
		if _, e := PitFiles(s, nil); e == nil {
			t.Fatal(s)
		}
	}
	files, err := PitFiles("127.0.0.1:3456", nil)
	if err != nil {
		t.Fatal(err)
	}
	var h pitHost
	if err = json.Unmarshal(files["host.json"], &h); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"play.json", "invite2.json", "invite3.json"} {
		var p pitInvite
		if err = json.Unmarshal(files[name], &p); err != nil {
			t.Fatal(err)
		}
		if _, err = PitFiles("", files[name]); err != nil {
			t.Fatal(err)
		}
		l := pitLogin{uint8(i + 1), [32]byte(p.Token), 1, 20}
		if !h.valid(l) {
			t.Fatal(name)
		}
		l.Board = l.Board%3 + 1
		if h.valid(l) {
			t.Fatal("cross-board token accepted")
		}
	}
	drop := strings.Split(string(pitDrop("B3U1", 2, 17)), "\r\n")
	if len(drop) != 53 || drop[3] != "2" || drop[9] != "B3U1" || drop[17] != "1020" || drop[18] != "17" || drop[35] != drop[9] {
		t.Fatal(drop)
	}
	s := new(pitSession)
	s.output(bytes.Repeat([]byte("a"), 99999))
	s.output([]byte("end"))
	if len(s.replay) != 65536 || !bytes.HasSuffix(s.replay, []byte("end")) {
		t.Fatal("unbounded replay")
	}
}

// The helper exercises the real serial bridge without redistributing DOS software.
func TestPitSerialHelper(t *testing.T) {
	cfg := os.Getenv("PIT_TEST_CONF")
	if cfg == "" {
		return
	}
	b, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	port := regexp.MustCompile("port:([0-9]+)").FindSubmatch(b)[1]
	c, err := net.Dial("tcp", "127.0.0.1:"+string(port))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	b, err = os.ReadFile(filepath.Join(filepath.Dir(cfg), "DOOR.SYS"))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(c, strings.Split(string(b), "\r\n")[9]+" Multiline Chat/Arena")
	_, _ = io.Copy(c, c)
}

func TestPitReconnectPreservesNodeAndRejectsConcurrentTakeover(t *testing.T) {
	t.Run("DOSBox", func(t *testing.T) { testPitReconnect(t, false) })
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		t.Run("native", func(t *testing.T) { testPitReconnect(t, true) })
	}
}

func testPitReconnect(t *testing.T, native bool) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	if native {
		if err := os.Symlink(t.TempDir(), "native"); err != nil {
			t.Fatal(err)
		}
		const fake = `#!/bin/sh
set -eu
drop="${2#/PATH=}/DOOR.SYS"
test "${#drop}" -lt 60
test "$(sed -n '1p' "$drop" | tr -d '\r')" = COM0:SOCKET3
test "$(sed -n '4p' "$drop" | tr -d '\r')" = "${1#/NODE=}"
name=$(sed -n '10p' "$drop" | tr -d '\r')
printf '%s Multiline Chat/Arena' "$name" >&3
exec cat <&3 >&3
`
		if err := os.WriteFile("native/pit", []byte(fake), 0700); err != nil {
			t.Fatal(err)
		}
	} else {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("PIT_TEST_BINARY", exe)
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		if err = os.WriteFile("dosbox-x", []byte("#!/bin/sh\nexport PIT_TEST_CONF=\"$3\"\nexec \"$PIT_TEST_BINARY\" -test.run=^TestPitSerialHelper$\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	files, err := pitFiles(ln.Addr().String(), nil, native)
	if err != nil {
		t.Fatal(err)
	}
	var h pitHost
	if err = json.Unmarshal(files["host.json"], &h); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	cert := tls.Certificate{Certificate: [][]byte{h.Certificate}, PrivateKey: ed25519.NewKeyFromSeed(h.Seed)}
	go func() {
		done <- h.accept(ctx, tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}))
	}()
	defer func() {
		cancel()
		if e := <-done; e != nil {
			t.Error(e)
		}
	}()
	dial := func(board int, user uint32) *tls.Conn {
		p := pitInvite{h.Address, h.Certificate, board, h.Tokens[board-1]}
		cfg, e := p.clientFor("pit")
		if e != nil {
			t.Fatal(e)
		}
		c, e := tls.Dial("tcp", h.Address, cfg)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { _ = c.Close() })
		_ = c.SetDeadline(time.Now().Add(15 * time.Second))
		if e = binary.Write(c, binary.BigEndian, pitLogin{uint8(board), [32]byte(p.Token), user, 1}); e != nil {
			t.Fatal(e)
		}
		return c
	}
	read := func(c net.Conn, want string) {
		t.Helper()
		var buf bytes.Buffer
		for !strings.Contains(buf.String(), want) {
			var b [128]byte
			n, e := c.Read(b[:])
			buf.Write(b[:n])
			if e != nil {
				t.Fatalf("waiting for %q got %q: %v", want, buf.String(), e)
			}
		}
	}
	c := dial(1, 1)
	read(c, "B1U1 Multiline Chat/Arena")
	_, _ = io.WriteString(c, "duel")
	read(c, "duel")
	read(dial(1, 1), "Session busy")
	read(dial(2, 1), "B2U1 Multiline Chat/Arena")
	read(dial(3, 1), "B3U1 Multiline Chat/Arena")
	read(dial(1, 2), "All Pit nodes busy")
	// Wait for server EOF after detach before attempting a new login.
	if err := c.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, c); err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
	c = dial(1, 1)
	read(c, "B1U1 Multiline Chat/Arenaduel")
	_, _ = io.WriteString(c, "attack")
	read(c, "attack")
}

func TestPitOldDisconnectCannotExpireNewGracePeriod(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		serial, game := net.Pipe()
		defer func() { _ = serial.Close(); _ = game.Close() }()
		s := &pitSession{name: "B1U1", cancel: cancel, serial: serial, replay: []byte("chat")}
		hub := &pitHub{}
		hub.nodes[0] = s
		disconnect := func() {
			t.Helper()
			peer, client := net.Pipe()
			done := make(chan struct{})
			go func() {
				hub.attach(ctx, peer, pitLogin{Board: 1, User: 1, Minutes: 5}, new(sync.WaitGroup))
				_ = peer.Close()
				close(done)
			}()
			buf := make([]byte, len("chat"))
			if _, err := io.ReadFull(client, buf); err != nil || !bytes.HasSuffix(buf, []byte("chat")) {
				t.Fatal(string(buf), err)
			}
			_ = client.Close()
			<-done
		}
		disconnect()
		time.Sleep(60 * time.Second)
		disconnect()
		time.Sleep(89 * time.Second)
		synctest.Wait()
		if ctx.Err() != nil {
			t.Fatal("earlier disconnect expired a newer session")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if ctx.Err() == nil {
			t.Fatal("abandoned session still running after 90 seconds")
		}
	})
}

func TestPitMinutesCannotWrapAtWireLimit(t *testing.T) {
	for value, want := range map[string]uint16{"": 0, "-1": 0, "0": 0, "1": 1, "1440": 1440, "1441": 1440, "65536": 1440, "18446744073709551616": 0} {
		if got := pitMinutes(value); got != want {
			t.Errorf("pitMinutes(%q) = %d, want %d", value, got, want)
		}
	}
}

func TestPitStreamsPreserveANSIAndTranscodeOnlyUTF8(t *testing.T) {
	raw := "\x1b[31m\xdb\x82\r\n"
	for charset, terminal := range map[string]string{"UTF-8": "\x1b[31m█é\r\n", "CP437": raw, "": raw} {
		input, output := pitStreams(charset, strings.NewReader(terminal), strings.NewReader(raw))
		for stream, want := range map[io.Reader]string{input: raw, output: terminal} {
			b, err := io.ReadAll(stream)
			if err != nil || string(b) != want {
				t.Fatalf("%s got %q, %v want %q", charset, b, err, want)
			}
		}
	}
}

func TestNativePitMatchesDOSNamesAndRejectsAmbiguousConfig(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("native host")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "native")
	configs := filepath.Join(dir, "Config")
	if err := os.MkdirAll(configs, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "pit"), nil)
	nodes := make([]byte, 7025)
	copy(nodes, "PITNOD\x90\x01\x01\x03")
	for i := 1; i <= 3; i++ {
		copy(nodes[11+i*14:], "\x01DEFAULT.CFG")
	}
	write(filepath.Join(dir, "pitnode.lst"), nodes)
	cfg := make([]byte, 341)
	copy(cfg, "PITCFG\x9f\x01")
	write(filepath.Join(configs, "default.cfg"), cfg)
	if err := checkNativePit(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(configs, "DEFAULT.CFG")); !os.IsNotExist(err) {
		return
	}
	write(filepath.Join(configs, "Default.cfg"), cfg)
	if err := checkNativePit(root); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("expected ambiguous config, got %v", err)
	}
	write(filepath.Join(configs, "DEFAULT.CFG"), cfg)
	if err := checkNativePit(root); err != nil {
		t.Fatal(err)
	}
}
