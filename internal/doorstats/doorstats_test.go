package doorstats

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC)

func record(t *testing.T, st *Store, ls ...Launch) {
	t.Helper()
	for _, l := range ls {
		if err := st.Record(l); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRecordKeepsTotalsAndHistory(t *testing.T) {
	dir := t.TempDir()
	st := Open(dir)
	record(t, st,
		Launch{Door: "LORD", UserID: 1, Node: 2, Start: t0.Add(time.Hour), Seconds: 60},
		// Started earlier but ended later: last played stays the later start.
		Launch{Door: "LORD", UserID: 2, Node: 1, Start: t0, Seconds: 7200},
		Launch{Door: "TW", UserID: 1, Node: 2, Start: t0, Seconds: -5})

	// A fresh Store reads what is on disk, as after a restart.
	st = &Store{path: filepath.Join(dir, FileName)}
	doors, err := st.Doors()
	if err != nil {
		t.Fatal(err)
	}
	if got := doors["LORD"]; got.Launches != 2 || got.Seconds != 7260 || !got.LastPlayed.Equal(t0.Add(time.Hour)) {
		t.Errorf("LORD totals = %+v", got)
	}
	if got := doors["TW"]; got.Launches != 1 || got.Seconds != 0 {
		t.Errorf("a clock set back gave %+v", got)
	}
	if u, _ := st.User(2); len(u) != 1 || u["LORD"].Seconds != 7200 {
		t.Errorf("user 2 = %+v", u)
	}
	c, _ := st.load()
	if len(c.Launches) != 3 || c.Launches[0].Node != 2 || !c.Launches[0].Start.Equal(t0.Add(time.Hour)) {
		t.Errorf("launches = %+v", c.Launches)
	}
}

func TestLaunchHistoryIsCappedButTotalsAreNot(t *testing.T) {
	st := Open(t.TempDir())
	c, _ := st.load()
	for i := range maxLaunches {
		l := Launch{Door: "A", UserID: i, Start: t0}
		c.Doors["A"] = c.Doors["A"].add(l)
		c.Launches = append(c.Launches, l)
	}
	if err := st.save(c); err != nil {
		t.Fatal(err)
	}
	record(t, st, Launch{Door: "A", UserID: 9999, Start: t0})
	c, _ = st.load()
	if len(c.Launches) != maxLaunches || c.Launches[0].UserID != 1 || c.Launches[maxLaunches-1].UserID != 9999 {
		t.Errorf("kept %d launches, first %+v", len(c.Launches), c.Launches[0])
	}
	if c.Doors["A"].Launches != maxLaunches+1 {
		t.Errorf("total = %d", c.Doors["A"].Launches)
	}
}

func TestPruneRemovesDoorEverywhere(t *testing.T) {
	st := Open(t.TempDir())
	record(t, st, Launch{Door: "KEEP", UserID: 1, Start: t0}, Launch{Door: "GONE", UserID: 1, Start: t0}, Launch{Door: "GONE", UserID: 2, Start: t0})
	if err := st.Prune(func(code string) bool { return code == "KEEP" }); err != nil {
		t.Fatal(err)
	}
	c, _ := st.load()
	if len(c.Doors) != 1 || len(c.Users) != 1 || len(c.Users[1]) != 1 || len(c.Launches) != 1 || c.Launches[0].Door != "KEEP" {
		t.Errorf("after prune: %+v", c)
	}
}

func TestDamagedFileIsNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	st := Open(dir)
	if err := st.Record(Launch{Door: "A", Start: t0}); err == nil {
		t.Error("Record succeeded on a damaged file")
	}
	if err := st.Prune(func(string) bool { return false }); err == nil {
		t.Error("Prune succeeded on a damaged file")
	}
	if b, _ := os.ReadFile(path); string(b) != "{broken" {
		t.Errorf("file now %q", b)
	}
}

func TestRecordFromSeveralNodes(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := Open(dir).Record(Launch{Door: "A", UserID: i, Start: t0, Seconds: 1}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if d, _ := Open(dir).Doors(); d["A"].Launches != 20 || d["A"].Seconds != 20 {
		t.Errorf("totals = %+v", d["A"])
	}
}
