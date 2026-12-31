package configeditor

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/hub"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/keystore"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func TestBREWizardSignedCreateJoinAndNoOverwrite(t *testing.T) {
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	a, _ := newDiskModel(t)
	b, dir := newDiskModel(t)
	host, _, e := keystore.Load(a.configs.V3Net.KeystorePath)
	check(e)
	guest, _, e := keystore.Load(b.configs.V3Net.KeystorePath)
	check(e)
	data := t.TempDir()
	h, e := hub.New(hub.Config{DataDir: data, Keystore: host, Networks: []hub.NetworkConfig{{Name: "pilot"}}})
	check(e)
	defer func() { check(h.Close()) }()
	ts := httptest.NewServer(h.Mux())
	defer ts.Close()
	for _, k := range []*keystore.Keystore{host, guest} {
		_, e = h.Subscribers().Add(hub.Subscriber{NodeID: k.NodeID(), PubKeyB64: k.PubKeyBase64(), Network: "pilot", BBSName: "Pilot", Status: "active"})
		check(e)
	}
	for _, m := range []*Model{&a, &b} {
		m.splashActive = false
		m.configs.V3Net.Enabled = true
		m.configs.V3Net.Leaves = []config.V3NetLeafConfig{{Network: "pilot", HubURL: ts.URL, HubPubKey: host.PubKeyBase64()}}
		*m = press(t, *m, "7", "3")
		wantScreen(t, *m, "InterBBS League Setup", "Selected league game   BRE", "pilot")
	}
	a.configs.V3Net.Hub = config.V3NetHubConfig{Enabled: true, DataDir: data, Networks: []config.V3NetHubNetwork{{Name: "pilot"}}}
	load := func(m Model, k string) Model {
		t.Helper()
		next, cmd := m.Update(keyMsg(k))
		if cmd == nil {
			t.Fatalf("no hub call: %s", next.View())
		}
		return first(next.Update(cmd())).(Model)
	}
	b = load(b, "enter")
	wantScreen(t, b, "BRE disabled")
	a = load(a, "c")
	wantScreen(t, a, "League number")
	a = press(t, a, "enter", "enter")
	wantScreen(t, a, guest.NodeID())
	a = press(t, a, "enter")
	wantScreen(t, a, "select a member")
	a = press(t, a, "space", "enter")
	wantScreen(t, a, "bre.json", "S Save")
	if _, e = os.Stat(filepath.Join(data, "bre.json")); !os.IsNotExist(e) {
		t.Fatal("wrote before confirmation")
	}
	a = press(t, a, "s")
	wantScreen(t, a, "League ready")
	// Simulate a failed Create before switching to Join.
	b.bre.hubFile = "stale"
	b.bre.nodes = []protocol.NodeInfo{{}}
	b = load(b, "enter")
	if b.bre.hubFile != "" || len(b.bre.nodes) != 0 {
		t.Fatal("Join reused failed Create state")
	}
	wantScreen(t, b, "Board 2", "drive/2")
	b = press(t, b, "enter")
	wantScreen(t, b, "BRE.EXE")
	base := filepath.Join(filepath.Dir(dir), "doors", "bre")
	game := filepath.Join(base, "drive", "2")
	check(os.MkdirAll(game, 0700))
	for _, name := range []string{"BRE.EXE", "BRE.OVR"} {
		check(os.WriteFile(filepath.Join(game, name), []byte{1}, 0600))
	}
	b = press(t, b, "enter")
	wantScreen(t, b, "BBS.CFG", "BRNODES.DAT", "board.json")
	path := filepath.Join(game, "BRNODES.DAT")
	check(os.WriteFile(path, []byte("mine"), 0600))
	b = press(t, b, "s")
	wantScreen(t, b, "existing file differs")
	if _, e = os.Stat(filepath.Join(game, "BBS.CFG")); !os.IsNotExist(e) {
		t.Fatal("partial save on conflict")
	}
	raw, e := os.ReadFile(path)
	check(e)
	if string(raw) != "mine" {
		t.Fatal("overwrote sysop roster")
	}
	check(os.Remove(path))
	flag := filepath.Join(game, "INUSE.FLG")
	check(os.WriteFile(flag, []byte("busy"), 0600))
	b = press(t, b, "s")
	wantScreen(t, b, "cannot reserve idle game")
	raw, e = os.ReadFile(flag)
	check(e)
	if string(raw) != "busy" {
		t.Fatal("existing BRE lock was changed")
	}
	check(os.Remove(flag))
	b = press(t, b, "s")
	wantScreen(t, b, "Files ready")
	raw, e = os.ReadFile(filepath.Join(base, "board.json"))
	check(e)
	var c protocol.BREConfig
	check(json.Unmarshal(raw, &c))
	if c.Board(guest.NodeID()) != 2 || c.Game != game || c.Pin != host.PubKeyBase64() || c.League != 777 {
		t.Fatalf("bad assignment: %+v", c)
	}
	raw, e = os.ReadFile(filepath.Join(game, "BBS.CFG"))
	check(e)
	if !strings.Contains(string(raw), "1:1/2\r\nC:\\2\\IN\r\nC:\\2\\NET\r\n777\r\nNONE\r\n") {
		t.Fatalf("bad DOS settings: %q", raw)
	}
	check(saveBRE(b.bre.files))

	// Publish a second game on exactly the same subscription and league.
	installedLORD(t, a.bre.root, 1)
	lord := installedLORD(t, b.bre.root, 2)
	a = press(t, a, "enter", "3", "l")
	a = load(a, "c")
	a = press(t, a, "enter", "enter", "space", "enter", "enter", "s")
	wantScreen(t, a, "League ready")
	b = press(t, b, "enter", "3", "l")
	b = load(b, "j")
	b = press(t, b, "enter", "s")
	wantScreen(t, b, "Files saved")
	raw, e = os.ReadFile(filepath.Join(lord, "lord.json"))
	check(e)
	var lc protocol.BREConfig
	check(json.Unmarshal(raw, &lc))
	if lc.InterLORD == nil || lc.InterLORD.Tag != "LAB" || lc.Board(guest.NodeID()) != 2 || lc.Pin != c.Pin || lc.League != c.League {
		t.Fatal("wrong Inter-LORD assignment")
	}
	var original protocol.BREConfig
	raw, e = os.ReadFile(filepath.Join(base, "board.json"))
	check(e)
	check(json.Unmarshal(raw, &original))
	if original.InterLORD != nil || original.Board(guest.NodeID()) != 2 {
		t.Fatal("changed BRE assignment")
	}
}

