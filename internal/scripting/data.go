package scripting

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
	"github.com/ViSiON-3/vision-3-bbs/internal/jsutil"
	"github.com/dop251/goja"
)

// globalDataLocks provides per-file-path mutexes so concurrent sessions writing
// the same script's data file serialize each individual operation.
var globalDataLocks sync.Map // map[string]*sync.Mutex

func dataFileLock(path string) *sync.Mutex {
	mu := &sync.Mutex{}
	actual, _ := globalDataLocks.LoadOrStore(path, mu)
	return actual.(*sync.Mutex)
}

// dataStore manages a per-script JSON key-value store in the script's data root.
type dataStore struct {
	path string
}

// registerData creates the v3.data object for script-local persistent storage.
// Each script gets its own JSON file, <script-name>.json, in its data root.
func registerData(v3 *goja.Object, eng *Engine) {
	vm := eng.vm
	obj := vm.NewObject()

	store := &dataStore{
		path: dataFilePath(eng.cfg),
	}
	warnStoreLeftBehind(eng)

	// get(key) — read a value from the store, returns value or undefined.
	jsutil.Set(obj, "get", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			return goja.Undefined()
		}
		key := call.Arguments[0].String()
		mu := dataFileLock(store.path)
		mu.Lock()
		data, err := store.loadFile()
		mu.Unlock()
		if err != nil {
			panic(vm.NewGoError(err))
		}
		val, ok := data[key]
		if !ok {
			return goja.Undefined()
		}
		return vm.ToValue(val)
	})

	// set(key, value) — write a JSON-serializable value.
	jsutil.Set(obj, "set", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 2 {
			return goja.Undefined()
		}
		key := call.Arguments[0].String()
		value := call.Arguments[1].Export()
		mu := dataFileLock(store.path)
		mu.Lock()
		defer mu.Unlock()
		data, err := store.loadFile()
		if err != nil {
			panic(vm.NewGoError(err))
		}
		data[key] = value
		if err := store.saveFile(data, "v3.data.set"); err != nil {
			panic(vm.NewGoError(err))
		}
		return goja.Undefined()
	})

	registerDataUpdate(eng, obj, store)

	// delete(key) — remove a key.
	jsutil.Set(obj, "delete", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			return goja.Undefined()
		}
		key := call.Arguments[0].String()
		mu := dataFileLock(store.path)
		mu.Lock()
		defer mu.Unlock()
		data, err := store.loadFile()
		if err != nil {
			panic(vm.NewGoError(err))
		}
		delete(data, key)
		if err := store.saveFile(data, "v3.data.delete"); err != nil {
			panic(vm.NewGoError(err))
		}
		return goja.Undefined()
	})

	// keys() — return array of all keys.
	jsutil.Set(obj, "keys", func(call goja.FunctionCall) goja.Value {
		mu := dataFileLock(store.path)
		mu.Lock()
		data, err := store.loadFile()
		mu.Unlock()
		if err != nil {
			panic(vm.NewGoError(err))
		}
		arr := vm.NewArray()
		i := 0
		for k := range data {
			jsutil.Set(arr, intToDataStr(i), k)
			i++
		}
		return arr
	})

	// getAll() — return entire store as an object.
	jsutil.Set(obj, "getAll", func(call goja.FunctionCall) goja.Value {
		mu := dataFileLock(store.path)
		mu.Lock()
		data, err := store.loadFile()
		mu.Unlock()
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(data)
	})

	jsutil.Set(v3, "data", obj)
}

// maxUpdateTries is how often v3.data.update runs its callback before it gives
// up on a value that keeps changing. Other nodes can't change it that often
// in a row; a callback that sets its own key always does.
const maxUpdateTries = 100

