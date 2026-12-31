package sshserver

import (
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gliderlabs/ssh"
	gossh "golang.org/x/crypto/ssh"
)

const testSignInLimit = 300 * time.Millisecond

// limitedServer runs a server with testSignInLimit whose sessions and "sub"
// subsystem echo what they are sent.
func limitedServer(t *testing.T) string {
	t.Helper()
	echo := func(s ssh.Session) { _, _ = io.Copy(s, s) }
	srv, err := NewServer(Config{
		HostKeyPath:       writeTestHostKey(t),
		SignInLimit:       testSignInLimit,
		SessionHandler:    echo,
		PasswordHandler:   func(ssh.Context, string) bool { return true },
		SubsystemHandlers: map[string]func(ssh.Session){"sub": echo},
	})
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.inner.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	return l.Addr().String()
}

func dialTest(t *testing.T, addr string) *gossh.Client {
	t.Helper()
	c, err := gossh.Dial("tcp", addr, &gossh.ClientConfig{
		User: "ann", Auth: []gossh.AuthMethod{gossh.Password("x")},
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // the server is this test
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// A connection that never says anything is closed at the limit, not before.
func TestSignInLimitClosesSilentConnection(t *testing.T) {
	c, err := net.Dial("tcp", limitedServer(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	began := time.Now()
	if err := c.SetReadDeadline(began.Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(io.Discard, c) // the version line and key exchange, then the end
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("still open long past the limit")
	}
	if took := time.Since(began); took < testSignInLimit/2 {
		t.Errorf("closed after %v, before the limit", took)
	}
}

// Any password gets in, so one that signs in and then opens nothing is
// closed too.
func TestSignInLimitClosesClientWithoutSession(t *testing.T) {
	c := dialTest(t, limitedServer(t))
	gone := make(chan struct{})
	go func() { _ = c.Wait(); close(gone) }()
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Fatal("still open long past the limit")
	}
}

// A caller on the board isn't cut off by it.
func TestSignInLimitLeavesSessionsAlone(t *testing.T) {
	for name, start := range map[string]func(*gossh.Session) error{
		"session":   (*gossh.Session).Shell,
		"subsystem": func(s *gossh.Session) error { return s.RequestSubsystem("sub") },
	} {
		t.Run(name, func(t *testing.T) {
			sess, err := dialTest(t, limitedServer(t)).NewSession()
			if err != nil {
				t.Fatal(err)
			}
			in, err := sess.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			out, err := sess.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := start(sess); err != nil {
				t.Fatal(err)
			}
			time.Sleep(3 * testSignInLimit)
			if _, err := in.Write([]byte("hi")); err != nil {
				t.Fatalf("cut off: %v", err)
			}
			got := make([]byte, 2)
			if _, err := io.ReadFull(out, got); err != nil || string(got) != "hi" {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

// A session doesn't buy a client the right to stay on after it.
func TestSignInLimitAppliesAgainAfterSession(t *testing.T) {
	c := dialTest(t, limitedServer(t))
	for range 2 {
		sess, err := c.NewSession()
		if err != nil {
			t.Fatal(err)
		}
		if err := sess.Shell(); err != nil {
			t.Fatal(err)
		}
		_ = sess.Close()
	}
	gone := make(chan struct{})
	go func() { _ = c.Wait(); close(gone) }()
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Fatal("still open long past the limit")
	}
}

// One that ends by itself takes its timer with it.
func TestSignInLimitStopsWhenClosed(t *testing.T) {
	a, b := net.Pipe()
	defer func() { _ = b.Close() }()
	c := newUnsignedConn(a, time.Hour)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if c.timer.Stop() {
		t.Error("the timer was still running")
	}
}

func TestSignInLimitStaleExpiryCannotCloseActiveOrRearmedConnection(t *testing.T) {
	a, b := net.Pipe()
	defer func() { _ = b.Close() }()
	c := newUnsignedConn(a, time.Hour)
	defer func() { _ = c.Close() }()
	old := c.generation
	if !c.begin() {
		t.Fatal("first session rejected")
	}
	c.expire(old)
	if err := a.SetDeadline(time.Time{}); err != nil {
		t.Fatal("active session disconnected", err)
	}
	c.end()
	c.expire(old)
	if err := a.SetDeadline(time.Time{}); err != nil {
		t.Fatal("old timeout closed rearmed connection", err)
	}
	c.expire(c.generation)
	if c.begin() {
		t.Fatal("session admitted after timeout won")
	}
}

func TestSignInLimitWaitsForLastOverlappingSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, b := net.Pipe()
		defer func() { _ = b.Close() }()
		c := newUnsignedConn(a, time.Second)
		defer func() { _ = c.Close() }()
		c.begin()
		c.begin()
		c.end()
		time.Sleep(2 * time.Second)
		if err := a.SetDeadline(time.Time{}); err != nil {
			t.Fatal("remaining session disconnected", err)
		}
		c.end()
		time.Sleep(time.Second / 2)
		if err := a.SetDeadline(time.Time{}); err != nil {
			t.Fatal("last session did not get a fresh timeout", err)
		}
		time.Sleep(time.Second)
		if err := a.SetDeadline(time.Time{}); err == nil {
			t.Fatal("connection survived last session timeout")
		}
	})
}
