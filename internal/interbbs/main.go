// Package interbbs hosts shared DOS sessions and exchanges league packets via V3Net or binkd.
package interbbs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/keystore"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/leaf"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

type config = protocol.BREConfig

// Run executes one operation in the installation directory. Invoke once per
// process because DOS sessions own the working directory and serial port.
func Run(mode string) int {
	if err := dispatch(mode); err != nil {
		switch mode {
		case "gw-play":
			record("gw-play.log", err.Error())
			fmt.Print("\r\nGlobal War unavailable. Please try again later.\r\n")
		case "fe-play":
			fmt.Print("\r\nFalcon's Eye unavailable. Try again later.\r\n")
		case "ox-play":
			fmt.Print("\r\nIron Ox unavailable. Check league initialization or try later.\r\n")
		case "sre-play":
			record("sre-play.log", time.Now().UTC().Format(time.RFC3339)+" "+err.Error())
			fmt.Print("\r\nSolar Realms Elite is unavailable. Please try again later.\r\n")
		case "pit-play":
			fmt.Print("\r\nThe Pit is unavailable. Please try again later.\r\n")
		case "lord-play":
			fmt.Print("\r\nLORD unavailable. Please try again later.\r\n")
		case "play":
			fmt.Print("\r\nBRE unavailable. The game may be busy. Please try again later.\r\n")
		default:
			slog.Error("door operation failed", "error", err)
		}
		return 1
	}
	return 0
}

func run(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return exchange(ctx, path)
}

func exchange(ctx context.Context, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var cfg config
	if err = json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	if cfg.GlobalWar {
		return errors.New("use globalwar sync")
	}
	if cfg.IronOx {
		return errors.New("use ironox sync")
	}
	return exchangeBoard(ctx, cfg)
}
func exchangeBoard(ctx context.Context, cfg config) error {
	var err error
	if cfg.InterLORD != nil {
		return errors.New("use lord-sync for Inter-LORD")
	}
	if f := cfg.FTN; f != nil {
		if cfg.Hub != "" || !filepath.IsAbs(cfg.Game) || !filepath.IsAbs(cfg.Spool) || !filepath.IsAbs(f.Inbound) || !filepath.IsAbs(f.Outbound) || cfg.Boards[f.Board] == "" || cfg.League < 1 || cfg.League > 999 {
			return errors.New("invalid BRE FTN configuration")
		}
		s := syncer{cfg: cfg, board: f.Board, dir: filepath.Join(cfg.Spool, fmt.Sprintf("ftn-%03d", cfg.League))}
		return s.sync(ctx)
	}
	if err = protocol.ValidateBREHub(cfg.Hub); err != nil {
		return err
	}
	if cfg.Game == "" || cfg.Spool == "" {
		return errors.New("game and spool directories required")
	}
	if _, err = os.Stat(cfg.Key); err != nil {
		return err
	}
	ks, _, err := keystore.Load(cfg.Key)
	if err != nil {
		return err
	}
	b := cfg.Board(ks.NodeID())
	if b == 0 {
		return errors.New("invalid BRE league or unlisted local key")
	}
	l := leaf.New(leaf.Config{Network: cfg.Network, Keystore: ks, HubURL: cfg.Hub, HubPubKeyB64: cfg.Pin})
	s := syncer{cfg, b, l, filepath.Join(cfg.Spool, fmt.Sprintf("%s-%03d-%d-%s", cfg.Network, cfg.League, cfg.Season, ks.NodeID()))}
	return s.sync(ctx)
}

type syncer struct {
	cfg    config
	board  int
	client *leaf.Leaf
	dir    string
}

func (s syncer) call(ctx context.Context, q protocol.BRERequest) (protocol.BREResponse, error) {
	q.League = s.cfg.League
	q.Season = s.cfg.Season
	if s.cfg.GlobalWar {
		return s.client.ExchangeGlobalWar(ctx, q)
	}
	if s.cfg.IronOx {
		return s.client.ExchangeIronOx(ctx, q)
	} else if s.cfg.FalconsEye {
		return s.client.ExchangeFalconsEye(ctx, q)
	}
	if s.cfg.InterLORD != nil {
		return s.client.ExchangeInterLORD(ctx, q)
	}
	return s.client.ExchangeBRE(ctx, q)
}

func (s syncer) sync(ctx context.Context) (err error) {
	if s.cfg.GlobalWar {
		return s.syncQueues(ctx, filepath.Join(s.cfg.Spool, "in"), filepath.Join(s.cfg.Spool, "out"))
	}
	if s.cfg.IronOx {
		return s.syncQueues(ctx, filepath.Join(s.cfg.Game, "INBOUND"), filepath.Join(s.cfg.Game, "OUTBOUND"))
	}
	flag := filepath.Join(s.cfg.Game, "INUSE.FLG")
	f, err := os.OpenFile(flag, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("cannot reserve idle BRE game: %w", err)
	}
	defer func() { err = errors.Join(err, os.Remove(flag)) }()
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	raw, err := os.ReadFile(filepath.Join(s.cfg.Game, "BBS.CFG"))
	if err != nil {
		return err
	}
	lines := strings.Split(string(raw), "\n")
	if len(lines) < 7 || !strings.EqualFold(strings.TrimSpace(lines[6]), "NONE") {
		return errors.New("BRE requires BBS.CFG mailer NONE")
	}
	league, err := strconv.Atoi(strings.TrimSpace(lines[5]))
	if err != nil || league != s.cfg.League {
		return errors.New("BBS.CFG league mismatch")
	}
	if s.cfg.FTN != nil {
		return s.exchangeFTN(ctx, strings.TrimSpace(lines[2]))
	}
	// Drain inbound first so full send queues on both boards can recover.
	if err = s.receive(ctx); err != nil {
		return err
	}
	// Retry the previous batch first. BRE may append to files left in OUTBOUND.
	if err = s.send(ctx, s.dir); err != nil {
		return err
	}
	if err = s.send(ctx, filepath.Join(s.cfg.Game, "OUTBOUND")); err != nil {
		return err
	}
	return nil
}

