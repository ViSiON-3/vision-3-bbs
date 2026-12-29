package menu

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

func TestDoorCommandOnlyAcceptsReturningReports(t *testing.T) {
	for _, cmd := range []string{"RUN:TOPTEN", "run:topten posts", "RUN:TERMINFO", "RUN:DOORMENU @RECENT 4", "RUN:DOORMENU @MYRECENT", "RUN:DOORMENU @LONGEST", "RUN:DOORMENU @MOSTPLAYED"} {
		if err := ValidateDoorCommand(cmd); err != nil {
			t.Errorf("%s: %v", cmd, err)
		}
	}
	for _, cmd := range []string{"", "GOTO:MAIN", "LOGOFF", "RUN:LOGOFF", "DOOR:TEST", "RUN:OPENDOOR", "RUN:DOORMENU", "RUN:DOORMENU @SEARCH", "RUN:DOORMENU @RECENT 0", "RUN:TOPTEN bogus", "RUN:TERMINFO extra", "RUN:MISSING"} {
		if ValidateDoorCommand(cmd) == nil {
			t.Errorf("accepted %q", cmd)
		}
	}
}

func TestMenuCommandDoorRunsTopTenWithoutCountingLaunch(t *testing.T) {
	env := newMenuEnv(t)
	env.seedUsers(topTenUser(3, "Poster", 42, 5, 0))
	env.e.SetDoorRegistry(map[string]config.DoorConfig{"TOP": {Code: "TOP", Name: "Posters", Type: "menu_command", Command: "RUN:TOPTEN posts", SingleInstance: true, Commands: []string{"unused"}}})
	for _, tc := range []struct{ target, args, input string }{{"DOOR:", "TOP", "\r"}, {"OPENDOOR", "", "TOP\r\r"}} {
		r := env.runCmd(tc.target, env.caller, tc.args, tc.input)
		if r.err != nil || !r.has("Top Ten Posters", "Poster", "42") {
			t.Fatalf("%s: %v %s", tc.target, r.err, r.text())
		}
	}
	if _, err := os.Stat(filepath.Join(env.e.dataDir(), "door_stats.json")); !os.IsNotExist(err) {
		t.Fatalf("unexpected statistics file: %v", err)
	}
}

func TestMenuCommandDoorDeniesLevelAndACSBeforeDispatch(t *testing.T) {
	c, _, _ := doorMenuHarness(t, "list", "", 0)
	registerPlaceholderRunnables(c.e.RunRegistry)
	c.e.RunRegistry["TERMINFO"] = func(*cmdCtx, string) (*user.User, string, error) { t.Fatal("denied command ran"); return nil, "", nil }
	for _, d := range []config.DoorConfig{{MinAccessLevel: 100}, {ACS: "S100"}} {
		d.Type = "menu_command"
		d.Command = "RUN:TERMINFO"
		c.e.SetDoorRegistry(map[string]config.DoorConfig{"TERM": d})
		if _, _, err := c.e.RunRegistry["DOOR:"](c, "TERM"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMenuCommandDoorReturnsToSameSelectionAndOmitsOldStats(t *testing.T) {
	for _, back := range []string{"q", "\x1b"} {
		t.Run(back, func(t *testing.T) {
			c, s, _ := doorStatsHarness(t, "\x1b[B\r"+back+"\rqq", 3)
			cfg := c.e.GetServerConfig()
			cfg.DoorMenuMode = "lightbar"
			c.e.SetServerConfig(cfg)
			registerPlaceholderRunnables(c.e.RunRegistry)
			c.e.RunRegistry["DOORMENU"] = runDoorMenu
			doors := c.e.DoorRegistry()
			doors["D02"] = config.DoorConfig{Code: "D02", Name: "Report", Type: "menu_command", Command: "RUN:DOORMENU @MOSTPLAYED"}
			c.e.SetDoorRegistry(doors)
			if _, next, err := runDoorMenu(c, ""); err != nil || next != "" {
				t.Fatalf("%s %v", next, err)
			}
			screens := strings.Split(s.output(), ansi.ClearScreen())
			if len(screens) != 6 {
				t.Fatalf("expected outer, stats, outer, stats, outer; got %d screens", len(screens)-1)
			}
			for _, i := range []int{2, 4} {
				if !strings.Contains(screens[i], "Most Played") || strings.Contains(screens[i], "Report") || !strings.Contains(screens[i], "Door D01") {
					t.Fatalf("stats screen %d: %q", i, screens[i])
				}
				if !strings.Contains(screens[i+1], "Report") {
					t.Fatalf("missing outer picker after stats screen %d", i)
				}
			}
		})
	}
}

func TestMenuCommandDoorStopsNestedSearchRecursion(t *testing.T) {
	c, _, _ := doorMenuHarness(t, "list", "", 0)
	c.inDoorStats = true
	c.e.RunRegistry["DOORMENU"] = runDoorMenu
	if _, _, err := runDoorCommand(c, "RUN:DOORMENU @RECENT"); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("recursive launch: %v", err)
	}
}
