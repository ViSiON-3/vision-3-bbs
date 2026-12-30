package interbbs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
)

// FE can discard different senders' packets generated in the same second.
// Schedule before taking the door lock. Spread larger rosters over minutes.
func falconSlot(ctx context.Context) (time.Time, error) {
	raw, err := os.ReadFile("board.json")
	if err != nil {
		return time.Time{}, err
	}
	var c config
	if err = json.Unmarshal(raw, &c); err != nil {
		return time.Time{}, err
	}
	n, err := strconv.Atoi(filepath.Base(c.Game))
	if err != nil || !c.FalconsEye || n < 1 || n > 255 || c.Boards[n] == "" {
		return time.Time{}, fmt.Errorf("invalid Falcon's Eye board")
	}
	now := time.Now()
	at := falconTime(now, n, c.Boards)
	if at.IsZero() {
		return time.Time{}, nil
	}
	select {
	case <-ctx.Done():
		return time.Time{}, ctx.Err()
	case <-time.After(time.Until(at)):
		return at, nil
	}
}

func falconTime(now time.Time, n int, boards map[int]string) time.Time {
	rank := 0
	for id := range boards {
		if id < n {
			rank++
		}
	}
	if now.Unix()/60%int64((len(boards)+7)/8) != int64(rank/8) {
		return time.Time{}
	}
	// A scheduler waiting for capacity may miss its slot. Shifting the
	// deadline by that delay could put two senders in the same second.
	at := now.Truncate(time.Minute).Add(time.Duration(4*(rank%8)+2) * time.Second)
	if now.After(at) {
		return time.Time{}
	}
	return at
}

// Archive before DOS consumes IN. Identical retries can proceed, but FE
// silently drops the second distinct file sharing the same 12-byte header.
func archiveFalcon(in, archive string) error {
	files, err := os.ReadDir(in)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return nil
	}
	if err = os.MkdirAll(archive, 0700); err != nil {
		return err
	}
	// Persist the archive directory itself before relying on its entries.
	if err = atomicfile.SyncDir(filepath.Dir(archive)); err != nil {
		return err
	}
	retry := false
	for _, f := range files {
		if !f.Type().IsRegular() {
			return fmt.Errorf("unexpected FE inbound entry %s", f.Name())
		}
		data, e := os.ReadFile(filepath.Join(in, f.Name()))
		if e != nil {
			return e
		}
		if len(data) < 12 {
			return fmt.Errorf("short FE packet %s", f.Name())
		}
		path := filepath.Join(archive, fmt.Sprintf("%x", data[:12]))
		old, e := os.ReadFile(path)
		if os.IsNotExist(e) {
			if e = atomicfile.WriteFileDurable(path, data, 0600); e != nil {
				return e
			}
			continue
		}
		if e != nil {
			return e
		}
		if !bytes.Equal(old, data) {
			return fmt.Errorf("FE header collision: preserve %s and %s, request a fresh export", path, f.Name())
		}
		retry = true
	}
	// A previous rename may have succeeded while its directory sync failed.
	if retry {
		return atomicfile.SyncDir(archive)
	}
	return nil
}

// Start the exporting DOS command on the board's own clock boundary,
// independent of time spent on exchange, recon and inbound processing.
func falconExporter(slot time.Time, run func(context.Context, string) error) func(context.Context, string) error {
	at := slot.Add(10 * time.Second)
	return func(ctx context.Context, mode string) error {
		if mode == "planetary" || mode == "outbound" {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Until(at)):
			}
			if time.Now().Unix() != at.Unix() {
				return fmt.Errorf("missed FE %s export slot at %s, retry next cycle", mode, at.Format(time.RFC3339))
			}
		}
		return run(ctx, mode)
	}
}
