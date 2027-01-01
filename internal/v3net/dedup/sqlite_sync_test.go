package dedup

import (
	"path/filepath"
	"testing"
)

// TestIndexDoesNotSyncUnderTest catches the index going back to syncing
// every commit in a test binary, which slowed every leaf test on a Windows
// runner (#1227).
func TestIndexDoesNotSyncUnderTest(t *testing.T) {
	ix, err := Open(filepath.Join(t.TempDir(), "dedup.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ix.Close() })

	var mode int
	if err := ix.db.QueryRow("PRAGMA synchronous").Scan(&mode); err != nil {
		t.Fatalf("read synchronous: %v", err)
	}
	if mode != 0 {
		t.Errorf("synchronous = %d, want 0 (OFF)", mode)
	}
}
