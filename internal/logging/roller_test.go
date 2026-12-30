package logging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

// appendAt adds text to path the way binkd does, leaving it last written at t.
func appendAt(t *testing.T, path, text string, at time.Time) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// logNames lists dir without the lock file and the note of the last day rolled.
func logNames(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".lock") && !strings.HasSuffix(e.Name(), ".day") {
			names = append(names, e.Name())
		}
	}
	return strings.Join(names, " ")
}

func newRoller(cfg config.LoggingConfig, clk *fakeClock) *FileRoller {
	r := NewFileRoller(cfg)
	r.now = clk.now
	return r
}

func mustRoll(t *testing.T, r *FileRoller, path string) {
	t.Helper()
	if err := r.Roll(path); err != nil {
		t.Fatalf("Roll: %v", err)
	}
}

func TestFileRoller_NoneLeavesTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "binkd.log")
	clk := &fakeClock{t: time.Date(2026, 3, 2, 12, 0, 0, 0, time.Local)}
	appendAt(t, path, strings.Repeat("x", 5000), clk.t.AddDate(0, 0, -3))

	mustRoll(t, newRoller(config.LoggingConfig{Type: config.LogTypeNone, MaxFiles: 1, MaxSizeKB: 1}, clk), path)
	if got := logNames(t, dir); got != "binkd.log" {
		t.Errorf("files = %s", got)
	}
}

func TestFileRoller_SizeShiftsAndCapsBackups(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "binkd.log")
	clk := &fakeClock{t: time.Date(2026, 3, 2, 12, 0, 0, 0, time.Local)}
	r := newRoller(config.LoggingConfig{Type: config.LogTypeSize, MaxFiles: 2, MaxSizeKB: 1}, clk)

	mustRoll(t, r, path) // no file yet
	appendAt(t, path, "small", clk.t)
	mustRoll(t, r, path)
	if got := logNames(t, dir); got != "binkd.log" {
		t.Fatalf("rolled a file under the limit: %s", got)
	}

	for _, c := range []string{"a", "b", "c"} {
		appendAt(t, path, strings.Repeat(c, 2000), clk.t)
		mustRoll(t, r, path)
	}
	if got := logNames(t, dir); got != "binkd.log.1 binkd.log.2" {
		t.Fatalf("files = %s", got)
	}
	if got := mustRead(t, path+".1"); !strings.HasPrefix(got, "c") {
		t.Errorf("newest backup starts %.5q, want the last file rolled", got)
	}
	if got := mustRead(t, path+".2"); !strings.HasPrefix(got, "b") {
		t.Errorf("oldest backup starts %.5q", got)
	}
}

// Each day's lines end up in that day's file, whether the program running the
// roller was up at midnight or started later.
func TestFileRoller_Daily(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "binkd.log")
	clk := &fakeClock{t: time.Date(2026, 3, 2, 23, 59, 30, 0, time.Local)}
	cfg := config.LoggingConfig{Type: config.LogTypeDaily, MaxFiles: 3}
	for _, old := range []string{"2026-02-20", "2026-02-28", "2026-03-01"} {
		appendAt(t, filepath.Join(dir, "binkd."+old+".log"), old, clk.t)
	}

	r := newRoller(cfg, clk)
	appendAt(t, path, "monday\n", clk.t)
	mustRoll(t, r, path)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("rolled today's file: %v", err)
	}

	// binkd writes again after midnight, before the roller next looks.
	clk.advance(time.Minute)
	appendAt(t, path, "just after\n", clk.t)
	mustRoll(t, r, path)
	if got := logNames(t, dir); got != "binkd.2026-03-01.log binkd.2026-03-02.log" {
		t.Fatalf("files = %s", got)
	}

	// Another program that also thinks monday is due must not replace that file.
	appendAt(t, path, "tuesday\n", clk.t)
	if err := os.WriteFile(path+".day", []byte("2026-03-02"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRoll(t, newRoller(cfg, clk), path)
	if got := mustRead(t, filepath.Join(dir, "binkd.2026-03-02.log")); got != "monday\njust after\n" {
		t.Errorf("monday's file = %q", got)
	}

	// Started days later: the file is named for the day it was last written.
	clk.advance(48 * time.Hour)
	mustRoll(t, newRoller(cfg, clk), path)
	if got := mustRead(t, filepath.Join(dir, "binkd.2026-03-03.log")); got != "tuesday\n" {
		t.Errorf("tuesday's file = %q", got)
	}
	if got := logNames(t, dir); got != "binkd.2026-03-03.log" {
		t.Errorf("files = %s", got)
	}
}

// v3mail poll makes a new roller each time. One that only ever runs after binkd
// has already written that day still finds the days before.
func TestFileRoller_DailyAcrossRuns(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "binkd.log")
	clk := &fakeClock{t: time.Date(2026, 3, 2, 9, 0, 0, 0, time.Local)}
	cfg := config.LoggingConfig{Type: config.LogTypeDaily, MaxFiles: 3}
	for _, day := range []string{"2\n", "3\n", "4\n", "5\n"} {
		appendAt(t, path, day, clk.t)
		mustRoll(t, newRoller(cfg, clk), path)
		clk.advance(24 * time.Hour)
	}
	// Each file ends with the lines from before the first poll of the next day.
	if got := logNames(t, dir); got != "binkd.2026-03-03.log binkd.2026-03-04.log" {
		t.Errorf("files = %s", got)
	}
	if got := mustRead(t, filepath.Join(dir, "binkd.2026-03-04.log")); got != "5\n" {
		t.Errorf("last day rolled = %q", got)
	}

	// After a long gap the lines written today must not be filed under a day
	// so old that it is deleted at once.
	clk.advance(30 * 24 * time.Hour)
	appendAt(t, path, "today\n", clk.t)
	mustRoll(t, newRoller(cfg, clk), path)
	yesterday := filepath.Join(dir, "binkd."+clk.t.AddDate(0, 0, -1).Format(dateLayout)+".log")
	if got := mustRead(t, yesterday); got != "today\n" {
		t.Errorf("after a gap = %q", got)
	}
}

