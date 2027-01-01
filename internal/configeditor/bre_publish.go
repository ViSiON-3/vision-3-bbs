package configeditor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/google/uuid"
)

// kitUploader marks a file record as a kit this wizard published. Only a
// record carrying it, owned by no account, is ever replaced or retired.
const kitUploader = "League Setup"

func kitOurs(r file.FileRecord) bool {
	return r.UploadedBy == kitUploader && r.UploadedByID == file.NoUploaderID
}

// openKitAreas loads the file areas as saved on disk, which is what the BBS
// serves. An area added or repointed in this session is not among them, and
// neither is one the BBS would reject.
func (m Model) openKitAreas() error {
	fm, err := file.NewFileManager(m.dataPath(), m.configPath)
	if err != nil {
		return err
	}
	m.bre.fm = fm
	return nil
}

// kitAreas lists the areas a kit can go in. A file echo is left out: its
// files belong to the network that feeds it.
func (w *breSetup) kitAreas() []file.FileArea {
	var areas []file.FileArea
	if w.fm == nil {
		return nil
	}
	for _, a := range w.fm.ListAreas() {
		if !a.IsFileEcho() {
			areas = append(areas, a)
		}
	}
	return areas
}

// kitIn returns the wizard's record for name in area a, and whether anyone
// else has a record of that name there.
func (w *breSetup) kitIn(a file.FileArea, name string) (ours *file.FileRecord, other bool) {
	for _, r := range w.fm.GetFilesForArea(a.ID) {
		if !strings.EqualFold(r.Filename, name) {
			continue
		}
		if kitOurs(r) && ours == nil {
			ours = &r
		} else {
			other = true
		}
	}
	return ours, other
}

// findKit points the announcement at the area already holding the kit, so a
// later visit still says where to download it.
func (m Model) findKit() {
	w := m.bre
	w.announce.kitFile, w.announce.kitArea = "", ""
	name, err := w.announce.kitName()
	if err != nil || m.openKitAreas() != nil {
		return
	}
	for _, a := range w.kitAreas() {
		if ours, _ := w.kitIn(a, name); ours != nil {
			w.announce.kitFile, w.announce.kitArea = name, announceText(a.Name)
			return
		}
	}
}

func kitAccess(acs string) string {
	if strings.TrimSpace(acs) == "" {
		return "everyone"
	}
	return announceText(acs)
}

// publishKit puts the kit in the area's directory and lists it through the
// file manager, as an upload or a file echo delivery does. A file the
// wizard did not publish is never replaced, and a failure leaves the area
// as it was.
func (w *breSetup) publishKit(a file.FileArea) error {
	name, err := w.announce.kitName()
	if err != nil {
		return err
	}
	data, err := w.announce.kitZIP()
	if err != nil {
		return err
	}
	members, err := w.announce.kitMembers()
	if err != nil {
		return err
	}
	dir, err := w.fm.GetAreaUploadPath(a.ID)
	if err != nil {
		return err
	}
	ours, other := w.kitIn(a, name)
	if other {
		return errors.New("another file in that area has the kit's name")
	}
	path := filepath.Join(dir, name)
	describe := func(r *file.FileRecord) {
		r.Description = strings.Join(members[0].rows, "\n")
		r.Size = int64(len(data))
		r.UploadedAt = time.Now()
		r.UploadedBy, r.UploadedByID = kitUploader, file.NoUploaderID
		// The SysOp built and previewed it here, so it skips the upload queue.
		r.Reviewed = true
	}
	if ours == nil {
		if _, e := os.Lstat(path); e == nil {
			return errors.New("an unlisted file with the kit's name is in that area")
		} else if !errors.Is(e, os.ErrNotExist) {
			return e
		}
		if err = atomicfile.WriteFile(path, data, 0o644); err != nil {
			return err
		}
		record := file.FileRecord{ID: uuid.New(), AreaID: a.ID, Filename: name}
		describe(&record)
		if err = w.fm.AddFileRecord(record); err != nil {
			return errors.Join(err, os.Remove(path))
		}
	} else {
		if w.replace != path {
			w.replace = path
			return errors.New("already published there, press Enter again to replace it")
		}
		path = filepath.Join(dir, ours.Filename)
		// Without the old archive a failed listing could not be undone.
		old, e := os.ReadFile(path)
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
		if err = atomicfile.WriteFile(path, data, 0o644); err != nil {
			return err
		}
		if err = w.fm.UpdateFileRecord(ours.ID, describe); err != nil {
			if e == nil {
				return errors.Join(err, atomicfile.WriteFile(path, old, 0o644))
			}
			return errors.Join(err, os.Remove(path))
		}
	}
	w.replace = ""
	w.announce.kitFile, w.announce.kitArea = name, announceText(a.Name)
	w.notice = fmt.Sprintf("Published %s. The board draft now names it.", name)
	return nil
}

// retireKit unlists the wizard's kit and deletes its file through the file
// manager, which keeps the listing if the file cannot be removed.
func (w *breSetup) retireKit(a file.FileArea) error {
	name, err := w.announce.kitName()
	if err != nil {
		return err
	}
	ours, other := w.kitIn(a, name)
	if ours == nil {
		return errors.New("the wizard has no kit in that area")
	}
	if other {
		// Two records share the one file on disk.
		return errors.New("another listing there shares the kit's file, remove it first")
	}
	confirm := "retire:" + ours.ID.String()
	if w.replace != confirm {
		w.replace = confirm
		return errors.New("press R again to remove the kit from that area")
	}
	w.replace = ""
	deleted, err := w.fm.DeleteFileRecordIf(ours.ID, true, kitOurs)
	if err != nil {
		return err
	}
	if !deleted {
		return errors.New("that listing changed, look again")
	}
	if w.announce.kitArea == announceText(a.Name) {
		w.announce.kitFile, w.announce.kitArea = "", ""
	}
	w.notice = "Retired " + name + ". Update any posted announcement."
	return nil
}

func (m Model) updateKitArea(key string) {
	w := m.bre
	areas := w.kitAreas()
	if len(areas) == 0 {
		return
	}
	w.areaCursor = min(w.areaCursor, len(areas)-1)
	retiring := strings.HasPrefix(w.replace, "retire:")
	if key != "enter" && key != "r" && key != "R" || (key == "enter") == retiring {
		w.replace = ""
	}
	w.notice = ""
	var err error
	switch key {
	case "up":
		w.areaCursor = max(0, w.areaCursor-1)
	case "down":
		w.areaCursor = min(len(areas)-1, w.areaCursor+1)
	case "enter":
		err = w.publishKit(areas[w.areaCursor])
	case "r", "R":
		err = w.retireKit(areas[w.areaCursor])
	}
	if err != nil {
		w.problem = err.Error()
	}
}
