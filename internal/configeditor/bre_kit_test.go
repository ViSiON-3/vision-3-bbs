package configeditor

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readKit(t *testing.T, path string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("private-value")) {
		t.Fatalf("%s carries a seeded secret", path)
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	members := map[string]string{}
	for _, f := range z.File {
		if time.Since(f.Modified) > time.Hour {
			t.Errorf("%s is dated %s, not when the kit was built", f.Name, f.Modified)
		}
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		body, e := io.ReadAll(r)
		if e != nil {
			t.Fatal(e)
		}
		members[f.Name] = string(body)
	}
	return members
}

// Catches a setup kit that publishes more than the league facts: every
// archive member is checked for the hub pin, key path, local directories,
// member addresses and game files seeded beside board.json. Also catches a
// kit missing the description, instructions or manifest a joining SysOp
// and a later Join step rely on.
func TestBRESetupKitHoldsOnlyAllowlistedMembers(t *testing.T) {
	m, home := announceModel(t, ftnLeague())
	for _, name := range []string{"BRNODES.DAT", "league.secret"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte("private-value 21:400/102"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m = press(t, m, "7", "3", "a", "enter")
	m = typeText(t, m, "netmail the SysOp")
	m = press(t, m, "enter", "enter", "k")
	wantScreen(t, m, "BRE007.ZIP", "== FILE_ID.DIZ ==", "Nothing is published.")
	m = press(t, m, "x")
	wantScreen(t, m, "Exported BRE007.ZIP. Nothing was published.")

	kit := readKit(t, filepath.Join(home, "BRE007.ZIP"))
	if len(kit) != 3 {
		t.Fatalf("kit members = %v, want FILE_ID.DIZ, README.TXT and MANIFEST.JSON only", kit)
	}
	for name, body := range kit {
		for _, secret := range []string{"private-value", "/srv", home, "21:400/10", "BRE.EXE"} {
			if strings.Contains(body, secret) {
				t.Errorf("%s leaks %q:\n%s", name, secret, body)
			}
		}
	}
	diz := strings.Split(strings.TrimSuffix(kit["FILE_ID.DIZ"], "\r\n"), "\r\n")
	if len(diz) > 10 || !strings.Contains(diz[0], "league 007") {
		t.Errorf("FILE_ID.DIZ = %q", diz)
	}
	for _, row := range diz {
		if len(row) > 45 {
			t.Errorf("FILE_ID.DIZ row too wide: %q", row)
		}
	}
	readme := strings.Join(strings.Fields(kit["README.TXT"]), " ")
	for _, want := range []string{"Press B, then F, then Enter", "Contact: netmail the SysOp", "Before you start", "doors/bre/drive/N/", "Check the first exchange", "InterPlanetary Ops", "Not in this kit"} {
		if !strings.Contains(readme, want) {
			t.Errorf("README.TXT lacks %q:\n%s", want, kit["README.TXT"])
		}
	}
	var got kitManifest
	if err := json.Unmarshal([]byte(kit["MANIFEST.JSON"]), &got); err != nil {
		t.Fatal(err)
	}
	if want := (kitManifest{Format: 1, Game: "bre", Transport: "ftn", Network: "lab", League: 7, Host: "Night Owl"}); got != want {
		t.Errorf("manifest = %+v, want %+v", got, want)
	}
}

// Catches an export replacing a kit that may already be published, a
// cancelled preview leaving an archive behind, and two seasons of a league
// sharing one filename.
func TestBRESetupKitExportNeverReplacesSilently(t *testing.T) {
	m, home := announceModel(t, ftnLeague())
	path := filepath.Join(home, "BRE007.ZIP")
	m = press(t, m, "7", "3", "a", "enter", "enter", "enter", "k", "down", "esc")
	wantScreen(t, m, "For players here")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cancelled preview wrote a kit: %v", err)
	}
	if err := os.WriteFile(path, []byte("published"), 0o600); err != nil {
		t.Fatal(err)
	}
	m = press(t, m, "k", "x")
	wantScreen(t, m, "that kit exists, press X again to replace it")
	m = press(t, m, "up", "x")
	if raw, _ := os.ReadFile(path); string(raw) != "published" {
		t.Fatalf("kit replaced without a second X: %q", raw)
	}
	m = press(t, m, "x")
	wantScreen(t, m, "Exported BRE007.ZIP")
	if kit := readKit(t, path); kit["README.TXT"] == "" {
		t.Fatalf("confirmed export is not a kit: %v", kit)
	}
	for season, want := range map[int]string{0: "BRE007.ZIP", 2: "BRE00702.ZIP", 10: "BRE00710.ZIP", 99: "BRE00799.ZIP"} {
		if got, err := (breAnnouncement{league: 7, season: season}).kitName(); err != nil || got != want || len(got) > 12 {
			t.Errorf("season %d kit name = %q, %v, want %s", season, got, err, want)
		}
	}
}

// Catches seasons past 99 sharing the seasonless kit's filename, and a
// manifest row wider than the panel being shown with its middle elided.
func TestBRESetupKitRefusesUnnameableSeasonAndShowsWideRows(t *testing.T) {
	m, home := announceModel(t, ftnLeague())
	m = press(t, m, "7", "3", "a", "enter", "enter", "enter")
	m.bre.announce.season = 100
	m = press(t, m, "k", "x")
	wantScreen(t, m, "kit names cover seasons 1 to 99 only")
	if names, _ := filepath.Glob(filepath.Join(home, "*.ZIP")); len(names) != 0 {
		t.Fatalf("unnameable season wrote %v", names)
	}
	network := strings.Repeat("n", 64)
	rows := (breAnnouncement{bbs: "Night Owl", network: network, league: 7, boards: 2}).kitPreview()
	for _, row := range rows {
		if len(row) > announceWidth {
			t.Errorf("preview row would be elided: %q", row)
		}
	}
	if !strings.Contains(strings.Join(rows, ""), `"network": "`+network+`"`) {
		t.Errorf("preview lost part of the manifest:\n%s", strings.Join(rows, "\n"))
	}
}
