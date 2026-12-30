package configeditor

import (
	"encoding/json"
	"fmt"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func installedLORD(t *testing.T, root string, board int) string {
	t.Helper()
	base := filepath.Join(root, "doors", "lord")
	write := func(name, data string) {
		path := filepath.Join(base, "drive", name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"BNU.COM", "PKZIP.EXE", "PKUNZIP.EXE", "LORD/START.BAT", "LORD/LORD.OVR", "LORD/IL/MAINTAIN.EXE", "LORD/IL/INTRLORD.EXE", "LORD/IL/IGMINFO.DAT", "FD/NETMAIL/.keep", "FD/INBOUND/.keep"} {
		write(file, "fixture")
	}
	write("LORD/NODE1.DAT", "OPEN\nFOSSIL\nLOCKBAUD 38400\nCOMPORT 1\nBBSTYPE DOORSYS\nBBSDROP C:\\LORD\\\n")
	write("LORD/IL/INTRLORD.CFG", fmt.Sprintf("League LAB\r\nThisBBSAddress 21:400/10%d\r\nInboundDir C:\\FD\\INBOUND\\\r\nNetMailDir C:\\FD\\NETMAIL\\\r\n", board))
	write("LORD/IL/INTERBBS.CFG", "Use_Wagon_Wheel TRUE\nLinkWith 21:400/101\nLinkNumber 1\nLinkWith 21:400/102\nLinkNumber 2\n")
	return base
}

func TestInterLORDWizardRequiresAuthenticatedHubAndPreservesDOSFiles(t *testing.T) {
	m, dir := newDiskModel(t)
	root := filepath.Dir(dir)
	base := installedLORD(t, root, 2)
	m.splashActive = false
	for _, d := range []string{"secure", "out"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0700); err != nil {
			t.Fatal(err)
		}
	}
	links := []config.FTNLinkConfig{{Address: "21:400/101", SessionPassword: "-"}}
	m.configs.FTN = config.FTNConfig{SecureInboundPath: "secure", Networks: map[string]config.FTNNetworkConfig{"lab": {OwnAddress: "21:400/102", BinkdOutboundPath: "out", Links: links}}}
	m = press(t, m, "7", "3", "l", "f", "enter", "1", "enter", "enter", "enter")
	wantScreen(t, m, "authenticated binkd")
	links[0].SessionPassword = "never-copy"
	m = press(t, m, "enter")
	wantScreen(t, m, "Inter-LORD LAB", "lord.json")
	path := filepath.Join(base, "lord.json")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("wrote before confirmation")
	}
	m = press(t, m, "s")
	wantScreen(t, m, "Files saved")
	m = press(t, m, "enter", "3", "l", "d", "enter")
	wantScreen(t, m, "interlord league 1", "FTN/binkd", "Last inbound pass")
	m = press(t, m, "esc")
	wantScreen(t, m, "Check status")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var c protocol.BREConfig
	if json.Unmarshal(raw, &c) != nil || c.FTN == nil || !c.FTN.Links[1] || c.FTN.Board != 2 || c.Season != 1 || strings.Contains(string(raw), "never-copy") {
		t.Fatal("invalid board configuration")
	}
}

func TestLORDRegistrationUsesBoardSpecificDoorLock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix automatic installation")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "configs")
	base := installedLORD(t, root, 2)
	for name, data := range map[string]string{"configs/doors.json": "[]", "configs/events.json": `{"events":[]}`, "v3interbbs": "#!/bin/sh\nexit 1\n", "dosbox": "#!/bin/sh\nexit 1\n", "menus/v3/cfg/DOORSM.CFG": "[]", "menus/v3/mnu/DOORSM.MNU": `{"PROMPT1":"Doors"}`} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	m, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	m.dirty = false
	m.bre = &breSetup{root: root, lord: true, node: "0123456789abcdef", config: protocol.BREConfig{BRELeague: protocol.BRELeague{League: 118, Season: 1, Network: "test", Boards: map[int]string{1: "fedcba9876543210", 2: "0123456789abcdef"}, InterLORD: &protocol.InterLORD{Tag: "LAB", HubBoard: 1, Addresses: map[int]string{1: "21:400/101", 2: "21:400/102"}}}}}
	m.bre.field("directory", base)
	if err := m.previewLORD(); err != nil {
		t.Fatal(err)
	}
	if err := m.installBRE(); err != nil {
		t.Fatal(err)
	}
	door := m.configs.Doors["LORD2"]
	if !door.SingleInstance || len(door.Commands) != 3 || door.Commands[1] != "interlord" || door.Commands[2] != "play" {
		t.Fatal("missing board-specific LORD registration")
	}
	events := m.configs.Events.Events
	event := events[len(events)-1]
	if event.ID != "interlord_exchange" || !event.Enabled || strings.Join(event.Args, " ") != "interlord cycle" || event.WorkingDirectory != base {
		t.Fatal("invalid Inter-LORD event")
	}
	if err := m.installBRE(); err == nil {
		t.Fatal("allowed duplicate registration")
	}
}
