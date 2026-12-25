//go:build !windows

package menu

import (
	"errors"
	"net"
	"reflect"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/doorstats"
	"github.com/ViSiON-3/vision-3-bbs/internal/editor"
	"golang.org/x/term"
)

// Other callers' launches can push a door off the list while a caller looks
// at it; picking it still works.
func TestDoorStatMenuPicksDoorPushedOffTheList(t *testing.T) {
	c, _, calls := doorStatsHarness(t, "", 4)
	s := newDoorcovSession()
	t.Cleanup(func() { resetSessionIH(s) })
	c.s, c.terminal = s, term.NewTerminal(s, "")
	s.whenOutput("Most Played", func() {
		for range 5 {
			if err := c.e.doorStats().Record(doorstats.Launch{Door: "D04", UserID: 1, Start: doorStatsT0}); err != nil {
				t.Error(err)
			}
		}
		s.send("1\rq")
	})
	if _, _, err := runDoorMenu(c, "@MOSTPLAYED 1"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"D02"}; !reflect.DeepEqual(*calls, want) {
		t.Errorf("launched %v, want %v", *calls, want)
	}
}

func TestDoorLaunchIsRecorded(t *testing.T) {
	sh := func(script string) config.DoorConfig {
		return config.DoorConfig{Commands: []string{"/bin/sh", "-c", script}}
	}
	doors := map[string]config.DoorConfig{
		"GAME":   sh("sleep 1.1"),
		"EXIT3":  sh("exit 3"),
		"BROKEN": {Commands: []string{"/nonexistent/door"}},
	}
	clean := sh("true")
	clean.CleanupCommand = "/bin/sh"
	clean.CleanupArgs = []string{"-c", "sleep 2"}
	doors["CLEAN"] = clean
	busy := sh("true")
	busy.SingleInstance = true
	doors["BUSY"] = busy

	run := func(t *testing.T, code string, h RunnableFunc, args, input string) map[string]doorstats.Totals {
		doorcovIsolateTemp(t)
		env := newMenuEnv(t)
		env.e.SetDoorRegistry(doors)
		s := newDoorcovSession()
		s.whenOutput("Press Enter to continue...", func() { s.send("\r") })
		s.send(input)
		doorcovRun(env, s, h, env.caller, args)
		u, err := env.e.doorStats().User(env.caller.ID)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	reg := map[string]RunnableFunc{}
	registerPlaceholderRunnables(reg)
	for _, tc := range []struct {
		name, args, input string
		h                 RunnableFunc
	}{{"DOOR", "game", "", reg["DOOR:"]}, {"OPENDOOR", "", "game\r", runOpenDoor}} {
		t.Run(tc.name, func(t *testing.T) {
			got := run(t, "GAME", tc.h, tc.args, tc.input)["GAME"]
			if got.Launches != 1 || got.Seconds < 1 || time.Since(got.LastPlayed) > time.Minute {
				t.Errorf("recorded %+v", got)
			}
		})
	}
	t.Run("cleanup time does not count", func(t *testing.T) {
		got := run(t, "CLEAN", reg["DOOR:"], "CLEAN", "")["CLEAN"]
		if got.Launches != 1 || got.Seconds >= 2 {
			t.Errorf("cleanup included in play time: %+v", got)
		}
	})
	t.Run("nonzero exit counts", func(t *testing.T) {
		if got := run(t, "EXIT3", reg["DOOR:"], "EXIT3", ""); got["EXIT3"].Launches != 1 {
			t.Errorf("recorded %+v", got)
		}
	})
	t.Run("failed start does not", func(t *testing.T) {
		if got := run(t, "BROKEN", reg["DOOR:"], "BROKEN", ""); len(got) != 0 {
			t.Errorf("recorded %+v", got)
		}
	})
	t.Run("busy does not", func(t *testing.T) {
		doorcovIsolateTemp(t)
		if err := acquireDoorLock("BUSY", 9); err != nil {
			t.Fatal(err)
		}
		defer releaseDoorLock("BUSY", 9)
		env := newMenuEnv(t)
		env.e.SetDoorRegistry(doors)
		doorcovRun(env, newDoorcovSession(), reg["DOOR:"], env.caller, "BUSY")
		if got, _ := env.e.doorStats().Doors(); len(got) != 0 {
			t.Errorf("recorded %+v", got)
		}
	})
}

// Every caller passes through the login sequence, so its doors would top the
// lists without anyone picking them.
func TestLoginSequenceDoorIsNotRecorded(t *testing.T) {
	doorcovIsolateTemp(t)
	env := newMenuEnv(t)
	env.e.SetDoorRegistry(map[string]config.DoorConfig{"NEWS": {Commands: []string{"/bin/sh", "-c", "echo LOGIN-DOOR-RAN"}}})
	env.e.RunRegistry = map[string]RunnableFunc{}
	registerPlaceholderRunnables(env.e.RunRegistry)
	env.e.SetLoginSequence([]config.LoginItem{{Command: "DOOR:NEWS"}})
	r := doorcovRun(env, newDoorcovSession(), runFullLoginSequence, env.caller, "")
	if !r.has("LOGIN-DOOR-RAN") {
		t.Fatalf("err=%v, the door did not run:\n%s", r.err, r.text())
	}
	if got, _ := env.e.doorStats().Doors(); len(got) != 0 {
		t.Errorf("recorded %+v", got)
	}
}

// TestRefusedRemoteDoorDoesNotCount checks the caller-facing path where the
// runner reports a connection failure on screen and returns nil.
func TestRefusedRemoteDoorDoesNotCount(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host, port := (&doorServer{ln: ln}).hostPort(t)
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"telnet", "rlogin"} {
		t.Run(kind, func(t *testing.T) {
			ctx := newRLoginDoorCtx(t, newRelaySession(t), config.DoorConfig{Type: kind, Host: host, Port: port, ConnectTimeout: 2})
			cfg := ctx.Executor.GetServerConfig()
			cfg.DataDir = t.TempDir()
			ctx.Executor.SetServerConfig(cfg)
			ctx.Executor.SetDoorRegistry(map[string]config.DoorConfig{ctx.DoorName: ctx.Config})
			if err := runCallerDoor(ctx); err != nil {
				t.Fatal(err)
			}
			got, err := ctx.Executor.doorStats().Doors()
			if err != nil || len(got) != 0 {
				t.Fatalf("failed dial recorded: %v, %v", got, err)
			}
		})
	}
}

