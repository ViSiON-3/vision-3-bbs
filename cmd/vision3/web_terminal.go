package main

import (
	"log/slog"
	"net"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/webterm"
)

// webTerminalConfig is the web terminal's listener as cfg sets it up, under
// the same connection limits as telnet and SSH.
func webTerminalConfig(cfg config.WebTerminalConfig, tracker *ConnectionTracker, handler func(*webterm.Session)) webterm.Config {
	return webterm.Config{
		Host:           cfg.Host,
		Port:           cfg.Port,
		TrustedProxies: cfg.TrustedProxies,
		AllowedOrigins: cfg.AllowedOrigins,
		Admit:          tracker.TryAccept,
		Release:        tracker.RemoveConnection,
		SessionHandler: handler,
	}
}

// startWebTerminal opens the web terminal and returns what closes it. A bad
// setting leaves the web terminal off and the rest of the board running.
func startWebTerminal(cfg config.WebTerminalConfig) func() {
	srv, err := webterm.NewServer(webTerminalConfig(cfg, connectionTracker,
		func(s *webterm.Session) { sessionHandler(s) }))
	if err != nil {
		slog.Error("web terminal not started, check webTerminal in config.json", "error", err)
		return func() {}
	}
	if ip := net.ParseIP(cfg.Host); cfg.Host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		slog.Warn("web terminal is reachable from other machines without encryption; put a TLS reverse proxy in front of it", "host", cfg.Host)
	}
	go func() {
		if err := srv.ListenAndServe(); err != nil {
			slog.Error("web terminal error", "error", err)
		}
	}()
	slog.Info("web terminal enabled (experimental)", "host", cfg.Host, "port", cfg.Port)
	return func() { _ = srv.Close() } // best-effort shutdown
}
