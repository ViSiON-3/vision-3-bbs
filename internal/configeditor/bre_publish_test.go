package configeditor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/google/uuid"
)

// publishModel is an installed league on a board with two local file areas
// and a file echo, at the kit preview.
func publishModel(t *testing.T) (Model, string, string) {
	t.Helper()
	m, home := announceModel(t, ftnLeague())
	root := filepath.Dir(filepath.Dir(home))
	m.configs.FileAreas = []file.FileArea{
		{ID: 1, Tag: "ECHO", Name: "Net Files", Path: "echo", Network: "lab", FileEcho: "LAB_FILES"},
		{ID: 2, Tag: "DOORS", Name: "Door Games", Path: "doors", ACSDownload: "s20"},
		{ID: 3, Tag: "SYSOP", Name: "SysOp Only", Path: "sysop", ACSList: "s255"},
	}
	raw, err := json.Marshal(m.configs.FileAreas)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "configs", "file_areas.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"echo", "doors", "sysop"} {
		if err = os.MkdirAll(filepath.Join(root, "data/files", d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return press(t, m, "7", "3", "a", "enter", "enter", "enter", "k"), root, home
}

func areaList(t *testing.T, root, area string) []file.FileRecord {
	t.Helper()
	list, err := file.ReadAreaMetadata(filepath.Join(root, "data/files", area))
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// Catches a published kit the BBS cannot list or serve, a file echo offered
// as a target, access restrictions hidden from the SysOp, an announcement
// that does not say where the kit is, a republish that duplicates the
// listing, and a retired kit left downloadable or still announced.
func TestBREKitPublishesReplacesAndRetiresInAFileArea(t *testing.T) {
	m, root, home := publishModel(t)
	m = press(t, m, "p")
	wantScreen(t, m, "Publish BRE007.ZIP to a file area", "Door Games", "Can list: everyone", "Can download: s20", "SysOp Only")
	if strings.Contains(m.View(), "Net Files") {
		t.Fatalf("file echo offered as a kit target:\n%s", m.View())
	}
	m = press(t, m, "enter")
	wantScreen(t, m, "Published BRE007.ZIP. The board draft now names it.", "* Door Games")

	fm, err := file.NewFileManager(filepath.Join(root, "data"), filepath.Join(root, "configs"))
	if err != nil {
		t.Fatal(err)
	}
	files := fm.GetFilesForArea(2)
	if len(files) != 1 || files[0].Filename != "BRE007.ZIP" || !files[0].Reviewed || files[0].UploadedByID != file.NoUploaderID || !strings.Contains(files[0].Description, "league 007") {
		t.Fatalf("BBS listing = %+v", files)
	}
	path, err := fm.GetFilePath(files[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if kit := readKit(t, path); kit["README.TXT"] == "" || strings.Contains(kit["README.TXT"], "Setup kit: download") || files[0].Size != fileSize(t, path) {
		t.Fatalf("served kit is not the previewed one: %v", kit)
	}

	m = press(t, m, "enter")
	wantScreen(t, m, "already published there, press Enter again to replace it")
	m = press(t, m, "enter")
	wantScreen(t, m, "Published BRE007.ZIP")
	if list := areaList(t, root, "doors"); len(list) != 1 || list[0].ID != files[0].ID {
		t.Fatalf("republish changed the listing identity: %+v", list)
	}

	m = press(t, m, "esc", "esc", "t", "x")
	boards, err := os.ReadFile(filepath.Join(home, "ANNOUNCE-BOARDS.TXT"))
	if err != nil || !strings.Contains(strings.Join(strings.Fields(string(boards)), " "), "Setup kit: download BRE007.ZIP from file area Door Games on Night Owl.") {
		t.Fatalf("board draft does not name the kit (%v):\n%s", err, boards)
	}
	m = press(t, m, "esc", "a", "enter", "enter", "enter", "t")
	if again := strings.Join(m.bre.announce.draft(true), " "); !strings.Contains(again, "BRE007.ZIP from file area Door Games") {
		t.Fatalf("a later visit forgot where the kit is:\n%s", again)
	}

	m = press(t, m, "k", "p", "r")
	wantScreen(t, m, "press R again to remove the kit from that area")
	m = press(t, m, "r")
	wantScreen(t, m, "Retired BRE007.ZIP. Update any posted announcement.")
	if _, err = os.Stat(path); !os.IsNotExist(err) || len(areaList(t, root, "doors")) != 0 {
		t.Fatalf("retired kit still offered: %v %+v", err, areaList(t, root, "doors"))
	}
	m = press(t, m, "esc", "esc", "t")
	if strings.Contains(strings.Join(m.bre.announce.draft(true), " "), "Setup kit:") {
		t.Fatalf("draft still names a retired kit:\n%s", m.View())
	}
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}

// Catches a publish or retire touching a file the wizard did not put there,
// listed or not, and a failed publish leaving a file without a listing or a
// download reference in the announcement.
func TestBREKitPublishLeavesOtherFilesAndFailuresAlone(t *testing.T) {
	m, root, _ := publishModel(t)
	doors := filepath.Join(root, "data/files/doors")
	kit := filepath.Join(doors, "BRE007.ZIP")
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(kit, "a caller's upload")
	m = press(t, m, "p", "enter")
	wantScreen(t, m, "an unlisted file with the kit's name is in that area")

	theirs := []file.FileRecord{{ID: uuid.New(), AreaID: 2, Filename: "bre007.zip", UploadedBy: "Caller", UploadedByID: 7}}
	raw, err := json.Marshal(theirs)
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(doors, file.MetadataFileName), string(raw))
	m = press(t, m, "enter")
	wantScreen(t, m, "another file in that area has the kit's name")
	m = press(t, m, "r")
	wantScreen(t, m, "the wizard has no kit in that area")
	if body, _ := os.ReadFile(kit); string(body) != "a caller's upload" || len(areaList(t, root, "doors")) != 1 {
		t.Fatalf("caller's file changed: %q", body)
	}

	write(filepath.Join(root, "data/files/sysop", file.MetadataFileName), "{broken")
	m = press(t, m, "down", "enter")
	if strings.Contains(m.View(), "Published") {
		t.Fatalf("publish reported over an unreadable listing:\n%s", m.View())
	}
	if names, _ := filepath.Glob(filepath.Join(root, "data/files/sysop", "*.ZIP")); len(names) != 0 {
		t.Fatalf("failed publish left %v", names)
	}
	m = press(t, m, "esc", "esc", "t")
	if strings.Contains(strings.Join(m.bre.announce.draft(true), " "), "Setup kit:") {
		t.Fatalf("draft names a kit that was never published:\n%s", m.View())
	}
}

// Catches a kit going into an area the BBS does not serve: one added or
// repointed but not saved, or one whose path leaves data/files. Also
// catches a long access restriction shown cut short, and a board with
// nowhere to publish reaching an empty list.
func TestBREKitPublishOffersOnlySavedValidAreas(t *testing.T) {
	m, root, _ := publishModel(t)
	long := strings.Repeat("s20&fA|", 12) + "s255"
	saved := []file.FileArea{
		{ID: 1, Tag: "ECHO", Name: "Net Files", Path: "echo", Network: "lab", FileEcho: "LAB_FILES"},
		{ID: 4, Tag: "OUT", Name: "Escapes", Path: "../../configs"},
		{ID: 5, Tag: "LONG", Name: "Restricted", Path: "long", ACSDownload: long},
	}
	raw, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "configs", "file_areas.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	m.configs.FileAreas = append(m.configs.FileAreas, file.FileArea{ID: 9, Tag: "NEW", Name: "Unsaved", Path: "doors"})
	m = press(t, m, "p")
	wantScreen(t, m, "Restricted")
	screen := strings.Join(strings.Fields(strings.NewReplacer("\u2502", "", "\n", "").Replace(m.View())), "")
	if !strings.Contains(screen, long) {
		t.Fatalf("access restriction not shown whole:\n%s", m.View())
	}
	for _, absent := range []string{"Unsaved", "Escapes", "Net Files", "Door Games"} {
		if strings.Contains(m.View(), absent) {
			t.Fatalf("%s offered as a kit target:\n%s", absent, m.View())
		}
	}
	m = press(t, m, "enter")
	wantScreen(t, m, "Published BRE007.ZIP")
	if names, _ := filepath.Glob(filepath.Join(root, "configs", "*.ZIP")); len(names) != 0 {
		t.Fatalf("kit escaped data/files: %v", names)
	}
	if err = os.WriteFile(filepath.Join(root, "configs", "file_areas.json"), []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	m = press(t, m, "esc", "p")
	wantScreen(t, m, "add a local file area, save it, then come back", "== FILE_ID.DIZ ==")
}

// Catches retiring a kit deleting the file another listing of the same
// name still points at.
func TestBREKitRetireRefusesWhenAnotherListingSharesTheFile(t *testing.T) {
	m, root, _ := publishModel(t)
	m = press(t, m, "p", "enter")
	wantScreen(t, m, "Published BRE007.ZIP")
	doors := filepath.Join(root, "data/files/doors")
	err := file.UpdateAreaMetadata(doors, func(list []file.FileRecord) ([]file.FileRecord, error) {
		return append(list, file.FileRecord{ID: uuid.New(), AreaID: 2, Filename: "BRE007.ZIP", UploadedBy: "Caller", UploadedByID: 7}), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m = press(t, m, "r", "r")
	wantScreen(t, m, "another listing there shares the kit's file, remove it first")
	if _, err = os.Stat(filepath.Join(doors, "BRE007.ZIP")); err != nil || len(areaList(t, root, "doors")) != 2 {
		t.Fatalf("retire touched a shared file: %v", err)
	}
}
