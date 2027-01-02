package sshserver

import (
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/gliderlabs/ssh"
)

// DefaultSignInLimit is how long a client may be connected without a session.
// It covers a first-time caller deciding about the host key and typing a
// password.
const DefaultSignInLimit = 2 * time.Minute

// unsignedConnKey is the context key for a connection's unsignedConn.
type unsignedConnKey struct{}

// unsignedConn is a connection that is closed once it has gone limit without
// a session on it (signedIn). Without this one that never signs in would stay
// open for as long as the client liked.
type unsignedConn struct {
	net.Conn
	limit      time.Duration
	timer      *time.Timer
	generation uint64

	mu       sync.Mutex
	sessions int
	closed   bool
}

func newUnsignedConn(c net.Conn, limit time.Duration) *unsignedConn {
	u := &unsignedConn{Conn: c, limit: limit}
	u.mu.Lock()
	u.armLocked()
	u.mu.Unlock()
	return u
}

// Stop cannot recall a running callback. Each session-free interval gets
// its own generation so a delayed callback cannot expire the next one.
func (c *unsignedConn) armLocked() {
	c.generation++
	generation := c.generation
	c.timer = time.AfterFunc(c.limit, func() { c.expire(generation) })
}

func (c *unsignedConn) expire(generation uint64) {
	c.mu.Lock()
	if c.closed || c.sessions != 0 || generation != c.generation {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.mu.Unlock()
	_ = c.Conn.Close()
	slog.Info("closing SSH connection without a session", "remote", c.RemoteAddr(), "limit", c.limit)
}

// Close closes the connection and drops its timer.
func (c *unsignedConn) Close() error {
	c.mu.Lock()
	c.closed = true
	c.timer.Stop()
	c.mu.Unlock()
	return c.Conn.Close()
}

// begin takes the connection off the clock for a session.
func (c *unsignedConn) begin() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return false
	}
	c.sessions++
	c.timer.Stop()
	return true
}

// end puts it back on once its last session is over.
func (c *unsignedConn) end() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sessions--; c.sessions == 0 && !c.closed {
		c.armLocked()
	}
}

// limitSignIn returns the callback that puts each new connection on the clock.
func limitSignIn(limit time.Duration) ssh.ConnCallback {
	if limit <= 0 {
		limit = DefaultSignInLimit
	}
	return func(ctx ssh.Context, conn net.Conn) net.Conn {
		c := newUnsignedConn(conn, limit)
		ctx.SetValue(unsignedConnKey{}, c)
		return c
	}
}

// signedIn runs h with the session's connection off the clock.
func signedIn(h ssh.Handler) ssh.Handler {
	return func(s ssh.Session) {
		if c, ok := s.Context().Value(unsignedConnKey{}).(*unsignedConn); ok {
			if !c.begin() {
				return
			}
			defer c.end()
		}
		h(s)
	}
}
