package interbbs

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
	"github.com/ViSiON-3/vision-3-bbs/internal/jam"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

var lordSuffix = regexp.MustCompile(`\.[1-9][0-9]*$`)

func (s syncer) lordSync(ctx context.Context) error {
	if s.cfg.FTN == nil {
		if err := s.receive(ctx); err != nil {
			return err
		}
	} else if err := s.lordInbound(); err != nil {
		return err
	}
	return s.lordSend(ctx)
}

func (s syncer) lordPacket(path, name string) (protocol.BREPacket, int, int, error) {
	p := protocol.BREPacket{Name: name}
	info, e := os.Lstat(path)
	if e != nil {
		return p, 0, 0, e
	}
	if !info.Mode().IsRegular() || info.Size() > 4<<20 {
		return p, 0, 0, fmt.Errorf("invalid Inter-LORD attachment %q", path)
	}
	p.Data, e = os.ReadFile(path)
	if e != nil {
		return p, 0, 0, e
	}
	var from, to int
	if s.cfg.FTN != nil {
		from, to, e = s.cfg.InterLORD.Route(p)
	} else {
		from, to, e = p.Route(s.cfg.BRELeague)
	}
	return p, from, to, e
}

func (s syncer) lordInbound() error {
	src := s.cfg.FTN.Inbound
	dst := filepath.Join(s.cfg.Game, "FD", "INBOUND")
	a, e := os.Stat(src)
	if e != nil {
		return e
	}
	b, e := os.Stat(dst)
	if e != nil {
		return e
	}
	if os.SameFile(a, b) {
		return errors.New("use separate mailer and LORD inbound directories")
	}
	entries, e := os.ReadDir(src)
	if e != nil {
		return e
	}
	for _, entry := range entries {
		name := lordSuffix.ReplaceAllString(strings.ToUpper(entry.Name()), "")
		if s.cfg.InterLORD.Destination(name) != s.board {
			continue
		}
		path := filepath.Join(src, entry.Name())
		_, from, _, err := s.lordPacket(path, name)
		if err != nil {
			return err
		}
		if !s.cfg.FTN.Links[from] {
			return errors.New("unknown Inter-LORD sender")
		}
		target := filepath.Join(dst, name)
		if err = os.Link(path, target); errors.Is(err, os.ErrExist) {
			existing, statErr := os.Lstat(target)
			if statErr != nil {
				return statErr
			}
			original, statErr := os.Lstat(path)
			if statErr != nil {
				return statErr
			}
			if !os.SameFile(original, existing) {
				continue
			}
		} else if err != nil {
			return err
		}
		if err = atomicfile.SyncDir(dst); err != nil {
			return err
		}
		if err = os.Remove(path); err != nil {
			return err
		}
		if err = atomicfile.SyncDir(src); err != nil {
			return err
		}
		slog.Info("Inter-LORD staged", "file", name, "from", from)
	}
	return nil
}

// Only consume a file attach in the private DOS netmail directory.
// Never resolve a path supplied by netmail against the host filesystem.
func (s syncer) lordAttach(raw []byte) (string, int, error) {
	if len(raw) < 190 {
		return "", 0, errors.New("short netmail")
	}
	word := func(i int) int { return int(binary.LittleEndian.Uint16(raw[i:])) }
	subject, _, _ := strings.Cut(string(raw[72:144]), "\x00")
	name, ok := strings.CutPrefix(strings.ToUpper(subject), `C:\LORD\IL\OUTBOUND\`)
	if !ok || word(186)&16 == 0 {
		return "", 0, nil
	}
	to := s.cfg.InterLORD.Destination(name)
	if to == 0 {
		return "", 0, errors.New("unexpected Inter-LORD attachment")
	}
	for _, v := range []struct{ id, zone, net, node, point int }{{to, 176, 174, 166, 180}, {s.board, 178, 172, 168, 182}} {
		a, e := jam.ParseAddress(s.cfg.InterLORD.Addresses[v.id])
		if e != nil || a.Zone != word(v.zone) || a.Net != word(v.net) || a.Node != word(v.node) || a.Point != word(v.point) {
			return "", 0, errors.New("Inter-LORD netmail route mismatch")
		}
	}
	return name, to, nil
}

var errLordQueued = errors.New("Inter-LORD packet still queued")

func (s syncer) lordSend(ctx context.Context) error {
	// Retire interrupted netmail moves before publishing any attachment.
	// A successful send removes the spool file needed to recognize a retry.
	var busy error
	netmail := filepath.Join(s.cfg.Game, "FD", "NETMAIL")
	entries, e := os.ReadDir(netmail)
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(entry.Name()), ".MSG") {
			continue
		}
		msg := filepath.Join(netmail, entry.Name())
		raw, err := os.ReadFile(msg)
		if err != nil {
			return err
		}
		name, to, err := s.lordAttach(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", msg, err)
		}
		if name == "" {
			continue
		}
		path := filepath.Join(s.cfg.Game, "LORD", "IL", "OUTBOUND", name)
		queued := filepath.Join(s.dir, name)
		if _, err = os.Lstat(queued); os.IsNotExist(err) {
			_, from, _, err := s.lordPacket(path, name)
			if err != nil {
				return err
			}
			if from != s.board || s.cfg.FTN != nil && !s.cfg.FTN.Links[to] {
				return errors.New("unapproved Inter-LORD route")
			}
			if err = os.Rename(path, queued); err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else if _, err = os.Lstat(path); err == nil {
			// Flush the older file, leaving the new file and its netmail intact.
			busy = fmt.Errorf("%w: %s", errLordQueued, name)
			continue
		} else if !os.IsNotExist(err) {
			return err
		} else {
			_, from, _, err := s.lordPacket(queued, name)
			if err != nil {
				return err
			}
			if from != s.board {
				return errors.New("unexpected spool sender")
			}
		}
		if err = atomicfile.SyncDir(s.dir); err != nil {
			return err
		}
		if err = os.Remove(msg); err != nil {
			return err
		}
		if err = atomicfile.SyncDir(netmail); err != nil {
			return err
		}
	}
	if err := s.flushLord(ctx); err != nil {
		return err
	}
	return busy
}

func (s syncer) flushLord(ctx context.Context) error {
	entries, e := os.ReadDir(s.dir)
	if e != nil {
		return e
	}
	for _, entry := range entries {
		name := entry.Name()
		if s.cfg.InterLORD.Destination(name) == 0 {
			continue
		}
		path := filepath.Join(s.dir, name)
		p, from, to, err := s.lordPacket(path, name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if from != s.board {
			return errors.New("unexpected spool sender")
		}
		if f := s.cfg.FTN; f != nil {
			if !f.Links[to] {
				return errors.New("unapproved binkd destination")
			}
			local, _ := jam.ParseAddress(s.cfg.InterLORD.Addresses[from])
			peer, _ := jam.ParseAddress(s.cfg.InterLORD.Addresses[to])
			if err = publishFlow(flowPath(f.Outbound, local, peer), path); err != nil {
				return err
			}
			continue
		}
		reply, err := s.call(ctx, protocol.BRERequest{Action: "send", Packet: &p})
		if err != nil {
			return err
		}
		if reply.ID != p.ID() {
			return errors.New("invalid Inter-LORD receipt")
		}
		if err = os.Remove(path); err != nil {
			return err
		}
		slog.Info("Inter-LORD accepted", "file", name, "id", reply.ID)
	}
	return nil
}