func TestBREWizardCancelIgnoresLateRoster(t *testing.T) {
	m, _ := newDiskModel(t)
	m.splashActive = false
	m = press(t, m, "7", "3")
	m.bre.step = "loading"
	stale := breLoaded{owner: m.bre, roster: &protocol.BRELeague{}}
	m = press(t, m, "esc", "esc")
	m = first(m.Update(stale)).(Model)
	if m.mode != modeCategoryMenu || m.bre != nil {
		t.Fatal("late result reopened wizard")
	}
}

func TestBREWizardRequiresVerifiedSubscriptionBeforeNetworkCall(t *testing.T) {
	m, _ := newDiskModel(t)
	m.splashActive = false
	m.configs.V3Net = config.V3NetConfig{}
	m = press(t, m, "7", "3", "j")
	wantScreen(t, m, "Set up a V3Net subscription first")
	m.configs.V3Net.Enabled = true
	m.configs.V3Net.Leaves = []config.V3NetLeafConfig{{Network: "test", HubURL: "https://example.org", HubPubKey: "old", PendingHubPubKey: "new"}}
	for _, k := range []string{"c", "j"} {
		next, cmd := m.Update(keyMsg(k))
		if cmd != nil {
			t.Fatal("contacted a hub with a pending key change")
		}
		wantScreen(t, next.(Model), "Verify the hub key")
	}
}

func TestBREWizardAssignsConsecutiveNumbersAndPreservesCoordinator(t *testing.T) {
	m, _ := newDiskModel(t)
	m.splashActive = false
	m = press(t, m, "7", "3")
	w := m.bre
	w.node = "1111111111111111"
	w.config.BRELeague = protocol.BRELeague{Network: "test", Season: 1, League: 777, Boards: map[int]string{1: w.node}}
	w.nodes = []protocol.NodeInfo{{NodeID: "2222222222222222", BBSName: "Bad\x1b[2J\r\nName"}, {NodeID: "3333333333333333"}}
	w.field("league", "1000")
	m = press(t, m, "enter")
	wantScreen(t, m, "valid positive number")
	w.input.SetValue("007")
	m = press(t, m, "enter")
	w.input.SetValue("0")
	m = press(t, m, "enter")
	wantScreen(t, m, "valid positive number")
	w.input.SetValue("4")
	m = press(t, m, "enter", "space", "down", "space", "up", "space")
	if w.config.League != 7 || w.config.Season != 4 || w.config.Board(w.node) != 1 || w.config.Board(w.nodes[1].NodeID) != 2 || len(w.config.Boards) != 2 {
		t.Fatalf("bad selection: %+v", w.config.BRELeague)
	}
	wantScreen(t, m, "Bad?[2J??Name")
}

func TestLeagueSetupSeparatesGamesFromSubscriptionsAndShowsPrerequisites(t *testing.T) {
	m, _ := newDiskModel(t)
	m.splashActive = false
	m.configs.V3Net = config.V3NetConfig{Enabled: true}
	for _, n := range []string{"first", "second", "third", "last"} {
		m.configs.V3Net.Leaves = append(m.configs.V3Net.Leaves, config.V3NetLeafConfig{Network: n, HubURL: "https://example.org"})
	}
	m = press(t, m, "7", "3")
	wantScreen(t, m, "Supported league games", "Shared games", "Solar Realms Elite", "doors/bre/drive/N/", "register the door", "V3Net subscriptions", "first")
	m = press(t, m, "g", "down", "down", "down")
	wantScreen(t, m, "Global War - DOSBox-X", "doors/globalwar/source/", "4 of 4", "> last")
	if strings.Count(m.View(), "https://example.org") != 3 || strings.Count(m.View(), "\n") >= m.height {
		t.Fatal("subscriptions overflowed the panel")
	}
	m = press(t, m, "r")
	wantScreen(t, m, "Iron Ox - Rust", "data/ directory")
	m = press(t, m, "l")
	wantScreen(t, m, "Install LORD and Inter-LORD")
}
