package file

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
	"github.com/ViSiON-3/vision-3-bbs/internal/configmerge"
)

// BindSponsors gives each area whose Sponsor has no account ID yet the ID
// of the account holding that handle, as idFor returns it, or NoSponsorID
// when idFor finds none (0 or less). The BBS runs it whenever it loads the
// areas, for a sponsor set by name in the config editor or by hand. Once
// bound, only the ID counts, so a purged or renamed sponsor's area can't
// pass to whoever takes the old handle. It reports how many areas it bound
// to an account and how many to nobody.
//
// A sponsor already bound keeps its account; when nameFor reports that the
// account's handle has since changed, the stored name follows it. nameFor
// may be nil.
//
// The change is made to file_areas.json as it is on disk, under the lock its
// other writers take, and the file is written only when something changed.
// The areas in memory follow once it is saved, so after an error nobody has
// become a sponsor. An area whose sponsor differs on disk is left as it was
// in memory, for the reload that brings the rest of the edit.
func (fm *FileManager) BindSponsors(idFor func(handle string) int, nameFor func(id int) (string, bool)) (bound, unowned int, err error) {
	if !fm.sponsorsNeedBinding(idFor, nameFor) {
		return 0, 0, nil
	}
	lock, err := configmerge.Lock(fm.configPath)
	if err != nil {
		return 0, 0, fmt.Errorf("locking file areas: %w", err)
	}
	defer lock.Release()

	data, err := os.ReadFile(fm.configPath)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, fmt.Errorf("reading file areas: %w", err)
	}
	var areas []FileArea
	if err := json.Unmarshal(data, &areas); err != nil {
		return 0, 0, fmt.Errorf("parsing file areas %s: %w", fm.configPath, err)
	}

	was := map[int]FileArea{} // the areas changed, as they were
	for i := range areas {
		a := &areas[i]
		before := *a
		if !bindSponsor(a, idFor, nameFor) {
			continue
		}
		was[a.ID] = before
		switch {
		case before.SponsorID != 0:
			slog.Info("file area sponsor's name follows a rename of its account", "area", a.Tag, "was", before.Sponsor, "now", a.Sponsor, "id", a.SponsorID)
		case a.SponsorID == NoSponsorID:
			unowned++
			slog.Warn("file area sponsor names no account, so the area has no sponsor until it is set again", "area", a.Tag, "sponsor", a.Sponsor)
		default:
			bound++
			slog.Info("file area sponsor bound to an account", "area", a.Tag, "sponsor", a.Sponsor, "id", a.SponsorID)
		}
	}
	if len(was) == 0 {
		return 0, 0, nil
	}
	if data, err = json.MarshalIndent(areas, "", "  "); err != nil {
		return 0, 0, fmt.Errorf("marshal file areas: %w", err)
	}
	if err := atomicfile.WriteFile(fm.configPath, data, configmerge.FileMode(fm.configPath, 0o644)); err != nil {
		return 0, 0, fmt.Errorf("saving file areas: %w", err)
	}
	fm.adoptSponsors(areas, was)
	return bound, unowned, nil
}

// sponsorsNeedBinding reports whether BindSponsors would change an area as
// loaded, so a board with nothing to bind takes no lock on its configs.
func (fm *FileManager) sponsorsNeedBinding(idFor func(string) int, nameFor func(int) (string, bool)) bool {
	for _, a := range fm.ListAreas() { // copies
		if bindSponsor(&a, idFor, nameFor) {
			return true
		}
	}
	return false
}

// bindSponsor binds a's sponsor, or updates its name after a rename, and
// reports whether it changed a.
func bindSponsor(a *FileArea, idFor func(string) int, nameFor func(int) (string, bool)) bool {
	switch {
	case a.Sponsor == "":
		return false
	case a.SponsorID == 0:
		a.SponsorID = NoSponsorID
		if id := idFor(a.Sponsor); id > 0 {
			a.SponsorID = id
		}
		return true
	case a.SponsorID > 0 && nameFor != nil:
		name, ok := nameFor(a.SponsorID)
		if !ok || name == "" || strings.EqualFold(name, a.Sponsor) {
			return false
		}
		a.Sponsor = name
		return true
	}
	return false
}

// adoptSponsors gives the areas in memory the sponsors saved in areas, for
// those in was whose sponsor in memory is the one that was bound. An area is
// replaced, not changed in place: a caller may be reading the old one.
func (fm *FileManager) adoptSponsors(areas []FileArea, was map[int]FileArea) {
	fm.muAreas.Lock()
	defer fm.muAreas.Unlock()
	for _, a := range areas {
		before, changed := was[a.ID]
		cur := fm.fileAreas[a.ID]
		if !changed || cur == nil || cur.Sponsor != before.Sponsor || cur.SponsorID != before.SponsorID {
			continue
		}
		updated := *cur
		updated.Sponsor, updated.SponsorID = a.Sponsor, a.SponsorID
		fm.fileAreas[a.ID] = &updated
	}
}
