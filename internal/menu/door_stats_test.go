package menu

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/doorstats"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

var doorStatsT0 = time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC)

// doorStatsHarness is doorMenuHarness with n doors, a data directory and
// these launches: D01 once for a long time, D02 three times, D03 last and by
// the caller (user 7), D04 never.
func doorStatsHarness(t *testing.T, input string, n int) (*cmdCtx, *testSession, *[]string) {
	t.Helper()
	c, s, calls := doorMenuHarness(t, "list", input, n)
	c.currentUser.ID = 7
	cfg := c.e.GetServerConfig()
	cfg.DataDir = t.TempDir()
	c.e.SetServerConfig(cfg)
	setStringsField(c.e, func(s *config.StringsConfig) {
		s.DoorMenuMostPlayed, s.DoorMenuRecent, s.DoorMenuMyRecent, s.DoorMenuLongest = "Most Played", "Recently Played", "Your Recent Doors", "Most Time Played"
		s.DoorMenuNoStats, s.DoorMenuNeverPlayed = "No doors played yet", "Never"
	})
	at := func(h int) time.Time { return doorStatsT0.Add(time.Duration(h) * time.Hour) }
	for _, l := range []doorstats.Launch{
		{Door: "D01", UserID: 1, Start: at(0), Seconds: 7500},
		{Door: "D02", UserID: 1, Start: at(1), Seconds: 60},
		{Door: "D02", UserID: 7, Start: at(2), Seconds: 60},
		{Door: "D02", UserID: 1, Start: at(3), Seconds: 60},
		{Door: "D03", UserID: 7, Start: at(4), Seconds: 30},
	} {
		if err := c.e.doorStats().Record(l); err != nil {
			t.Fatal(err)
		}
	}
	return c, s, calls
}

func TestDoorStatMenusOrder(t *testing.T) {
	for _, tc := range []struct {
		args, title string
		want        []string
	}{
		{"@MOSTPLAYED", "Most Played", []string{"D02", "D01", "D03"}},
		{"@recent", "Recently Played", []string{"D03", "D02", "D01"}},
		{"@MYRECENT", "Your Recent Doors", []string{"D03", "D02"}},
		{"@LONGEST", "Most Time Played", []string{"D01", "D02", "D03"}},
		{"@MOSTPLAYED 2", "Most Played", []string{"D02", "D01"}},
	} {
		t.Run(tc.args, func(t *testing.T) {
			// Pick every number up to one past the end: the last is refused.
			var in strings.Builder
			for i := range len(tc.want) + 1 {
				in.WriteString(string(rune('1'+i)) + "\r")
			}
			c, s, calls := doorStatsHarness(t, in.String()+"q", 4)
			if _, next, err := runDoorMenu(c, tc.args); err != nil || next != "" {
				t.Fatalf("next=%q err=%v", next, err)
			}
			if !reflect.DeepEqual(*calls, tc.want) {
				t.Errorf("launched %v, want %v", *calls, tc.want)
			}
			if !strings.Contains(s.output(), tc.title) {
				t.Errorf("no %q heading:\n%s", tc.title, s.output())
			}
		})
	}
}

func TestDoorStatMenuShowsNumbers(t *testing.T) {
	c, s, _ := doorStatsHarness(t, "q", 4)
	if _, _, err := runDoorMenu(c, "@LONGEST"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"2h 05m", "3m", "30s", "2026-12-0", "Last played"} {
		if !strings.Contains(s.output(), want) {
			t.Errorf("%q missing:\n%s", want, s.output())
		}
	}
}

func TestDoorStatMenuConfigLimit(t *testing.T) {
	c, _, calls := doorStatsHarness(t, "2\r1\rq", 4)
	cfg := c.e.GetServerConfig()
	cfg.DoorMenuStatsLimit = 1
	c.e.SetServerConfig(cfg)
	if _, _, err := runDoorMenu(c, "@MOSTPLAYED"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"D02"}; !reflect.DeepEqual(*calls, want) {
		t.Errorf("launched %v, want %v", *calls, want)
	}
}

// A statistics menu lists only what the normal menu would show the caller.
func TestDoorStatMenuHidesInaccessibleDoors(t *testing.T) {
	c, _, calls := doorStatsHarness(t, "1\r2\rq", 4)
	doors := c.e.DoorRegistry()
	d := doors["D01"]
	d.Category = "STAFF"
	doors["D01"] = d
	d = doors["D02"]
	d.Hidden = true
	doors["D02"] = d
	c.e.SetDoorRegistry(doors)
	cfg := c.e.GetServerConfig()
	cfg.DoorCategories = []config.DoorCategory{{Code: "STAFF", Name: "Staff", MinAccessLevel: 200}}
	c.e.SetServerConfig(cfg)
	if _, _, err := runDoorMenu(c, "@MOSTPLAYED"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"D03"}; !reflect.DeepEqual(*calls, want) {
		t.Errorf("launched %v, want %v", *calls, want)
	}
}

