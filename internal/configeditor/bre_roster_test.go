package configeditor

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

func rosterModel(t *testing.T, links ...string) (Model, string) {
	t.Helper()
	m, dir := newDiskModel(t)
	root := filepath.Dir(dir)
	m.splashActive = false
	m.configs.V3Net = config.V3NetConfig{}
	network := config.FTNNetworkConfig{OwnAddress: "21:400/101", BinkdOutboundPath: "out"}
	for _, l := range links {
		network.Links = append(network.Links, config.FTNLinkConfig{Address: l, SessionPassword: "private-value"})
	}
	m.configs.FTN = config.FTNConfig{SecureInboundPath: "secure", Networks: map[string]config.FTNNetworkConfig{"lab": network}}
	for _, d := range []string{"doors/bre/drive/1", "secure", "out"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"BRE.EXE", "BRE.OVR"} {
		if err := os.WriteFile(filepath.Join(root, "doors/bre/drive/1", f), []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return m, root
}

func readRoster(t *testing.T, root, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, "doors/bre", name))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("private-value")) {
		t.Fatalf("%s carries a session password", name)
	}
	return string(b)
}

// Catches a coordinator being unable to start an FTN league in the wizard:
// the roster must be created without V3Net, exported without credentials
// and accepted unchanged by the join steps that install board 1.
func TestBRECoordinatorCreatesFTNRosterAndInstallsFromIt(t *testing.T) {
	m, root := rosterModel(t, "21:400/102")
	m = press(t, m, "7", "3", "f", "c", "4", "5", "6", "enter", "enter")
	wantScreen(t, m, "League 456 roster", "21:400/101")
	m = typeText(t, press(t, m, "a"), "South; 21:400/102; Houston; TX; USA")
	m = press(t, m, "enter")
	wantScreen(t, m, "South", "21:400/102")
	m = press(t, m, "enter")
	wantScreen(t, m, "Exported", "Authenticated binkd links found for boards 2")
	want := "1\r\nViSiON/3 BBS\r\n21:400/101\r\n--\r\n--\r\n---\r\n\r\n2\r\nSouth\r\n21:400/102\r\nHouston\r\nTX\r\nUSA\r\n\r\n"
	if got := readRoster(t, root, "BRNODES.DAT"); got != want {
		t.Fatalf("exported roster:\n%q", got)
	}
	m = press(t, m, "enter", "enter")
	wantScreen(t, m, "Board 1", "League 456")
	m = press(t, m, "s")
	wantScreen(t, m, "Files ready")
	if got := readRoster(t, root, "drive/1/BRNODES.DAT"); got != want {
		t.Fatalf("installed roster differs from the export:\n%q", got)
	}
	if got := readRoster(t, root, "board.json"); !strings.Contains(got, `"board": 1`) || !strings.Contains(got, `"2": true`) {
		t.Fatalf("board.json: %s", got)
	}
}

// Catches installing a routed league whose next hop has no authenticated
// link: board 1 is hosted by board 2, so a link to board 3 alone is useless.
func TestBRECoordinatorNamesMissingLinksForRoutedNextHop(t *testing.T) {
	m, root := rosterModel(t, "21:400/103")
	m = press(t, m, "7", "3", "f", "c", "7", "enter", "enter")
	m = typeText(t, press(t, m, "a"), "Hub; 21:400/102")
	m = typeText(t, press(t, m, "enter", "a"), "Leaf; 21:400/103")
	m = typeText(t, press(t, m, "enter", "up", "e"), "1 3")
	m = press(t, m, "enter", "enter")
	wantScreen(t, m, "exchanges files with: 2", "binkd link yet for: 2")
	if got := readRoster(t, root, "BRNODES.DAT"); !strings.Contains(got, "2 HOST 1 3\r\nHub\r\n") {
		t.Fatalf("HOST line missing:\n%q", got)
	}
	m = press(t, m, "enter")
	wantScreen(t, m, "add the missing binkd links")
	if m.bre.step != "rosterDone" {
		t.Fatalf("installation continued at step %q", m.bre.step)
	}
}

