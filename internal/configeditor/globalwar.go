package configeditor

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/jam"
)

func (m Model) warRoster(own string) error {
	w := m.bre
	local, e := jam.ParseAddress(own)
	if e != nil {
		return e
	}
	r := breftn.Roster{Name: "Global War", Addresses: map[int]string{}}
	seen := map[string]bool{}
	for i, v := range strings.Split(w.input.Value(), ",") {
		a, e := jam.ParseAddress(strings.TrimSpace(v))
		if e != nil || seen[a.String()] || i >= 255 {
			return errors.New("use unique FTN addresses in board order")
		}
		seen[a.String()] = true
		r.Addresses[i+1] = a.String()
		if a.String() == local.String() {
			r.Local = i + 1
		}
	}
	if r.Local == 0 {
		return errors.New("include this board in the league")
	}
	if e = m.configureMailer(r); e != nil {
		return e
	}
	for id := range r.Addresses {
		if id != r.Local && (r.Local == 1 || id == 1) && !w.config.FTN.Links[id] {
			return fmt.Errorf("missing authenticated link to board %d", id)
		}
	}
	w.rosterPath = w.input.Value()
	w.field("directory", w.realmHome())
	return nil
}

func (w *breSetup) previewGW() error {
	base := brePath(w.root, strings.TrimSpace(w.input.Value()))
	secret, e := os.ReadFile(filepath.Join(base, "league.secret"))
	if e != nil {
		return e
	}
	if len(bytes.TrimSpace(secret)) < 32 {
		return errors.New("use a shared random secret of at least 32 characters")
	}
	c := w.config
	c.WarEngine = w.engine
	c.Game = filepath.Join(base, "game")
	c.Spool = filepath.Join(base, "spool")
	id := w.board()
	var routes []byte
	for i := 2; i <= len(c.Boards); i++ {
		if c.Boards[i] == "" {
			return errors.New("number boards consecutively")
		}
		if id == 1 {
			routes = fmt.Appendf(routes, "1:100/%d;BOARD%d\r\n", i, i)
		}
	}
	var files []breFile
	add := func(n string, b []byte) {
		if w.engine == "dosemu2" {
			n = strings.ToLower(n)
		}
		files = append(files, breFile{filepath.Join(c.Game, n), b})
	}
	for _, n := range strings.Fields("WAR.CFG WAR.EXE GWIBBS.EXE PKZIP.EXE PKUNZIP.EXE WAR.IMG AFRICA.ANS ASIA.ANS AUSTRALI.ANS BEGIN.ANS EUROPE.ANS GLOBE.ANS NAMERICA.ANS SAMERICA.ANS WONGAME.ANS") {
		b, e := os.ReadFile(filepath.Join(base, "source", n))
		if e != nil {
			return e
		}
		if n == "WAR.CFG" {
			lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
			if len(lines) < 63 {
				return errors.New("expected Global War 3 WAR.CFG")
			}
			lines[2], lines[5], lines[8], lines[59], lines[60], lines[61], lines[62] = "255", "0", "U", "A", "3", fmt.Sprintf("Board %d", id), "Y"
			b = []byte(strings.Join(lines[:63], "\r\n") + "\r\n")
		}
		add(n, b)
	}
	h := sha256.Sum256(bytes.TrimSpace(secret))
	add("IBBS.CFG", fmt.Appendf(nil, "1:100/1\r\nTOHUB\r\nC:\\INBOUND\r\n%X\r\nIBBS.LOG\r\n1:100/%d\r\n", h[:4], id))
	add("ROUTE.CFG", routes)
	add("IBBSMOVE.BAT", []byte("@echo off\r\ncopy %1 C:\\SPOOL >nul\r\nif errorlevel 1 goto done\r\ndel %1\r\nOK.COM\r\n:done\r\n"))
	add("OK.COM", []byte{0xb8, 0, 0x4c, 0xcd, 0x21})
	b, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	w.files = append(files, breFile{filepath.Join(base, "board.json"), b})
	w.step = "review"
	return nil
}

func (w *breSetup) warEngineName() string {
	if w.engine == "dosemu2" {
		return "DOSEMU2"
	}
	return "DOSBox-X"
}
