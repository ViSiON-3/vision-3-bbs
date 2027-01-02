package interbbs

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

// Operation maps a game and action to a dispatch mode. Arbitrary filenames
// are accepted only by the compatibility command.
func Operation(game, action string) (string, bool) {
	modes := map[string]map[string]string{
		"globalwar": {"play": "gw-play", "cycle": "gw-cycle", "sync": "gw-sync", "status": "gw-status"},
		"ironox":    {"play": "ox-play", "cycle": "ox-cycle", "sync": "ox-sync", "status": "ox-status"},
		"fe":        {"play": "fe-play", "cycle": "fe-cycle", "sync": "fe-sync", "initialize": "fe-initialize", "status": "fe-status"},
		"sre":       {"host": "sre-host", "play": "sre-play"},
		"pit":       {"host": "pit-host", "play": "pit-play"},
		"bre":       {"play": "play", "cycle": "cycle", "sync": "bre-sync", "initialize": "initialize", "status": "bre-status"},
		"interlord": {"play": "lord-play", "cycle": "lord-cycle", "sync": "lord-sync", "status": "lord-status"},
	}
	mode, ok := modes[game][action]
	return mode, ok
}

func reserve(path string) (func(), error) {
	if err := os.Mkdir(path, 0700); err != nil {
		return nil, err
	}
	return func() {
		if err := os.Remove(path); err != nil {
			slog.Warn("release game lock", "error", err)
		}
	}, nil
}

// Record diagnostics outside the DOS mount. A write failure must never cause
// an already successful import to be replayed.
func record(path, value string) {
	if err := atomicfile.WriteFile(path, []byte(value), 0600); err != nil {
		slog.Warn("write league status", "error", err)
	}
}
func recordCycle(prefix string, err error) {
	result := "ok"
	if err != nil {
		result = err.Error()
	}
	record(prefix+"-cycle.log", time.Now().UTC().Format(time.RFC3339)+" "+result)
}
func recordImport(prefix string) { record(prefix+"-import.log", time.Now().UTC().Format(time.RFC3339)) }

// Status reads local game and transport diagnostics without starting DOS,
// taking a lock, contacting peers or modifying receipt state.
func Status(base, gameName string) ([]string, error) {
	if gameName == "globalwar" {
		return gwStatus(base)
	}
	prefix := "bre"
	if gameName == "interlord" {
		prefix = "lord"
	} else if gameName == "ironox" {
		prefix = "ironox"
	} else if gameName == "fe" {
		prefix = "fe"
	} else if gameName != "bre" {
		return nil, errors.New("unknown game")
	}
	file, lock, day := "board.json", "cycle.lock", "last-day"
	if prefix == "ironox" {
		file, lock, day = "ironox.json", "ironox.lock", "ironox-day"
	}
	if prefix == "lord" {
		file, lock, day = "lord.json", "lord.lock", "drive/LORD/IL/MAINDATE.DAT"
	}
	raw, err := os.ReadFile(filepath.Join(base, file))
	if err != nil {
		return nil, err
	}
	var c config
	if err = json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	if c.FalconsEye != (prefix == "fe") {
		return nil, errors.New("wrong game configuration")
	}
	transport := "V3Net"
	if c.FTN != nil {
		transport = "FTN/binkd"
	}
	inbox, outbox, spool := filepath.Join(c.Game, "IN"), filepath.Join(c.Game, "OUTBOUND"), c.Spool
	if prefix == "lord" {
		if c.InterLORD == nil {
			return nil, errors.New("missing Inter-LORD roster")
		}
		inbox, outbox, spool = filepath.Join(base, "drive/FD/INBOUND"), filepath.Join(base, "drive/FD/NETMAIL"), filepath.Join(base, "lord-spool")
	} else if !filepath.IsAbs(c.Game) || !filepath.IsAbs(spool) || c.InterLORD != nil {
		return nil, errors.New("invalid BRE paths")
	}
	if prefix == "ironox" {
		inbox = filepath.Join(c.Game, "INBOUND")
	}
	_, err = os.Stat(filepath.Join(base, lock))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	season := ""
	if c.Season > 0 {
		season = fmt.Sprintf(" season %d", c.Season)
	}
	lines := []string{fmt.Sprintf("%s league %d%s via %s, locked=%t", gameName, c.League, season, transport, err == nil)}
	for _, item := range []struct{ label, path string }{{"Maintenance", day}, {"Last inbound pass", prefix + "-import.log"}, {"Last cycle", prefix + "-cycle.log"}} {
		data, e := os.ReadFile(filepath.Join(base, item.path))
		if os.IsNotExist(e) {
			data = []byte("unknown")
		} else if e != nil {
			return nil, e
		}
		lines = append(lines, fmt.Sprintf("%s %q", item.label, strings.TrimSpace(string(data))))
	}
	var pending []string
	// The mailer directory is shared. Match only direct arrivals for this
	// installation, without opening archives that binkd may still be writing.
	if f := c.FTN; f != nil {
		if !filepath.IsAbs(f.Inbound) || f.Board < 1 {
			return nil, errors.New("invalid FTN inbound configuration")
		}
		entries, e := os.ReadDir(f.Inbound)
		if e != nil {
			return nil, e
		}
		for _, entry := range entries {
			if entry.Type().IsRegular() && matchesInbound(c, entry.Name()) {
				pending = append(pending, fmt.Sprintf("Pending %q", filepath.Join(f.Inbound, entry.Name())))
			}
		}
	}
	if c.IronOx {
		exports, e := filepath.Glob(oxFile(c, "OUTD8A.*"))
		if e != nil {
			return nil, e
		}
		for _, path := range exports {
			pending = append(pending, fmt.Sprintf("Queued action %q", path))
		}
	}
	dirs := []string{inbox, outbox, spool}
	if prefix == "lord" {
		dirs = append(dirs, filepath.Join(base, "drive/LORD/IL/OUT"), filepath.Join(base, "drive/LORD/IL/OUTBOUND"))
	}
	for _, dir := range dirs {
		err = filepath.WalkDir(dir, func(path string, d os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			name := strings.ToUpper(d.Name())
			if prefix != "lord" && !strings.HasPrefix(name, c.PacketPrefix()) && !strings.HasPrefix(name, "PENDING-") {
				return nil
			}
			if d.Type().IsRegular() && !strings.HasPrefix(name, "RECEIVED-") {
				pending = append(pending, fmt.Sprintf("Pending %q", path))
			}
			return nil
		})
		if err != nil && (dir == inbox || dir == outbox || !os.IsNotExist(err)) {
			return nil, err
		}
	}
	lines = append(lines, fmt.Sprintf("Pending files across this installation: %d", len(pending)))
	return append(lines, pending...), nil
}

func matchesInbound(c config, name string) bool {
	name = strings.ToUpper(name)
	if l := c.InterLORD; l != nil {
		return l.Destination(lordSuffix.ReplaceAllString(name, "")) == c.FTN.Board
	}
	if match := binkdCollision.FindStringSubmatch(name); match != nil {
		name = match[1]
	}
	from, to, err := protocol.BREPacketRoute(name, c.BRELeague)
	return err == nil && to == c.FTN.Board && c.FTN.Links[from]
}