// registerDataUpdate adds v3.data.update(key, fn): fn gets the value and
// returns the new one. The store is not locked while fn runs, as fn may wait
// for the caller; if the value changed meanwhile, fn runs again on the new one.
func registerDataUpdate(eng *Engine, obj *goja.Object, store *dataStore) {
	vm := eng.vm
	// Values pass through the runtime's own JSON.parse, so fn gets plain
	// objects and arrays that it can change in place.
	parse, _ := goja.AssertFunction(vm.Get("JSON").ToObject(vm).Get("parse"))

	// read returns key's value as stored and as a fresh object for the script.
	read := func(key string) ([]byte, goja.Value) {
		stored, err := store.loadValue(key)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		if stored == nil {
			return nil, goja.Undefined()
		}
		value, err := parse(goja.Undefined(), vm.ToValue(string(stored)))
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return stored, value
	}

	jsutil.Set(obj, "update", func(call goja.FunctionCall) goja.Value {
		key := call.Argument(0).String()
		fn, ok := goja.AssertFunction(call.Argument(1))
		if !ok {
			panic(vm.NewTypeError("v3.data.update: the second argument must be a function"))
		}
		for range maxUpdateTries {
			before, current := read(key)
			next, err := fn(goja.Undefined(), current)
			var stop *goja.InterruptedError
			if errors.As(err, &stop) {
				// exit() or a disconnect: raise it again for the script
				// around the callback.
				vm.Interrupt(stop.Value())
				return goja.Undefined()
			}
			if err != nil {
				panic(err)
			}
			if goja.IsUndefined(next) {
				// fn may have changed current in place, which is not saved.
				_, stored := read(key)
				return stored
			}
			saved, err := store.replaceValue(key, before, next.Export())
			if err != nil {
				panic(vm.NewGoError(err))
			}
			if saved {
				return next
			}
		}
		panic(vm.NewGoError(fmt.Errorf("v3.data.update: %q kept changing; the callback must not set it itself", key)))
	})
}

// loadValue returns key's value as JSON, or nil when the store has none.
func (ds *dataStore) loadValue(key string) ([]byte, error) {
	mu := dataFileLock(ds.path)
	mu.Lock()
	data, err := ds.loadFile()
	mu.Unlock()
	if err != nil {
		return nil, err
	}
	return encodeValue(data, key)
}

// replaceValue sets key to value if it still holds before, as loadValue
// returned it, and reports whether it did.
func (ds *dataStore) replaceValue(key string, before []byte, value any) (bool, error) {
	mu := dataFileLock(ds.path)
	mu.Lock()
	defer mu.Unlock()
	data, err := ds.loadFile()
	if err != nil {
		return false, err
	}
	now, err := encodeValue(data, key)
	if err != nil || !bytes.Equal(now, before) {
		return false, err
	}
	data[key] = value
	return true, ds.saveFile(data, "v3.data.update")
}

// encodeValue returns data[key] as JSON with its object keys sorted, so equal
// values encode the same, or nil when there is no such key.
func encodeValue(data map[string]any, key string) ([]byte, error) {
	v, ok := data[key]
	if !ok {
		return nil, nil
	}
	return json.Marshal(v)
}

// dataFilePath computes the JSON storage path for a script.
// Given script "voting.js" with working dir "scripts/", produces "scripts/data/voting.json".
// Given working dir "scripts/examples/", produces "scripts/data/voting.json".
// With data folder "vote", either produces "scripts/door-data/vote/voting.json".
func dataFilePath(cfg ScriptConfig) string {
	scriptName := filepath.Base(cfg.Script)
	scriptName = strings.TrimSuffix(scriptName, filepath.Ext(scriptName))
	return filepath.Join(dataRoot(cfg), scriptName+".json")
}

// resolveDataDir returns the scripts/data directory for the given working dir.
// If workingDir IS the scripts dir (i.e. its base name is "scripts"), data lives
// directly inside it. Otherwise we walk up one level, covering the common case
// where the working dir is a subdirectory such as scripts/examples.
func resolveDataDir(workingDir string) string {
	var dataDir string
	if filepath.Base(workingDir) == "scripts" {
		dataDir = filepath.Join(workingDir, "data")
	} else {
		dataDir = filepath.Join(workingDir, "..", "data")
	}
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		abs = filepath.Join(workingDir, "data")
	}
	return abs
}