func TestDoorStatMenuEmptyAndUnknown(t *testing.T) {
	c, s, _ := doorStatsHarness(t, "q", 4)
	c.currentUser.ID = 99
	if _, _, err := runDoorMenu(c, "@MYRECENT"); err != nil || !strings.Contains(s.output(), "No doors played yet") {
		t.Errorf("err=%v output:\n%s", err, s.output())
	}
	for _, args := range []string{"@NOPE", "@RECENT 0", "@RECENT x", "@RECENT 101", "@RECENT 1 2"} {
		c, s, _ := doorStatsHarness(t, "q", 4)
		if _, _, err := runDoorMenu(c, args); err != nil || !strings.Contains(s.output(), "Denied") {
			t.Errorf("%s: err=%v output:\n%s", args, err, s.output())
		}
	}
}

func TestDoorStatMenuCommandForms(t *testing.T) {
	for _, action := range []string{"DOORMENU:@RECENT 5", "RUN:DOORMENU @RECENT 5", "RUN:DOORMENU:@RECENT 5"} {
		c, _, _ := doorMenuHarness(t, "list", "", 1)
		seen := ""
		c.e.RunRegistry["DOORMENU"] = func(_ *cmdCtx, args string) (*user.User, string, error) {
			seen = args
			return c.currentUser, "", nil
		}
		c.e.executeCommandAction(action, c.s, c.terminal, nil, c.currentUser, 1, c.sessionStartTime, c.outputMode, 80, 24)
		if seen != "@RECENT 5" {
			t.Errorf("%s passed %q", action, seen)
		}
	}
}

// The placeholders also work in the ordinary menu's own rows.
func TestDoorStatTokensInOrdinaryRow(t *testing.T) {
	got := expandDoorStatTokens("^LC|^TT|^LP", doorstats.Totals{}, "Never")
	if want := "    0|      0s|Never     "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPruneDoorStats(t *testing.T) {
	c, _, _ := doorStatsHarness(t, "", 2) // D03 is no longer configured
	e := c.e
	kept := e.DoorRegistry()

	// A missing doors.json loads as no doors, and costs nothing.
	missing, err := config.LoadDoors(filepath.Join(t.TempDir(), "doors.json"))
	if err != nil {
		t.Fatal(err)
	}
	e.SetDoorRegistry(missing)
	e.PruneDoorStats()
	if got, _ := e.doorStats().Doors(); len(got) != 3 {
		t.Fatalf("no doors.json left %+v", got)
	}
	e.SetDoorRegistry(kept)
	e.PruneDoorStats()
	got, _ := e.doorStats().Doors()
	if _, ok := got["D03"]; ok || len(got) != 2 {
		t.Errorf("left %+v", got)
	}
}

// TestDoorRemovalWinsAgainstFinishingLaunches checks both orders of a reload
// and caller views returning from games on the same board.
func TestDoorRemovalWinsAgainstFinishingLaunches(t *testing.T) {
	c, _, _ := doorStatsHarness(t, "", 2)
	board := c.e
	view := board.newView("test", "", nil)
	start := make(chan struct{})
	done := make(chan error, 16)
	for i := range cap(done) {
		go func() {
			<-start
			done <- view.recordDoorLaunch(doorstats.Launch{Door: "D02", UserID: i + 1, Start: doorStatsT0})
		}()
	}
	doors := board.DoorRegistry()
	delete(doors, "D02")
	close(start)
	board.SetDoorRegistry(doors)
	board.PruneDoorStats()
	for range cap(done) {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if err := view.recordDoorLaunch(doorstats.Launch{Door: "D02", UserID: 7, Start: doorStatsT0}); err != nil {
		t.Fatal(err)
	}
	got, err := board.doorStats().Doors()
	if err != nil || len(got) != 1 || got["D01"].Launches != 1 {
		t.Fatalf("after removal: %+v, %v", got, err)
	}
	mine, err := board.doorStats().User(7)
	if err != nil || len(mine) != 0 {
		t.Fatalf("removed personal totals returned: %+v, %v", mine, err)
	}
}

func TestDoorSearchRestoresRecentDoorAfterReordering(t *testing.T) {
	c, _, calls := doorStatsHarness(t, "/d01\r\rq\rq", 3)
	cfg := c.e.GetServerConfig()
	cfg.DoorMenuMode = "lightbar"
	c.e.SetServerConfig(cfg)
	launch := c.e.RunRegistry["DOOR:"]
	c.e.RunRegistry["DOOR:"] = func(c *cmdCtx, code string) (*user.User, string, error) {
		if err := c.e.doorStats().Record(doorstats.Launch{Door: code, UserID: 7, Start: doorStatsT0.Add(5 * time.Hour), Seconds: 20}); err != nil {
			t.Fatal(err)
		}
		return launch(c, code)
	}
	if _, _, err := runDoorMenu(c, "@RECENT"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(*calls, ","); got != "D01,D03" {
		t.Fatalf("calls %s, want D01 then originally highlighted D03", got)
	}
}
