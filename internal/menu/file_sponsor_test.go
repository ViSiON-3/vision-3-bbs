package menu

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/file"
)

// sponsorFileAreas makes env's caller the sponsor of the file areas in ids
// and of no others, as the config editor and a reload would.
func sponsorFileAreas(t *testing.T, env *menuEnv, ids ...int) {
	t.Helper()
	path := filepath.Join(env.e.RootConfigPath, "file_areas.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var areas []file.FileArea
	if err := json.Unmarshal(data, &areas); err != nil {
		t.Fatal(err)
	}
	for i := range areas {
		areas[i].Sponsor, areas[i].SponsorID = "", 0
		for _, id := range ids {
			if areas[i].ID == id {
				areas[i].Sponsor, areas[i].SponsorID = env.caller.Handle, env.caller.ID
			}
		}
	}
	if data, err = json.Marshal(areas); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := env.e.FileMgr.Reload(); err != nil {
		t.Fatal(err)
	}
}

// A file area's sponsor, an ordinary caller with no role, can delete a file
// in it, and nothing in an area they don't sponsor (#1206).
func TestFileSponsorKillsOnlyInTheirArea(t *testing.T) {
	useRoles(t, `{"roles": []}`)
	env := lightbarListEnv(t)
	sponsorFileAreas(t, env, 1)
	id, p := addReviewUpload(t, env, 1, "DOOMED.ZIP", 4)
	r := env.runCmd("LISTFILES", env.caller, "", "kYq")
	if !r.has("Delete DOOMED.ZIP from disk?") || reloadedFileRecord(t, env, id) != nil {
		t.Fatalf("the sponsor couldn't delete:\n%s", r.text())
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("file still on disk: %v", err)
	}

	sponsorFileAreas(t, env, 2)
	id, _ = addReviewUpload(t, env, 1, "KEEP.ZIP", 4)
	r = env.runCmd("LISTFILES", env.caller, "", "kYq")
	if r.has("Delete KEEP.ZIP") || reloadedFileRecord(t, env, id) == nil {
		t.Errorf("a sponsor of UPLOADS deleted from GENERAL:\n%s", r.text())
	}
}

// A sponsor can move a file only to another area they sponsor: a move puts a
// file in front of the other area's callers.
func TestFileSponsorMoveNeedsBothAreas(t *testing.T) {
	useRoles(t, `{"roles": []}`)
	env := lightbarListEnv(t)
	sponsorFileAreas(t, env, 1)
	id, _ := addReviewUpload(t, env, 1, "MOVER.ZIP", 4)
	r := env.runCmd("LISTFILES", env.caller, "", "m2\rq")
	if !r.has("You don't manage the files in Upload Queue.") || reloadedFileRecord(t, env, id).AreaID != 1 {
		t.Errorf("move into an unsponsored area wasn't refused:\n%s", r.text())
	}
	sponsorFileAreas(t, env, 1, 2)
	env.runCmd("LISTFILES", env.caller, "", "m2\rYq")
	if got := reloadedFileRecord(t, env, id).AreaID; got != 2 {
		t.Errorf("area = %d after a move between sponsored areas, want 2", got)
	}
}

// A sponsor removed while they are at the prompt can't finish the change.
func TestFileSponsorRemovedAtPrompt(t *testing.T) {
	useRoles(t, `{"roles": []}`)
	env := lightbarListEnv(t)
	sponsorFileAreas(t, env, 1)
	id, _ := addReviewUpload(t, env, 1, "DOOMED.ZIP", 4)
	env.whenOutput("Delete DOOMED.ZIP from disk?", func() { sponsorFileAreas(t, env) })
	r := env.runCmd("LISTFILES", env.caller, "", "kYq")
	if !r.has("You can no longer manage files in this area. Nothing was changed.") || reloadedFileRecord(t, env, id) == nil {
		t.Errorf("a removed sponsor deleted the file:\n%s", r.text())
	}
}

// The review queue opens for a sponsor on their areas only, and a menu's
// PERM:files.manage agrees with it.
func TestFileSponsorReviewQueueAndMenuTerm(t *testing.T) {
	useRoles(t, `{"roles": []}`)
	env := newMenuEnv(t)
	sponsorFileAreas(t, env, 1)
	addReviewUpload(t, env, 1, "MINE.ZIP", 4)
	addReviewUpload(t, env, 2, "THEIRS.ZIP", 4)
	r := env.runCmd("EDITFILERECORD", env.caller, "", "Y\rQ\r")
	if !r.has("MINE.ZIP") || r.has("THEIRS.ZIP") {
		t.Errorf("review queue for GENERAL's sponsor:\n%s", r.text())
	}
	for id, want := range map[int]bool{1: true, 2: false} {
		env.caller.CurrentFileAreaID = id
		if got := env.e.fileManagement(env.um, env.caller, id).Allowed; got != want {
			t.Errorf("area %d: manages = %v, want %v", id, got, want)
		}
		if got := env.e.currentFileAreaScope(env.caller).SponsorID == env.caller.ID; got != want {
			t.Errorf("area %d: menu scope names the caller as sponsor = %v, want %v", id, got, want)
		}
	}
}
