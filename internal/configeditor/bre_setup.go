package configeditor

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/interbbs"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/leaf"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type breSetup struct {
	gw                                  bool
	fe                                  bool
	engine                              string
	oxNodes                             []byte
	report                              []string
	ox                                  bool
	lord                                bool
	rosterPath                          string
	domains                             []string
	roster                              breftn.Roster
	step                                string
	network, cursor                     int
	root, node, hubFile, problem, sysop string
	config                              protocol.BREConfig
	nodes                               []protocol.NodeInfo
	input                               textinput.Model
	installed                           bool
	files                               []breFile
	// FTN coordinator roster editing.
	create, adding, live, held bool
	home                       string
	entries                    []breftn.Entry
	cursor2                    int
	missing                    []int
	// Public announcement drafting.
	announce        breAnnouncement
	forBoards       bool
	replace, notice string
	areaCursor      int
	fm              *file.FileManager
	invite          *breInvite
}
type breLoaded struct {
	owner  *breSetup
	nodes  []protocol.NodeInfo
	roster *protocol.BRELeague
	err    error
}

func (m Model) enterBRE() (Model, tea.Cmd) {
	root, err := filepath.Abs(filepath.Dir(filepath.Clean(m.configPath)))
	if err != nil {
		m.message = err.Error()
		return m, nil
	}
	m.mode = modeBRE
	m.bre = &breSetup{root: root, step: "network"}
	return m, nil
}

func (m Model) beginBRE(host bool) (Model, tea.Cmd) {
	w := &breSetup{gw: m.bre.gw, fe: m.bre.fe, engine: m.bre.engine, ox: m.bre.ox, lord: m.bre.lord, root: m.bre.root, network: m.bre.network, step: "network"}
	m.bre = w
	v := m.configs.V3Net
	if !v.Enabled || len(v.Leaves) == 0 {
		w.problem = "Set up a V3Net subscription first."
		return m, nil
	}
	sub := v.Leaves[w.network]
	if sub.PendingHubPubKey != "" || sub.HubPubKey == "" {
		w.problem = "Verify the hub key in V3Net first."
		return m, nil
	}
	if err := protocol.ValidateBREHub(sub.HubURL); err != nil {
		w.problem = err.Error()
		return m, nil
	}
	path := brePath(w.root, v.KeystorePath)
	ks, err := loadAdminKeystore(path)
	if err != nil {
		w.problem = err.Error()
		return m, nil
	}
	w.node = ks.NodeID()
	w.sysop = m.configs.Server.SysOpName
	g := protocol.BRELeague{GlobalWar: w.gw, FalconsEye: w.fe, IronOx: w.ox, Network: sub.Network, League: 777, Season: 1, Boards: map[int]string{1: w.node}}
	if g.Board(w.node) != 1 {
		w.problem = "Invalid network name"
		return m, nil
	}
	w.config = protocol.BREConfig{BRELeague: g, Hub: sub.HubURL, Pin: sub.HubPubKey, Key: path}
	if host {
		hosted := false
		for _, net := range v.Hub.Networks {
			if net.Name == sub.Network {
				hosted = true
			}
		}
		if !v.Hub.Enabled || !hosted || v.Hub.DataDir == "" || sub.HubPubKey != ks.PubKeyBase64() {
			w.problem = "Only the subscribed local hub can create a league."
			return m, nil
		}
		file := "bre.json"
		if w.gw {
			file = "globalwar.json"
		}
		if w.fe {
			file = "falconseye.json"
		}
		if w.ox {
			file = "ironox.json"
		}
		if w.lord {
			file = "interlord.json"
		}
		w.hubFile = filepath.Join(brePath(w.root, v.Hub.DataDir), file)
	}
	w.step = "loading"
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		l := leaf.New(leaf.Config{HubURL: sub.HubURL, Network: sub.Network, HubPubKeyB64: sub.HubPubKey, Keystore: ks})
		result := breLoaded{owner: w}
		if host {
			result.nodes, result.err = l.BREParticipants(ctx)
		} else {
			exchange := l.ExchangeBRE
			if w.gw {
				exchange = l.ExchangeGlobalWar
			}
			if w.fe {
				exchange = l.ExchangeFalconsEye
			}
			if w.ox {
				exchange = l.ExchangeIronOx
			}
			if w.lord {
				exchange = l.ExchangeInterLORD
			}
			reply, e := exchange(ctx, protocol.BRERequest{Action: "roster"})
			result.err = e
			result.roster = reply.Roster
			if e == nil && reply.Roster == nil {
				result.err = errors.New("hub does not support league discovery")
			}
		}
		return result
	}
}

