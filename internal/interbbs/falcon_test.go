package interbbs

import (
	"os"
	"path/filepath"
	"testing"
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
			at := falconTime(time.Unix(int64(minute*60+35), 0), n, boards)
			if at.IsZero() {
				continue
			}
			if at.Unix() <= int64(minute*60+35) || seen[n] || slots[at.Unix()/4] {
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
