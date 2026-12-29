package scripting

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/jsutil"
	"github.com/dop251/goja"
)

// TestFSRoundTrip exercises v3.fs write/append/read/exists/list/mkdir/delete
// and checks the files land inside scripts/data on disk.
func TestFSRoundTrip(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.mustRun(`
		v3.fs.mkdir("notes");
		v3.fs.write("notes/a.txt", "one");
		v3.fs.append("notes/a.txt", "+two");
		v3.fs.append("fresh.txt", "new");
		v3.fs.mkdir("sub");
		v3.fs.mkdir("sub/deeper");
	`)
	if b, err := os.ReadFile(filepath.Join(h.dataDir, "notes", "a.txt")); err != nil || string(b) != "one+two" {
		t.Fatalf("notes/a.txt = %q, %v; want %q", b, err, "one+two")
	}
	if fi, err := os.Stat(filepath.Join(h.dataDir, "sub", "deeper")); err != nil || !fi.IsDir() {
		t.Fatalf("mkdir did not create sub/deeper: %v", err)
	}

	checks := []struct{ expr, want string }{
		{`v3.fs.read("notes/a.txt")`, "one+two"},
		{`v3.fs.read("fresh.txt")`, "new"},
		{`String(v3.fs.exists("fresh.txt"))`, "true"},
		{`String(v3.fs.exists("nope.txt"))`, "false"},
		{`String(v3.fs.exists())`, "false"},
		{`String(v3.fs.exists("../x"))`, "false"},
		{`String(v3.fs.delete("fresh.txt"))`, "true"},
		{`String(v3.fs.delete("fresh.txt"))`, "false"},
		{`String(v3.fs.delete())`, "false"},
		{`String(v3.fs.delete("../test.js"))`, "false"},
		{`v3.fs.list("notes").map(function(e){return e.name+":"+e.isDir+":"+e.size}).join(",")`, "a.txt:false:7"},
		{`v3.fs.list().map(function(e){return e.name}).sort().join(",")`, "notes,sub"},
	}
	for _, c := range checks {
		if got := h.eval(c.expr).String(); got != c.want {
			t.Errorf("%s = %q, want %q", c.expr, got, c.want)
		}
	}
	// delete("../test.js") must not have removed the script outside the sandbox.
	if _, err := os.Stat(filepath.Join(h.scriptsDir, "test.js")); err != nil {
		t.Errorf("script outside sandbox was deleted: %v", err)
	}
}

// TestFSErrorsThrow checks argument validation and I/O failures surface to
// JS as catchable exceptions carrying the Go error text.
func TestFSErrorsThrow(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.mustRun(`v3.fs.write("afile", "x")`)
	// The OS error text differs between platforms (and, for a file in the
	// way of a directory, between mkdir and the create-parents path), so the
	// I/O cases only require the error to name the offending path.
	noFile := "no such file"
	if runtime.GOOS == "windows" {
		noFile = "cannot find the file specified"
	}
	tests := []struct{ expr, want string }{
		{`v3.fs.read()`, "read requires arguments: path"},
		{`v3.fs.write("x")`, "write requires arguments: path, content"},
		{`v3.fs.append("x")`, "append requires arguments: path, content"},
		{`v3.fs.mkdir()`, "mkdir requires arguments: path"},
		{`v3.fs.read("missing.txt")`, noFile},
		{`v3.fs.list("missing")`, noFile},
		{`v3.fs.mkdir("afile/child")`, "afile"},
		{`v3.fs.write("afile/child", "x")`, "afile"},
		{`v3.fs.append("afile/child", "x")`, "afile"},
	}
	for _, tt := range tests {
		if got := h.evalErr(tt.expr); !strings.Contains(got, tt.want) {
			t.Errorf("%s threw %q, want it to contain %q", tt.expr, got, tt.want)
		}
	}
	if b, err := os.ReadFile(filepath.Join(h.dataDir, "afile")); err != nil || string(b) != "x" {
		t.Errorf("afile after failed child writes = %q, %v; want it untouched", b, err)
	}
	// Errors are ordinary JS exceptions a script can catch.
	if got := h.eval(`try { v3.fs.read("missing.txt"); "no" } catch (e) { "caught" }`).String(); got != "caught" {
		t.Errorf("fs error not catchable: %q", got)
	}
}

