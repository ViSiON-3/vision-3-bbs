package mailer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

// The BBS keeps binkd's log to the Logging settings while binkd runs.
func TestServiceRollsBinkdLog(t *testing.T) {
	root := newTestRoot(t)
	logPath := filepath.Join(root, "binkd.log")
	conf := "iport 24554\nloglevel 4\nlog " + logPath + "\n"
	if err := os.WriteFile(filepath.Join(root, "data", "ftn", "binkd.conf"), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	svc, err := New(Config{BBSRoot: root, FTN: testFTNConfig(), Server: config.ServerConfig{
		Logging: config.LoggingConfig{Type: config.LogTypeSize, MaxFiles: 2, MaxSizeKB: 1},
	}})
	if err != nil {
		t.Fatal(err)
	}
	svc.logRollEvery = 10 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); svc.rollLogLoop(ctx) }()
	defer func() { cancel(); <-done }()

	// Twice, so it is the loop rolling and not only its start.
	for _, text := range []string{"first", "second"} {
		if err := os.WriteFile(logPath, []byte(strings.Repeat(text, 400)), 0o644); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			got, _ := os.ReadFile(logPath + ".1")
			if strings.HasPrefix(string(got), text) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("binkd.log.1 never held the %s log", text)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
}
