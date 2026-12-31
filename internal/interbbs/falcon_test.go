package interbbs

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

func TestFalconSameHeaderDifferentSendersNeverReachDOS(t *testing.T) {
	in, archive := t.TempDir(), t.TempDir()
	for i, name := range []string{"117F0201.002", "117F0301.002"} {
		data := append([]byte("123456789012"), 10, 29, 0, byte(i+2), 1)
		if err := os.WriteFile(filepath.Join(in, name), data, 0600); err != nil {
			t.Fatal(err)
		}
		err := archiveFalcon(in, archive)
		if i == 0 {
			if err != nil {
				t.Fatal(err)
			}
			if err = archiveFalcon(in, archive); err != nil {
				t.Fatal("identical retry", err)
			}
			if err = os.Remove(filepath.Join(in, name)); err != nil {
				t.Fatal(err)
			}
		} else if err == nil {
			t.Fatal("accepted a colliding header after a previous import")
		}
	}
}

func TestFalconSlotsSeparateSparseBoardsAcrossMinuteBoundary(t *testing.T) {
	boards := map[int]string{1: "a", 3: "b", 4: "c", 6: "d", 9: "e", 20: "f", 99: "g", 200: "h", 255: "i"}
	seen := map[int]bool{}
	slots := map[int64]bool{}
	for minute := 0; minute < 2; minute++ {
		for n := range boards {
			at := falconTime(time.Unix(int64(minute*60+1), 0), n, boards)
			if at.IsZero() {
				continue
			}
			if at.Unix() <= int64(minute*60+1) || seen[n] || slots[at.Unix()/4] {
				t.Fatalf("duplicate export slot %d at %v", n, at)
			}
			seen[n] = true
			slots[at.Unix()/4] = true
		}
	}
	if len(seen) != len(boards) {
		t.Fatal("missed export")
	}
}

func TestFalconLateStartCannotTakeNextBoardsSlot(t *testing.T) {
	boards := map[int]string{1: "a", 2: "b"}
	start := time.Unix(120, 0)
	late := start.Add(4 * time.Second)
	if at := falconTime(late, 1, boards); !at.IsZero() {
		t.Errorf("missed slot rescheduled at %v", at)
	}
	for _, now := range []time.Time{start, late} {
		if at := falconTime(now, 2, boards); !at.Equal(start.Add(6 * time.Second)) {
			t.Errorf("second board shifted to %v", at)
		}
	}
}

func TestFalconArchivePublishesCompleteEntryWithoutFollowingDanglingLink(t *testing.T) {
	in, archive := t.TempDir(), t.TempDir()
	data := []byte("123456789012payload")
	if err := os.WriteFile(filepath.Join(in, "117F0201.002"), data, 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(archive, "313233343536373839303132")
	target := filepath.Join(t.TempDir(), "unrelated")
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := archiveFalcon(in, archive); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("archive wrote through a stale link")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(data) {
		t.Fatalf("incomplete archive %q: %v", got, err)
	}
}

func TestFalconVariableExchangeCannotMoveExportsIntoSameSecond(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		boards := map[int]string{1: "a", 2: "b"}
		for n, mode := range []string{"planetary", "outbound"} {
			at := falconTime(start, n+1, boards)
			if n == 0 {
				time.Sleep(6 * time.Second)
			}
			process := falconExporter(at, func(_ context.Context, cmd string) error {
				if cmd == mode && !time.Now().Equal(at.Add(10*time.Second)) {
					t.Errorf("%s started at %v, expected %v", cmd, time.Now(), at.Add(10*time.Second))
				}
				return nil
			})
			if err := process(t.Context(), mode); err != nil {
				t.Fatal(err)
			}
		}
		late := falconExporter(falconTime(start, 1, boards), func(context.Context, string) error { t.Fatal("ran a late export"); return nil })
		if err := late(t.Context(), "outbound"); err == nil {
			t.Fatal("missed export not reported")
		}
	})
}