// TestDataStore exercises v3.data get/set/delete/keys/getAll and checks the
// JSON file it persists to.
func TestDataStore(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.mustRun(`
		v3.data.set("count", 3);
		v3.data.set("obj", {a: [1, 2], b: "x"});
		v3.data.set("gone", true);
		v3.data.delete("gone");
		v3.data.set("only-key");   // ignored: needs a value
		v3.data.delete();          // ignored: needs a key
	`)
	raw, err := os.ReadFile(filepath.Join(h.dataDir, "test.json"))
	if err != nil {
		t.Fatalf("data file not written: %v", err)
	}
	var stored map[string]any
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if len(stored) != 2 || stored["count"] != float64(3) {
		t.Fatalf("stored = %v, want count=3 and obj only", stored)
	}

	checks := map[string]string{
		`String(v3.data.get("count"))`:                                           "3",
		`v3.data.get("obj").a[1] + v3.data.get("obj").b`:                         "2x",
		`String(v3.data.get("gone"))`:                                            "undefined",
		`String(v3.data.get())`:                                                  "undefined",
		`v3.data.keys().sort().join(",")`:                                        "count,obj",
		`var all = v3.data.getAll(); all.count + all.obj.b + all.obj.a.join("")`: "3x12",
	}
	for expr, want := range checks {
		if got := h.eval(expr).String(); got != want {
			t.Errorf("%s = %q, want %q", expr, got, want)
		}
	}

	// A second engine for the same script sees the persisted values.
	eng2 := NewEngine(t.Context(), h.sc, h.eng.cfg, nil)
	defer eng2.Close()
	v, err := eng2.vm.RunString(`v3.data.get("count")`)
	if err != nil || v.ToInteger() != 3 {
		t.Errorf("second engine get(count) = %v, %v; want 3", v, err)
	}
}

// TestDataStoreInvalidOrUnreadable rejects damaged stores for every operation.
func TestDataStoreInvalidOrUnreadable(t *testing.T) {
	for _, raw := range []string{"{not json", `{"kept":1, "broken":}`, "null", "[]", "42", "", `{"kept":1} {}`} {
		t.Run(raw, func(t *testing.T) {
			h := newHarness(t, harnessOpts{})
			h.writeFile("scripts/data/test.json", raw)
			for _, expr := range []string{`v3.data.get("k")`, `v3.data.keys()`, `v3.data.getAll()`, `v3.data.set("k", 1)`, `v3.data.delete("k")`} {
				if got := h.evalErr(expr); !strings.Contains(got, "decode script data") {
					t.Errorf("%s: %s", expr, got)
				}
				got, err := os.ReadFile(filepath.Join(h.dataDir, "test.json"))
				if err != nil || string(got) != raw {
					t.Fatalf("store changed: %q, %v", got, err)
				}
			}
			// A caught error must release the lock and allow a subsequent operation.
			h.writeFile("scripts/data/test.json", `{"kept":1}`)
			h.mustRun(`v3.data.set("next", 2)`)
		})
	}
	h := newHarness(t, harnessOpts{})
	if err := os.MkdirAll(filepath.Join(h.dataDir, "test.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, expr := range []string{`v3.data.get("k")`, `v3.data.keys()`, `v3.data.getAll()`, `v3.data.set("k", 1)`, `v3.data.delete("k")`} {
		if got := h.evalErr(expr); !strings.Contains(got, "read script data") {
			t.Errorf("%s: %s", expr, got)
		}
	}
}

// TestDataStoreMissing retains first-use and missing-key behavior.
func TestDataStoreMissing(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.mustRun(`if (v3.data.get("absent") !== undefined || v3.data.keys().length !== 0 || Object.keys(v3.data.getAll()).length !== 0) throw Error("missing store"); v3.data.delete("absent"); v3.data.set("k", 1)`)
	if got := h.eval(`v3.data.get("k")`).ToInteger(); got != 1 {
		t.Fatal(got)
	}
}

// TestDataStoreFailedEncodingPreservesStore exercises failure through JavaScript.
func TestDataStoreFailedEncodingPreservesStore(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.mustRun(`v3.data.set("kept", 1)`)
	path := filepath.Join(h.dataDir, "test.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	h.mustRun(`try { v3.data.set("bad", NaN); throw Error("save succeeded"); } catch (e) { if (!String(e).includes("unsupported value")) throw e; }`)
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatalf("store changed: %q, %v", after, err)
	}
	h.mustRun(`v3.data.set("next", 2)`)
}

// TestDataStoreInvalidDestinationPreservesContents rejects a non-file target.
func TestDataStoreInvalidDestinationPreservesContents(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "store.json")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(path, "kept")
	if err := os.WriteFile(sentinel, []byte("valid prior contents"), 0o644); err != nil {
		t.Fatal(err)
	}
	ds := dataStore{path: path}
	if err := ds.saveFile(map[string]any{"k": 1}, "v3.data.set"); err == nil {
		t.Fatal("replacement unexpectedly succeeded")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary files remain: %v, %v", entries, err)
	}
	got, err := os.ReadFile(sentinel)
	if err != nil || string(got) != "valid prior contents" {
		t.Fatalf("destination changed: %q, %v", got, err)
	}
}