// With one day kept, yesterday's file would be deleted at once, so a log that
// also holds today's lines must not be filed there.
func TestFileRoller_DailyKeepsTodayWithOneDayKept(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "binkd.log")
	clk := &fakeClock{t: time.Date(2026, 3, 2, 9, 0, 0, 0, time.Local)}
	cfg := config.LoggingConfig{Type: config.LogTypeDaily, MaxFiles: 1}
	appendAt(t, path, "monday\n", clk.t)
	mustRoll(t, newRoller(cfg, clk), path)

	clk.advance(24 * time.Hour)
	appendAt(t, path, "tuesday\n", clk.t)
	mustRoll(t, newRoller(cfg, clk), path)
	tuesday := filepath.Join(dir, "binkd.2026-03-03.log")
	if got := mustRead(t, tuesday); !strings.Contains(got, "tuesday\n") {
		t.Fatalf("tuesday's lines are not kept: %q", got)
	}
	// The rest of the day goes on in a new log, and both are still there
	// after another poll.
	appendAt(t, path, "tuesday evening\n", clk.t.Add(time.Hour))
	mustRoll(t, newRoller(cfg, clk), path)
	if got := logNames(t, dir); got != "binkd.2026-03-03.log binkd.log" {
		t.Errorf("files on tuesday = %s", got)
	}

	// Wednesday: tuesday is past the one day kept, and wednesday is not.
	clk.advance(24 * time.Hour)
	appendAt(t, path, "wednesday\n", clk.t)
	mustRoll(t, newRoller(cfg, clk), path)
	if got := logNames(t, dir); got != "binkd.2026-03-04.log" {
		t.Errorf("files on wednesday = %s", got)
	}
	if got := mustRead(t, filepath.Join(dir, "binkd.2026-03-04.log")); got != "tuesday evening\nwednesday\n" {
		t.Errorf("wednesday's file = %q", got)
	}
}

// A day nobody called leaves no log. The next day's log is that day's own.
func TestFileRoller_DailyQuietDay(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "binkd.log")
	clk := &fakeClock{t: time.Date(2026, 3, 2, 9, 0, 0, 0, time.Local)}
	r := newRoller(config.LoggingConfig{Type: config.LogTypeDaily, MaxFiles: 5}, clk)
	appendAt(t, path, "monday\n", clk.t)
	mustRoll(t, r, path)
	for range 2 { // tuesday moves monday's log, wednesday has none
		clk.advance(24 * time.Hour)
		mustRoll(t, r, path)
	}
	appendAt(t, path, "wednesday\n", clk.t)
	mustRoll(t, r, path)
	if got := logNames(t, dir); got != "binkd.2026-03-02.log binkd.log" {
		t.Errorf("files = %s", got)
	}
}

// Old days go even when nothing new has been logged.
func TestFileRoller_DailyPrunesWithoutALog(t *testing.T) {
	dir := t.TempDir()
	clk := &fakeClock{t: time.Date(2026, 3, 9, 12, 0, 0, 0, time.Local)}
	appendAt(t, filepath.Join(dir, "binkd.2026-03-01.log"), "x", clk.t)
	mustRoll(t, newRoller(config.LoggingConfig{Type: config.LogTypeDaily, MaxFiles: 3}, clk), filepath.Join(dir, "binkd.log"))
	if got := logNames(t, dir); got != "" {
		t.Errorf("files = %s", got)
	}
}

// A log pointed at a device or a link belongs to someone else.
func TestFileRoller_LeavesWhatIsNotAFile(t *testing.T) {
	dir := t.TempDir()
	clk := &fakeClock{t: time.Now()}
	r := newRoller(config.LoggingConfig{Type: config.LogTypeSize, MaxFiles: 2, MaxSizeKB: 1}, clk)
	mustRoll(t, r, os.DevNull)

	sub := filepath.Join(dir, "binkd.log")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	mustRoll(t, r, sub)
	if got := logNames(t, dir); got != "binkd.log" {
		t.Errorf("files = %s", got)
	}

	target, link := filepath.Join(dir, "elsewhere"), filepath.Join(dir, "link.log")
	appendAt(t, target, strings.Repeat("x", 2000), clk.t)
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	mustRoll(t, r, link)
	if got := logNames(t, dir); got != "binkd.log elsewhere link.log" {
		t.Errorf("files = %s", got)
	}
}

func TestFileRoller_ReportsAFailedRoll(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "binkd.log")
	clk := &fakeClock{t: time.Now()}
	appendAt(t, path, strings.Repeat("x", 2000), clk.t)
	// A backup that can't be deleted: a folder with something in it.
	if err := os.MkdirAll(filepath.Join(path+".1", "full"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := newRoller(config.LoggingConfig{Type: config.LogTypeSize, MaxFiles: 1, MaxSizeKB: 1}, clk)
	if err := r.Roll(path); err == nil || !strings.Contains(err.Error(), "binkd.log") {
		t.Errorf("err = %v, want one naming the log", err)
	}
	if got := mustRead(t, path); len(got) != 2000 {
		t.Errorf("the log holds %d bytes after a failed roll, want 2000", len(got))
	}
}
