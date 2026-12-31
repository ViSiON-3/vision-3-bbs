package configeditor

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

func TestBREJoinFTNWithoutV3NetKeepsCoordinatorAddressesAndNoPasswords(t *testing.T) {
	m, dir := newDiskModel(t)
	root := filepath.Dir(dir)
	m.splashActive = false
	m.configs.V3Net = config.V3NetConfig{}
	m.configs.FTN = config.FTNConfig{SecureInboundPath: "secure", Networks: map[string]config.FTNNetworkConfig{"lab": {OwnAddress: "21:400/102", BinkdOutboundPath: "out", Links: []config.FTNLinkConfig{{Address: "21:400/101", SessionPassword: "private-value"}}}}}
	game := filepath.Join(root, "doors/bre/drive/10")
	for _, d := range []string{game, filepath.Join(root, "secure"), filepath.Join(root, "out")} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"BRE.EXE", "BRE.OVR", "ROUTE.CFG"} {
		write(filepath.Join(game, f), "test")
	}
	write(filepath.Join(root, "doors/bre/BRNODES.DAT"), "1 HOST 10\nNorth\n21:400/101\nTown\nON\nCA\n\n10\nSouth\n400/102\nTown\nON\nCA\n\n")
	m = press(t, m, "7", "3", "f", "enter", "4", "5", "6", "enter", "enter")
	wantScreen(t, m, "Board 10", "21:400/102")
	m = press(t, m, "enter", "s")
	wantScreen(t, m, "Files ready")
	for _, v := range []struct{ path, want string }{{"drive/10/BBS.CFG", "South\r\n21:400/102\r\nC:\\10\\IN\r\nC:\\10\\NET\r\n456\r\nNONE"}, {"drive/10/BRNODES.DAT", "1 HOST 10\r\nNorth"}, {"board.json", `"board": 10`}} {
		b, e := os.ReadFile(filepath.Join(root, "doors/bre", v.path))
		if e != nil || !bytes.Contains(b, []byte(v.want)) || bytes.Contains(b, []byte("private-value")) {
			t.Fatalf("%s: %s %v", v.path, b, e)
		}
	}
}

func TestOxFTNWizardKeepsNativeEngineAndDoesNotCopyPasswords(t *testing.T) {
	testOxFTNInstall(t, false)
}

func TestOxHostRegistrationFailureAllowsRetry(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell RESET fixture")
	}
	testOxFTNInstall(t, true)
}