// TestDoorIdleCountsOnlyStartedProcesses distinguishes identical logoff errors
// from a game that ran and a failed launch whose cleanup outlasted the timer.
func TestDoorIdleCountsOnlyStartedProcesses(t *testing.T) {
	for _, tc := range []struct {
		name string
		door config.DoorConfig
		want int
	}{
		{"idle in game", config.DoorConfig{Commands: []string{"/bin/sh", "-c", "cat >/dev/null"}}, 1},
		{"idle after failed start", config.DoorConfig{Commands: []string{"/nonexistent/door"}, CleanupCommand: "/bin/sh", CleanupArgs: []string{"-c", "sleep 1"}}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doorcovIsolateTemp(t)
			s := newDoorcovSession()
			ctx := idleDoorCtx(t, s, tc.door)
			ctx.Executor.SetDoorRegistry(map[string]config.DoorConfig{ctx.DoorName: tc.door})
			if err := doorcovExec(t, s, runCallerDoor, ctx); !errors.Is(err, editor.ErrIdleTimeout) {
				t.Fatalf("expected idle timeout, got %v", err)
			}
			got, err := ctx.Executor.doorStats().Doors()
			if err != nil || len(got) != tc.want {
				t.Fatalf("recorded %+v, %v, want %d played doors", got, err, tc.want)
			}
		})
	}
}
