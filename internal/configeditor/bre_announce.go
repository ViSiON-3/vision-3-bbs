package configeditor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
	"github.com/muesli/termenv"
)

// announceWidth fits the wizard panel, so the preview shows the exact text,
// and stays inside the 79 columns echomail and BBS messages allow.
const announceWidth = 68

// breCopy asks the SysOp's terminal to take text onto its clipboard. A
// terminal may ignore the request and cannot confirm it.
var breCopy = func(text string) { termenv.Copy(text) }

// breAnnouncement is the allowlist of what a public draft may say. Nothing
// else from board.json, such as the hub pin, key path or local directories,
// can reach the text.
type breAnnouncement struct {
	bbs, network, contact, note string
	// kitFile and kitArea name a published setup kit, when there is one.
	kitFile, kitArea              string
	league, season, board, boards int
	ftn                           bool
}

// announceText keeps typed and configured text printable in any code page.
func announceText(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r < 32 || r > 126 {
			return '?'
		}
		return r
	}, s)), " ")
}

func wrapAnnounce(text, indent string) []string {
	return wrapWidth(text, indent, announceWidth)
}

func wrapWidth(text, indent string, width int) []string {
	var lines []string
	row := ""
	for _, word := range strings.Fields(text) {
		// A token with no space, such as a URL, is cut to keep the width.
		for room := width - len(indent); len(word) > room; word = word[room:] {
			if row != "" {
				lines = append(lines, row)
			}
			if row = ""; len(lines) > 0 {
				row = indent
			}
			lines = append(lines, row+word[:room])
			row = ""
		}
		if row == "" && len(lines) > 0 {
			row = indent + word
			continue
		}
		switch {
		case row == "":
			row = word
		case len(row)+1+len(word) > width-len(indent):
			lines = append(lines, row)
			row = indent + word
		default:
			row += " " + word
		}
	}
	return append(lines, row)
}

// draft returns the announcement for players on this BBS, or for SysOps of
// other boards when boards is set.
func (a breAnnouncement) draft(boards bool) []string {
	var out []string
	para := func(format string, args ...any) {
		out = append(append(out, wrapAnnounce(fmt.Sprintf(format, args...), "")...), "")
	}
	step := func(n int, format string, args ...any) {
		out = append(out, wrapAnnounce(fmt.Sprintf("%d. ", n)+fmt.Sprintf(format, args...), "   ")...)
	}
	league := fmt.Sprintf("league %03d", a.league)
	if a.season > 0 {
		league += fmt.Sprintf(", season %d", a.season)
	}
	transport := "V3Net network " + a.network
	if a.ftn {
		transport = "FTN network " + a.network + " with binkd"
	}
	if !boards {
		para("Barren Realms Elite InterBBS league on %s", a.bbs)
		para("%s plays Barren Realms Elite in %s, against %d other boards over %s.", a.bbs, league, a.boards-1, transport)
		para("To play, log in to %s, open Doors and choose Barren Realms Elite. Your empire plays for this board. Messages and moves travel between the boards automatically.", a.bbs)
	} else {
		para("Barren Realms Elite InterBBS %s is looking for boards", league)
		role := fmt.Sprintf(" %s is board %d.", a.bbs, a.board)
		if a.board == 1 {
			role = fmt.Sprintf(" %s coordinates the league as board 1.", a.bbs)
		} else if a.board < 1 {
			role = ""
		}
		para("The league runs over %s and has %d boards.%s", transport, a.boards, role)
		para("To join with ViSiON/3:")
		out = out[:len(out)-1]
		if a.ftn {
			step(1, "Hold an authenticated binkd link in FTN network %s to the boards the coordinator names.", a.network)
			step(2, "Ask the coordinator for a board number N and the league roster, BRNODES.DAT. The roster is sent privately.")
			step(3, "Unpack Barren Realms Elite 0.988 into doors/bre/drive/N/.")
			step(4, "Run ./config, Door Programs, InterBBS League Setup. Press B, then F, then Enter, and A at the review.")
		} else {
			step(1, "Subscribe to V3Net network %s and verify the hub key.", a.network)
			step(2, "Ask the coordinator to add your board to the league roster. You are told your board number N.")
			step(3, "Unpack Barren Realms Elite 0.988 into doors/bre/drive/N/.")
			step(4, "Run ./config, Door Programs, InterBBS League Setup. Press B, then Enter, and A at the review.")
		}
		out = append(out, "")
		para("The game itself is not supplied. Passwords and keys are never part of an announcement. Exchange them privately.")
		para("Guide: https://vision3bbs.com/sysop/ under How-to guides, BRE league.")
		if a.kitFile != "" {
			para("Setup kit: download %s from file area %s on %s.", a.kitFile, a.kitArea, a.bbs)
		}
	}
	if a.contact != "" {
		para("Contact: %s", a.contact)
	}
	if a.note != "" {
		para("%s", a.note)
	}
	return out[:len(out)-1]
}

