package configeditor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func announceModel(t *testing.T, c protocol.BREConfig) (Model, string) {
	t.Helper()
	m, dir := newDiskModel(t)
	root := filepath.Dir(dir)
	m.splashActive = false
	m.configs.Server.BoardName = "Night Owl"
	home := filepath.Join(root, "doors/bre")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(home, "board.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return m, home
}

func ftnLeague() protocol.BREConfig {
	return protocol.BREConfig{
		BRELeague: protocol.BRELeague{Network: "lab", League: 7, Boards: map[int]string{1: "21:400/101", 2: "21:400/102", 3: "21:400/103"}},
		FTN:       &breftn.Config{Board: 1, Inbound: "/srv/private-value/in", Outbound: "/srv/private-value/out", Links: map[int]bool{2: true}},
		Hub:       "https://private-value.example", Pin: "private-value-pin", Key: "/srv/private-value/key", Game: "/srv/private-value/game", Spool: "/srv/private-value/spool",
	}
}

// Catches a public draft leaking what board.json holds beside the league
// facts: hub pin, key path, local directories and member addresses. Also
// catches a draft too wide for echomail or missing the steps a caller or a
// joining SysOp needs.
func TestBREAnnouncementDraftsCarryOnlyPublicLeagueFacts(t *testing.T) {
	m, home := announceModel(t, ftnLeague())
	var copied string
	old := breCopy
	breCopy = func(s string) { copied = s }
	defer func() { breCopy = old }()

	m = press(t, m, "7", "3", "a", "enter")
	wantScreen(t, m, "Public contact")
	m = typeText(t, m, "netmail Owl at\x1b[31m 21:400/101")
	m = typeText(t, press(t, m, "enter"), "Signups close 1 March")
	m = press(t, m, "enter")
	wantScreen(t, m, "For players here", "To play, log in to Night Owl", "league 007")
	m = press(t, m, "x", "t", "c", "x")
	wantScreen(t, m, "Exported ANNOUNCE-BOARDS.TXT. Nothing was posted.")

	for name, wants := range map[string][]string{
		"ANNOUNCE-PLAYERS.TXT": {"log in to Night Owl", "against 2 other boards over FTN network lab with binkd", "Contact: netmail Owl at", "Signups close 1 March"},
		"ANNOUNCE-BOARDS.TXT":  {"Night Owl coordinates the league as board 1", "has 3 boards", "authenticated binkd link in FTN network lab", "BRNODES.DAT", "Press B, then F, then Enter", "Signups close 1 March"},
	} {
		raw, err := os.ReadFile(filepath.Join(home, name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for _, want := range wants {
			if !strings.Contains(strings.Join(strings.Fields(text), " "), want) {
				t.Errorf("%s lacks %q:\n%s", name, want, text)
			}
		}
		for _, secret := range []string{"private-value", "/srv", home, "21:400/102", "\x1b"} {
			if strings.Contains(text, secret) {
				t.Errorf("%s leaks %q:\n%s", name, secret, text)
			}
		}
		for _, row := range strings.Split(text, "\n") {
			if len(row) > 79 {
				t.Errorf("%s row too wide for echomail: %q", name, row)
			}
		}
	}
	boards, err := os.ReadFile(filepath.Join(home, "ANNOUNCE-BOARDS.TXT"))
	if err != nil || copied != string(boards) {
		t.Fatalf("copy and export differ (%v):\n%q\n%q", err, copied, boards)
	}
}

// Catches an export destroying the SysOp's edited draft without warning,
// and Esc or a refused export leaving a file behind.
func TestBREAnnouncementExportKeepsEditsUntilConfirmed(t *testing.T) {
	m, home := announceModel(t, ftnLeague())
	path := filepath.Join(home, "ANNOUNCE-PLAYERS.TXT")
	if err := os.WriteFile(path, []byte("my wording\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m = press(t, m, "7", "3", "a", "enter", "enter", "enter", "x")
	wantScreen(t, m, "that file exists and differs, press X again to replace it")
	m = press(t, m, "down", "x")
	wantScreen(t, m, "press X again")
	if raw, _ := os.ReadFile(path); string(raw) != "my wording\n" {
		t.Fatalf("edited draft replaced without a second X: %q", raw)
	}
	m = press(t, m, "x")
	wantScreen(t, m, "Exported ANNOUNCE-PLAYERS.TXT")
	if raw, _ := os.ReadFile(path); !strings.Contains(string(raw), "Night Owl") {
		t.Fatalf("confirmed export not written: %q", raw)
	}
	m = press(t, m, "esc")
	wantScreen(t, m, "InterBBS League Setup")
	if _, err := os.Stat(filepath.Join(home, "ANNOUNCE-BOARDS.TXT")); !os.IsNotExist(err) {
		t.Fatalf("unrequested draft written: %v", err)
	}
}

// Catches an announcement drafted for a directory with no league, another
// game's league, a league number BRE cannot use, or a game the drafts do
// not describe.
func TestBREAnnouncementNeedsAnInstalledBRELeague(t *testing.T) {
	war := ftnLeague()
	war.GlobalWar = true
	m, home := announceModel(t, war)
	m = press(t, m, "7", "3", "a", "enter")
	wantScreen(t, m, "that directory does not hold a BRE league")
	if err := os.Remove(filepath.Join(home, "board.json")); err != nil {
		t.Fatal(err)
	}
	m = press(t, m, "enter")
	wantScreen(t, m, "no installed BRE league there, set one up first")
	big := ftnLeague()
	big.League = 1000
	raw, err := json.Marshal(big)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(home, "board.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	m = press(t, m, "enter")
	wantScreen(t, m, "that directory does not hold a BRE league")
	m = press(t, m, "esc", "g", "a", "enter")
	wantScreen(t, m, "announcements cover BRE only, press B first")
}

// Catches the V3Net draft describing FTN steps, and a member board
// claiming to coordinate.
func TestBREAnnouncementDescribesV3NetJoinForMemberBoard(t *testing.T) {
	a := breAnnouncement{bbs: "Night Owl", network: "pilot", league: 777, season: 2, board: 2, boards: 2}
	text := strings.Join(strings.Fields(strings.Join(a.draft(true), " ")), " ")
	for _, want := range []string{"league 777, season 2", "V3Net network pilot", "Night Owl is board 2.", "verify the hub key", "Press B, then Enter"} {
		if !strings.Contains(text, want) {
			t.Errorf("draft lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "binkd") || strings.Contains(text, "Contact") {
		t.Errorf("draft carries FTN steps or an empty contact:\n%s", text)
	}
}

// Catches a signup URL wider than the page exporting an overlong row that
// the preview would show elided, and a board whose number is unknown
// announcing itself as board 0.
func TestBREAnnouncementCutsLongTokensAndOmitsUnknownBoard(t *testing.T) {
	url := "https://example.org/" + strings.Repeat("signup-", 20) + "end"
	a := breAnnouncement{bbs: "Night Owl", network: "pilot", league: 7, boards: 2, contact: "see " + url, note: url}
	rows := a.draft(true)
	for _, row := range rows {
		if len(row) > announceWidth {
			t.Errorf("row wider than the preview: %q", row)
		}
	}
	text := strings.Join(rows, "")
	if !strings.Contains(text, "Contact: see"+url) || !strings.HasSuffix(text, url) {
		t.Errorf("long token lost characters:\n%s", strings.Join(rows, "\n"))
	}
	if strings.Contains(text, "board 0") || strings.Contains(text, "Night Owl is") {
		t.Errorf("unknown board number announced:\n%s", strings.Join(rows, "\n"))
	}
}
