package interbbs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/jam"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

// The BSO basename is hexadecimal net/node. Other zones and points have
// separate directories. BRE already chose the next hop in its DOS filename.
func flowPath(dir string, local, dest *jam.FidoAddress) string {
	if local.Zone != dest.Zone {
		dir += fmt.Sprintf(".%03x", dest.Zone)
	}
	base := filepath.Join(dir, fmt.Sprintf("%04x%04x", dest.Net, dest.Node))
	if dest.Point != 0 {
		base = filepath.Join(base+".pnt", fmt.Sprintf("%08x", dest.Point))
	}
	return base + ".dlo"
}

func (s syncer) exchangeFTN(ctx context.Context, address string) error {
	c := s.cfg
	f := c.FTN
	rosterName := c.RosterName()
	raw, err := os.ReadFile(filepath.Join(c.Game, rosterName))
	if err != nil {
		return err
	}
	// Existing BBS.CFG files may use a zone-less coordinator address.
	if !strings.Contains(address, ":") {
		local, e := jam.ParseAddress(c.Boards[s.board])
		if e != nil {
			return e
		}
		address = fmt.Sprintf("%d:%s", local.Zone, address)
	}
	roster, err := breftn.Parse(raw, address)
	if err != nil {
		return err
	}
	if roster.Local != s.board || roster.Addresses[s.board] != c.Boards[s.board] {
		return errors.New("FTN board assignment changed")
	}
	for id, allowed := range f.Links {
		if allowed && (c.Boards[id] == "" || c.Boards[id] != roster.Addresses[id]) {
			return fmt.Errorf("check updated league address for board %d", id)
		}
	}
	if err = s.moveFTN(ctx, f.Inbound, filepath.Join(c.Game, "IN"), true); err != nil {
		return err
	}
	if err = s.moveFTN(ctx, filepath.Join(c.Game, "OUTBOUND"), s.dir, false); err != nil {
		return err
	}
	return s.queueFTN(ctx)
}

// binkd's postfix rename style appends .1, .2, ... on collision.
var binkdCollision = regexp.MustCompile(`^([0-9]{3}[BFX][0-9A-F]{4}\.[0-9A-F]{3}|[0-9]{3}G[0-9A-F]{4}\.[0-9A-F]{32})\.[1-9][0-9]*$`)

// Link before unlink prevents overwriting a reused DOS filename. Both
// directories must share a volume. A retry can finish an interrupted move.
func (s syncer) moveFTN(ctx context.Context, src, dst string, inbound bool) error {
	a, err := os.Stat(src)
	if err != nil {
		return err
	}
	b, err := os.Stat(dst)
	if err != nil {
		return err
	}
	if os.SameFile(a, b) {
		return fmt.Errorf("BRE source and destination must be separate directories: %s and %s", src, dst)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err = ctx.Err(); err != nil {
			return err
		}
		name := strings.ToUpper(entry.Name())
		if !strings.HasPrefix(name, s.cfg.PacketPrefix()) {
			continue
		}
		info, e := entry.Info()
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			continue
		}
		if inbound {
			if match := binkdCollision.FindStringSubmatch(name); match != nil {
				name = match[1]
			}
		}
		from, to, e := protocol.BREPacketRoute(name, s.cfg.BRELeague)
		if inbound {
			if e != nil || to != s.board || !s.cfg.FTN.Links[from] {
				continue
			}
		} else if e != nil || from != s.board || !s.cfg.FTN.Links[to] {
			return fmt.Errorf("check BRE route and binkd link for %s", name)
		}
		source, target := filepath.Join(src, entry.Name()), filepath.Join(dst, name)
		if s.cfg.IronOx {
			var invalid error
			if info.Size() > 4<<20 {
				invalid = errors.New("oversize Iron Ox archive")
			} else {
				raw, err := os.ReadFile(source)
				if err != nil {
					return err
				}
				invalid = protocol.CheckOx(raw)
			}
			if invalid != nil {
				if !inbound {
					return fmt.Errorf("%s: %w", name, invalid)
				}
				slog.Warn("Skipping rejected Iron Ox archive", "path", source, "error", invalid)
				continue
			}
		}
		if e = os.Link(source, target); e != nil {
			if !errors.Is(e, os.ErrExist) {
				return e
			}
			existing, statErr := os.Lstat(target)
			if statErr != nil {
				return statErr
			}
			if !os.SameFile(info, existing) {
				if existing.Mode().IsRegular() {
					// Leave the newer file in place. The current batch must still
					// publish the older attachment or let BRE import it.
					continue
				}
				return fmt.Errorf("occupied BRE path %s", target)
			}
		}
		if e = atomicfile.SyncDir(dst); e != nil {
			return e
		}
		if e = os.Remove(source); e != nil {
			return e
		}
		if e = atomicfile.SyncDir(src); e != nil {
			return e
		}
		slog.Info("BRE file staged", "name", name, "inbound", inbound)
	}
	return nil
}

func (s syncer) queueFTN(ctx context.Context) error {
	local, err := jam.ParseAddress(s.cfg.Boards[s.board])
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err = ctx.Err(); err != nil {
			return err
		}
		name := entry.Name()
		from, to, e := protocol.BREPacketRoute(name, s.cfg.BRELeague)
		if e != nil || from != s.board || !s.cfg.FTN.Links[to] || !entry.Type().IsRegular() {
			return fmt.Errorf("inspect FTN spool file %q", name)
		}
		peer, e := jam.ParseAddress(s.cfg.Boards[to])
		if e != nil {
			return e
		}
		flow := flowPath(s.cfg.FTN.Outbound, local, peer)
		if e = publishFlow(flow, filepath.Join(s.dir, name)); e != nil {
			return e
		}
	}
	return nil
}

// Publish one complete direct flow at a time. Never append to, rewrite or
// remove a mailer's active flow. binkd removes the ^ attachment on success.
func publishFlow(flow, packet string) error {
	if !filepath.IsAbs(packet) || strings.ContainsAny(packet, "\r\n") {
		return errors.New("invalid BSO attachment path")
	}
	dir := filepath.Dir(flow)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	for _, ext := range []string{".bsy", ".csy", ".dlo"} {
		if _, e := os.Lstat(strings.TrimSuffix(flow, ".dlo") + ext); e == nil {
			return nil
		} else if !os.IsNotExist(e) {
			return e
		}
	}
	if _, e := os.Lstat(packet); e != nil {
		if os.IsNotExist(e) {
			return nil
		}
		return e
	}
	tmp, err := os.CreateTemp(dir, ".bre-flow-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err = fmt.Fprintf(tmp, "^%s\n", packet); err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	if err = os.Link(tmp.Name(), flow); errors.Is(err, os.ErrExist) {
		return nil
	} else if err != nil {
		return err
	}
	return atomicfile.SyncDir(dir)
}
