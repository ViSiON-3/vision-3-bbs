package interbbs

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/transform"
)

type pitInvite struct {
	Address     string
	Certificate []byte
	Board       int
	Token       []byte
}
type pitHost struct {
	SRE               bool `json:",omitempty"`
	Native            bool `json:",omitempty"`
	Address           string
	Certificate, Seed []byte
	Tokens            [][]byte
}

func (p pitInvite) clientFor(kind string) (*tls.Config, error) {
	host, port, e := net.SplitHostPort(p.Address)
	n, _ := strconv.Atoi(port)
	if e != nil || host == "" || net.ParseIP(host).IsUnspecified() || n < 1 || n > 65535 || len(p.Token) != 32 || p.Board < 1 || p.Board > 3 {
		return nil, errors.New("invalid shared game invitation")
	}
	cert, e := x509.ParseCertificate(p.Certificate)
	if e != nil {
		return nil, e
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	if _, e = cert.Verify(x509.VerifyOptions{Roots: pool, DNSName: kind + ".invalid"}); e != nil {
		return nil, e
	}
	return &tls.Config{RootCAs: pool, ServerName: kind + ".invalid", MinVersion: tls.VersionTLS13}, nil
}

// PitFiles prepares private host and board credentials or validates a join invitation.
func PitFiles(address string, invite []byte) (map[string][]byte, error) {
	return pitFiles(address, invite, false)
}

func pitFiles(address string, invite []byte, native bool) (map[string][]byte, error) {
	return sharedFiles("pit", address, invite, native)
}
func sharedFiles(kind, address string, invite []byte, native bool) (map[string][]byte, error) {
	files := map[string][]byte{}
	if address == "" {
		var p pitInvite
		if e := json.Unmarshal(invite, &p); e != nil {
			return nil, e
		}
		if _, e := p.clientFor(kind); e != nil {
			return nil, e
		}
		files["play.json"] = invite
		return files, nil
	}
	pub, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		return nil, e
	}
	now := time.Now()
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{kind + ".invalid"}, NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(10, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, key)
	if e != nil {
		return nil, e
	}
	h := pitHost{SRE: kind == "sre", Native: native, Address: address, Certificate: der, Seed: key.Seed()}
	for i := 1; i <= 3; i++ {
		token := make([]byte, 32)
		rand.Read(token)
		h.Tokens = append(h.Tokens, token)
		p := pitInvite{address, der, i, token}
		if _, e = p.clientFor(kind); e != nil {
			return nil, e
		}
		name := fmt.Sprintf("invite%d.json", i)
		if i == 1 {
			name = "play.json"
		}
		files[name], _ = json.MarshalIndent(p, "", "  ")
	}
	files["host.json"], _ = json.MarshalIndent(h, "", "  ")
	return files, nil
}

// The fixed-size, big-endian login precedes the raw bidirectional serial stream.
type pitLogin struct {
	Board   uint8
	Token   [32]byte
	User    uint32
	Minutes uint16
}

func pitMinutes(value string) uint16 {
	minutes, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0
	}
	if minutes > 1440 {
		return 1440
	}
	return uint16(minutes)
}

func runShared(kind, mode string) error {
	b, e := os.ReadFile(mode + ".json")
	if e != nil {
		return e
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if mode == "host" {
		var h pitHost
		if e = json.Unmarshal(b, &h); e != nil {
			return e
		}
		if h.SRE != (kind == "sre") {
			return errors.New("wrong game host file")
		}
		return h.serve(ctx)
	}
	var p pitInvite
	if e = json.Unmarshal(b, &p); e != nil {
		return e
	}
	cfg, e := p.clientFor(kind)
	if e != nil {
		return e
	}
	id, parseErr := strconv.ParseUint(os.Getenv("BBS_USERID"), 10, 32)
	mins := pitMinutes(os.Getenv("BBS_TIMELEFT"))
	if parseErr != nil || id == 0 || mins == 0 {
		return errors.New("invalid shared game caller or time limit")
	}
	c, e := tls.DialWithDialer(&net.Dialer{Timeout: 10 * time.Second}, "tcp", p.Address, cfg)
	if e != nil {
		return e
	}
	defer func() { _ = c.Close() }()
	if e = binary.Write(c, binary.BigEndian, pitLogin{uint8(p.Board), [32]byte(p.Token), uint32(id), mins}); e != nil {
		return e
	}
	input, output := pitStreams(os.Getenv("BBS_CHARSET"), os.Stdin, c)
	go func() { _, _ = io.Copy(c, input); stop() }()
	context.AfterFunc(ctx, func() { _ = c.Close() })
	_, e = io.Copy(os.Stdout, output)
	return e
}

// Keep replay and host traffic in DOS encoding across terminal changes.
func pitStreams(charset string, input, output io.Reader) (io.Reader, io.Reader) {
	if charset != "UTF-8" {
		return input, output
	}
	return transform.NewReader(input, encoding.ReplaceUnsupported(charmap.CodePage437.NewEncoder())), charmap.CodePage437.NewDecoder().Reader(output)
}

type pitHub struct {
	sre, maintaining bool
	native           bool
	mu               sync.Mutex
	nodes            [3]*pitSession
	entry            chan struct{}
}

// A session owns a node until the game exits. Only the authenticated peer can
// change during a reconnect. The hub lock never covers network I/O.
type pitSession struct {
	name   string
	mu     sync.Mutex
	peer   net.Conn
	epoch  int
	serial net.Conn
	replay []byte
	cancel context.CancelFunc
}

func (h pitHost) serve(ctx context.Context) error {
	if len(h.Seed) != 32 || len(h.Tokens) != 3 {
		return errors.New("invalid host credentials")
	}
	lock := "pit.lock"
	if h.SRE {
		lock = "sre.lock"
		if err := checkSRE(".", h.Native); err != nil {
			return err
		}
	} else if h.Native {
		if e := checkNativePit("."); e != nil {
			return e
		}
	} else if _, e := exec.LookPath("dosbox-x"); e != nil {
		return e
	} else if _, e := os.Stat("drive/PIT4/PIT.EXE"); e != nil {
		return e
	}
	release, e := reserve(lock)
	if e != nil {
		return e
	}
	defer release()
	cert := tls.Certificate{Certificate: [][]byte{h.Certificate}, PrivateKey: ed25519.NewKeyFromSeed(h.Seed)}
	ln, e := tls.Listen("tcp", h.Address, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13})
	if e != nil {
		return e
	}
	defer func() { _ = ln.Close() }()
	return h.accept(ctx, ln)
}