// Catches invalid assignments being accepted into the roster.
func TestBRERosterEditorRefusesInvalidAssignments(t *testing.T) {
	m, root := rosterModel(t, "21:400/102")
	m = press(t, m, "7", "3", "f", "c", "7", "enter", "enter")
	for line, want := range map[string]string{
		"Twin; 21:400/101":       "share 21:400/101",
		"Short; 400/102":         "full FTN address",
		"Loop; 21:400/102; ;;;9": "cannot host board 9",
	} {
		m = typeText(t, press(t, m, "a"), line)
		m = press(t, m, "enter")
		wantScreen(t, m, want)
		m = press(t, m, "esc")
	}
	if len(m.bre.entries) != 1 {
		t.Fatalf("roster grew to %d boards", len(m.bre.entries))
	}
	m = press(t, m, "d")
	wantScreen(t, m, "keep at least one board")
	if _, err := os.Stat(filepath.Join(root, "doors/bre/BRNODES.DAT")); !os.IsNotExist(err) {
		t.Fatalf("roster written before export: %v", err)
	}
}

// Catches a roster edit that resets an installed game, renumbers a member
// or leaves board.json refusing the new board's packets.
func TestBRERosterUpdateReachesInstalledGameWithoutReset(t *testing.T) {
	m, root := rosterModel(t, "21:400/102", "21:400/103")
	m = press(t, m, "7", "3", "f", "c", "7", "enter", "enter")
	m = typeText(t, press(t, m, "a"), "South; 21:400/102")
	m = press(t, m, "enter", "enter", "enter", "enter", "s")
	wantScreen(t, m, "Files ready")
	save := filepath.Join(root, "doors/bre/drive/1/DATA")
	if err := os.WriteFile(save, []byte("season in progress"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(filepath.Join(root, "doors/bre/drive/1/BBS.CFG"))
	if err != nil {
		t.Fatal(err)
	}

	m = press(t, m, "enter", "7", "3", "f", "c", "7", "enter", "enter")
	wantScreen(t, m, "South")
	m = typeText(t, press(t, m, "a"), "East; 21:400/103")
	m = press(t, m, "enter")
	wantScreen(t, m, "  3  East")

	lock := filepath.Join(root, "doors/bre/cycle.lock")
	if err = os.Mkdir(lock, 0700); err != nil {
		t.Fatal(err)
	}
	m = press(t, m, "enter")
	wantScreen(t, m, "busy")
	if strings.Contains(readRoster(t, root, "drive/1/BRNODES.DAT"), "East") {
		t.Fatal("installed roster changed while the game was busy")
	}
	if err = os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	m = press(t, m, "enter")
	wantScreen(t, m, "installed game and board.json now use this roster")
	for _, name := range []string{"BRNODES.DAT", "drive/1/BRNODES.DAT"} {
		if got := readRoster(t, root, name); !strings.Contains(got, "2\r\nSouth\r\n21:400/102") || !strings.Contains(got, "3\r\nEast\r\n21:400/103") {
			t.Fatalf("%s:\n%q", name, got)
		}
	}
	if got := readRoster(t, root, "board.json"); !strings.Contains(got, `"3": "21:400/103"`) || !strings.Contains(got, `"3": true`) || !strings.Contains(got, `"board": 1`) {
		t.Fatalf("board.json: %s", got)
	}
	if b, _ := os.ReadFile(save); string(b) != "season in progress" {
		t.Fatalf("game data changed: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "doors/bre/drive/1/BBS.CFG")); !bytes.Equal(b, cfg) {
		t.Fatal("BBS.CFG changed")
	}
	if _, err = os.Stat(lock); !os.IsNotExist(err) {
		t.Fatal("lock left behind")
	}
	m = press(t, m, "enter")
	wantScreen(t, m, "already installed")
}

// Catches a roster update cutting off an installed league: board.json must
// not start accepting a roster whose next hop has no authenticated link.
func TestBRERosterUpdateWaitsForMissingLinksOnInstalledGame(t *testing.T) {
	m, root := rosterModel(t, "21:400/102")
	m = press(t, m, "7", "3", "f", "c", "7", "enter", "enter")
	m = typeText(t, press(t, m, "a"), "South; 21:400/102")
	m = press(t, m, "enter", "enter", "enter", "enter", "s")
	wantScreen(t, m, "Files ready")
	before := readRoster(t, root, "board.json")

	m = press(t, m, "enter", "7", "3", "f", "c", "7", "enter", "enter")
	m = typeText(t, press(t, m, "a"), "East; 21:400/103")
	m = press(t, m, "enter", "enter")
	wantScreen(t, m, "binkd link yet for: 3", "keeps its old roster")
	if !strings.Contains(readRoster(t, root, "BRNODES.DAT"), "East") {
		t.Fatal("roster for distribution was not exported")
	}
	if strings.Contains(readRoster(t, root, "drive/1/BRNODES.DAT"), "East") || readRoster(t, root, "board.json") != before {
		t.Fatal("installed game took a roster it cannot deliver")
	}
}

// Catches a league installed outside doors/bre never receiving roster
// updates because the wizard only looked in the default home.
func TestBRERosterUpdateFindsLeagueInItsOwnHome(t *testing.T) {
	m, root := rosterModel(t, "21:400/102", "21:400/103")
	game := filepath.Join(root, "doors/bre-two/drive/1")
	if err := os.MkdirAll(game, 0700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"BRE.EXE", "BRE.OVR"} {
		if err := os.WriteFile(filepath.Join(game, f), []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	m = typeText(t, press(t, m, "7", "3", "f", "c", "7", "enter"), "-two")
	m = typeText(t, press(t, m, "enter", "a"), "South; 21:400/102")
	m = press(t, m, "enter", "enter")
	wantScreen(t, m, "Exported doors/bre-two/BRNODES.DAT")
	m = press(t, m, "enter", "enter", "s")
	wantScreen(t, m, "Files ready")
	if _, err := os.Stat(filepath.Join(root, "doors/bre/BRNODES.DAT")); !os.IsNotExist(err) {
		t.Fatalf("roster written to the default home: %v", err)
	}

	m = typeText(t, press(t, m, "enter", "7", "3", "f", "c", "7", "enter"), "-two")
	m = typeText(t, press(t, m, "enter", "a"), "East; 21:400/103")
	m = press(t, m, "enter", "enter")
	wantScreen(t, m, "now use this roster")
	b, err := os.ReadFile(filepath.Join(game, "BRNODES.DAT"))
	if err != nil || !strings.Contains(string(b), "3\r\nEast\r\n21:400/103") {
		t.Fatalf("installed roster: %q %v", b, err)
	}
}

func installedLeague(t *testing.T) (Model, string) {
	t.Helper()
	m, root := rosterModel(t, "21:400/102", "21:400/103")
	m = press(t, m, "7", "3", "f", "c", "7", "enter", "enter")
	m = typeText(t, press(t, m, "a"), "South; 21:400/102")
	m = press(t, m, "enter", "enter", "enter", "enter", "s")
	wantScreen(t, m, "Files ready")
	return press(t, m, "enter", "7", "3", "f", "c", "7", "enter", "enter"), root
}

// Catches an update that strands the installed game: a changed local
// address no longer matches BBS.CFG, a held INUSE.FLG means BRE or a manual
// exchange owns the files, and a queued packet must not be delivered to
// whichever board later takes its number.
func TestBRERosterUpdateRefusesChangesTheInstalledGameCannotFollow(t *testing.T) {
	m, root := installedLeague(t)
	before := readRoster(t, root, "board.json")
	game := filepath.Join(root, "doors/bre/drive/1")

	flag := filepath.Join(game, "INUSE.FLG")
	if err := os.WriteFile(flag, nil, 0600); err != nil {
		t.Fatal(err)
	}
	m = typeText(t, press(t, m, "a"), "East; 21:400/103")
	m = press(t, m, "enter", "enter")
	wantScreen(t, m, "INUSE.FLG")
	if err := os.Remove(flag); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(game, "OUTBOUND", "007B0102.001"), []byte("queued"), 0600); err != nil {
		t.Fatal(err)
	}
	m = press(t, m, "up", "d", "enter")
	wantScreen(t, m, "packets for board 2 are queued")
	if err := os.Remove(filepath.Join(game, "OUTBOUND", "007B0102.001")); err != nil {
		t.Fatal(err)
	}

	m.configs.FTN.Networks["lab"] = config.FTNNetworkConfig{OwnAddress: "21:400/199", BinkdOutboundPath: "out", Links: m.configs.FTN.Networks["lab"].Links}
	m.bre.entries[0].Address = "21:400/199"
	m = press(t, m, "enter")
	wantScreen(t, m, "installed as board 1 at 21:400/101")

	if got := readRoster(t, root, "board.json"); got != before {
		t.Fatalf("board.json changed:\n%s", got)
	}
	for _, name := range []string{"cycle.lock", "drive/1/INUSE.FLG"} {
		if _, err := os.Stat(filepath.Join(root, "doors/bre", name)); !os.IsNotExist(err) {
			t.Fatalf("%s left behind", name)
		}
	}
}

// Catches a long HOST list being cut off when a hub entry is edited.
func TestBRERosterEditKeepsLongHostLists(t *testing.T) {
	m, _ := rosterModel(t)
	m = press(t, m, "7", "3", "f", "c", "7", "enter", "enter")
	for i := 2; i <= 90; i++ {
		m.bre.entries = append(m.bre.entries, breftn.Entry{Board: i, Name: "Board", Address: fmt.Sprintf("21:400/%d", 200+i)})
		m.bre.entries[0].Hosts = append(m.bre.entries[0].Hosts, i)
	}
	m = press(t, m, "e", "enter")
	if m.bre.problem != "" || len(m.bre.entries[0].Hosts) != 89 {
		t.Fatalf("hosts after edit: %d %q", len(m.bre.entries[0].Hosts), m.bre.problem)
	}
}

// Catches a half-applied update: if board.json cannot be written, the
// installed roster must go back, or the exchange runs on mismatched files.
func TestBRERosterUpdateRestoresRosterWhenBoardJSONFails(t *testing.T) {
	m, root := installedLeague(t)
	before := readRoster(t, root, "drive/1/BRNODES.DAT")
	breWrite = func(path string, data []byte, perm os.FileMode) error {
		if filepath.Base(path) == "board.json" {
			return os.ErrPermission
		}
		return atomicfile.WriteFile(path, data, perm)
	}
	t.Cleanup(func() { breWrite = atomicfile.WriteFile })
	m = typeText(t, press(t, m, "a"), "East; 21:400/103")
	m = press(t, m, "enter", "enter")
	wantScreen(t, m, "permission denied")
	if got := readRoster(t, root, "drive/1/BRNODES.DAT"); got != before {
		t.Fatalf("installed roster left ahead of board.json:\n%q", got)
	}
}

// Catches an installed game taking another network's addresses and links
// when two networks share a local address, and an entry that cannot be
// saved again because its name holds the field separator.
func TestBRERosterUpdateRefusesAnotherNetworkAndEditsSeparatorInNames(t *testing.T) {
	m, root := installedLeague(t)
	before := readRoster(t, root, "board.json")
	m.configs.FTN.Networks["other"] = m.configs.FTN.Networks["lab"]
	m = press(t, m, "esc", "esc", "esc", "esc", "f", "down", "c", "7", "enter", "enter")
	m = typeText(t, press(t, m, "a"), "East; 21:400/103")
	m = press(t, m, "enter", "enter")
	wantScreen(t, m, "another league or FTN network")
	if got := readRoster(t, root, "board.json"); got != before {
		t.Fatalf("board.json changed:\n%s", got)
	}
	m.bre.entries[1].Name = "North; Annex"
	m = press(t, m, "up", "e", "enter")
	if m.bre.problem != "" || m.bre.entries[1].Name != "North, Annex" {
		t.Fatalf("edit of a name with a separator: %q %q", m.bre.entries[1].Name, m.bre.problem)
	}
}
