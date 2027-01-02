package interbbs

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func TestSharedActionsKeepLegacyModesAndRejectUnknownGames(t *testing.T) {
	for _, pair := range []struct{ game, action, legacy string }{
		{"pit", "host", "pit-host"}, {"pit", "play", "pit-play"}, {"pit", "cycle", ""},
		{"sre", "host", "sre-host"}, {"sre", "play", "sre-play"}, {"sre", "cycle", ""},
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

func TestStatusIncludesDeferredFTNFilesAndUnattachedLORDExports(t *testing.T) {
	base := t.TempDir()
	for _, dir := range []string{"secure/sub", "drive/1/IN", "drive/1/OUTBOUND", "drive/FD/NETMAIL", "drive/FD/INBOUND", "drive/LORD/IL/OUTBOUND"} {
		if err := os.MkdirAll(filepath.Join(base, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(base, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	f := &breftn.Config{Board: 1, Inbound: filepath.Join(base, "secure"), Links: map[int]bool{2: true}}
	c := config{FTN: f, Game: filepath.Join(base, "drive", "1"), Spool: filepath.Join(base, "spool")}
	c.League = 777
	c.Boards = map[int]string{1: "21:400/101", 2: "21:400/102", 3: "21:400/103"}
	save := func(name string) {
		raw, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		write(name, raw)
	}
	save("board.json")
	c.InterLORD = &protocol.InterLORD{Tag: "LAB", HubBoard: 1, Addresses: c.Boards}
	save("lord.json")
	for _, name := range []string{"777b0201.001.1", "778B0201.001", "777B0203.001", "777B0301.001", "sub/777B0201.002", "il010101.lab.2", "IL020101.LAB", "IL010101.ABC", "other.pkt"} {
		write("secure/"+name, []byte("waiting"))
	}
	write("drive/LORD/IL/OUTBOUND/IL020102.LAB", []byte("orphan"))
	for game, want := range map[string][]string{"bre": {"777b0201.001.1"}, "interlord": {"il010101.lab.2", "IL020102.LAB"}} {
		lines, err := Status(base, game)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Join(lines, "\n")
		if strings.Count(text, "Pending \"") != len(want) {
			t.Errorf("%s: unexpected pending files: %s", game, text)
		}
		for _, file := range want {
			if !strings.Contains(text, file) {
				t.Errorf("%s missing %s", game, file)
			}
		}
	}
}