// TestDataFilePath maps script names and working dirs to the store location.
func TestDataFilePath(t *testing.T) {
	root := t.TempDir()
	tests := []struct {
		cfg  ScriptConfig
		want string
	}{
		{ScriptConfig{Script: "voting.js", WorkingDir: filepath.Join(root, "scripts")}, filepath.Join(root, "scripts", "data", "voting.json")},
		{ScriptConfig{Script: "sub/poll.js", WorkingDir: filepath.Join(root, "scripts", "examples")}, filepath.Join(root, "scripts", "data", "poll.json")},
		{ScriptConfig{Script: "noext", WorkingDir: filepath.Join(root, "scripts")}, filepath.Join(root, "scripts", "data", "noext.json")},
	}
	for _, tt := range tests {
		if got := dataFilePath(tt.cfg); got != tt.want {
			t.Errorf("dataFilePath(%+v) = %q, want %q", tt.cfg, got, tt.want)
		}
	}
	if sandboxRoot(tests[1].cfg) != filepath.Join(root, "scripts", "data") {
		t.Errorf("sandboxRoot for subdir = %q", sandboxRoot(tests[1].cfg))
	}
}

// TestDataFromSubdirWorkingDir: a script run from scripts/examples shares
// scripts/data with its parent.
func TestDataFromSubdirWorkingDir(t *testing.T) {
	h := newHarness(t, harnessOpts{workingDir: "scripts/examples"})
	h.mustRun(`v3.data.set("k", "v"); v3.fs.write("f.txt", "y")`)
	if _, err := os.Stat(filepath.Join(h.dataDir, "test.json")); err != nil {
		t.Errorf("data store not in scripts/data: %v", err)
	}
	if _, err := os.Stat(filepath.Join(h.dataDir, "f.txt")); err != nil {
		t.Errorf("fs sandbox not in scripts/data: %v", err)
	}
}

// TestDataStoreUnwritableDirectoryPreservesStore forces temp creation to fail
// with a valid, readable destination that a direct WriteFile could truncate.
func TestDataStoreUnwritableDirectoryPreservesStore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permission bits are not enforced on Windows")
	}
	h := newHarness(t, harnessOpts{})
	h.mustRun(`v3.data.set("kept", 1)`)
	path := filepath.Join(h.dataDir, "test.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(h.dataDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(h.dataDir, 0o755) })
	probe, err := os.CreateTemp(h.dataDir, "probe")
	if err == nil {
		_ = probe.Close()
		_ = os.Remove(probe.Name())
		t.Skip("process can bypass directory permissions")
	}
	for _, expr := range []string{`v3.data.set("k", 2)`, `v3.data.delete("kept")`} {
		if got := h.evalErr(expr); !strings.Contains(got, "create temp file") {
			t.Errorf("%s: %s", expr, got)
		}
		after, err := os.ReadFile(path)
		if err != nil || string(before) != string(after) {
			t.Fatalf("store changed: %q, %v", after, err)
		}
	}
	entries, err := os.ReadDir(h.dataDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary files remain: %v, %v", entries, err)
	}
}

// TestDataStorePreservesPermissions covers both mutation operations on a
// restricted store and verifies that an OS read-only rejection is preserved.
func TestDataStorePreservesPermissions(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.mustRun(`v3.data.set("kept", 1)`)
	path := filepath.Join(h.dataDir, "test.json")
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
	for _, expr := range []string{`v3.data.set("next", 2)`, `v3.data.delete("next")`} {
		h.mustRun(expr)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %o, want 600", info.Mode().Perm())
		}
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	probe, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err == nil {
		_ = probe.Close()
		t.Skip("process can bypass read-only file protection")
	}
	for _, expr := range []string{`v3.data.set("k", 2)`, `v3.data.delete("kept")`} {
		if got := h.evalErr(expr); !strings.Contains(got, "open script data for writing") {
			t.Errorf("%s: %s", expr, got)
		}
		after, err := os.ReadFile(path)
		if err != nil || string(after) != string(before) {
			t.Fatalf("read-only store changed: %q, %v", after, err)
		}
	}
}

