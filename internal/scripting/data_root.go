package scripting

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
)

// doorDataDirName holds the data folders of doors that have their own. It is
// beside the shared "data" directory, not inside it, so the os.Root that
// confines v3.fs to one of them can't reach the other.
const doorDataDirName = "door-data"

// dataRoot returns the directory a script's v3.data store and v3.fs files are
// in: scripts/door-data/<folder> for a door with a data folder, otherwise
// scripts/data, shared by every script without one.
func dataRoot(cfg ScriptConfig) string {
	if cfg.DataFolder == "" {
		return resolveDataDir(cfg.WorkingDir)
	}
	return filepath.Join(doorDataDir(cfg.WorkingDir), cfg.DataFolder)
}

// doorDataDir returns the scripts/door-data directory for a working dir.
func doorDataDir(workingDir string) string {
	return filepath.Join(filepath.Dir(resolveDataDir(workingDir)), doorDataDirName)
}

// warnStoreLeftBehind logs where a script's old store is when its door has a
// data folder with no store in it but the shared folder has one. The BBS does
// not copy it: the shared store may belong to another script of that name.
func warnStoreLeftBehind(eng *Engine) {
	if eng.cfg.DataFolder == "" {
		return
	}
	shared := eng.cfg
	shared.DataFolder = ""
	store, old := dataFilePath(eng.cfg), dataFilePath(shared)
	if _, err := os.Lstat(store); !errors.Is(err, os.ErrNotExist) {
		return
	}
	if _, err := os.Lstat(old); err != nil {
		return
	}
	slog.Warn("script data folder has no store yet; to keep the script's old data, copy its shared store there",
		"script", eng.cfg.Script, "shared", old, "store", store)
}

// isOtherData reports whether path (with its symbolic links resolved) is data
// that isn't the script's own: scripts/door-data and each folder in it, which
// may be a link, and scripts/data for a script with its own folder.
// Directories are compared as files, so another spelling of a name is still
// caught on a file system that ignores case.
func isOtherData(cfg ScriptConfig, path string) bool {
	folders := doorDataDir(cfg.WorkingDir)
	var others []os.FileInfo
	add := func(dir string) {
		if info, err := os.Stat(dir); err == nil {
			others = append(others, info)
		}
	}
	add(resolveDataDir(cfg.WorkingDir))
	add(folders)
	entries, err := os.ReadDir(folders)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("script data folders can't be listed; refusing the file", "path", path, "error", err)
		return true
	}
	for _, entry := range entries {
		add(filepath.Join(folders, entry.Name()))
	}

	own, ownErr := os.Stat(dataRoot(cfg))
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if info, err := os.Stat(dir); err == nil {
			if ownErr == nil && os.SameFile(info, own) {
				return false
			}
			if slices.ContainsFunc(others, func(o os.FileInfo) bool { return os.SameFile(info, o) }) {
				return true
			}
		}
		if dir == filepath.Dir(dir) {
			return false
		}
	}
}