// loadAnnounce reads the installed league in the directory the SysOp named.
func (m Model) loadAnnounce() error {
	w := m.bre
	if w.gw || w.fe || w.ox || w.lord {
		return errors.New("announcements cover BRE only, press B first")
	}
	dir := brePath(w.root, strings.TrimSpace(w.input.Value()))
	raw, err := os.ReadFile(filepath.Join(dir, "board.json"))
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("no installed BRE league there, set one up first")
	}
	if err != nil {
		return err
	}
	var c protocol.BREConfig
	if err = json.Unmarshal(raw, &c); err != nil {
		return err
	}
	a := breAnnouncement{bbs: announceText(m.configs.Server.BoardName), network: announceText(c.Network), league: c.League, season: c.Season, boards: len(c.Boards), ftn: c.FTN != nil}
	if c.FTN != nil {
		a.board = c.FTN.Board
	} else if ks, e := loadAdminKeystore(c.Key); e == nil {
		a.board = c.Board(ks.NodeID())
	}
	if c.GlobalWar || c.FalconsEye || c.IronOx || c.InterLORD != nil || a.league < 1 || a.league > 999 || a.boards < 2 || a.network == "" {
		return errors.New("that directory does not hold a BRE league")
	}
	if a.bbs == "" {
		return errors.New("set the board name in System Configuration first")
	}
	w.announce, w.home = a, dir
	m.findKit()
	w.field("announceContact", "")
	return nil
}

func (w *breSetup) announceFile() string {
	name := "ANNOUNCE-PLAYERS.TXT"
	if w.forBoards {
		name = "ANNOUNCE-BOARDS.TXT"
	}
	return filepath.Join(w.home, name)
}

// exportAnnounce writes the draft for the SysOp to edit and post by hand.
// A second request is needed to replace a file that differs, because it may
// hold their edits.
func (w *breSetup) exportAnnounce() error {
	data := []byte(strings.Join(w.announce.draft(w.forBoards), "\n") + "\n")
	path := w.announceFile()
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil && !bytes.Equal(old, data) && w.replace != path {
		w.replace = path
		return errors.New("that file exists and differs, press X again to replace it")
	}
	w.replace = ""
	if err = atomicfile.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	w.notice = "Exported " + filepath.Base(path) + ". Nothing was posted."
	return nil
}

func (m Model) updateAnnounce(key string) {
	w := m.bre
	rows := len(w.announce.draft(w.forBoards))
	if key != "x" && key != "X" {
		w.replace = ""
	}
	w.notice = ""
	switch key {
	case "up":
		w.cursor = max(0, w.cursor-1)
	case "down":
		w.cursor = min(max(0, rows-11), w.cursor+1)
	case "t", "T":
		w.forBoards, w.cursor = !w.forBoards, 0
	case "c", "C":
		breCopy(strings.Join(w.announce.draft(w.forBoards), "\n") + "\n")
		w.notice = "Copy sent to your terminal. If nothing arrives, press X."
	case "i", "I":
		w.field("inviteTo", "")
	case "k", "K":
		w.step, w.cursor = "announceKit", 0
	case "x", "X":
		if err := w.exportAnnounce(); err != nil {
			w.problem = err.Error()
		}
	}
}
