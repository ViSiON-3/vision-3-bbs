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
	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

type breFile struct {
	path string
	data []byte
}

func brePath(root, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(root, path)
}

func breJSON(path string, v any) (breFile, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	return breFile{path, append(data, '\n')}, err
}

// The private league uses a shared virtual address book and direct delivery.
// The sysop mounts drive as C: so no host path ever enters a DOS control file.
func breJoinFiles(base string, c protocol.BREConfig, node, sysop string, r breftn.Roster) ([]breFile, error) {
	board := c.Board(node)
	if c.FTN != nil {
		board = r.Local
	}
	if board == 0 || len(c.Boards) < 2 {
		return nil, errors.New("no valid board assignment")
	}
	var roster strings.Builder
	if c.FTN != nil {
		roster.Write(r.Data)
	} else {
		for i := 1; i <= len(c.Boards); i++ {
			if c.Boards[i] == "" {
				return nil, errors.New("this wizard requires consecutive boards starting at 1")
			}
			fmt.Fprintf(&roster, "%d\r\nBoard%d\r\n1:1/%d\r\nV3Net\r\n--\r\n---\r\n\r\n", i, i, i)
		}
	}
	c.Game = filepath.Join(base, "drive", fmt.Sprint(board))
	c.Spool = filepath.Join(base, "spool")
	if c.FTN != nil {
		in := filepath.Join(c.Game, "IN")
		secure, _ := os.Stat(c.FTN.Inbound)
		gameIn, _ := os.Stat(in)
		if filepath.Clean(c.FTN.Inbound) == in || (secure != nil && gameIn != nil && os.SameFile(secure, gameIn)) {
			return nil, errors.New("keep secure binkd inbound separate from game IN")
		}
	}
	for _, file := range []string{c.DOSName() + ".EXE", c.DOSName() + ".OVR"} {
		info, e := os.Lstat(filepath.Join(c.Game, file))
		if e != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("install %s in %s", file, c.Game)
		}
	}
	for _, file := range []string{"INUSE.FLG", "ROUTE.CFG"} {
		if c.FTN != nil && file == "ROUTE.CFG" {
			continue
		}
		if _, e := os.Lstat(filepath.Join(c.Game, file)); !errors.Is(e, os.ErrNotExist) {
			return nil, fmt.Errorf("check %s before configuring direct delivery", file)
		}
	}
	sysop = strings.TrimSpace(sysop)
	if sysop == "" || len(sysop) > 35 || breLine(sysop) != sysop {
		sysop = "SysOp"
	}
	cfg := fmt.Sprintf("%s\r\nBoard%d\r\n1:1/%d\r\nC:\\%d\\IN\r\nC:\\%d\\NET\r\n%d\r\nNONE\r\n", sysop, board, board, board, board, c.League)
	if c.FTN != nil {
		cfg = fmt.Sprintf("%s\r\n%s\r\n%s\r\nC:\\%d\\IN\r\nC:\\%d\\NET\r\n%d\r\nNONE\r\n", sysop, r.Name, r.Addresses[board], board, board, c.League)
	}
	local, err := breJSON(filepath.Join(base, "board.json"), c)
	if err != nil {
		return nil, err
	}
	return []breFile{
		{filepath.Join(c.Game, "BBS.CFG"), []byte(cfg)},
		{filepath.Join(c.Game, c.RosterName()), []byte(roster.String())},
		local,
	}, nil
}

// Check every target before creating anything. Publication via Link never
// replaces a file created by another process after the preview.
func breMissing(files []breFile) ([]breFile, error) {
	var missing []breFile
	for _, file := range files {
		info, e := os.Lstat(file.path)
		if errors.Is(e, os.ErrNotExist) {
			missing = append(missing, file)
			continue
		}
		if e != nil {
			return nil, e
		}
		if info.Mode().IsRegular() && info.Size() == int64(len(file.data)) {
			old, e := os.ReadFile(file.path)
			if e == nil && bytes.Equal(old, file.data) {
				continue
			}
		}
		return nil, fmt.Errorf("existing file differs: %s", file.path)
	}
	return missing, nil
}

func publishBRE(file breFile) error {
	return publishBRESynced(file, atomicfile.SyncDir)
}

func publishBRESynced(file breFile, syncDir func(string) error) error {
	f, err := os.CreateTemp(filepath.Dir(file.path), ".bre-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(file.data)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = os.Link(f.Name(), file.path); err != nil {
		return err
	}
	if err = syncDir(filepath.Dir(file.path)); err != nil {
		return errors.Join(err, os.Remove(file.path))
	}
	return nil
}

func saveBRE(files []breFile) (err error) {
	pending, err := breMissing(files)
	if err != nil {
		return err
	}
	if len(files) == 3 && filepath.Base(files[2].path) != "ironox.json" {
		game := filepath.Dir(files[0].path)
		flag := filepath.Join(game, "INUSE.FLG")
		lock, e := os.OpenFile(flag, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return fmt.Errorf("cannot reserve idle game: %w", e)
		}
		defer func() { err = errors.Join(err, os.Remove(flag)) }()
		if e = lock.Close(); e != nil {
			return e
		}
		var local protocol.BREConfig
		if e = json.Unmarshal(files[2].data, &local); e != nil {
			return e
		}
		if _, e = os.Lstat(filepath.Join(game, "ROUTE.CFG")); local.FTN == nil && !os.IsNotExist(e) {
			return errors.New("check ROUTE.CFG before configuring direct delivery")
		}
		for _, name := range []string{"IN", "NET", "OUTBOUND"} {
			path := filepath.Join(game, name)
			if err = os.MkdirAll(path, 0700); err != nil {
				return err
			}
			if info, e := os.Lstat(path); e != nil || !info.IsDir() {
				return fmt.Errorf("expected directory: %s", path)
			}
		}
	}
	for _, file := range pending {
		if err = publishBRE(file); err != nil {
			return err
		}
	}
	return nil
}