var errInboundBusy = errors.New("inbound filename in use")

func (s syncer) receive(ctx context.Context) error {
	for range 64 {
		reply, e := s.call(ctx, protocol.BRERequest{Action: "poll"})
		if e != nil {
			return e
		}
		if reply.Packet == nil {
			return nil
		}
		if e = s.deliver(reply); errors.Is(e, errInboundBusy) {
			// Leave the queue head unacknowledged until BRE consumes the earlier file.
			slog.Info("BRE delivery deferred until import", "file", reply.Packet.Name)
			return nil
		} else if e != nil {
			return e
		}
		ack, e := s.call(ctx, protocol.BRERequest{Action: "ack", Receipt: reply.ID})
		if e != nil {
			return e
		}
		if ack.ID != reply.ID {
			return errors.New("unexpected BRE receipt")
		}
	}
	return nil
}

func (s syncer) send(ctx context.Context, dir string) error {
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, file := range files {
		name := strings.ToUpper(file.Name())
		if !strings.HasPrefix(name, s.cfg.PacketPrefix()) {
			continue
		}
		info, e := file.Info()
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() || info.Size() > 47*1024 {
			return fmt.Errorf("invalid BRE file %q", name)
		}
		path := filepath.Join(dir, file.Name())
		data, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		p := protocol.BREPacket{Name: name, Data: data}
		from, _, e := p.Route(s.cfg.BRELeague)
		if e != nil || from != s.board {
			return fmt.Errorf("refusing outbound file %q", name)
		}
		queued := filepath.Join(s.dir, name)
		if dir != s.dir {
			if _, e = os.Lstat(queued); !errors.Is(e, os.ErrNotExist) {
				return fmt.Errorf("BRE spool collision: %s", name)
			}
			if e = os.Rename(path, queued); e != nil {
				return e
			}
		}
		reply, e := s.call(ctx, protocol.BRERequest{Action: "send", Packet: &p})
		if e != nil {
			return e
		}
		if reply.ID != p.ID() {
			return errors.New("unexpected BRE acceptance ID")
		}
		if e = os.Remove(queued); e != nil {
			return e
		}
		slog.Info("BRE queued at hub", "file", name, "bytes", len(data), "id", reply.ID)
	}
	return nil
}

func (s syncer) deliver(r protocol.BREResponse) error {
	p := r.Packet
	_, to, err := p.Route(s.cfg.BRELeague)
	if err != nil || to != s.board || r.ID != p.ID() {
		return errors.New("invalid inbound BRE packet")
	}
	done := filepath.Join(s.dir, "received-"+r.ID)
	if _, err = os.Stat(done); err == nil {
		// Retry a failed receipt-directory flush before acknowledging a duplicate.
		return atomicfile.SyncDir(s.dir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	target := filepath.Join(s.cfg.Game, "IN", p.Name)
	if s.cfg.GlobalWar {
		target = filepath.Join(s.cfg.Spool, "in", p.Name)
	}
	if s.cfg.IronOx {
		target = filepath.Join(s.cfg.Game, "INBOUND", p.Name)
	}
	if s.cfg.InterLORD != nil {
		target = filepath.Join(s.cfg.Game, "FD", "INBOUND", p.Name)
	}
	// A crash between publication and marking receipt is ambiguous if BRE
	// has run since. Leave the staged copy for operator review on restart.
	stage := filepath.Join(s.dir, "pending-"+r.ID)
	f, err := os.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("inspect pending delivery %s: %w", p.Name, err)
	}
	_, err = f.Write(p.Data)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	// Persist the recovery marker before BRE can consume the inbound link.
	if err = atomicfile.SyncDir(s.dir); err != nil {
		return err
	}
	// Link publishes the complete file without replacing an unconsumed packet.
	if err = os.Link(stage, target); err != nil {
		if cleanup := os.Remove(stage); cleanup != nil {
			return errors.Join(err, cleanup)
		}
		if errors.Is(err, os.ErrExist) {
			if info, e := os.Lstat(target); e == nil && info.Mode().IsRegular() {
				return errInboundBusy
			}
		}
		return err
	}
	if err = atomicfile.SyncDir(filepath.Dir(target)); err != nil {
		return err
	}
	if err = os.Rename(stage, done); err != nil {
		return err
	}
	if err = atomicfile.SyncDir(s.dir); err != nil {
		return err
	}
	slog.Info("game packet staged for import", "file", p.Name, "bytes", len(p.Data), "id", r.ID)
	return nil
}

func (s syncer) syncQueues(ctx context.Context, in, out string) error {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}

	if f := s.cfg.FTN; f != nil {
		if err := s.moveFTN(ctx, f.Inbound, in, true); err != nil {
			return err
		}
		if err := s.moveFTN(ctx, out, s.dir, false); err != nil {
			return err
		}
		return s.queueFTN(ctx)
	}
	if err := s.receive(ctx); err != nil {
		return err
	}
	if err := s.send(ctx, s.dir); err != nil {
		return err
	}
	return s.send(ctx, out)
}
