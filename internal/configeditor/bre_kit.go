package configeditor

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
)

// kitFormat is the version of MANIFEST.JSON. Raise it when a field changes
// meaning, so a later reader can refuse a kit it does not understand.
const kitFormat = 1

// kitManifest identifies the league a setup kit is for. It carries no
// credential, address or path.
type kitManifest struct {
	Format    int    `json:"format"`
	Game      string `json:"game"`
	Transport string `json:"transport"`
	Network   string `json:"network"`
	League    int    `json:"league"`
	Season    int    `json:"season,omitempty"`
	Host      string `json:"host"`
}

type kitMember struct {
	name string
	rows []string
}

// kitName is one archive per league and season, in a DOS 8.3 name. Two
// digits are all the name has room for, so a later season has no kit name.
func (a breAnnouncement) kitName() (string, error) {
	switch {
	case a.season < 1:
		return fmt.Sprintf("BRE%03d.ZIP", a.league), nil
	case a.season > 99:
		return "", errors.New("kit names cover seasons 1 to 99 only")
	}
	return fmt.Sprintf("BRE%03d%02d.ZIP", a.league, a.season), nil
}

// kitMembers builds every file of the setup kit from the announcement
// allowlist alone. The game, the roster and anything private stay out.
func (a breAnnouncement) kitMembers() ([]kitMember, error) {
	// The kit does not point at its own download.
	a.kitFile, a.kitArea = "", ""
	transport, wire := "V3Net network "+a.network, "v3net"
	if a.ftn {
		transport, wire = "FTN network "+a.network+" with binkd", "ftn"
	}
	var diz []string
	for _, text := range []string{
		fmt.Sprintf("Barren Realms Elite InterBBS league %03d", a.league),
		"Setup kit for boards joining over " + transport + ".",
		"From " + a.bbs + ". Read README.TXT. The game is not included.",
	} {
		diz = append(diz, wrapWidth(text, "", 44)...)
	}
	// Ten rows is all a file listing shows.
	diz = diz[:min(len(diz), 10)]
	readme := a.draft(true)
	section := func(title string, texts ...string) {
		readme = append(readme, "", title, strings.Repeat("-", len(title)))
		for _, text := range texts {
			readme = append(readme, wrapAnnounce("- "+text, "  ")...)
		}
	}
	section("Before you start",
		"A ViSiON/3 board on a Unix host with the v3interbbs binary in the BBS root.",
		"DOSBox Staging, with dosbox on the PATH of the account that runs ./config.",
		"A fresh, unpacked Barren Realms Elite 0.988 distribution with its GAME directory. Obtain it yourself. It is not part of this kit.",
		"Your board number N from the coordinator.")
	section("Where things go",
		"doors/bre/drive/N/ holds the game. Only drive/ is mounted in DOS.",
		"doors/bre/board.json is written by the wizard. Do not copy one from another board.",
		"doors/bre/spool/ holds packets in transit.")
	section("Check the first exchange",
		"Restart the BBS after the wizard reports BRE ready.",
		"In League Setup press D and check doors/bre.",
		"Log in as a caller, open Doors and choose Barren Realms Elite. Create an empire and send a message under InterPlanetary Ops. Leave the game.",
		"Allow several minutes. Ask another SysOp to read it under Play Game and reply.")
	section("Not in this kit",
		"The game files, the league roster, passwords, keys and league secrets. Ask the coordinator for what your board needs and receive it privately.")
	manifest, err := json.MarshalIndent(kitManifest{Format: kitFormat, Game: "bre", Transport: wire, Network: a.network, League: a.league, Season: a.season, Host: a.bbs}, "", "  ")
	if err != nil {
		return nil, err
	}
	return []kitMember{{"FILE_ID.DIZ", diz}, {"README.TXT", readme}, {"MANIFEST.JSON", strings.Split(string(manifest), "\n")}}, nil
}

// kitPreview lists the archive name and every member in full, so the SysOp
// sees all that would be published.
func (a breAnnouncement) kitPreview() []string {
	name, err := a.kitName()
	if err != nil {
		return []string{err.Error()}
	}
	members, err := a.kitMembers()
	if err != nil {
		return []string{err.Error()}
	}
	rows := []string{name}
	for _, m := range members {
		rows = append(rows, "", "== "+m.name+" ==")
		for _, row := range m.rows {
			// The panel elides a wider row. Show all of it instead.
			for ; len(row) > announceWidth; row = row[announceWidth:] {
				rows = append(rows, row[:announceWidth])
			}
			rows = append(rows, row)
		}
	}
	return rows
}

func (a breAnnouncement) kitZIP() ([]byte, error) {
	members, err := a.kitMembers()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, m := range members {
		// A header without a time lists the member as dated 1980.
		f, e := z.CreateHeader(&zip.FileHeader{Name: m.name, Method: zip.Deflate, Modified: time.Now()})
		if e != nil {
			return nil, e
		}
		if _, e = f.Write([]byte(strings.Join(m.rows, "\r\n") + "\r\n")); e != nil {
			return nil, e
		}
	}
	if err = z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// updateKit exports the kit to the BRE home. An existing archive is never
// replaced on the first request: it may be the one already published.
func (m Model) updateKit(key string) {
	w := m.bre
	if key != "x" && key != "X" {
		w.replace = ""
	}
	w.notice = ""
	switch key {
	case "up":
		w.cursor = max(0, w.cursor-1)
	case "down":
		w.cursor = min(max(0, len(w.announce.kitPreview())-11), w.cursor+1)
	case "p", "P":
		if _, err := w.announce.kitName(); err != nil {
			w.problem = err.Error()
		} else if err = m.openKitAreas(); err != nil {
			w.problem = err.Error()
		} else if len(w.kitAreas()) == 0 {
			w.problem = "add a local file area, save it, then come back"
		} else {
			w.step = "kitArea"
		}
	case "x", "X":
		name, err := w.announce.kitName()
		if err != nil {
			w.problem = err.Error()
			return
		}
		path := filepath.Join(w.home, name)
		if _, err = os.Lstat(path); err == nil && w.replace != path {
			w.replace = path
			w.problem = "that kit exists, press X again to replace it"
			return
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			w.problem = err.Error()
			return
		}
		w.replace = ""
		data, err := w.announce.kitZIP()
		if err == nil {
			err = atomicfile.WriteFile(path, data, 0o644)
		}
		if err != nil {
			w.problem = err.Error()
			return
		}
		w.notice = "Exported " + filepath.Base(path) + ". Nothing was published."
	}
}
