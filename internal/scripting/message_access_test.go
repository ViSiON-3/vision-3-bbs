package scripting

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// canReadAny and canPostAny are Providers.CanRead and CanPost for a caller who
// may use every area.
func canReadAny(*message.MessageArea) bool       { return true }
func canPostAny(*message.MessageArea, bool) bool { return true }

// An area the caller may not read looks like one that doesn't exist, and one
// they may not post in refuses the post.
func TestMessageObjectFollowsTheCallersAccess(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	areas := `[{"id":1,"tag":"GENERAL","name":"General","base_path":"general","area_type":"local"},
	           {"id":2,"tag":"NEWS","name":"News","base_path":"news","area_type":"local","acs_write":"s200"},
	           {"id":3,"tag":"STAFF","name":"Staff","base_path":"staff","area_type":"local","acs_read":"s200","acs_write":"s200"},
	           {"id":4,"tag":"PRIVMAIL","name":"Mail","base_path":"mail","area_type":"local","acs_read":"s200","acs_write":"s200"}]`
	if err := os.WriteFile(filepath.Join(cfg, "message_areas.json"), []byte(areas), 0o644); err != nil {
		t.Fatal(err)
	}
	mm, err := message.NewMessageManager(dir, cfg, "TestBBS", nil)
	if err != nil {
		t.Fatal(err)
	}
	for id := 1; id <= 3; id++ {
		if _, err := mm.AddMessage(id, "Sysop", "All", "Hi", "Hello", ""); err != nil {
			t.Fatal(err)
		}
	}
	p := &Providers{
		MessageMgr: mm, UserMgr: user.NewUserMgrForTest(&user.User{ID: 1, Handle: "Sysop"}),
		CanRead: func(a *message.MessageArea) bool { return a.ACSRead == "" || a.Tag == "PRIVMAIL" },
		CanPost: func(a *message.MessageArea, private bool) bool {
			return a.ACSWrite == "" || private && a.Tag == "PRIVMAIL"
		},
	}
	h := newHarness(t, harnessOpts{providers: p})
	for expr, want := range map[string]string{
		`v3.message.areas().map(function(a){return a.tag}).join(",")`:               "GENERAL,NEWS,PRIVMAIL",
		`String(v3.message.areas().length)`:                                         "3",
		`String(v3.message.area("STAFF"))`:                                          "null",
		`v3.message.area("NEWS").tag`:                                               "NEWS",
		`[2, 3].map(function(a){return v3.message.count(a)}).join(",")`:             "1,0",
		`[2, 3].map(function(a){return v3.message.newCount(a)}).join(",")`:          "1,0",
		`v3.message.get(2, 1).subject + v3.message.get(3, 1)`:                       "Hinull",
		`String(v3.message.totalCount())`:                                           "2",
		`String(v3.message.post(1, {subject: "x", body: "y"}))`:                     "2",
		`String(v3.message.postPrivate(4, {to: "Sysop", subject: "x", body: "y"}))`: "1",
	} {
		if got := h.eval(expr).String(); got != want {
			t.Errorf("%s = %q, want %q", expr, got, want)
		}
	}
	for expr, want := range map[string]string{
		`v3.message.post(2, {subject: "x"})`:                      "may not post in area 2",
		`v3.message.post(3, {subject: "x"})`:                      "may not post in area 3",
		`v3.message.post(4, {subject: "x"})`:                      "may not post in area 4",
		`v3.message.postPrivate(3, {to: "Sysop", subject: "x"})`:  "may not post in area 3",
		`v3.message.post(99, {subject: "x"})`:                     "not found",
		`v3.message.postPrivate(99, {to: "Sysop", subject: "x"})`: "not found",
	} {
		if got := h.evalErr(expr); !strings.Contains(got, want) {
			t.Errorf("%s threw %q, want %q", expr, got, want)
		}
	}
	for id, want := range map[int]int{2: 1, 3: 1} {
		if n, _ := mm.GetMessageCountForArea(id); n != want {
			t.Errorf("area %d holds %d messages, want %d", id, n, want)
		}
	}

	// Without the checks, nothing is readable or postable.
	none := newHarness(t, harnessOpts{providers: &Providers{MessageMgr: mm}})
	if got := none.eval(`v3.message.areas().length + "," + v3.message.totalCount()`).String(); got != "0,0" {
		t.Errorf("no CanRead: %s", got)
	}
	if got := none.evalErr(`v3.message.post(1, {subject: "x"})`); !strings.Contains(got, "may not post") {
		t.Errorf("no CanPost: %q", got)
	}
}