func (w *breSetup) field(step, value string) {
	w.step = step
	w.input = textinput.New()
	w.input.Width = 52
	w.input.CharLimit = 240
	if step == "roster" && w.gw {
		// Allow all 255 FTN addresses including points and separators.
		w.input.CharLimit = 255 * 32
	}
	w.input.SetValue(value)
	w.input.CursorEnd()
	w.input.Focus()
}

func (m Model) finishBRE(msg breLoaded) (tea.Model, tea.Cmd) {
	w := m.bre
	if m.mode != modeBRE || msg.owner != w || w.step != "loading" {
		return m, nil
	}
	w.step = "network"
	if msg.err != nil {
		w.problem = msg.err.Error()
		return m, nil
	}
	if msg.roster != nil {
		if msg.roster.GlobalWar != w.gw || msg.roster.FalconsEye != w.fe || msg.roster.IronOx != w.ox || (msg.roster.InterLORD != nil) != w.lord || msg.roster.Network != w.config.Network || msg.roster.Board(w.node) == 0 {
			w.problem = "No valid assignment for this node."
			return m, nil
		}
		w.config.BRELeague = *msg.roster
		if w.ox {
			w.field("directory", "doors/ironox")
			return m, nil
		}
		if w.lord {
			w.field("directory", "doors/lord")
		} else {
			w.field("directory", w.realmHome())
		}
		return m, nil
	}
	for _, n := range msg.nodes {
		if n.Status == "active" && n.NodeID != w.node {
			w.nodes = append(w.nodes, n)
		}
	}
	if len(w.nodes) == 0 {
		w.problem = "Approve at least one other subscriber first."
		return m, nil
	}
	w.field("league", "777")
	return m, nil
}

func (w *breSetup) preview() error {
	var err error
	if w.step == "members" {
		if len(w.config.Boards) < 2 {
			return errors.New("select a member with Space first")
		}
		if w.config.Board(w.node) != 1 {
			return errors.New("invalid roster")
		}
		if w.lord {
			w.field("directory", "doors/lord")
			return nil
		}
		f, e := breJSON(w.hubFile, w.config.BRELeague)
		if e != nil {
			return e
		}
		w.files = []breFile{f}
	} else {
		dir := strings.TrimSpace(w.input.Value())
		if dir == "" {
			return errors.New("enter a game directory")
		}
		w.files, err = breJoinFiles(brePath(w.root, dir), w.config, w.node, w.sysop, w.roster)
		if err != nil {
			return err
		}
	}
	if _, err = breMissing(w.files); err != nil {
		return err
	}
	w.step = "review"
	return nil
}

func (w *breSetup) member(id string) int {
	for i, n := range w.config.Boards {
		if n == id {
			return i
		}
	}
	return 0
}
func (w *breSetup) toggle() {
	id := w.nodes[w.cursor].NodeID
	boards := w.config.Boards
	if pos := w.member(id); pos != 0 {
		for i := pos; i < len(boards); i++ {
			boards[i] = boards[i+1]
		}
		delete(boards, len(boards))
	} else if len(boards) < 255 && (!w.ox || len(boards) < 100) {
		boards[len(boards)+1] = id
	}
}

