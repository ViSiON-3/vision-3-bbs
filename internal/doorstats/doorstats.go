// Package doorstats keeps the board's door launch statistics: totals per
// door, totals per user and door, and the latest launches.
package doorstats

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
)

// FileName is the statistics file's name in the data directory.
const FileName = "door_stats.json"

// maxLaunches is how many of the latest launches are kept one by one. The
// totals cover every launch, however old.
const maxLaunches = 500

// Launch is one run of a door by a caller.
type Launch struct {
	Door    string    `json:"door"`
	UserID  int       `json:"user_id"`
	Node    int       `json:"node"`
	Start   time.Time `json:"start"`
	Seconds int64     `json:"seconds"`
}

// Totals sums up the launches of one door.
type Totals struct {
	Launches   int       `json:"launches"`
	Seconds    int64     `json:"seconds"`
	LastPlayed time.Time `json:"last_played"` // start of the latest launch
}

func (t Totals) add(l Launch) Totals {
	t.Launches++
	t.Seconds += l.Seconds
	if l.Start.After(t.LastPlayed) {
		t.LastPlayed = l.Start
	}
	return t
}

// contents is the file's layout. Launches are in the order they ended.
type contents struct {
	Doors    map[string]Totals         `json:"doors"`
	Users    map[int]map[string]Totals `json:"users"`
	Launches []Launch                  `json:"launches"`
}

// Store is the statistics file of one data directory.
type Store struct {
	path string
	mu   sync.Mutex
}

// stores holds one Store per path, so every node shares its lock.
var stores sync.Map

// Open returns the store for the given data dir, falling back to the
// conventional "data" dir when none is configured.
func Open(dataDir string) *Store {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = "data"
	}
	path := filepath.Join(dataDir, FileName)
	v, _ := stores.LoadOrStore(path, &Store{path: path})
	return v.(*Store)
}

func (st *Store) load() (contents, error) {
	var c contents
	data, err := os.ReadFile(st.path)
	if err != nil && !os.IsNotExist(err) {
		return c, err
	}
	if strings.TrimSpace(string(data)) != "" {
		if err := json.Unmarshal(data, &c); err != nil {
			return contents{}, fmt.Errorf("read %s: %w", st.path, err)
		}
	}
	if c.Doors == nil {
		c.Doors = map[string]Totals{}
	}
	if c.Users == nil {
		c.Users = map[int]map[string]Totals{}
	}
	return c, nil
}

func (st *Store) save(c contents) error {
	if err := os.MkdirAll(filepath.Dir(st.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(st.path, data, 0o644)
}

// Record adds one launch. A file that can't be read is left as it is and the
// error returned, so a damaged file is never replaced by an empty one.
func (st *Store) Record(l Launch) error {
	st.mu.Lock()
	defer st.mu.Unlock()

	c, err := st.load()
	if err != nil {
		return err
	}
	l.Seconds = max(0, l.Seconds)
	c.Doors[l.Door] = c.Doors[l.Door].add(l)
	if c.Users[l.UserID] == nil {
		c.Users[l.UserID] = map[string]Totals{}
	}
	c.Users[l.UserID][l.Door] = c.Users[l.UserID][l.Door].add(l)
	c.Launches = append(c.Launches, l)
	if n := len(c.Launches) - maxLaunches; n > 0 {
		c.Launches = c.Launches[n:]
	}
	return st.save(c)
}

// Doors returns the totals of every door that has been launched, by code.
func (st *Store) Doors() (map[string]Totals, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	c, err := st.load()
	return c.Doors, err
}

// User returns one user's totals for each door they have launched, by code.
func (st *Store) User(id int) (map[string]Totals, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	c, err := st.load()
	return c.Users[id], err
}

// Prune removes everything about doors that exists says are gone.
func (st *Store) Prune(exists func(code string) bool) error {
	st.mu.Lock()
	defer st.mu.Unlock()

	c, err := st.load()
	if err != nil {
		return err
	}
	var gone []string
	for code := range c.Doors {
		if !exists(code) {
			gone = append(gone, code)
			delete(c.Doors, code)
		}
	}
	if len(gone) == 0 {
		return nil
	}
	for id, doors := range c.Users {
		for _, code := range gone {
			delete(doors, code)
		}
		if len(doors) == 0 {
			delete(c.Users, id)
		}
	}
	kept := c.Launches[:0]
	for _, l := range c.Launches {
		if exists(l.Door) {
			kept = append(kept, l)
		}
	}
	c.Launches = kept
	if err := st.save(c); err != nil {
		return err
	}
	slog.Info("removed statistics of doors no longer in doors.json", "doors", gone)
	return nil
}