// Two callers changing one key at once both keep their change. With get and
// set, the second set writes over the first.
func TestDataUpdateKeepsBothCallersChanges(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	path := h.writeFile("scripts/data/test.json", `{"poll": {"votes": 5, "voters": []}}`)
	calls := 0
	jsutil.Set(h.eng.vm, "otherCallerVotes", func(goja.FunctionCall) goja.Value {
		if calls++; calls == 1 {
			h.writeFile("scripts/data/test.json", `{"poll": {"votes": 6, "voters": ["Eve"]}, "motd": "hi"}`)
		}
		return goja.Undefined()
	})
	h.mustRun(`
		var now = v3.data.update("poll", function (poll) {
			otherCallerVotes();
			poll.votes++;
			poll.voters.push("Tester");
			return poll;
		});
		v3.console.print(now.votes + ":" + now.voters.join());
	`)
	if got := h.output(); got != "7:Eve,Tester" || calls != 2 {
		t.Errorf("update returned %q after %d tries, want both votes after 2", got, calls)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var store map[string]any
	if err := json.Unmarshal(raw, &store); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"poll": map[string]any{"votes": 7.0, "voters": []any{"Eve", "Tester"}}, "motd": "hi"}
	if !reflect.DeepEqual(store, want) {
		t.Errorf("stored %v, want %v", store, want)
	}
}

// Nodes adding to one counter together lose none of it.
func TestDataUpdateFromManyNodes(t *testing.T) {
	const nodes, each = 8, 25
	h := newHarness(t, harnessOpts{})
	var wg sync.WaitGroup
	for range nodes {
		eng := NewEngine(t.Context(), h.sc, h.eng.cfg, nil)
		defer eng.Close()
		wg.Go(func() {
			if _, err := eng.vm.RunString(fmt.Sprintf(
				`for (var i = 0; i < %d; i++) v3.data.update("n", function (n) { return (n || 0) + 1; })`, each)); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := h.eval(`v3.data.get("n")`).ToInteger(); got != nodes*each {
		t.Errorf("counter = %d, want %d", got, nodes*each)
	}
}

// What a callback does other than return a value leaves the store as it was
// and never holds it locked.
func TestDataUpdateLeavesStoreAlone(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.mustRun(`v3.data.set("n", 1)`)
	for expr, want := range map[string]string{
		`v3.data.update("n", function (n) {})`:                                                       "1",
		`v3.data.update("none", function (n) {})`:                                                    "undefined",
		`try { v3.data.update("n", function () { throw new Error("no") }) } catch (e) { e.message }`: "no",
		`v3.data.update("n", function (n) { v3.data.set("other", 1); return n })`:                    "1",
		`try { v3.data.update("n", 5) } catch (e) { e.message }`:                                     "v3.data.update: the second argument must be a function",
		`try { v3.data.update("n") } catch (e) { e.message }`:                                        "v3.data.update: the second argument must be a function",
	} {
		if got := h.eval(expr).String(); got != want {
			t.Errorf("%s = %q, want %q", expr, got, want)
		}
	}
	// A callback that changes its own key can never settle.
	if got := h.evalErr(`v3.data.update("n", function (n) { v3.data.set("n", n + 1); return 0 })`); !strings.Contains(got, `"n" kept changing`) {
		t.Errorf("error %q", got)
	}
}

// Changing the value in place without returning it saves nothing, and update
// returns what the store holds, not the callback's discarded copy.
func TestDataUpdateReturnsStoredValue(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.mustRun(`v3.data.set("k", {n: 1, tags: ["a"]})`)
	got := h.eval(`
		var got = v3.data.update("k", function (v) { v.n = 2; v.tags.push("b"); });
		JSON.stringify([got, v3.data.get("k")])
	`).String()
	// Object key order can differ when Go maps are converted to JS.
	var values []map[string]any
	if err := json.Unmarshal([]byte(got), &values); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"n": float64(1), "tags": []any{"a"}}
	if !reflect.DeepEqual(values, []map[string]any{want, want}) {
		t.Errorf("update and get should both return the original value, got %s", got)
	}
}

// exit() inside the callback ends the script without saving.
func TestDataUpdateExit(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.mustRun(`
		v3.data.update("n", function () { exit(); return 1; });
		v3.console.print("still running");
	`)
	if got := h.output(); got != "" {
		t.Errorf("script went on after exit: %q", got)
	}
	if _, err := os.Stat(filepath.Join(h.dataDir, "test.json")); !os.IsNotExist(err) {
		t.Errorf("the store was saved: %v", err)
	}
}