func (h pitHost) accept(ctx context.Context, ln net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	context.AfterFunc(ctx, func() { _ = ln.Close() })
	hub := &pitHub{sre: h.SRE, native: h.Native, entry: make(chan struct{}, 1)}
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()
	if h.SRE {
		wg.Add(1)
		go func() { defer wg.Done(); hub.scheduleSRE(ctx) }()
	}
	slots := make(chan struct{}, 24)
	for {
		c, e := ln.Accept()
		if e != nil {
			if ctx.Err() != nil {
				return nil
			}
			return e
		}
		select {
		case slots <- struct{}{}:
		default:
			_ = c.Close()
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			defer func() { _ = c.Close() }()
			_ = c.SetDeadline(time.Now().Add(10 * time.Second))
			var l pitLogin
			if binary.Read(c, binary.BigEndian, &l) != nil || !h.valid(l) {
				return
			}
			_ = c.SetDeadline(time.Time{})
			hub.attach(ctx, c, l, &wg)
		}()
	}
}

func (h pitHost) valid(l pitLogin) bool {
	return l.Board > 0 && int(l.Board) <= len(h.Tokens) && l.User > 0 && l.Minutes > 0 && l.Minutes <= 1440 && subtle.ConstantTimeCompare(l.Token[:], h.Tokens[l.Board-1]) == 1
}

func (h *pitHub) attach(ctx context.Context, c net.Conn, l pitLogin, wg *sync.WaitGroup) {
	name := fmt.Sprintf("B%dU%d", l.Board, l.User)
	h.mu.Lock()
	var s *pitSession
	free := -1
	for i, v := range h.nodes {
		if h.sre && (i > 0 || h.maintaining) {
			break
		}
		if v == nil && free < 0 {
			free = i
		}
		if v != nil && v.name == name {
			s = v
		}
	}
	if s == nil && free >= 0 {
		run, cancel := context.WithTimeout(ctx, time.Duration(l.Minutes)*time.Minute)
		s = &pitSession{name: name, cancel: cancel}
		h.nodes[free] = s
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer cancel()
			var e error
			if h.sre {
				e = runGalaxy(run, h.native, s, int(l.Minutes), time.Now())
			} else if h.native {
				e = s.launchNative(run, free+1, int(l.Minutes))
			} else {
				e = s.launch(run, h.entry, free+1, int(l.Minutes))
			}
			if e != nil {
				slog.Warn("shared session ended", "player", name, "error", e)
				s.output([]byte("\r\nGame session ended.\r\n"))
			}
			s.mu.Lock()
			if s.peer != nil {
				_ = s.peer.Close()
			}
			s.cancel = nil
			s.mu.Unlock()
			h.mu.Lock()
			h.nodes[free] = nil
			h.mu.Unlock()
		}()
	}
	h.mu.Unlock()
	if s == nil {
		if h.sre {
			_, _ = fmt.Fprint(c, "\r\nSRE busy. One player per galaxy. Please try again later.\r\n")
		} else {
			_, _ = fmt.Fprint(c, "\r\nAll Pit nodes busy.\r\n")
		}
		return
	}
	s.mu.Lock()
	if s.peer != nil || s.cancel == nil {
		s.mu.Unlock()
		_, _ = fmt.Fprint(c, "\r\nSession busy.\r\n")
		return
	}
	s.peer = c
	if s.serial == nil && h.sre {
		s.send([]byte("\r\nWaiting for Solar Realms Elite.\r\n"))
	} else if s.serial == nil {
		if h.native {
			s.send([]byte("\r\nWaiting for The Pit.\r\n"))
		} else {
			s.send([]byte("\r\nWaiting for The Pit. Players enter one at a time.\r\n"))
		}
	}
	s.send(s.replay)
	s.mu.Unlock()
	buf := make([]byte, 1024)
	for {
		n, e := c.Read(buf)
		s.mu.Lock()
		if n > 0 && s.serial != nil {
			_ = s.serial.SetWriteDeadline(time.Now().Add(3 * time.Second))
			_, _ = s.serial.Write(buf[:n])
		}
		if e != nil {
			s.peer = nil
			s.epoch++
			epoch := s.epoch
			time.AfterFunc(90*time.Second, func() {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.epoch == epoch && s.peer == nil && s.cancel != nil {
					s.cancel()
				}
			})
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
	}
}

func (s *pitSession) send(b []byte) {
	if s.peer != nil && len(b) > 0 {
		_ = s.peer.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, e := s.peer.Write(b); e != nil {
			_ = s.peer.Close()
		}
	}
}
func (s *pitSession) output(b []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replay = append(s.replay, b...)
	if len(s.replay) > 65536 {
		s.replay = s.replay[len(s.replay)-65536:]
	}
	s.send(b)
}
