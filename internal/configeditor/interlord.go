package configeditor

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/interbbs"
	"github.com/ViSiON-3/vision-3-bbs/internal/jam"
)

// Use the installed DOS roster as the authority for addresses. V3Net binds
// those same board numbers to subscriber identities.
func (m Model) previewLORD() error {
	w := m.bre
	dir := strings.TrimSpace(w.input.Value())
	if dir == "" {
		return errors.New("enter the LORD directory")
	}
	base := brePath(w.root, dir)
	l, id, err := interbbs.InspectLORD(base)
	if err != nil {
		return err
	}
	if len(w.domains) > 0 {
		own, err := jam.ParseAddress(m.configs.FTN.Networks[w.domains[w.cursor]].OwnAddress)
		if err != nil || own.String() != l.Addresses[id] {
			return errors.New("FTN address differs from ThisBBSAddress")
		}
		if err = m.configureMailer(breftn.Roster{Local: id, Addresses: l.Addresses, Name: l.Tag}); err != nil {
			return err
		}
		f := w.config.FTN
		secure, err := os.Stat(f.Inbound)
		if err != nil {
			return err
		}
		inbox, err := os.Stat(filepath.Join(base, "drive", "FD", "INBOUND"))
		if err != nil {
			return err
		}
		if os.SameFile(secure, inbox) {
			return errors.New("use a separate secure inbound")
		}
		for peer := range l.Addresses {
			if id != peer && (id == l.HubBoard || peer == l.HubBoard) && !f.Links[peer] {
				return fmt.Errorf("missing authenticated binkd link to board %d", peer)
			}
		}
	} else {
		if w.board() != id || len(l.Addresses) != len(w.config.Boards) {
			return errors.New("check local board number and roster size")
		}
		for n := range l.Addresses {
			if w.config.Boards[n] == "" {
				return fmt.Errorf("missing subscriber for board %d", n)
			}
		}
		if w.hubFile == "" {
			expected := w.config.InterLORD
			if expected == nil || l.Tag != expected.Tag || l.HubBoard != expected.HubBoard || !maps.Equal(l.Addresses, expected.Addresses) {
				return errors.New("DOS roster differs from signed league")
			}
		}
	}
	w.config.InterLORD = l
	f, err := breJSON(filepath.Join(base, "lord.json"), w.config)
	if w.hubFile != "" {
		f, err = breJSON(w.hubFile, w.config.BRELeague)
	}
	if err != nil {
		return err
	}
	w.files = []breFile{f}
	if _, err = breMissing(w.files); err != nil {
		return err
	}
	w.step = "review"
	return nil
}
