package configeditor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/jam"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

// Only a link with a session password counts. binkd accepts files from an
// unprotected peer into the nonsecure inbound, which the importer ignores.
func breLinks(network config.FTNNetworkConfig, r breftn.Roster) map[int]bool {
	links := map[int]bool{}
	for _, l := range network.Links {
		a, e := jam.ParseAddress(l.Address)
		if e != nil || strings.TrimSpace(l.SessionPassword) == "" || strings.TrimSpace(l.SessionPassword) == "-" {
			continue
		}
		for id, addr := range r.Addresses {
			if id != r.Local && addr == a.String() {
				links[id] = true
			}
		}
	}
	return links
}

func (w *breSetup) rosterFile() string {
	return filepath.Join(w.realmHome(), w.config.RosterName())
}

func (m Model) beginRoster() error {
	w := m.bre
	network := m.configs.FTN.Networks[w.domains[w.cursor]]
	raw, err := os.ReadFile(brePath(w.root, w.rosterFile()))
	if errors.Is(err, os.ErrNotExist) {
		name := strings.TrimSpace(m.configs.Server.BoardName)
		if _, e := breftn.Build([]breftn.Entry{{Board: 1, Name: name, Address: network.OwnAddress}}); e != nil {
			name = "Board 1"
		}
		w.entries = []breftn.Entry{{Board: 1, Name: name, Address: network.OwnAddress}}
	} else if err != nil {
		return err
	} else {
		r, e := breftn.ParseDraft(raw, network.OwnAddress)
		if e != nil {
			return fmt.Errorf("%s: %w", w.rosterFile(), e)
		}
		w.entries = r.Entries
	}
	w.step, w.cursor2 = "rosterEdit", 0
	return nil
}

func rosterLine(e breftn.Entry) string {
	hosts := make([]string, len(e.Hosts))
	for i, h := range e.Hosts {
		hosts[i] = strconv.Itoa(h)
	}
	// A roster from elsewhere can hold the field separator in its text.
	text := func(v string) string { return strings.ReplaceAll(v, ";", ",") }
	return strings.Join([]string{strconv.Itoa(e.Board), text(e.Name), e.Address, text(e.City), text(e.State), text(e.Country), strings.Join(hosts, " ")}, "; ")
}

func rosterEntry(line string) (breftn.Entry, error) {
	f := strings.Split(line, ";")
	for i := range f {
		f[i] = strings.TrimSpace(f[i])
	}
	if len(f) < 3 || len(f) > 7 {
		return breftn.Entry{}, errors.New("enter board; name; address; city; state; country; hosted boards")
	}
	f = append(f, "", "", "", "")
	n, err := strconv.Atoi(f[0])
	if err != nil {
		return breftn.Entry{}, errors.New("start with the board number")
	}
	e := breftn.Entry{Board: n, Name: f[1], Address: f[2], City: f[3], State: f[4], Country: f[5]}
	for _, h := range strings.Fields(strings.ReplaceAll(f[6], ",", " ")) {
		id, err := strconv.Atoi(h)
		if err != nil {
			return e, errors.New("list hosted boards by number")
		}
		e.Hosts = append(e.Hosts, id)
	}
	return e, nil
}

// A new entry gets the lowest free number, so boards already in the league
// keep theirs.
func (w *breSetup) editEntry(add bool) {
	w.adding = add
	line := ""
	if add {
		used := map[int]bool{}
		for _, e := range w.entries {
			used[e.Board] = true
		}
		n := 1
		for used[n] {
			n++
		}
		line = fmt.Sprintf("%d; ", n)
	} else if w.cursor2 < len(w.entries) {
		line = rosterLine(w.entries[w.cursor2])
	}
	w.field("rosterEntry", "")
	// A hub can host every other board. The default limit would cut the
	// list short and saving would drop routes.
	w.input.CharLimit = 2048
	w.input.SetValue(line)
	w.input.CursorEnd()
}

func (w *breSetup) saveEntry() error {
	e, err := rosterEntry(w.input.Value())
	if err != nil {
		return err
	}
	entries := append([]breftn.Entry(nil), w.entries...)
	if w.adding {
		entries = append(entries, e)
	} else {
		// Hosts elsewhere keep pointing at this board when its number changes.
		old := entries[w.cursor2].Board
		entries[w.cursor2] = e
		for i := range entries {
			hosts := append([]int(nil), entries[i].Hosts...)
			for j, h := range hosts {
				if h == old && i != w.cursor2 {
					hosts[j] = e.Board
				}
			}
			entries[i].Hosts = hosts
		}
	}
	data, err := breftn.Build(entries)
	if err != nil {
		return err
	}
	r, err := breftn.ParseDraft(data, "1:1/1")
	if err != nil {
		return err
	}
	w.entries = r.Entries
	for i, v := range w.entries {
		if v.Board == e.Board {
			w.cursor2 = i
		}
	}
	w.step = "rosterEdit"
	return nil
}

func (w *breSetup) deleteEntry() error {
	if w.cursor2 >= len(w.entries) {
		return nil
	}
	gone := w.entries[w.cursor2].Board
	var entries []breftn.Entry
	for _, e := range w.entries {
		if e.Board == gone {
			continue
		}
		var hosts []int
		for _, h := range e.Hosts {
			if h != gone {
				hosts = append(hosts, h)
			}
		}
		e.Hosts = hosts
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return errors.New("keep at least one board")
	}
	w.entries = entries
	w.cursor2 = min(w.cursor2, len(entries)-1)
	return nil
}

