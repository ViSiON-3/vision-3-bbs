package scripting

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// folderEngine runs scripts in root/scripts with the given data folder, all
// of them called test.js, so without folders they would share one store.
func folderEngine(t *testing.T, root, folder string) *scriptHarness {
	t.Helper()
	return newHarness(t, harnessOpts{root: root, dataFolder: folder})
}

// TestDataFoldersKeepScriptsApart: two scripts with the same file name and
// different data folders have their own store and files, and neither touches
// the shared folder.
func TestDataFoldersKeepScriptsApart(t *testing.T) {
	root := t.TempDir()
	const save = `v3.data.set("who", v3.args[0]); v3.fs.write("notes/log.txt", v3.args[0])`
	for _, name := range []string{"one", "two"} {
		h := newHarness(t, harnessOpts{root: root, dataFolder: name, args: []string{name}})
		h.mustRun(save)
	}
	for _, name := range []string{"one", "two"} {
		dir := filepath.Join(root, "scripts", "door-data", name)
		if got, err := os.ReadFile(filepath.Join(dir, "notes", "log.txt")); err != nil || string(got) != name {
			t.Errorf("%s: log.txt = %q, %v", name, got, err)
		}
		if got, err := os.ReadFile(filepath.Join(dir, "test.json")); err != nil || !strings.Contains(string(got), `"who": "`+name+`"`) {
			t.Errorf("%s: store = %q, %v", name, got, err)
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, "scripts", "data"))
	if err != nil || len(entries) != 0 {
		t.Errorf("shared folder = %v, %v; want it empty", entries, err)
	}
}

// TestDataFolderOutOfReach: neither another folder's script nor one in the
// shared folder can reach into a data folder, by path or through v3.ansi.
func TestDataFolderOutOfReach(t *testing.T) {
	root := t.TempDir()
	folderEngine(t, root, "private").mustRun(`v3.fs.write("secret.txt", "hush")`)
	for _, folder := range []string{"", "other"} {
		h := folderEngine(t, root, folder)
		h.mustRun(`
			["../private/secret.txt", "../door-data/private/secret.txt", "door-data/private/secret.txt"].forEach(function (p) {
				if (v3.fs.exists(p)) { throw new Error("exists: " + p); }
				if (v3.fs.delete(p)) { throw new Error("deleted: " + p); }
				var got = null;
				try { got = v3.fs.read(p); } catch (e) {}
				if (got !== null) { throw new Error("read: " + p); }
			});
			try { v3.ansi.display("door-data/private/secret.txt"); } catch (e) {}
		`)
		if strings.Contains(h.output(), "hush") {
			t.Errorf("folder %q: v3.ansi showed another door's file", folder)
		}
	}
	h := folderEngine(t, root, "private")
	h.mustRun(`v3.ansi.display("door-data/private/secret.txt")`)
	if !strings.Contains(h.output(), "hush") {
		t.Error("v3.ansi refused the door's own file")
	}
}

// TestDataFolderSharedByName: doors given the same folder share it.
func TestDataFolderSharedByName(t *testing.T) {
	root := t.TempDir()
	folderEngine(t, root, "game").mustRun(`v3.data.set("best", 9)`)
	folderEngine(t, root, "game").mustRun(`if (v3.data.get("best") !== 9) { throw new Error("not shared"); }`)
}

// TestDataFolderFromSubdir: a script in scripts/examples has its folder next
// to scripts/data, as its shared store is.
func TestDataFolderFromSubdir(t *testing.T) {
	h := newHarness(t, harnessOpts{workingDir: "scripts/examples", dataFolder: "vote"})
	h.mustRun(`v3.data.set("k", 1)`)
	if _, err := os.Stat(filepath.Join(h.scriptsDir, "door-data", "vote", "test.json")); err != nil {
		t.Error(err)
	}
}

// TestDataFolderWarnsOfStoreLeftBehind: a door moved to its own folder starts
// empty; the log says where its old store is until it has a new one.
func TestDataFolderWarnsOfStoreLeftBehind(t *testing.T) {
	var log bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	const warning = "script data folder has no store yet"

	root := t.TempDir()
	folderEngine(t, root, "fresh").mustRun(`v3.data.get("k")`)
	if strings.Contains(log.String(), warning) {
		t.Errorf("warned with no old store: %s", log.String())
	}
	folderEngine(t, root, "").mustRun(`v3.data.set("k", "old")`)
	folderEngine(t, root, "vote").mustRun(`
		if (v3.data.get("k") !== undefined) { throw new Error("read the shared store"); }`)
	old := filepath.Join(root, "scripts", "data", "test.json")
	if !strings.Contains(log.String(), warning) || !strings.Contains(log.String(), "test.json") {
		t.Errorf("no warning about %s: %s", old, log.String())
	}
	folderEngine(t, root, "vote").mustRun(`v3.data.set("k", "new")`)
	log.Reset()
	folderEngine(t, root, "vote").mustRun(`v3.data.get("k")`)
	if strings.Contains(log.String(), warning) {
		t.Errorf("still warns once the store exists: %s", log.String())
	}
	if got, err := os.ReadFile(old); err != nil || !strings.Contains(string(got), "old") {
		t.Errorf("old store changed: %q, %v", got, err)
	}
}

// TestArtLookupKeepsDataApart: v3.ansi finds art in the working directory, but
// not in the shared data for a door with its own folder, nor in a data folder
// that is a link to somewhere else in the working directory.
func TestArtLookupKeepsDataApart(t *testing.T) {
	root := t.TempDir()
	scripts := filepath.Join(root, "scripts")
	for _, f := range []string{"data/shared.txt", "stores/linked/linked.txt", "art/logo.txt"} {
		path := filepath.Join(scripts, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("SHOWN"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(scripts, "door-data"), 0o755); err != nil {
		t.Fatal(err)
	}
	hasLink := os.Symlink(filepath.Join(scripts, "stores", "linked"), filepath.Join(scripts, "door-data", "linked")) == nil

	for _, tc := range []struct {
		folder, path string
		want, isLink bool
	}{
		{"vote", "data/shared.txt", false, false},
		{"", "data/shared.txt", true, false},
		{"vote", "art/logo.txt", true, false},
		{"vote", "door-data/linked/linked.txt", false, true},
		{"", "door-data/linked/linked.txt", false, true},
		{"linked", "door-data/linked/linked.txt", true, true},
	} {
		if tc.isLink && !hasLink {
			continue // no symlinks here
		}
		h := folderEngine(t, root, tc.folder)
		h.mustRun(`try { v3.ansi.displayRaw("` + tc.path + `"); } catch (e) {}`)
		if got := strings.Contains(h.output(), "SHOWN"); got != tc.want {
			t.Errorf("folder %q, %s: shown = %v, want %v", tc.folder, tc.path, got, tc.want)
		}
	}
}
