package configeditor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/ftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/jam"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func (m *Model) beginBREFTN() {
	w := &breSetup{gw: m.bre.gw, fe: m.bre.fe, engine: m.bre.engine, ox: m.bre.ox, lord: m.bre.lord, step: "network", root: m.bre.root, network: m.bre.network}
	m.bre = w
	if m.dirty {
		w.problem = "Save FTN settings first."
		return
	}
	for name, n := range m.configs.FTN.Networks {
		if n.OwnAddress != "" {
			w.domains = append(w.domains, name)
		}
	}
	if len(w.domains) == 0 {
		w.problem = "Configure an FTN network with a local address first."
		return
	}
	sort.Strings(w.domains)
	w.step = "ftn"
	w.cursor = 0
	w.sysop = m.configs.Server.SysOpName
}

func (m Model) loadBREFTN() error {
	w := m.bre
	cfg := m.configs.FTN
	domain := w.domains[w.cursor]
	network := cfg.Networks[domain]
	if w.gw {
		return m.warRoster(network.OwnAddress)
	}
	path := brePath(w.root, strings.TrimSpace(w.input.Value()))
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if w.ox {
		return m.loadOx(data, network.OwnAddress)
	}
	roster, err := breftn.Parse(data, network.OwnAddress)
	if err != nil {
		return err
	}
	if err = m.configureMailer(roster); err != nil {
		return err
	}
	w.rosterPath = w.input.Value()
	w.field("directory", w.realmHome())
	return nil
}
func (m Model) configureMailer(roster breftn.Roster) error {
	w := m.bre
	cfg := m.configs.FTN
	domain := w.domains[w.cursor]
	network := cfg.Networks[domain]
	inbound := cfg.SecureInboundPath
	if inbound == "" {
		inbound = filepath.Join("data", "ftn", "secure_in")
	}
	f := &breftn.Config{Board: roster.Local, Inbound: brePath(w.root, inbound), Outbound: ftn.BinkdOutboundFor(w.root, cfg).For(domain), Links: map[int]bool{}}
	insecure := cfg.InboundPath
	if insecure == "" {
		insecure = filepath.Join("data", "ftn", "in")
	}
	secureInfo, e := os.Stat(f.Inbound)
	if e != nil {
		return e
	}
	if other, e := os.Stat(brePath(w.root, insecure)); e == nil && os.SameFile(secureInfo, other) {
		return errors.New("separate secure and nonsecure binkd inbound directories")
	}
	for _, l := range network.Links {
		a, e := jam.ParseAddress(l.Address)
		if e != nil || strings.TrimSpace(l.SessionPassword) == "" || strings.TrimSpace(l.SessionPassword) == "-" {
			continue
		}
		for id, addr := range roster.Addresses {
			if id != roster.Local && addr == a.String() {
				f.Links[id] = true
			}
		}
	}
	if len(f.Links) == 0 {
		return errors.New("add an authenticated binkd link to a league peer first")
	}
	for _, dir := range []string{f.Inbound, f.Outbound} {
		if info, e := os.Stat(dir); e != nil || !info.IsDir() {
			return fmt.Errorf("check binkd directory %s", dir)
		}
	}
	w.config = protocol.BREConfig{BRELeague: protocol.BRELeague{GlobalWar: w.gw, FalconsEye: w.fe, Network: domain, League: w.config.League, Season: w.config.Season, Boards: roster.Addresses}, FTN: f}
	w.roster = roster
	w.node = roster.Addresses[roster.Local]
	return nil
}

func (w *breSetup) board() int {
	if w.config.FTN != nil {
		return w.config.FTN.Board
	}
	return w.config.Board(w.node)
}

func (w *breSetup) summary() string {
	if w.config.FTN != nil {
		return fmt.Sprintf("FTN %s   League %03d   Board %d   %s", w.config.Network, w.config.League, w.board(), w.node)
	}
	return fmt.Sprintf("%s   League %03d   Season %d   Board %d", w.config.Network, w.config.League, w.config.Season, w.board())
}