// loadFile reads the data file without acquiring the mutex (caller must hold it).
func (ds *dataStore) loadFile() (map[string]any, error) {
	data := make(map[string]any)
	raw, err := os.ReadFile(ds.path)
	if errors.Is(err, os.ErrNotExist) {
		// A dangling symlink is an unreadable store, not a missing store.
		if _, statErr := os.Lstat(ds.path); errors.Is(statErr, os.ErrNotExist) {
			return data, nil
		}
	}
	if err != nil {
		return nil, fmt.Errorf("read script data %s: %w", ds.path, err)
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("decode script data %s: %w", ds.path, err)
	}
	if data == nil {
		return nil, fmt.Errorf("decode script data %s: expected JSON object, got null", ds.path)
	}
	return data, nil
}

// saveFile writes the data file without acquiring the mutex (caller must hold it).
func (ds *dataStore) saveFile(data map[string]any, call string) error {
	if err := os.MkdirAll(filepath.Dir(ds.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	if err := checkStoreSize(ds.path, call, len(raw)); err != nil {
		return err
	}
	info, err := os.Lstat(ds.path)
	if err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("cannot safely replace script data at a symbolic link: %s", ds.path)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect script data destination %s: %w", ds.path, err)
	}
	// A data-free probe discovers the creation mode after the process umask.
	// It also provides the inherited ACL a replacement would receive.
	probe, err := dataModeProbe(ds.path)
	if err != nil {
		return err
	}
	defer func() { _ = probe.Close(); _ = os.Remove(probe.Name()) }()
	probeInfo, err := probe.Stat()
	if err != nil {
		return fmt.Errorf("stat script data mode probe: %w", err)
	}
	perm := probeInfo.Mode().Perm()
	// Opening without truncation preserves the old write-access check.
	f, err := os.OpenFile(ds.path, os.O_WRONLY, 0)
	if err == nil {
		info, statErr := f.Stat()
		if statErr == nil {
			statErr = checkDataReplacementAccess(f, probe)
		}
		closeErr := f.Close()
		if statErr != nil {
			return fmt.Errorf("prepare script data replacement %s: %w", ds.path, statErr)
		}
		if closeErr != nil {
			return fmt.Errorf("close script data %s: %w", ds.path, closeErr)
		}
		perm = info.Mode().Perm()
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("open script data for writing %s: %w", ds.path, err)
	}
	return atomicfile.WriteFile(ds.path, raw, perm)
}

func intToDataStr(i int) string {
	return itoa(i)
}

// dataModeProbe creates an empty file with the same requested mode as the
// former os.WriteFile path, without changing the process-wide umask.
func dataModeProbe(path string) (*os.File, error) {
	probe, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".mode-*")
	if err != nil {
		return nil, fmt.Errorf("create temp file for script data mode: %w", err)
	}
	name := probe.Name()
	if err := probe.Close(); err != nil {
		_ = os.Remove(name)
		return nil, err
	}
	if err := os.Remove(name); err != nil {
		return nil, err
	}
	// O_EXCL prevents following or modifying any file created in the interval.
	probe, err = os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("create script data mode probe: %w", err)
	}
	return probe, nil
}

// checkStoreSize refuses a save of size bytes to the store at path when it is
// over maxDataStoreBytes, unless it makes a store already over the cap
// smaller: a store from before the cap, or edited by hand, can still shrink.
// The current store is measured as a save would write it, so a compact file
// edited by hand compares fairly with the indented one a save produces.
func checkStoreSize(path, call string, size int) error {
	err := checkBytes(call, "the data store", size, maxDataStoreBytes)
	if err == nil {
		return nil
	}
	raw, readErr := os.ReadFile(path)
	if readErr != nil {
		return err
	}
	var current map[string]any
	if json.Unmarshal(raw, &current) != nil {
		return err
	}
	if saved, mErr := json.MarshalIndent(current, "", "  "); mErr == nil && size < len(saved) {
		return nil
	}
	return err
}
