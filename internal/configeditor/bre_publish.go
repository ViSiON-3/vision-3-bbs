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

func kitRecord(r file.FileRecord, name string) bool {
	return strings.EqualFold(r.Filename, name)
}

func kitOurs(r file.FileRecord) bool {
	return r.UploadedBy == kitUploader && r.UploadedByID == file.NoUploaderID
}

// kitAreas lists the areas a kit can go in. A file echo is left out: its
// files belong to the network that feeds it.
func (m Model) kitAreas() []file.FileArea {
	var areas []file.FileArea
	for _, a := range m.configs.FileAreas {
		if !a.IsFileEcho() && a.ID > 0 && a.Path != "" {
			areas = append(areas, a)
		}
	}
	return areas
}

func (m Model) kitAreaDir(a file.FileArea) string {
	return filepath.Join(m.dataPath(), "files", a.Path)
}

// kitPublished reports whether the wizard's kit named name is listed in a.
func (m Model) kitPublished(a file.FileArea, name string) bool {
	list, err := file.ReadAreaMetadata(m.kitAreaDir(a))
	if err != nil {
		return false
	}
	for _, r := range list {
		if kitRecord(r, name) && kitOurs(r) {
			return true
		}
	}
	return false
}

// findKit points the announcement at the area already holding the kit, so a
// later visit still says where to download it.
func (m Model) findKit() {
	w := m.bre
	w.announce.kitFile, w.announce.kitArea = "", ""
	name, err := w.announce.kitName()
	if err != nil {
		return
	}
	for _, a := range m.kitAreas() {
		if m.kitPublished(a, name) {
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

// publishKit puts the kit in the area's directory and lists it, under the
// lock the BBS takes on that list. A file the wizard did not publish is
// never replaced, and a failure leaves the area as it was.
func (m Model) publishKit(a file.FileArea) error {
	w := m.bre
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
	dir := m.kitAreaDir(a)
	if info, e := os.Stat(dir); e != nil || !info.IsDir() {
		return errors.New("that area has no directory yet, save and restart the BBS")
	}
	path := filepath.Join(dir, name)
	var old []byte
	wrote, had := false, false
	err = file.UpdateAreaMetadata(dir, func(list []file.FileRecord) ([]file.FileRecord, error) {
		at := -1
		for i, r := range list {
			if !kitRecord(r, name) {
				continue
			}
			if !kitOurs(r) {
				return nil, errors.New("another file in that area has the kit's name")
			}
			at = i
		}
		if at < 0 {
			if _, e := os.Lstat(path); e == nil {
				return nil, errors.New("an unlisted file with the kit's name is in that area")
			} else if !errors.Is(e, os.ErrNotExist) {
				return nil, e
			}
		} else {
			if w.replace != path {
				w.replace = path
				return nil, errors.New("already published there, press Enter again to replace it")
			}
			path = filepath.Join(dir, list[at].Filename)
			if b, e := os.ReadFile(path); e == nil {
				old, had = b, true
			}
		}
		if e := atomicfile.WriteFile(path, data, 0o644); e != nil {
			return nil, e
		}
		wrote = true
		record := file.FileRecord{ID: uuid.New(), AreaID: a.ID, Filename: name}
		if at >= 0 {
			record = list[at]
		}
		record.Description = strings.Join(members[0].rows, "\n")
		record.Size = int64(len(data))
		record.UploadedAt = time.Now()
		record.UploadedBy, record.UploadedByID = kitUploader, file.NoUploaderID
		// The SysOp built and previewed it here, so it skips the upload queue.
		record.Reviewed = true
		if at >= 0 {
			list[at] = record
			return list, nil
		}
		return append(list, record), nil
	})
	if err != nil && wrote {
		if had {
			err = errors.Join(err, atomicfile.WriteFile(path, old, 0o644))
		} else {
			err = errors.Join(err, os.Remove(path))
		}
	}
	if err != nil {
		return err
	}
	w.replace = ""
	w.announce.kitFile, w.announce.kitArea = name, announceText(a.Name)
	w.notice = fmt.Sprintf("Published %s. The board draft now names it.", name)
	return nil
}

// retireKit unlists the wizard's kit and then removes its file, so a caller
// is never offered a download that is gone.
func (m Model) retireKit(a file.FileArea) error {
	w := m.bre
	name, err := w.announce.kitName()
	if err != nil {
		return err
	}
	dir, gone := m.kitAreaDir(a), ""
	err = file.UpdateAreaMetadata(dir, func(list []file.FileRecord) ([]file.FileRecord, error) {
		for i, r := range list {
			if !kitRecord(r, name) || !kitOurs(r) {
				continue
			}
			if w.replace != "retire:"+dir {
				w.replace = "retire:" + dir
				return nil, errors.New("press R again to remove the kit from that area")
			}
			gone = r.Filename
			return append(list[:i:i], list[i+1:]...), nil
		}
		return nil, errors.New("the wizard has no kit in that area")
	})
	if err != nil {
		return err
	}
	w.replace = ""
	if w.announce.kitArea == announceText(a.Name) {
		w.announce.kitFile, w.announce.kitArea = "", ""
	}
	w.notice = "Retired " + name + ". Update any posted announcement."
	if err = os.Remove(filepath.Join(dir, gone)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (m Model) updateKitArea(key string) {
	w := m.bre
	areas := m.kitAreas()
	if len(areas) == 0 {
		return
	}
	w.areaCursor = min(w.areaCursor, len(areas)-1)
	if key != "enter" && key != "r" && key != "R" {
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
		if strings.HasPrefix(w.replace, "retire:") {
			w.replace = ""
		}
		err = m.publishKit(areas[w.areaCursor])
	case "r", "R":
		if !strings.HasPrefix(w.replace, "retire:") {
			w.replace = ""
		}
		err = m.retireKit(areas[w.areaCursor])
	}
	if err != nil {
		w.problem = err.Error()
	}
}
