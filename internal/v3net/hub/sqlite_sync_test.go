package hub

import (
	"database/sql"
	"testing"
)

// TestDatabasesDoNotSyncUnderTest catches a hub or helper database that goes
// back to syncing every commit in a test binary, which made this package
// take over three minutes on a Windows runner (#1227).
func TestDatabasesDoNotSyncUnderTest(t *testing.T) {
	h, _ := setupTestHub(t)
	helper, err := sql.Open("sqlite", unsyncedDSN(t, "helper.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = helper.Close() })

	for name, db := range map[string]*sql.DB{"hub.New": h.db, "unsyncedDSN": helper} {
		var mode int
		if err := db.QueryRow("PRAGMA synchronous").Scan(&mode); err != nil {
			t.Fatalf("%s: read synchronous: %v", name, err)
		}
		if mode != 0 {
			t.Errorf("%s: synchronous = %d, want 0 (OFF)", name, mode)
		}
	}
}
