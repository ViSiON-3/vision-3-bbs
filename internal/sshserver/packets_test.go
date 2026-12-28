package sshserver

import (
	"bytes"
	"errors"
	"io"
	"net"
	"testing"

	"github.com/gliderlabs/ssh"
	gossh "golang.org/x/crypto/ssh"
)

var errLineGone = errors.New("line gone")

// packetLog records each write it is given; failAt, if not 0, is the write
// that fails.
type packetLog struct {
	packets [][]byte
	failAt  int
}

func (l *packetLog) write(p []byte) (int, error) {
	if l.failAt != 0 && len(l.packets)+1 == l.failAt {
		return 0, errLineGone
	}
	l.packets = append(l.packets, bytes.Clone(p))
	return len(p), nil
}

// loggedSession and loggedChannel are a session and its raw channel that
// only write.
type loggedSession struct {
	ssh.Session
	packetLog
}

func (s *loggedSession) Write(p []byte) (int, error)             { return s.write(p) }
func (s *loggedSession) Pty() (ssh.Pty, <-chan ssh.Window, bool) { return ssh.Pty{}, nil, true }

type loggedChannel struct {
	gossh.Channel
	packetLog
}

func (c *loggedChannel) Write(p []byte) (int, error) { return c.write(p) }

func checkPackets(t *testing.T, got [][]byte, want []byte) {
	t.Helper()
	if joined := bytes.Join(got, nil); !bytes.Equal(joined, want) {
		t.Errorf("sent %d bytes that differ from the %d written", len(joined), len(want))
	}
	for i, p := range got {
		if len(p) == 0 || len(p) > maxPacket {
			t.Errorf("packet %d has %d bytes; want 1 to %d", i, len(p), maxPacket)
		}
	}
}

func TestWriteSmallPackets(t *testing.T) {
	cases := map[string][]byte{
		"empty":            {},
		"one byte":         []byte("x"),
		"exactly one":      bytes.Repeat([]byte("x"), maxPacket),
		"one over":         bytes.Repeat([]byte("x"), maxPacket+1),
		"a picture":        bytes.Repeat([]byte("#1!80~-"), 5000),
		"only returns":     bytes.Repeat([]byte("\r"), maxPacket*2+7),
		"newline at split": append(bytes.Repeat([]byte("x"), maxPacket-1), "\r\nrest"...),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			var l packetLog
			n, err := writeSmallPackets(data, l.write)
			if n != len(data) || err != nil {
				t.Fatalf("got %d, %v; want %d, nil", n, err, len(data))
			}
			checkPackets(t, l.packets, data)
		})
	}
}

// gliderlabs turns a lone \n into \r\n, so a \r\n cut in two would reach the
// caller as \r\r\n.
func TestWriteSmallPacketsKeepsLineEndsWhole(t *testing.T) {
	for _, end := range []string{"\r\n", "\r\r\n"} {
		for before := maxPacket - 3; before <= maxPacket; before++ {
			var l packetLog
			data := append(bytes.Repeat([]byte("x"), before), end+"rest"...)
			if _, err := writeSmallPackets(data, l.write); err != nil {
				t.Fatal(err)
			}
			checkPackets(t, l.packets, data)
			for i, p := range l.packets[1:] {
				if p[0] == '\n' {
					t.Errorf("%q after %d bytes: packet %d starts with its newline", end, before, i+1)
				}
			}
		}
	}
}

// The same for a run of returns that fills a packet before its newline.
func TestWriteSmallPacketsKeepsLastReturnWithNewline(t *testing.T) {
	for _, returns := range []int{maxPacket - 1, maxPacket, maxPacket + 1, maxPacket * 2} {
		var l packetLog
		data := append(bytes.Repeat([]byte("\r"), returns), "\nrest"...)
		if _, err := writeSmallPackets(data, l.write); err != nil {
			t.Fatal(err)
		}
		checkPackets(t, l.packets, data)
		for i, p := range l.packets {
			if p[0] == '\n' {
				t.Errorf("%d returns: packet %d starts with the newline", returns, i)
			}
		}
	}
}

func TestWriteSmallPacketsStopsAtError(t *testing.T) {
	l := packetLog{failAt: 3}
	n, err := writeSmallPackets(bytes.Repeat([]byte("x"), maxPacket*5), l.write)
	if n != maxPacket*2 || !errors.Is(err, errLineGone) {
		t.Fatalf("got %d, %v; want %d, %v", n, err, maxPacket*2, errLineGone)
	}
}

func TestWriteSmallPacketsStopsAtShortWrite(t *testing.T) {
	calls := 0
	n, err := writeSmallPackets(bytes.Repeat([]byte("x"), maxPacket*3), func([]byte) (int, error) {
		calls++
		return 10, nil
	})
	if n != 10 || calls != 1 || !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("got %d, %v after %d writes; want 10, %v after 1", n, err, calls, io.ErrShortWrite)
	}
}

// Screens and file transfers each have their own way out to the caller; both
// must send small packets.
func TestSessionSendsSmallPackets(t *testing.T) {
	data := bytes.Repeat([]byte("#1!80~-"), 5000)
	t.Run("screen", func(t *testing.T) {
		s := &loggedSession{}
		if n, err := WrapSession(s).Write(data); n != len(data) || err != nil {
			t.Fatalf("got %d, %v", n, err)
		}
		checkPackets(t, s.packets, data)
	})
	t.Run("transfer", func(t *testing.T) {
		ch := &loggedChannel{}
		bs := &BBSSession{Session: &loggedSession{}, rawCh: ch}
		bs.SetTransferActive(true)
		if n, err := bs.RawWrite(data); n != len(data) || err != nil {
			t.Fatalf("got %d, %v", n, err)
		}
		checkPackets(t, ch.packets, data)
	})
}

// A real client on a real connection: every byte of a transfer and of a
// screen arrives, in order.
func TestSmallPacketsOverSSH(t *testing.T) {
	binary := make([]byte, 1<<20)
	for i := range binary {
		binary[i] = byte(i * 7 >> 3)
	}
	screen := bytes.Repeat([]byte("line one\nline two\r\n\x1b[31m#1!80~-"), 3000)

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &ssh.Server{Handler: func(s ssh.Session) {
		bs := WrapSession(s)
		_, _ = bs.Write(screen)
		bs.SetTransferActive(true)
		_, _ = bs.RawWrite(binary)
	}}
	go func() { _ = srv.Serve(l) }()
	defer func() { _ = srv.Close() }()

	client, err := gossh.Dial("tcp", l.Addr().String(), &gossh.ClientConfig{
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // the server is this test
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	sess, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.RequestPty("syncterm", 25, 80, gossh.TerminalModes{}); err != nil {
		t.Fatal(err)
	}
	got, err := sess.Output("")
	if err != nil {
		t.Fatal(err)
	}
	if want := append(normalizeNewlines(screen), binary...); !bytes.Equal(got, want) {
		t.Fatalf("the client got %d bytes that differ from the %d expected", len(got), len(want))
	}
}