func testOxFTNInstall(t *testing.T, host bool) {
	m, dir := newDiskModel(t)
	root := filepath.Dir(dir)
	m.splashActive = false
	m.configs.V3Net = config.V3NetConfig{}
	m.configs.FTN = config.FTNConfig{SecureInboundPath: "secure", Networks: map[string]config.FTNNetworkConfig{"lab": {OwnAddress: "21:400/102", BinkdOutboundPath: "out", Links: []config.FTNLinkConfig{{Address: "21:400/101", SessionPassword: "private-value"}}}}}
	if host {
		n := m.configs.FTN.Networks["lab"]
		n.OwnAddress, n.Links[0].Address = n.Links[0].Address, n.OwnAddress
		m.configs.FTN.Networks["lab"] = n
	}
	for _, d := range []string{"secure", "out", "doors/ironox/data"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write("doors/ironox/OXNODES.DAT", "1\nNorth\n21:400/101\nNONE\nTown\nON\nCA\n\n2\nSouth\n21:400/102\nNONE\nTown\nON\nCA\n")
	write("doors/ironox/data/IRONOX.ANS", "art")
	write("doors/ironox/ironox", "fixture")
	write("v3interbbs", "fixture")
	write("configs/doors.json", "[]")
	write("configs/events.json", `{"events":[]}`)
	m.configs.doorSnapshot = []byte("[]")
	m.configs.eventSnapshot = []byte(`{"events":[]}`)
	for _, d := range []string{"menus/v3/cfg", "menus/v3/mnu"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write("menus/v3/cfg/DOORSM.CFG", "[]")
	write("menus/v3/mnu/DOORSM.MNU", `{"PROMPT1":"original"}`)
	m = press(t, m, "7", "3", "r", "f", "enter", "1", "1", "7", "enter")
	wantScreen(t, m, "coordinator's OXNODES.DAT")
	m = press(t, m, "enter", "enter")
	if host {
		wantScreen(t, m, "Rust", "Board 1")
		const reset = `#!/bin/sh
set -e
for f in LC.KEY MAP.DAT DRONE.DAT NEWS001.DAT NLDATA.DAT PSTAT.DAT VDATA.DAT OUTD8A.02 NVDATA.DAT
do echo state > "$f"; done
`
		write("doors/ironox/ironox", reset+`echo ' ' >> "$(dirname "$0")/../../configs/doors.json"`)
		if err := m.installBRE(); err == nil || !strings.Contains(err.Error(), "file changed:") {
			t.Fatalf("expected concurrent edit failure, got %v", err)
		}
		write("configs/doors.json", "[]")
		write("doors/ironox/ironox", reset)
	} else {
		wantScreen(t, m, "Rust", "Board 2")
	}
	if runtime.GOOS == "windows" {
		return
	}
	m = press(t, m, "a")
	if m.bre.problem != "" {
		t.Fatal(m.bre.problem)
	}
	wantScreen(t, m, "Iron Ox ready")
	raw, e := os.ReadFile(filepath.Join(root, "doors/ironox/ironox.json"))
	if e != nil || !bytes.Contains(raw, []byte(`"ox_engine": "rust"`)) || bytes.Contains(raw, []byte("private-value")) {
		t.Fatal(string(raw), e)
	}
}

func TestFalconFTNWizardInstallsLocalRosterAndIndependentDoor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix launcher")
	}
	m, dir := newDiskModel(t)
	root := filepath.Dir(dir)
	m.splashActive = false
	m.configs.FTN = config.FTNConfig{SecureInboundPath: "secure", Networks: map[string]config.FTNNetworkConfig{"lab": {OwnAddress: "1:1/2", BinkdOutboundPath: "out", Links: []config.FTNLinkConfig{{Address: "1:1/1", SessionPassword: "lab"}}}}}
	for _, d := range []string{"secure", "out", "doors/fe/drive/2/GAME", "menus/v3/cfg", "menus/v3/mnu"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0700); err != nil {
			t.Fatal(err)
		}
	}
	m.configs.doorSnapshot = []byte("[]")
	m.configs.eventSnapshot = []byte(`{"events":[]}`)
	for file, body := range map[string]string{
		"configs/doors.json": string(m.configs.doorSnapshot), "configs/events.json": string(m.configs.eventSnapshot),
		"doors/fe/FENODES.DAT":    "1\nOne\n1:1/1\nTown\nON\nCA\n\n2\nTwo\n1:1/2\nTown\nON\nCA\n\n",
		"doors/fe/drive/2/FE.EXE": "test", "doors/fe/drive/2/FE.OVR": "test",
		"menus/v3/cfg/DOORSM.CFG": "[]", "menus/v3/mnu/DOORSM.MNU": `{"PROMPT1":"test"}`,
		"dosbox": "#!/bin/sh\nexit 1\n",
		"v3interbbs": `#!/bin/sh
set -eu
test "$1 $2" = "fe initialize"
cd drive/2
test -f FENODES.DAT
test -f FE.OVR
mkdir DATA BACKUP BULLETIN
touch FEREG.DAT
echo fresh >DATA/GAME.DAT
`,
	} {
		if err := os.WriteFile(filepath.Join(root, file), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	m = press(t, m, "7", "3", "e", "f", "enter", "1", "1", "7", "enter", "enter", "enter")
	wantScreen(t, m, "FENODES.DAT", "FE 1.06")
	m = press(t, m, "a")
	wantScreen(t, m, "Falcon's Eye ready")
	door := m.configs.Doors["FE2"]
	if door.SingleInstance || len(door.Commands) != 3 || door.Commands[1] != "fe" {
		t.Fatalf("wrong door %+v", door)
	}
	for _, event := range m.configs.Events.Events {
		if event.ID == "fe_exchange" && event.Enabled && strings.Join(event.Args, " ") == "fe cycle" && event.Schedule == "* * * * *" {
			return
		}
	}
	t.Fatal("missing FE exchange")
}

func TestGlobalWarGuestNeedsCoordinatorLinkAndPreservesRosterOrder(t *testing.T) {
	m, dir := newDiskModel(t)
	m.splashActive = false
	m.configs.V3Net = config.V3NetConfig{}
	m.configs.FTN = config.FTNConfig{SecureInboundPath: "secure", Networks: map[string]config.FTNNetworkConfig{"lab": {OwnAddress: "1:1/3", BinkdOutboundPath: "out", Links: []config.FTNLinkConfig{{Address: "1:1/1", SessionPassword: "private"}}}}}
	for _, d := range []string{"secure", "out"} {
		if e := os.MkdirAll(filepath.Join(filepath.Dir(dir), d), 0700); e != nil {
			t.Fatal(e)
		}
	}
	m = press(t, m, "7", "3", "g", "f", "enter", "1", "1", "7", "enter", "enter")
	for _, bad := range []string{"1:1/2,1:1/1,1:1/3", "1:1/1,1:1/3,1:1/3", "1:1/1,1:1/2"} {
		m.bre.input.SetValue(bad)
		m = press(t, m, "enter")
		if m.bre.step != "roster" || m.bre.problem == "" {
			t.Fatal("accepted bad roster", bad)
		}
	}
	m.bre.input.SetValue("1:1/1,1:1/2,1:1/3")
	m = press(t, m, "enter")
	if m.bre.step != "directory" || !m.bre.config.GlobalWar || m.bre.board() != 3 || m.bre.config.Boards[1] != "1:1/1" || m.bre.config.Season != 1 || m.bre.config.League != 117 {
		t.Fatalf("wrong guest setup %s %s", m.bre.step, m.bre.problem)
	}
}
