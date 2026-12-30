package configeditor

import (
	"bytes"
	"os"
	"path/filepath"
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
	write(filepath.Join(root, "doors/bre/BRNODES.DAT"), "1 HOST 10\nNorth\n21:400/101\nTown\nON\nCA\n\n10\nSouth\n21:400/102\nTown\nON\nCA\n\n")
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
