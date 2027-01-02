// Package webterm serves the optional web terminal: one static page that draws
// the board's screens in a browser, and the WebSocket it calls the board on.
// A call becomes an ordinary session, as a telnet call does.
//
// The listener is one more public door, so it refuses what the telnet one
// would (Config.Admit) and three things only a browser brings: a caller whose
// address a proxy hides (clientAddr), a page from another site opening calls
// with a visitor's browser (the Origin check), and being framed by one.
package webterm

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/coder/websocket"

	"github.com/ViSiON-3/vision-3-bbs/internal/util"
)

//go:embed static
var staticFiles embed.FS

// contentPolicy lets the page load its own files and nothing else. xterm.js
// builds style elements as it runs, hence the unsafe-inline for styles.
const contentPolicy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"font-src 'self'; img-src data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// Config holds the web terminal's settings and its hooks into the board.
type Config struct {
	Host string
	Port int

	// TrustedProxies lists the reverse proxies, as IP addresses or CIDR
	// ranges, whose X-Forwarded-For is believed.
	TrustedProxies []string
	// AllowedOrigins lists hosts besides the one asked for whose pages may
	// open a call, for a proxy that changes the Host header.
	AllowedOrigins []string

	// Admit applies the board's connection limits and blocklist to a caller's
	// address, and registers the call if it returns true. Release undoes that
	// when the call ends.
	Admit   func(net.Addr) (ok bool, reason string)
	Release func(net.Addr)

	// SessionHandler runs the call. The session ends when it returns.
	SessionHandler func(*Session)
}

// Server is the web terminal's listener.
type Server struct {
	cfg     Config
	proxies []netip.Prefix
	http    *http.Server
	cancel  context.CancelFunc
}

// NewServer checks cfg and returns a server ready to listen.
func NewServer(cfg Config) (*Server, error) {
	if cfg.SessionHandler == nil || cfg.Admit == nil || cfg.Release == nil {
		return nil, errors.New("session handler, admit and release are required")
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return nil, fmt.Errorf("invalid port: %d", cfg.Port)
	}
	proxies, err := parseProxies(cfg.TrustedProxies)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{cfg: cfg, proxies: proxies, cancel: cancel}
	s.http = &http.Server{
		Addr:              util.ListenAddress(cfg.Host, cfg.Port),
		Handler:           s.handler(),
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	return s, nil
}

// ListenAndServe answers calls until Close, which makes it return nil.
func (s *Server) ListenAndServe() error {
	if err := s.http.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Close stops listening and hangs up on every caller.
func (s *Server) Close() error {
	s.cancel() // http.Server does not track websockets
	return s.http.Close()
}

func (s *Server) handler() http.Handler {
	static, err := fs.Sub(staticFiles, "static")
	if err != nil {
		panic(err) // the embedded directory is fixed at build time
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(static))
	mux.HandleFunc("GET /ws", s.serveCall)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentPolicy)
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	})
}

// serveCall turns a WebSocket request into a session.
func (s *Server) serveCall(w http.ResponseWriter, r *http.Request) {
	remote, err := clientAddr(r, s.proxies)
	if err != nil {
		slog.Warn("web terminal call refused, caller's address unknown", "reason", err)
		http.Error(w, "The board could not tell where this call comes from.", http.StatusForbidden)
		return
	}

	// Accept refuses an Origin that is neither the host asked for nor listed.
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: s.cfg.AllowedOrigins})
	if err != nil {
		slog.Warn("web terminal call refused", "remote", remote.String(), "origin", r.Header.Get("Origin"), "error", err)
		return
	}
	defer func() { _ = ws.CloseNow() }() // a no-op after a normal close
	ws.SetReadLimit(maxMessage)

	// Before anything is set up for the call, so a refused caller costs little.
	if ok, reason := s.cfg.Admit(remote); !ok {
		slog.Info("rejecting web terminal connection", "addr", remote.String(), "reason", reason)
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		_ = ws.Write(ctx, websocket.MessageBinary, // best-effort display
			[]byte("\r\nConnection rejected: "+reason+"\r\nPlease try again later.\r\n"))
		_ = ws.Close(websocket.StatusTryAgainLater, "")
		return
	}
	defer s.cfg.Release(remote)

	slog.Info("web terminal connection", "remote", remote.String())
	defer slog.Info("web terminal connection closed", "remote", remote.String())
	local, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	runCall(r.Context(), ws, remote, local, s.cfg.SessionHandler)
}
