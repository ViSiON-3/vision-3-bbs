package interbbs

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSREInvitationsRejectPitAndWorkWithoutGuestGame(t *testing.T) {
	for _, kind := range []string{"sre", "pit"} {
		files, err := sharedFiles(kind, "127.0.0.1:1234", nil, true)
		if err != nil {
			t.Fatal(err)
		}
		invite := files["invite2.json"]
		_, err = SREFiles("", "", invite, false)
		if (err == nil) != (kind == "sre") {
			t.Fatalf("SRE accepted wrong invitation type %s: %v", kind, err)
		}
		_, err = PitFiles("", invite)
		if (err == nil) != (kind == "pit") {
			t.Fatalf("Pit invitation check %s: %v", kind, err)
		}
	}
}

func TestSREMaintenanceSkipsDisconnectedSlotAndRetriesFailureOnceIdle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("game/DATA", 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"GALAXY", "SYSTEM", "EMPIRE"} {
		write("game/DATA/"+f+".II", "fixture")
	}
	write("sre-native", "#!/bin/sh\nexit 1\n")
	if err := checkSRE(".", true); err != nil {
		t.Fatal(err)
	}
	h := pitHub{sre: true, native: true}
	h.nodes[0] = &pitSession{name: "B2U1"}
	now := time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC)
	run := func() error { return h.maintainSRE(context.Background(), now) }
	if err := run(); err != nil {
		t.Fatal(err)
	}
	h.nodes[0] = nil
	if run() == nil {
		t.Fatal("failed maintenance marked complete")
	}
	t.Setenv("SRE_CLOCK", "0")
	write("sre-native", "#!/bin/sh\n[ -z \"${SRE_CLOCK+x}\" ] || exit 2\n[ \"$1\" = maintenance ] || exit 1\necho ok >> runs\n")
	for i := range 3 {
		if i == 2 {
			now = now.AddDate(0, 0, 1)
		}
		if err := run(); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := os.ReadFile("game/runs"); err != nil || string(b) != "ok\nok\n" {
		t.Fatalf("unexpected runs %q: %v", b, err)
	}
}

func TestSREBusyCannotStartSecondWriterDuringMaintenanceOrGrace(t *testing.T) {
	for _, maintenance := range []bool{true, false} {
		h := pitHub{sre: true, maintaining: maintenance}
		if !maintenance {
			h.nodes[0] = &pitSession{name: "B1U1"}
		}
		a, b := net.Pipe()
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer func() { _ = a.Close() }()
			var wg sync.WaitGroup
			h.attach(t.Context(), a, pitLogin{Board: 2, User: 1, Minutes: 1}, &wg)
			wg.Wait()
		}()
		_ = b.SetDeadline(time.Now().Add(3 * time.Second))
		data, err := io.ReadAll(b)
		_ = b.Close()
		<-done
		if err != nil || !strings.Contains(string(data), "SRE busy") {
			t.Fatalf("maintenance=%v: %q %v", maintenance, data, err)
		}
	}
}

func TestSREPreexistingLockSurvivesCancelledSession(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("game", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("game/INUSE.SR", []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := runGalaxy(ctx, true, &pitSession{name: "B1U1"}, 30, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); err == nil {
		t.Fatal("ignored existing session")
	}
	if b, err := os.ReadFile("game/INUSE.SR"); err != nil || string(b) != "existing" {
		t.Fatalf("existing marker lost %q %v", b, err)
	}
	if _, err := os.Stat("game/DOORFILE.SR"); !os.IsNotExist(err) {
		t.Fatal("overwrote caller before checking game lock")
	}
}

func TestSRECancelledNativeSessionReleasesMixedCaseMarker(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	t.Chdir(t.TempDir())
	if err := os.Mkdir("game", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("sre-native", []byte("#!/bin/sh\n: > InUse.SR\nexec cat\n"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	done := make(chan error, 1)
	go func() {
		done <- runGalaxy(ctx, true, &pitSession{name: "B2U1"}, 30, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	}()
	defer func() {
		cancel()
		if err := <-done; err == nil {
			t.Error("native fixture exited before cancellation")
		}
		if _, err := os.Stat("game/InUse.SR"); !os.IsNotExist(err) {
			t.Errorf("session left a stale marker: %v", err)
		}
	}()
	for {
		if _, err := os.Stat("game/InUse.SR"); err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("native process never created marker")
		}
		time.Sleep(10 * time.Millisecond)
	}
	marker, err := sreMarker()
	if err != nil || marker != filepath.Join("game", "InUse.SR") {
		t.Fatalf("wrong marker spelling %q: %v", marker, err)
	}
}

func TestSRESerialExitHelper(t *testing.T) {
	cfg := os.Getenv("SRE_TEST_CONF")
	if cfg == "" {
		return
	}
	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	port := regexp.MustCompile("port:([0-9]+)").FindSubmatch(data)
	if len(port) != 2 {
		t.Fatal("no serial port")
	}
	c, err := net.Dial("tcp", "127.0.0.1:"+string(port[1]))
	if err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
	os.Exit(17)
}

func TestSREDOSCleanSerialEOFDoesNotHideFailedExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SRE_TEST_BIN", exe)
	t.Setenv("PATH", dir)
	if err = os.WriteFile("dosbox-x", []byte("#!/bin/sh\nexport SRE_TEST_CONF=\"$3\"\nexec \"$SRE_TEST_BIN\" -test.run=^TestSRESerialExitHelper$\n"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	err = dosGalaxy(ctx, &pitSession{}, time.Now())
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 17 {
		t.Fatalf("lost DOSBox-X exit status: %v", err)
	}
}

func TestSREUnavailableInvitationRecordsDiagnostic(t *testing.T) {
	t.Chdir(t.TempDir())
	if Run("sre-play") != 1 {
		t.Fatal("missing invitation accepted")
	}
	b, err := os.ReadFile("sre-play.log")
	if err != nil || !strings.Contains(string(b), "play.json") {
		t.Fatalf("missing invitation diagnostic %q: %v", b, err)
	}
}
