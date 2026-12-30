package interbbs

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/leaf"
)

func TestBREInitializationNeverResetsExistingData(t *testing.T) {
	t.Chdir(t.TempDir())
	old := game
	defer func() { game = old }()
	game = "1"
	if err := os.MkdirAll("drive/1/DATA", 0700); err != nil {
		t.Fatal(err)
	}
	if err := realm("bre").initialize(context.Background()); err == nil || err.Error() != "refusing reset of existing data" {
		t.Fatalf("expected refusal before DOS startup, got %v", err)
	}
	if _, err := os.Stat("drive/1/INIT.COM"); !os.IsNotExist(err) {
		t.Fatal("installed reset keys on existing game")
	}
}

func TestBREBusyCycleDefersWithoutReleasingPlayerLock(t *testing.T) {
	t.Chdir(t.TempDir())
	old := game
	defer func() { game = old }()
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile("board.json", []byte(`{"game":`+strconv.Quote(filepath.Join(root, "drive", "1"))+`,"boards":{"1":"a"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir("cycle.lock", 0700); err != nil {
		t.Fatal(err)
	}
	if err = dispatch("cycle"); err != nil {
		t.Fatal(err)
	}
	if err = dispatch("play"); !errors.Is(err, os.ErrExist) {
		t.Fatal("second player admitted")
	}
	if _, err = os.Stat("cycle.lock"); err != nil {
		t.Fatal(err)
	}
}

func TestBREOfflineMaintenanceKeepsExportAndRejectsUnsafeImport(t *testing.T) {
	t.Chdir(t.TempDir())
	old := game
	defer func() { game = old }()
	game = "1"
	if err := os.MkdirAll("drive/1/IN", 0700); err != nil {
		t.Fatal(err)
	}
	var calls []string
	process := func(_ context.Context, mode string) error { calls = append(calls, mode); return nil }
	unsafe := errors.New("ambiguous receipt")
	if err := realm("bre").cycle(t.Context(), unsafe, process); err != unsafe || len(calls) != 0 {
		t.Fatal("processed unsafe import")
	}
	outage := &url.Error{Op: "Post", Err: errors.New("connection refused")}
	for _, failure := range []error{outage, leaf.ErrBREQueueFull} {
		if err := realm("bre").cycle(t.Context(), failure, process); err != failure {
			t.Fatalf("lost outage: %v", err)
		}
		if _, err := os.Stat("needs-export"); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Join(calls, ","); got != "planetary,inbound,outbound" {
		t.Fatal(got)
	}
}

func TestFalconOfflineCycleDoesNotRepeatDailyMaintenanceOrLoseRecon(t *testing.T) {
	t.Chdir(t.TempDir())
	old := game
	defer func() { game = old }()
	game = "2"
	if err := os.MkdirAll("drive/2/IN", 0700); err != nil {
		t.Fatal(err)
	}
	var calls []string
	process := func(_ context.Context, mode string) error { calls = append(calls, mode); return nil }
	for i, want := range []string{"recon,planetary", "inbound,outbound", "recon,inbound,outbound"} {
		if i == 2 {
			if err := os.WriteFile("needs-recon", nil, 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := realm("fe").cycle(t.Context(), leaf.ErrBREQueueFull, process); err != leaf.ErrBREQueueFull {
			t.Fatal(err)
		}
		if got := strings.Join(calls, ","); got != want {
			t.Fatalf("cycle %d got %s, want %s", i, got, want)
		}
		calls = nil
	}
	for _, name := range []string{"117F0102.002", "117F0302.002"} {
		if err := os.WriteFile(filepath.Join("drive", "2", "IN", name), []byte("sameheader12"+name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := realm("fe").cycle(t.Context(), nil, process); err == nil || !strings.Contains(err.Error(), "header collision") || len(calls) != 0 {
		t.Fatalf("unsafe FE import %v %v", calls, err)
	}
}
