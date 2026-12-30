package interbbs

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSharedActionsKeepLegacyModesAndRejectUnknownGames(t *testing.T) {
	for _, pair := range []struct{ game, action, legacy string }{
		{"bre", "sync", "bre-sync"}, {"bre", "play", "play"}, {"bre", "cycle", "cycle"},
		{"interlord", "play", "lord-play"}, {"interlord", "cycle", "lord-cycle"}, {"interlord", "sync", "lord-sync"},
		{"bre", "lord.json", ""}, {"interlord", "initialize", ""}, {"other", "play", ""},
	} {
		got, ok := Operation(pair.game, pair.action)
		if got != pair.legacy || ok != (got != "") {
			t.Errorf("bad mapping for %v: %q", pair, got)
		}
	}
}

func TestStatusSeparatesReceiptsFromPendingAndPreservesLock(t *testing.T) {
	base := t.TempDir()
	t.Chdir(base)
	c := config{Game: filepath.Join(base, "drive", "1"), Spool: filepath.Join(base, "spool")}
	c.League = 777
	c.Season = 12
	c.Pin = "do-not-print"
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"board.json": string(raw), "drive/1/IN/777B0201.001": "one", "drive/1/OUTBOUND/BRNODES.777": "roster", "spool/season/received-abc": "receipt", "spool/season/pending-abc": "pending", "last-day": "2026-12-30"} {
		if e := os.MkdirAll(filepath.Dir(name), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(name, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	release, err := reserve("cycle.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	recordImport("bre")
	recordCycle("bre", errors.New("queue full"))
	lines, err := Status(base, "bre")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(lines, "\n")
	for _, s := range []string{"locked=true", "season 12", "2026-12-30", "queue full", "777B0201.001", "pending-abc", "installation: 2"} {
		if !strings.Contains(text, s) {
			t.Errorf("missing %s in %s", s, text)
		}
	}
	for _, s := range []string{"received-abc", "BRNODES", "do-not-print", "unknown"} {
		if strings.Contains(text, s) {
			t.Errorf("unexpected %s", s)
		}
	}
	if _, err = reserve("cycle.lock"); !os.IsExist(err) {
		t.Fatal("status released the game lock")
	}
}

func TestSharedSessionDefersScheduledCyclesButRejectsConcurrentSync(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"bre", "interlord"} {
		lock := "cycle.lock"
		if name == "interlord" {
			lock = "lord.lock"
		}
		release, err := reserve(lock)
		if err != nil {
			t.Fatal(err)
		}
		for _, op := range []string{"cycle", "sync", "play"} {
			mode, _ := Operation(name, op)
			err := dispatch(mode)
			if op == "cycle" && err != nil || op != "cycle" && !errors.Is(err, os.ErrExist) {
				t.Fatalf("%s with busy game: %v", mode, err)
			}
		}
		release()
	}
}
