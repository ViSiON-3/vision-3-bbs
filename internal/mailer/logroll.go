package mailer

import (
	"context"
	"log/slog"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/ftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/logging"
)

// defaultLogRoll is how often binkd's log is checked against the Logging
// settings. Held on the Service so tests can shorten it.
const defaultLogRoll = time.Minute

// rollLogLoop keeps binkd's log to the board's Logging settings until ctx is
// cancelled. binkd writes the file itself and never rolls it.
func (s *Service) rollLogLoop(ctx context.Context) {
	roller := logging.NewFileRoller(s.cfg.Server.Logging)
	ticker := time.NewTicker(s.logRollEvery)
	defer ticker.Stop()

	lastErr := ""
	for {
		// Read each time: the sysop can change the log line while we run.
		if path := ftn.BinkdLogPath(s.confPath, s.cfg.BBSRoot); path != "" {
			msg := ""
			if err := roller.Roll(path); err != nil {
				msg = err.Error()
			}
			if msg != "" && msg != lastErr { // once, not every minute
				slog.Warn("binkd log not rolled", "path", path, "error", msg)
			}
			lastErr = msg
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