func (m Model) updateBRE(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	w := m.bre
	w.problem = ""
	key := k.String()
	if (w.step == "pitReady" || w.step == "sreReady") && key == "enter" {
		key = "esc"
	}
	if key == "esc" || w.step == "done" && key == "enter" {
		switch w.step {
		case "report":
			w.step = "diagnostics"
		case "network", "done":
			m.mode = modeCategoryMenu
			m.bre = nil
		case "review":
			if w.hubFile != "" && !w.lord {
				w.step = "members"
			} else {
				w.step = "directory"
			}
		case "ftnLeague":
			w.step = "ftn"
		case "announceKit":
			w.step, w.cursor, w.replace, w.notice = "announceDraft", 0, "", ""
		case "inviteTo", "invitePreview":
			w.step, w.cursor, w.notice, w.invite = "announceDraft", 0, "", nil
		case "kitArea":
			w.step, w.cursor, w.replace, w.notice = "announceKit", 0, "", ""
		case "rosterEntry", "rosterDone":
			w.step = "rosterEdit"
		case "rosterEdit":
			w.field("rosterHome", w.realmHome())
		case "rosterHome":
			w.home = ""
			w.field("ftnLeague", fmt.Sprint(w.config.League))
		case "roster", "ftnSeason":
			if w.create {
				w.step = "rosterDone"
				break
			}
			w.field("ftnLeague", fmt.Sprint(w.config.League))
		case "directory":
			if w.lord && w.hubFile != "" {
				w.step = "members"
			} else if w.lord && len(w.domains) > 0 {
				w.field("ftnSeason", fmt.Sprint(w.config.Season))
			} else if w.config.FTN != nil {
				w.field("roster", w.rosterPath)
			} else {
				m.bre = &breSetup{gw: w.gw, fe: w.fe, engine: w.engine, ox: w.ox, lord: w.lord, step: "network", root: w.root, network: w.network}
			}
		case "members":
			w.field("season", fmt.Sprint(w.config.Season))
		case "season":
			w.field("league", fmt.Sprint(w.config.League))
		default:
			idx := w.network
			m.bre = &breSetup{gw: w.gw, fe: w.fe, engine: w.engine, ox: w.ox, lord: w.lord, step: "network", root: w.root, network: idx}
		}
		return m, nil
	}
	switch w.step {
	case "report":
		switch key {
		case "up":
			w.cursor = max(0, w.cursor-1)
		case "down":
			w.cursor = min(max(0, len(w.report)-11), w.cursor+1)
		case "enter":
			w.step = "diagnostics"
		}
	case "pit", "sre":
		prefix, addr := w.step, "127.0.0.1:35790"
		if prefix == "sre" {
			addr = "127.0.0.1:35791"
		}
		switch key {
		case "n", "N":
			w.field(prefix+"Native", addr)
		case "h", "H":
			w.field(prefix+"Host", addr)
		case "j", "J":
			w.field(prefix+"Join", "")
		}
	case "pitNative", "pitHost", "pitJoin", "sreNative", "sreHost", "sreJoin":
		if key != "enter" {
			var cmd tea.Cmd
			w.input, cmd = w.input.Update(k)
			return m, cmd
		}
		if err := m.installShared(); err != nil {
			w.problem = err.Error()
		} else {
			prefix := w.step[:3]
			w.installed = w.step != prefix+"Join"
			w.step = prefix + "Ready"
		}
	case "pitReady", "sreReady":
	case "network":
		switch key {
		case "s", "S":
			w.step = "sre"
		case "p", "P":
			w.step = "pit"
		case "up":
			w.network = max(0, w.network-1)
		case "down":
			if w.network+1 < len(m.configs.V3Net.Leaves) {
				w.network++
			}
		case "d", "D":
			dir := w.realmHome()
			if w.ox {
				dir = "doors/ironox"
			}
			if w.lord {
				dir = "doors/lord"
			}
			w.field("diagnostics", dir)
		case "a", "A":
			w.field("announce", w.realmHome())
		case "w", "W", "g", "G", "e", "E", "r", "R", "u", "U", "o", "O", "l", "L", "b", "B":
			choice := strings.ToLower(key)
			engine, ox := map[string]string{"r": "rust", "u": "dosemu2", "o": ""}[choice]
			if choice == "w" {
				engine = "dosemu2"
			}
			m.bre = &breSetup{root: w.root, network: w.network, step: "network", gw: choice == "g" || choice == "w", fe: choice == "e", engine: engine, ox: ox, lord: choice == "l"}
		case "f", "F":
			m.beginBREFTN()
		case "c", "C":
			return m.beginBRE(true)
		case "enter", "j", "J":
			return m.beginBRE(false)
		}
	case "ftn":
		switch key {
		case "up":
			w.cursor = max(0, w.cursor-1)
		case "down":
			w.cursor = min(len(w.domains)-1, w.cursor+1)
		case "c", "C":
			if !w.gw && !w.fe && !w.ox && !w.lord {
				w.create = true
				w.field("ftnLeague", "")
			}
		case "enter":
			w.create = false
			w.field("ftnLeague", "")
		}
	case "rosterEdit":
		var err error
		switch key {
		case "up":
			w.cursor2 = max(0, w.cursor2-1)
		case "down":
			w.cursor2 = min(len(w.entries)-1, w.cursor2+1)
		case "a", "A":
			w.editEntry(true)
		case "e", "E":
			w.editEntry(false)
		case "d", "D":
			err = w.deleteEntry()
		case "enter":
			err = m.exportRoster()
		}
		if err != nil {
			w.problem = err.Error()
		}
	case "rosterDone":
		if key == "enter" {
			if err := m.continueRoster(); err != nil {
				w.problem = err.Error()
			}
		}
	case "members":
		switch key {
		case "up":
			w.cursor = max(0, w.cursor-1)
		case "down":
			w.cursor = min(len(w.nodes)-1, w.cursor+1)
		case " ":
			w.toggle()
		case "enter":
			if err := w.preview(); err != nil {
				w.problem = err.Error()
			}
		}
	case "announceDraft":
		m.updateAnnounce(key)
	case "announceKit":
		m.updateKit(key)
	case "kitArea":
		m.updateKitArea(key)
	case "invitePreview":
		m.updateInvite(key)
	case "diagnostics", "league", "season", "directory", "ftnLeague", "ftnSeason", "roster", "rosterEntry", "rosterHome", "announce", "announceContact", "announceNote", "inviteTo":
		if key != "enter" {
			var cmd tea.Cmd
			w.input, cmd = w.input.Update(k)
			return m, cmd
		}
		switch w.step {
		case "announce":
			if e := m.loadAnnounce(); e != nil {
				w.problem = e.Error()
			}
			return m, nil
		case "inviteTo":
			inv, e := m.resolveInvite(w.input.Value())
			if e != nil {
				w.problem = e.Error()
			} else {
				w.invite, w.step, w.cursor = inv, "invitePreview", 0
			}
			return m, nil
		case "announceContact":
			w.announce.contact = announceText(w.input.Value())
			w.field("announceNote", "")
			return m, nil
		case "announceNote":
			w.announce.note = announceText(w.input.Value())
			w.step, w.cursor, w.forBoards = "announceDraft", 0, false
			return m, nil
		}
		if w.step == "rosterEntry" {
			if e := w.saveEntry(); e != nil {
				w.problem = e.Error()
			}
			break
		}
		if w.step == "rosterHome" {
			if w.home = strings.TrimSpace(w.input.Value()); w.home == "" {
				w.problem = "Enter the league home directory."
			} else if e := m.beginRoster(); e != nil {
				w.problem = e.Error()
			}
			break
		}
		if w.step == "diagnostics" {
			name := "bre"
			if w.gw {
				name = "globalwar"
			}
			if w.fe {
				name = "fe"
			}
			if w.ox {
				name = "ironox"
			}
			if w.lord {
				name = "interlord"
			}
			report, e := interbbs.Status(brePath(w.root, strings.TrimSpace(w.input.Value())), name)
			if e != nil {
				w.problem = e.Error()
			} else {
				w.report = report
				w.cursor = 0
				w.step = "report"
			}
			break
		}
		if w.step == "roster" {
			if e := m.loadBREFTN(); e != nil {
				w.problem = e.Error()
			}
			break
		}
		if w.step == "directory" {
			preview := w.preview
			if w.gw {
				preview = w.previewGW
			}
			if w.ox {
				preview = w.previewOx
			}
			if w.lord {
				preview = m.previewLORD
			}
			if err := preview(); err != nil {
				w.problem = err.Error()
			}
			break
		}
		n, err := strconv.ParseInt(w.input.Value(), 10, 32)
		if err != nil || n < 1 || (w.step == "league" || w.step == "ftnLeague") && n > 999 {
			w.problem = "Enter a valid positive number."
			break
		}
		switch w.step {
		case "ftnLeague":
			w.config.FalconsEye = w.fe
			w.config.League = int(n)
			if w.gw {
				w.field("ftnSeason", "1")
				break
			}
			if w.ox {
				w.field("roster", "doors/ironox/OXNODES.DAT")
				break
			}
			if w.lord {
				w.field("ftnSeason", "1")
			} else if w.create {
				w.field("rosterHome", w.realmHome())
			} else {
				w.field("roster", w.realmHome()+"/"+w.config.RosterName())
			}
		case "ftnSeason":
			w.config.Season = int(n)
			if w.gw {
				w.field("roster", "")
				break
			}
			w.field("directory", "doors/lord")
		case "league":
			w.config.FalconsEye = w.fe
			w.config.League = int(n)
			w.field("season", fmt.Sprint(w.config.Season))
		default:
			w.config.Season = int(n)
			w.step = "members"
		}
	case "review":
		if (key == "a" || key == "A") && w.hubFile == "" {
			if err := m.installBRE(); err != nil {
				w.problem = err.Error()
			} else {
				w.installed = true
				w.step = "done"
			}
		} else if (!w.ox && !w.gw || w.hubFile != "") && (key == "s" || key == "S") {
			if err := saveBRE(w.files); err != nil {
				w.problem = err.Error()
			} else {
				w.step = "done"
			}
		}
	}
	return m, nil
}

func (w *breSetup) realmHome() string {
	if w.home != "" {
		return w.home
	}
	if w.gw {
		return "doors/globalwar"
	}
	if w.fe {
		return "doors/fe"
	}
	return "doors/bre"
}
