package configeditor

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
	"github.com/ViSiON-3/vision-3-bbs/internal/leagueinvite"
	"github.com/muesli/termenv"
)

// announceWidth fits the wizard panel, so the preview shows the exact text,
// and stays inside the 79 columns echomail and BBS messages allow.
const announceWidth = leagueinvite.Width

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
func announceText(s string) string { return leagueinvite.Text(s) }

func wrapAnnounce(text, indent string) []string {
	return wrapWidth(text, indent, announceWidth)
}

func wrapWidth(text, indent string, width int) []string {
	return leagueinvite.Wrap(text, indent, width)
}

// shared is the announcement as the package that writes the drafts takes it.
func (a breAnnouncement) shared() leagueinvite.Announcement {
	return leagueinvite.Announcement{BBS: a.bbs, Network: a.network, Contact: a.contact, Note: a.note, KitFile: a.kitFile, KitArea: a.kitArea,
		Board: a.board, League: a.league, Season: a.season, Boards: a.boards, FTN: a.ftn}
}

// draft returns the announcement for players on this BBS, or for SysOps of
// other boards when boards is set.
func (a breAnnouncement) draft(boards bool) []string { return a.shared().Draft(boards) }

// loadAnnounce reads the installed league in the directory the SysOp named.
func (m Model) loadAnnounce() error {
	w := m.bre
	if w.gw || w.fe || w.ox || w.lord {
		return errors.New("announcements cover BRE only, press B first")
	}
	dir := brePath(w.root, strings.TrimSpace(w.input.Value()))
	l, err := leagueinvite.Load(dir, m.configs.Server.BoardName)
	if err != nil {
		return err
	}
	a := breAnnouncement{bbs: l.BBS, network: l.Network, league: l.League, season: l.Season, board: l.Board, boards: l.Boards, ftn: l.FTN}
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
