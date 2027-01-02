package file

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// sponsorManager is a manager over the file areas in body, and the path of
// its file_areas.json.
func sponsorManager(t *testing.T, body string) (*FileManager, string) {
	t.Helper()
	cfg := t.TempDir()
	path := filepath.Join(cfg, "file_areas.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	fm, err := NewFileManager(t.TempDir(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return fm, path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// A sponsor named only by handle is bound once, to the account holding the
// handle then, and saved. One that names no account is bound to nobody, so a
// later sign-up with the handle doesn't become the sponsor.
func TestBindSponsors(t *testing.T) {
	fm, path := sponsorManager(t, `[
		{"id":1,"tag":"A","name":"A","path":"a","sponsor":"Alice"},
		{"id":2,"tag":"B","name":"B","path":"b","sponsor":"Ghost"},
		{"id":3,"tag":"C","name":"C","path":"c","sponsor":"Bob","sponsor_id":9},
		{"id":4,"tag":"D","name":"D","path":"d"}]`)
	ids := map[string]int{"alice": 5, "bob": 6}
	idFor := func(h string) int { return ids[strings.ToLower(h)] }

	bound, unowned, err := fm.BindSponsors(idFor, nil)
	if err != nil || bound != 1 || unowned != 1 {
		t.Fatalf("BindSponsors = %d, %d, %v", bound, unowned, err)
	}
	for id, want := range map[int]int{1: 5, 2: NoSponsorID, 3: 9, 4: 0} {
		if a, _ := fm.GetAreaByID(id); a.SponsorID != want {
			t.Errorf("area %d SponsorID = %d, want %d", id, a.SponsorID, want)
		}
	}
	if saved := readFile(t, path); !strings.Contains(saved, `"sponsor_id": 5`) {
		t.Errorf("binding not saved:\n%s", saved)
	}

	ids["ghost"] = 7
	if bound, unowned, err := fm.BindSponsors(idFor, nil); err != nil || bound+unowned != 0 {
		t.Errorf("second run = %d, %d, %v", bound, unowned, err)
	}
	if a, _ := fm.GetAreaByID(2); a.SponsoredBy(7) {
		t.Error("a later account with the handle became the sponsor")
	}
}

// A board with no file sponsors has nothing to bind, so its file, and the
// time on it the config watcher compares, are left alone.
func TestBindSponsorsLeavesAnUnsponsoredFileAlone(t *testing.T) {
	const body = `[{"id":1,"tag":"A","name":"A","path":"a","kept":"by hand"}]`
	fm, path := sponsorManager(t, body)
	if _, _, err := fm.BindSponsors(func(string) int { return 5 }, nil); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != body {
		t.Errorf("file rewritten:\n%s", got)
	}
}

// With nothing to bind, a configs directory the BBS can't write (its lock
// file goes there too) is no error: the config watcher would retry the
// reload at every poll.
func TestBindSponsorsNothingToBindInReadOnlyConfigs(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions aren't enforced here")
	}
	fm, path := sponsorManager(t, `[{"id":1,"tag":"A","name":"A","path":"a"},{"id":2,"tag":"B","name":"B","path":"b","sponsor":"Bob","sponsor_id":5}]`)
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	nameFor := func(int) (string, bool) { return "Bob", true }
	if _, _, err := fm.BindSponsors(func(string) int { return 0 }, nameFor); err != nil {
		t.Errorf("nothing to bind, but: %v", err)
	}
}

// The binding is made to the file as it is now: an area the config editor
// added or changed since the BBS loaded it isn't undone.
func TestBindSponsorsKeepsAnotherWritersChange(t *testing.T) {
	fm, path := sponsorManager(t, `[{"id":1,"tag":"A","name":"Old","path":"a","sponsor":"Alice"}]`)
	edited := `[{"id":1,"tag":"A","name":"New","path":"a","sponsor":"Alice"},{"id":2,"tag":"B","name":"B","path":"b"}]`
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := fm.BindSponsors(func(string) int { return 5 }, nil); err != nil {
		t.Fatal(err)
	}
	saved := readFile(t, path)
	for _, want := range []string{`"name": "New"`, `"tag": "B"`, `"sponsor_id": 5`} {
		if !strings.Contains(saved, want) {
			t.Errorf("saved file lacks %s:\n%s", want, saved)
		}
	}
	if a, _ := fm.GetAreaByID(1); !a.SponsoredBy(5) {
		t.Errorf("running area = %+v, want sponsor #5", a)
	}
}

// If the sponsor was changed in the file after the BBS loaded it, the
// running area doesn't get the new sponsor's ID under the old name: the
// reload the change has queued brings both.
func TestBindSponsorsIgnoresAChangedSponsorInMemory(t *testing.T) {
	fm, path := sponsorManager(t, `[{"id":1,"tag":"A","name":"A","path":"a","sponsor":"Alice"}]`)
	if err := os.WriteFile(path, []byte(`[{"id":1,"tag":"A","name":"A","path":"a","sponsor":"Bob"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := fm.BindSponsors(func(string) int { return 6 }, nil); err != nil {
		t.Fatal(err)
	}
	if a, _ := fm.GetAreaByID(1); a.Sponsor != "Alice" || a.SponsorID != 0 {
		t.Errorf("running area = %+v, want Alice still unbound", a)
	}
}

// A binding that can't be saved isn't made in memory either.
func TestBindSponsorsSaveFailureLeavesAreasUnbound(t *testing.T) {
	// The save is made to fail with a read-only directory, which Windows
	// doesn't enforce and root ignores.
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions aren't enforced here")
	}
	fm, path := sponsorManager(t, `[{"id":1,"tag":"A","name":"A","path":"a","sponsor":"Alice"}]`)
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if _, _, err := fm.BindSponsors(func(string) int { return 5 }, nil); err == nil {
		t.Fatal("BindSponsors saved into a read-only directory")
	}
	if a, _ := fm.GetAreaByID(1); a.SponsorID != 0 || a.SponsoredBy(5) {
		t.Errorf("after a failed save, SponsorID = %d", a.SponsorID)
	}
}

// A bound sponsor's stored name follows a rename of its account; one whose
// account is gone is left as it is.
func TestBindSponsorsFollowsRename(t *testing.T) {
	fm, path := sponsorManager(t, `[
		{"id":1,"tag":"A","name":"A","path":"a","sponsor":"Bob","sponsor_id":5},
		{"id":2,"tag":"B","name":"B","path":"b","sponsor":"Gone","sponsor_id":9}]`)
	names := map[int]string{5: "Robert"}
	nameFor := func(id int) (string, bool) { n, ok := names[id]; return n, ok }
	if _, _, err := fm.BindSponsors(func(string) int { return 0 }, nameFor); err != nil {
		t.Fatal(err)
	}
	if a, _ := fm.GetAreaByID(1); a.Sponsor != "Robert" || a.SponsorID != 5 {
		t.Errorf("area A sponsor = %q #%d, want Robert #5", a.Sponsor, a.SponsorID)
	}
	if a, _ := fm.GetAreaByID(2); a.Sponsor != "Gone" || a.SponsorID != 9 {
		t.Errorf("area B sponsor = %q #%d, want it untouched", a.Sponsor, a.SponsorID)
	}
	if saved := readFile(t, path); !strings.Contains(saved, `"sponsor": "Robert"`) {
		t.Errorf("rename not saved:\n%s", saved)
	}
}
