package menu

import (
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/doorstats"
)

// startPlay marks a successful launch and returns the timer to stop before
// cleanup, terminal restoration or waiting on the statistics store.
func (ctx *DoorCtx) startPlay() func() {
	ctx.startedAt = time.Now()
	return func() { ctx.playTime = time.Since(ctx.startedAt) }
}

// runCallerDoor runs a door the caller picked and records the launch. Doors
// the board runs for its own ends (the login sequence's, string and menu
// scripts, the file viewer) call executeDoor instead and are not counted.
func runCallerDoor(ctx *DoorCtx) error {
	err := executeDoor(ctx)
	// Not started (busy, or no time left), or ended in an error. A caller
	// who hung up, idled or ran out of time in the door did play it.
	if ctx.startedAt.IsZero() || (err != nil && !isSessionFatal(err)) {
		return err
	}
	code := strings.ToUpper(ctx.DoorName)
	if serr := ctx.Executor.recordDoorLaunch(doorstats.Launch{
		Door:    code,
		UserID:  ctx.User.ID,
		Node:    ctx.NodeNumber,
		Start:   ctx.startedAt.UTC().Truncate(time.Second),
		Seconds: int64(ctx.playTime.Seconds()),
	}); serr != nil {
		slog.Error("failed to record door launch", "node", ctx.NodeNumber, "door", code, "error", serr)
	}
	return err
}

// A reload must not prune a removed door between its lookup and the write.
func (e *MenuExecutor) recordDoorLaunch(l doorstats.Launch) error {
	e = e.shared()
	e.doorStatsMu.Lock()
	defer e.doorStatsMu.Unlock()
	if d, ok := e.GetDoorConfig(l.Door); !ok || d.IsMenuCommand() {
		return nil
	}
	return e.doorStats().Record(l)
}

func (e *MenuExecutor) doorStats() *doorstats.Store { return doorstats.Open(e.dataDir()) }

// PruneDoorStats removes the statistics of doors that are no longer
// configured. With no doors at all it does nothing: a missing doors.json
// loads as an empty one, and must not cost the board its history.
func (e *MenuExecutor) PruneDoorStats() {
	e = e.shared()
	e.doorStatsMu.Lock()
	defer e.doorStatsMu.Unlock()
	doors := e.DoorRegistry()
	if len(doors) == 0 {
		return
	}
	if err := e.doorStats().Prune(func(code string) bool { _, ok := doors[code]; return ok }); err != nil {
		slog.Error("failed to remove old door statistics", "error", err)
	}
}

// doorStatMenu is one menu DOORMENU generates from the statistics.
type doorStatMenu struct {
	// arg is the menu's name as DOORMENU takes it.
	arg string
	// title is the menu's heading, from strings.json.
	title func(*config.StringsConfig) string
	// own says the menu goes by the caller's launches, not the board's.
	own bool
	// before reports whether a door with totals a is listed above one with b.
	before func(a, b doorstats.Totals) bool
}

func doorPlayedLater(a, b doorstats.Totals) bool { return a.LastPlayed.After(b.LastPlayed) }

var doorStatMenus = []doorStatMenu{
	{"@MOSTPLAYED", func(s *config.StringsConfig) string { return s.DoorMenuMostPlayed }, false,
		func(a, b doorstats.Totals) bool { return a.Launches > b.Launches }},
	{"@RECENT", func(s *config.StringsConfig) string { return s.DoorMenuRecent }, false, doorPlayedLater},
	{"@MYRECENT", func(s *config.StringsConfig) string { return s.DoorMenuMyRecent }, true, doorPlayedLater},
	{"@LONGEST", func(s *config.StringsConfig) string { return s.DoorMenuLongest }, false,
		func(a, b doorstats.Totals) bool { return a.Seconds > b.Seconds }},
}

// parseDoorStatMenu reads DOORMENU's argument as a statistics menu and an
// optional number of doors, such as "@MOSTPLAYED 5". limit is 0 when none is
// given; ok is false when the argument is not one of the menus.
func parseDoorStatMenu(args string) (m *doorStatMenu, limit int, ok bool) {
	f := strings.Fields(strings.ToUpper(args))
	if len(f) == 0 || len(f) > 2 {
		return nil, 0, false
	}
	if len(f) == 2 {
		n, err := strconv.Atoi(f[1])
		if err != nil || n < 1 || n > config.MaxDoorMenuStatsLimit {
			return nil, 0, false
		}
		limit = n
	}
	for i := range doorStatMenus {
		if doorStatMenus[i].arg == f[0] {
			return &doorStatMenus[i], limit, true
		}
	}
	return nil, 0, false
}

// doorTotals returns the totals m goes by, or the board's for a nil m. A
// file that can't be read is logged and shown as no statistics.
func (e *MenuExecutor) doorTotals(m *doorStatMenu, userID int) map[string]doorstats.Totals {
	var totals map[string]doorstats.Totals
	var err error
	if m != nil && m.own {
		totals, err = e.doorStats().User(userID)
	} else {
		totals, err = e.doorStats().Doors()
	}
	if err != nil {
		slog.Error("failed to read door statistics", "error", err)
	}
	return totals
}

// buildDoorStatEntries lists the launched doors the caller would find in the
// generated menu, in m's order; limit 0 lists them all.
func buildDoorStatEntries(doors map[string]config.DoorConfig, cfg config.ServerConfig, m *doorStatMenu, totals map[string]doorstats.Totals, limit, level int, allows func(string) bool) []doorMenuEntry {
	var entries []doorMenuEntry
	for _, group := range doorMenuGroups(doors, cfg, level, allows) {
		for _, entry := range group {
			if !entry.door.IsMenuCommand() && totals[entry.code].Launches > 0 {
				entries = append(entries, entry)
			}
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		switch ta, tb := totals[a.code], totals[b.code]; {
		case m.before(ta, tb):
			return true
		case m.before(tb, ta):
			return false
		}
		if !strings.EqualFold(a.name, b.name) {
			return strings.ToUpper(a.name) < strings.ToUpper(b.name)
		}
		return a.code < b.code
	})
	if limit > 0 && len(entries) > limit {
		entries = entries[:limit]
	}
	return entries
}

// hasDoorStatTokens reports whether a row template shows statistics.
func hasDoorStatTokens(s string) bool {
	return strings.Contains(s, "^LC") || strings.Contains(s, "^TT") || strings.Contains(s, "^LP")
}

// expandDoorStatTokens fills a row's ^LC (launches), ^TT (total time) and
// ^LP (last played, never when it has not been).
func expandDoorStatTokens(s string, t doorstats.Totals, never string) string {
	last := never
	if !t.LastPlayed.IsZero() {
		last = boardTime(t.LastPlayed).Format("2006-01-02")
	}
	return strings.NewReplacer(
		"^LC", fmt.Sprintf("%5d", t.Launches),
		"^TT", fmt.Sprintf("%8s", formatDoorPlayTime(t.Seconds)),
		"^LP", fmt.Sprintf("%-10s", last),
	).Replace(s)
}

// formatDoorPlayTime shows a play time in hours and minutes, or in seconds
// below a minute.
func formatDoorPlayTime(seconds int64) string {
	switch {
	case seconds < 60:
		return fmt.Sprintf("%ds", seconds)
	case seconds < 3600:
		return fmt.Sprintf("%dm", seconds/60)
	}
	return fmt.Sprintf("%dh %02dm", seconds/3600, seconds/60%60)
}