// exportRoster writes the roster for distribution, refreshes an installed
// game that already uses it and reports the links this board still needs.
func (m Model) exportRoster() error {
	w := m.bre
	network := m.configs.FTN.Networks[w.domains[w.cursor]]
	data, err := breftn.Build(w.entries)
	if err != nil {
		return err
	}
	r, err := breftn.ParseDraft(data, network.OwnAddress)
	if err != nil {
		return err
	}
	path := brePath(w.root, w.rosterFile())
	if old, e := os.ReadFile(path); e != nil || !bytes.Equal(old, data) {
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		if err = atomicfile.WriteFile(path, data, 0600); err != nil {
			return err
		}
	}
	links := breLinks(network, r)
	w.roster, w.missing, w.live, w.held = r, nil, false, false
	for _, hop := range r.NextHops() {
		if r.Local != 0 && !links[hop] {
			w.missing = append(w.missing, hop)
		}
	}
	// An installed game keeps exchanging on its old roster until every
	// next hop of the new one has a link. The cycle refuses the others.
	if _, e := os.Stat(filepath.Join(filepath.Dir(path), "board.json")); e == nil && len(w.missing) > 0 {
		w.held = true
	} else if r.Local != 0 {
		if w.live, err = breUpdateInstalled(filepath.Dir(path), r, links, w.config.League, w.domains[w.cursor]); err != nil {
			return err
		}
	}
	w.step = "rosterDone"
	return nil
}

// A roster edit reaches an installed game without a reset. Game data,
// BBS.CFG and the board's own number stay as they are.
func breUpdateInstalled(base string, r breftn.Roster, links map[int]bool, league int, network string) (bool, error) {
	file := filepath.Join(base, "board.json")
	if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	lock := filepath.Join(base, "cycle.lock")
	if err := os.Mkdir(lock, 0700); err != nil {
		return false, errors.New("the game or its exchange is busy, try again in a minute")
	}
	defer func() { _ = os.Remove(lock) }()
	// Read under the lock, so another update cannot commit in between.
	raw, err := os.ReadFile(file)
	if err != nil {
		return false, err
	}
	var c protocol.BREConfig
	if err = json.Unmarshal(raw, &c); err != nil {
		return false, err
	}
	if c.FTN == nil || c.League != league || c.Network != network {
		return false, errors.New("this home holds another league or FTN network")
	}
	// BBS.CFG carries the installed number and address. The exchange finds
	// this board by them, so neither can change without a fresh install.
	if c.FTN.Board != r.Local || c.Boards[c.FTN.Board] != r.Addresses[r.Local] {
		return false, fmt.Errorf("this board is installed as board %d at %s, keep both", c.FTN.Board, c.Boards[c.FTN.Board])
	}
	if len(r.Addresses) < 2 {
		return false, errors.New("an installed league needs at least two boards")
	}
	// A manual v3bre exchange and BRE itself reserve the game this way.
	flag := filepath.Join(c.Game, "INUSE.FLG")
	inUse, err := os.OpenFile(flag, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return false, errors.New("the game is in use or was interrupted, check INUSE.FLG")
	}
	defer func() { _ = os.Remove(flag) }()
	if err = inUse.Close(); err != nil {
		return false, err
	}
	// A packet already queued is named for a board number. It must still
	// reach the address that number had when BRE wrote it.
	for _, dir := range []string{filepath.Join(c.Game, "OUTBOUND"), filepath.Join(c.Spool, fmt.Sprintf("ftn-%03d", c.League))} {
		queued, e := os.ReadDir(dir)
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			return false, e
		}
		for _, q := range queued {
			if _, to, e := protocol.BREPacketRoute(q.Name(), c.BRELeague); e == nil && r.Addresses[to] != c.Boards[to] {
				return false, fmt.Errorf("packets for board %d are queued, wait for delivery first", to)
			}
		}
	}
	c.Boards, c.FTN.Links = r.Addresses, links
	local, err := breJSON(file, c)
	if err != nil {
		return false, err
	}
	roster := filepath.Join(c.Game, c.RosterName())
	old, err := os.ReadFile(roster)
	if err != nil {
		return false, err
	}
	if !bytes.Equal(old, r.Data) {
		if err = breWrite(roster, r.Data, 0600); err != nil {
			return true, err
		}
	}
	if !bytes.Equal(raw, local.data) {
		// The exchange must never see a roster that board.json does not match.
		if err = breWrite(file, local.data, 0600); err != nil {
			return true, errors.Join(err, breWrite(roster, old, 0600))
		}
	}
	return true, nil
}

var breWrite = atomicfile.WriteFile

// continueRoster hands the exported roster to the join steps, which install
// the coordinator's own board like any other.
func (m Model) continueRoster() error {
	w := m.bre
	if w.roster.Local == 0 {
		return fmt.Errorf("add this board (%s) to the roster first", m.configs.FTN.Networks[w.domains[w.cursor]].OwnAddress)
	}
	if len(w.entries) < 2 {
		return errors.New("add at least one other board first")
	}
	if len(w.missing) > 0 {
		return errors.New("add the missing binkd links in FTN setup, then return here")
	}
	if w.live {
		return errors.New("this board is already installed and uses this roster")
	}
	w.field("roster", w.rosterFile())
	return m.loadBREFTN()
}
