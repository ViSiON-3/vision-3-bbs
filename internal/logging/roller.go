package logging

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/filelock"
)

// FileRoller applies the Logging settings to a log another program writes, such
// as binkd's. The files it leaves are named like the ones our own logs roll to.
//
// It moves the log out of the way and lets the other program start a new one,
// so it only suits a program that opens its log for each line, as binkd does;
// one that held the file open would carry on writing to the moved file.
type FileRoller struct {
	cfg config.LoggingConfig
	now func() time.Time
	day string // the day Roll last left the log for, "" before the first
}

// NewFileRoller returns a roller for cfg. cfg's directory is not used: Roll is
// told where the log is.
func NewFileRoller(cfg config.LoggingConfig) *FileRoller {
	cfg.Normalize()
	return &FileRoller{cfg: cfg, now: time.Now}
}

// Roll moves the log at path aside if it is due, and deletes what the settings
// no longer keep. Call it from time to time; a log can pass its size limit by
// whatever is written between calls. Anything but a plain file is left alone.
func (r *FileRoller) Roll(path string) error {
	switch r.cfg.Type {
	case config.LogTypeSize:
		return r.rollSize(path)
	case config.LogTypeDaily:
		return r.rollDaily(path)
	}
	return nil
}

// rollSize moves the log to path.1 once it is over the size limit.
func (r *FileRoller) rollSize(path string) error {
	limit := int64(r.cfg.MaxSizeKB) * 1024
	isDue := func() (bool, error) {
		fi, err := plainFile(path)
		return fi != nil && fi.Size() > limit, err
	}
	if due, err := isDue(); !due || err != nil {
		return err
	}
	// The BBS and v3mail poll can both be here. The second one looks again
	// once it has the lock, and finds the log already moved.
	lock, err := filelock.Acquire(path, filelock.DefaultTimeout)
	if err != nil {
		return fmt.Errorf("rolling %s: %w", path, err)
	}
	defer lock.Release()
	if due, err := isDue(); !due || err != nil {
		return err
	}
	if err := shiftBackups(path, r.cfg.MaxFiles); err != nil {
		return fmt.Errorf("rolling %s: %w", path, err)
	}
	return nil
}

// rollDaily moves a log from an earlier day to that day's dated file.
func (r *FileRoller) rollDaily(path string) error {
	ext := filepath.Ext(path)
	dir, stem := filepath.Dir(path), strings.TrimSuffix(filepath.Base(path), ext)
	now := r.now()
	pruneDated(dir, stem, ext, r.cfg.MaxFiles, now)

	fi, err := plainFile(path)
	if err != nil {
		return err
	}
	today := now.Format(dateLayout)
	if fi != nil {
		// The day it was last written. A log already written to since midnight
		// still holds the day before, which only an earlier call can know.
		day := fi.ModTime().In(now.Location()).Format(dateLayout)
		if day == today && r.day != "" {
			day = r.day
		}
		if day < today {
			if err := moveToDay(path, filepath.Join(dir, stem+"."+day+ext)); err != nil {
				return fmt.Errorf("rolling %s: %w", path, err)
			}
			pruneDated(dir, stem, ext, r.cfg.MaxFiles, now)
		}
	}
	r.day = today
	return nil
}

// moveToDay renames the log to its dated file. If that exists, another program
// has already moved the day's log and what is there now is newer, so it stays.
func moveToDay(path, dated string) error {
	lock, err := filelock.Acquire(path, filelock.DefaultTimeout)
	if err != nil {
		return err
	}
	defer lock.Release()
	if _, err := os.Lstat(dated); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(path, dated); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// plainFile stats path, returning nil if there is no plain file there.
func plainFile(path string) (os.FileInfo, error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, nil
	}
	return fi, nil
}
