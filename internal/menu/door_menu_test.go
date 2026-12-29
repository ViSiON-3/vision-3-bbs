package menu

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/session"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

func doorMenuCodes(entries []doorMenuEntry) []string {
	codes := []string{}
	for _, e := range entries {
		codes = append(codes, e.code)
	}
	return codes
}

func TestDoorMenuFilteringGroupingSorting(t *testing.T) {
	doors := map[string]config.DoorConfig{
		"A": {Name: "Zulu", Category: "GAMES", ConfigOrder: 1, SortOrder: 2},
		"B": {Name: "Alpha", Category: "GAMES", ConfigOrder: 2, SortOrder: 1},
		"C": {Name: "Charlie", Category: "GAMES", MinAccessLevel: 100},
		"H": {Name: "Hidden", Hidden: true},
		"S": {Name: "Secret", Category: "SECRET"},
		"L": {Name: "Level", Category: "LEVEL"},
		"O": {Name: "Other"}, "U": {Name: "Unknown", Category: "MISSING"},
	}
	cfg := config.ServerConfig{DoorCategories: []config.DoorCategory{{Code: "GAMES", Name: "Games"}, {Code: "SECRET", ACS: "DENY"}, {Code: "LEVEL", MinAccessLevel: 100}}}
	allow := func(s string) bool { return s != "DENY" }
	checks := []struct {
		category, sort string
		want           []string
	}{
		{"", "", []string{"GAMES", "OTHER"}},
		{"GAMES", "name", []string{"B", "A"}},
		{"GAMES", "code", []string{"A", "B"}},
		{"GAMES", "config", []string{"A", "B"}},
		{"GAMES", "manual", []string{"B", "A"}},
		{"OTHER", "", []string{"O", "U"}}, {"SECRET", "", []string{}}, {"LEVEL", "", []string{}},
	}
	for _, tc := range checks {
		t.Run(tc.category+tc.sort, func(t *testing.T) {
			cfg.DoorMenuSort = tc.sort
			got := doorMenuCodes(buildDoorMenuEntries(doors, cfg, tc.category, 10, allow, "Other"))
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
	cfg.DoorMenuSort = "code"
	cfg.DoorCategories[0].Sort = "name"
	if got := doorMenuCodes(buildDoorMenuEntries(doors, cfg, "GAMES", 10, allow, "Other")); !reflect.DeepEqual(got, []string{"B", "A"}) {
		t.Fatal(got)
	}
	cfg.DoorCategories = nil
	if got := doorMenuCodes(buildDoorMenuEntries(doors, cfg, "", 10, allow, "Other")); !reflect.DeepEqual(got, []string{"A", "B", "L", "O", "S", "U"}) {
		t.Fatal(got)
	}
}

func TestDoorMenuPageGeometry(t *testing.T) {
	for _, tc := range []struct{ height, top, bot, prompt, row, want int }{{24, 3, 2, 2, 1, 16}, {50, 3, 2, 2, 1, 42}, {24, 3, 2, 2, 2, 8}, {4, 3, 2, 2, 1, 1}} {
		if got := doorMenuPageSize(tc.height, tc.top, tc.bot, tc.prompt, tc.row); got != tc.want {
			t.Fatalf("%+v: got %d", tc, got)
		}
	}
	for _, tc := range []struct {
		text        string
		width, want int
	}{{"a\r\nb\r\n", 80, 2}, {"header", 80, 1}, {"123456789", 5, 2}, {"\x1b[79Cx", 80, 2}, {"", 80, 0}, {strings.Repeat("=", 78) + "\n" + strings.Repeat("-", 41) + "\n" + strings.Repeat("=", 78), 80, 3}} {
		if got := doorMenuLines(tc.text, tc.width); got != tc.want {
			t.Errorf("%q: %d want %d", tc.text, got, tc.want)
		}
	}
}

func TestDoorMenuTemplateFallback(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "menus", "v3")
	overlay := filepath.Join(root, "menus.d", "v3")
	put := func(root, name, text string) {
		t.Helper()
		p := filepath.Join(root, "templates", name)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	put(base, "DOORMENU.TOP", "generic")
	put(base, "DOORMENU_GAMES.TOP.ANS", "category")
	put(overlay, "DOORMENU_GAMES.TOP.ans", "overlay")
	put(overlay, "DOORMENU.MID", "generic mid")
	put(base, "DOORCAT.TOP", "categories")
	e := &MenuExecutor{MenuSetPath: base}
	for _, tc := range []struct {
		cat, part string
		cats      bool
		want      string
	}{{"GAMES", "TOP", false, "overlay"}, {"GAMES", "MID", false, "generic mid"}, {"OTHER", "TOP", false, "generic"}, {"", "TOP", true, "categories"}} {
		b, err := e.doorMenuTemplate(tc.cat, tc.part, tc.cats)
		if err != nil || string(b) != tc.want {
			t.Fatalf("%+v got %q %v", tc, b, err)
		}
	}
	if _, err := e.doorMenuTemplate("../../BAD", "TOP", false); err == nil {
		t.Fatal("unsafe category accepted")
	}
}

func doorMenuHarness(t *testing.T, mode, input string, n int) (*cmdCtx, *testSession, *[]string) {
	t.Helper()
	root, err := filepath.Abs("../../menus/v3")
	if err != nil {
		t.Fatal(err)
	}
	e := &MenuExecutor{MenuSetPath: root, RunRegistry: map[string]RunnableFunc{}}
	e.SetServerConfig(config.ServerConfig{DoorMenuMode: mode, DoorMenuSort: "code"})
	e.SetStrings(config.StringsConfig{DoorMenuOther: "Other", DoorMenuEmpty: "No doors available", DoorMenuDenied: "Denied", ExecRunDoorError: "Door %s: %v"})
	doors := map[string]config.DoorConfig{}
	for i := 1; i <= n; i++ {
		code := fmt.Sprintf("D%02d", i)
		doors[code] = config.DoorConfig{Code: code, Name: "Door " + code}
	}
	e.SetDoorRegistry(doors)
	s := newTestSession(input)
	t.Cleanup(func() { resetSessionIH(s) })
	c := &cmdCtx{e: e, s: s, terminal: newTestTerminal(s), currentUser: &user.User{Handle: "Caller", AccessLevel: 10}, nodeNumber: 1, sessionStartTime: time.Now(), outputMode: ansi.OutputModeCP437, termWidth: 80, termHeight: 24}
	calls := []string{}
	e.RunRegistry["DOOR:"] = func(c *cmdCtx, code string) (*user.User, string, error) {
		calls = append(calls, code)
		return c.currentUser, "", nil
	}
	return c, s, &calls
}

func TestDoorMenuSelectionAndReturn(t *testing.T) {
	for _, tc := range []struct {
		mode, input string
		want        []string
	}{{"list", "12\rD02\rq", []string{"D12", "D02"}}, {"lightbar", "\x1b[B\r\rq", []string{"D02", "D02"}}, {"lightbar", "\x1b[F\rq", []string{"D30"}}, {"list", "]1\rq", []string{"D01"}}} {
		t.Run(tc.mode+tc.input, func(t *testing.T) {
			c, _, calls := doorMenuHarness(t, tc.mode, tc.input, 30)
			_, next, err := runDoorMenu(c, "")
			if err != nil || next != "" {
				t.Fatalf("%q %v", next, err)
			}
			if !reflect.DeepEqual(*calls, tc.want) {
				t.Fatalf("got %v want %v", *calls, tc.want)
			}
		})
	}
}

func TestDoorMenuCategoryBackAndDirectAccess(t *testing.T) {
	c, s, calls := doorMenuHarness(t, "list", "1\r1\rqq", 1)
	cfg := c.e.GetServerConfig()
	cfg.DoorCategories = []config.DoorCategory{{Code: "GAMES", Name: "Games"}}
	c.e.SetServerConfig(cfg)
	doors := c.e.DoorRegistry()
	d := doors["D01"]
	d.Category = "GAMES"
	doors["D01"] = d
	c.e.SetDoorRegistry(doors)
	if _, _, err := runDoorMenu(c, ""); err != nil {
		t.Fatal(err)
	}
	plain := ansi.StripAnsi(s.output())
	if len(*calls) != 1 || strings.Count(plain, "Main > Doors") != 2 || !strings.Contains(plain, "Main > Games") {
		t.Fatalf("calls %v output %q", *calls, s.output())
	}
	cfg.DoorCategories[0].MinAccessLevel = 100
	c.e.SetServerConfig(cfg)
	if _, _, err := runDoorMenu(c, "GAMES"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.output(), "Denied") {
		t.Fatal("direct category bypassed access")
	}
}

func TestDoorMenuLaunchErrorsAndDisconnect(t *testing.T) {
	for _, tc := range []struct {
		err   error
		next  string
		input string
	}{{errors.New("launch failed"), "", "\rq"}, {io.EOF, "", "\r"}, {nil, "LOGOFF", "\r"}} {
		c, s, _ := doorMenuHarness(t, "lightbar", tc.input, 1)
		c.e.RunRegistry["DOOR:"] = func(c *cmdCtx, _ string) (*user.User, string, error) { return c.currentUser, tc.next, tc.err }
		_, next, err := runDoorMenu(c, "")
		if next != tc.next {
			t.Fatal(next)
		}
		if errors.Is(tc.err, io.EOF) {
			if !errors.Is(err, io.EOF) {
				t.Fatal(err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
		if tc.err != nil && !errors.Is(tc.err, io.EOF) && !strings.Contains(s.output(), "launch failed") {
			t.Fatal("missing launch error")
		}
	}
}

func TestDoorMenuRechecksAccessAfterInput(t *testing.T) {
	c, s, calls := doorMenuHarness(t, "lightbar", "\rq", 1)
	s.whenOutput("Selection", func() {
		doors := c.e.DoorRegistry()
		d := doors["D01"]
		d.MinAccessLevel = 100
		doors["D01"] = d
		c.e.SetDoorRegistry(doors)
	})
	if _, _, err := runDoorMenu(c, ""); err != nil {
		t.Fatal(err)
	}
	if len(*calls) > 0 {
		t.Fatal("launched revoked door")
	}
}

func TestDoorMenuMNUAccessAndDispatch(t *testing.T) {
	for _, action := range []string{"DOORMENU", "RUN:DOORMENU", "DOORMENU:GAMES", "RUN:DOORMENU:GAMES", "RUN:DOORMENU GAMES"} {
		c, _, _ := doorMenuHarness(t, "list", "q", 1)
		seen := "unset"
		c.e.RunRegistry["DOORMENU"] = func(_ *cmdCtx, args string) (*user.User, string, error) { seen = args; return c.currentUser, "", nil }
		kind, _, _, _ := c.e.executeCommandAction(action, c.s, c.terminal, nil, c.currentUser, 1, time.Now(), c.outputMode, 80, 24)
		want := ""
		if strings.Contains(action, "GAMES") {
			want = "GAMES"
		}
		if seen != want || kind != "CONTINUE" {
			t.Fatalf("%s: %s %q", action, kind, seen)
		}
	}
	c, s, _ := doorMenuHarness(t, "list", "", 1)
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "mnu"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "mnu", "DOORMENU.MNU"), []byte(`{"ACS":"s100","FALLBACK":"MAIN"}`), 0644); err != nil {
		t.Fatal(err)
	}
	c.e.MenuSetPath = root
	if _, next, err := runDoorMenu(c, ""); err != nil || next != "GOTO:MAIN" {
		t.Fatalf("%q %v", next, err)
	}
	if !strings.Contains(s.output(), "Denied") {
		t.Fatal("no denied message")
	}
}

func TestDoorMenuResizeAfterLaunch(t *testing.T) {
	c, s, calls := doorMenuHarness(t, "lightbar", "30\r\rq", 60)
	// No PTY: preferences supply dimensions when no session size is known.
	c.termWidth, c.termHeight = 0, 0
	c.currentUser.ScreenHeight = 24
	c.e.SessionRegistry = session.NewSessionRegistry()
	node := &session.BbsSession{NodeID: 1, ID: 1, Width: 80, Height: 24}
	c.e.SessionRegistry.Register(node)
	original := c.e.RunRegistry["DOOR:"]
	c.e.RunRegistry["DOOR:"] = func(c *cmdCtx, code string) (*user.User, string, error) {
		node.Mutex.Lock()
		node.Height = 50
		node.Mutex.Unlock()
		return original(c, code)
	}
	if _, _, err := runDoorMenu(c, ""); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*calls, []string{"D30", "D30"}) {
		t.Fatal(*calls)
	}
	output := stripAreaAnsi(s.output())
	if !strings.Contains(output, "Page 1 of 5") || !strings.Contains(output, "Page 1 of 2") {
		t.Fatalf("missing resized pagination: %s", output)
	}
}

func TestDoorMenuPromptAndColors(t *testing.T) {
	c, s, _ := doorMenuHarness(t, "lightbar", "q", 1)
	root := t.TempDir()
	for _, dir := range []string{"mnu", "templates", "bar"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		"mnu/DOORMENU.MNU":       `{"TITLE":"Custom Doors","CLR":false,"USEPROMPT":true,"PROMPT1":"Caller |UH","PROMPT2":"Your choice"}`,
		"templates/DOORMENU.TOP": "^TI",
		"templates/DOORMENU.MID": "|12^ID ^NA ^DS",
		"templates/DOORMENU.BOT": "^PG/^PT",
		"bar/DOORMENUHI.BAR":     "0,0,31,2,*,*,Highlight\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	c.e.MenuSetPath = root
	if _, _, err := runDoorMenu(c, ""); err != nil {
		t.Fatal(err)
	}
	out := s.output()
	if strings.Contains(out, ansi.ClearScreen()) || !strings.Contains(out, "Caller Caller") || !strings.Contains(out, "Your choice") || !strings.Contains(out, "Custom Doors") || !strings.Contains(out, colorCodeToAnsi(31)) {
		t.Fatalf("unexpected rendering %q", out)
	}
}

func TestDoorMenuCategorySnapshotsAreOwned(t *testing.T) {
	e := &MenuExecutor{}
	cfg := config.ServerConfig{DoorCategories: []config.DoorCategory{{Code: "GAMES", Name: "Games"}}}
	e.SetServerConfig(cfg)
	cfg.DoorCategories[0].Name = "caller mutated"
	got := e.GetServerConfig()
	if got.DoorCategories[0].Name != "Games" {
		t.Fatal("store retained caller slice")
	}
	got.DoorCategories[0].Name = "reader mutated"
	if e.GetServerConfig().DoorCategories[0].Name != "Games" {
		t.Fatal("reader changed snapshot")
	}
}

func TestDoorMenuBrokenCategoryOverrideDoesNotFallBack(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "templates"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "templates", "DOORMENU.TOP"), []byte("generic"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(root, "templates", "DOORMENU_GAMES.TOP")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	e := &MenuExecutor{MenuSetPath: root}
	if b, err := e.doorMenuTemplate("GAMES", "TOP", false); err == nil {
		t.Fatalf("broken explicit override fell back to %q", b)
	}
}

func TestDoorMenuRenderedPagesFitTerminal(t *testing.T) {
	for _, height := range []int{24, 50} {
		for _, mode := range []string{"list", "lightbar"} {
			t.Run(fmt.Sprintf("%s/%d", mode, height), func(t *testing.T) {
				c, s, _ := doorMenuHarness(t, mode, "q", 100)
				c.termHeight = height
				if _, _, err := runDoorMenu(c, ""); err != nil {
					t.Fatal(err)
				}
				rows, _ := ansi.ArtGeometry([]byte(s.output()), 80)
				if rows >= height {
					t.Fatalf("rendered page reaches row %d on %d-row terminal (must reserve bottom row)", rows, height)
				}
			})
		}
	}
}

// Paging help is noise when every door fits on one screen: header and footer
// lines that show the page number or count appear only with several pages.
func TestDoorMenuPagingHelpOnlyWithSeveralPages(t *testing.T) {
	for _, tc := range []struct {
		doors int
		want  bool
	}{{3, false}, {100, true}} {
		c, s, _ := doorMenuHarness(t, "lightbar", "q", tc.doors)
		if _, _, err := runDoorMenu(c, ""); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(s.output(), "Page"); got != tc.want {
			t.Errorf("%d doors: paging help shown=%v, want %v\n%q", tc.doors, got, tc.want, s.output())
		}
	}
	if got := doorMenuDropPaging("head\r\nPage ^PG of ^PT\r\nfoot"); got != "head\r\nfoot" {
		t.Errorf("doorMenuDropPaging = %q", got)
	}
}

// withDoorColumns sets the harness's global column count.
func withDoorColumns(c *cmdCtx, n int) {
	cfg := c.e.GetServerConfig()
	cfg.DoorMenuColumns = n
	c.e.SetServerConfig(cfg)
}

// Entries run down each column, and a page that is not full splits evenly:
// seven doors in two columns are four rows, D01 beside D05.
func TestDoorMenuColumnsLayout(t *testing.T) {
	c, s, _ := doorMenuHarness(t, "list", "q", 7)
	withDoorColumns(c, 2)
	if _, _, err := runDoorMenu(c, ""); err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, l := range strings.Split(ansi.StripAnsi(s.output()), "\r\n") {
		if strings.Contains(l, "Door D") {
			rows = append(rows, l)
		}
		if ansi.VisibleLength(strings.TrimRight(l, "\r")) > 79 {
			t.Errorf("line reaches the last column: %q", l)
		}
	}
	if len(rows) != 4 || !strings.Contains(rows[0], "D01") || !strings.Contains(rows[0], "D05") || strings.Contains(rows[3], "D08") {
		t.Fatalf("unexpected column layout:\n%s", strings.Join(rows, "\n"))
	}
}

// Left and Right move between columns on the same row; Right from a row the
// shorter last column lacks lands on the last entry.
func TestDoorMenuColumnsArrowKeys(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"\x1b[C\r", "D05"},
		{"\x1b[C\x1b[D\r", "D01"},
		{"\x1b[B\x1b[B\x1b[B\x1b[C\r", "D07"},
		{"\x1b[C\x1b[C\r", "D05"},
		{"\x1b[D\r", "D01"},
	} {
		c, _, calls := doorMenuHarness(t, "lightbar", tc.input+"q", 7)
		withDoorColumns(c, 2)
		if _, _, err := runDoorMenu(c, ""); err != nil {
			t.Fatal(err)
		}
		if len(*calls) != 1 || (*calls)[0] != tc.want {
			t.Errorf("%q: launched %v, want %s", tc.input, *calls, tc.want)
		}
	}
}

// Moving the bar within a page repaints the two cells involved instead of
// clearing and redrawing the screen; changing page still redraws it.
func TestDoorMenuLightbarRepaintsInPlace(t *testing.T) {
	for _, tc := range []struct {
		input  string
		clears int
	}{{"\x1b[B\x1b[B\x1b[Aq", 1}, {"]q", 2}} {
		c, s, _ := doorMenuHarness(t, "lightbar", tc.input, 30)
		if _, _, err := runDoorMenu(c, ""); err != nil {
			t.Fatal(err)
		}
		out := s.output()
		if got := strings.Count(out, ansi.ClearScreen()); got != tc.clears {
			t.Errorf("%q: %d screen clears, want %d", tc.input, got, tc.clears)
		}
		if tc.clears == 1 && !strings.Contains(out, ansi.SaveCursor()+ansi.MoveCursor(8, 1)) {
			t.Errorf("%q: no in-place repaint of the first row", tc.input)
		}
	}
}

func TestDoorMenuFitColumns(t *testing.T) {
	for _, tc := range []struct{ cols, width, want int }{{2, 80, 2}, {4, 80, 4}, {4, 77, 4}, {4, 76, 3}, {4, 40, 2}, {4, 38, 1}, {1, 80, 1}, {3, 10, 1}} {
		if got := doorMenuFitColumns(tc.cols, tc.width); got != tc.want {
			t.Errorf("doorMenuFitColumns(%d, %d) = %d, want %d", tc.cols, tc.width, got, tc.want)
		}
	}
}

// A header of full-width lines separated by bare LFs, like the block-bar art
// sysops draw, must not throw the in-place repaint off: entries start on the
// row right after the header.
func TestDoorMenuRepaintBelowWideHeader(t *testing.T) {
	c, s, _ := doorMenuHarness(t, "lightbar", "\x1b[Bq", 3)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "templates"), 0755); err != nil {
		t.Fatal(err)
	}
	header := strings.Repeat("=", 78) + "\n" + strings.Repeat("-", 41) + "\n" + strings.Repeat("=", 78) + "\n  #   Code   Door\n"
	if err := os.WriteFile(filepath.Join(root, "templates", "DOORMENU.TOP"), []byte(header), 0644); err != nil {
		t.Fatal(err)
	}
	shipped := c.e.MenuSetPath
	c.e.MenuSetPath = root
	for _, name := range []string{"mnu/DOORMENU.MNU", "templates/DOORMENU.MID", "templates/DOORMENU.BOT"} {
		b, err := os.ReadFile(filepath.Join(shipped, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), b, 0644); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := runDoorMenu(c, ""); err != nil {
		t.Fatal(err)
	}
	// Four header rows: the first entry is row 5, the second row 6.
	if out := s.output(); !strings.Contains(out, ansi.MoveCursor(5, 1)) || !strings.Contains(out, ansi.MoveCursor(6, 1)) {
		t.Fatalf("repaint not on rows 5 and 6:\n%q", out)
	}
}

func TestDoorMenuShippedBar(t *testing.T) {
	c, s, _ := doorMenuHarness(t, "lightbar", "q", 3)
	if _, _, err := runDoorMenu(c, ""); err != nil {
		t.Fatal(err)
	}
	out := s.output()
	lines := strings.Split(out, "\n")
	if len(lines) < 6 {
		t.Fatal("incomplete header")
	}
	for i, line := range lines[:5] {
		if _, width := ansi.ArtGeometry([]byte(strings.TrimRight(line, "\r")), 80); width != 79 {
			t.Errorf("header row %d ends at column %d, want 79", i+1, width)
		}
	}
	if !strings.Contains(out, colorCodeToAnsi(63)) || !strings.Contains(out, colorCodeToAnsi(7)) {
		t.Fatal("expected white on cyan selection and grey on black rows")
	}
}

func useInheritedDoorBar(t *testing.T, c *cmdCtx) {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"templates", "mnu"} {
		if err := os.CopyFS(filepath.Join(root, dir), os.DirFS(filepath.Join(c.e.MenuSetPath, dir))); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "bar"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bar", "DOORMENUHI.BAR"), []byte("INHERIT\n"), 0644); err != nil {
		t.Fatal(err)
	}
	c.e.MenuSetPath = root
}

func TestDoorMenuHighlightFollowsTheme(t *testing.T) {
	c, s, _ := doorMenuHarness(t, "lightbar", "q", 3)
	useInheritedDoorBar(t, c)
	c.e.SetTheme(config.ThemeConfig{YesNoHighlightColor: 47})
	if _, _, err := runDoorMenu(c, ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.output(), colorCodeToAnsi(47)) {
		t.Fatalf("highlight does not use the theme colour:\n%q", s.output())
	}
}

// The column heading follows the layout: the one-column heading once, or
// the column heading over each column in use.
func TestDoorMenuHeadingFollowsLayout(t *testing.T) {
	for _, tc := range []struct {
		cols       int
		want, miss string
	}{{1, "  #   Code              Door", " #   Door"}, {2, " #   Door", "Code"}} {
		c, s, _ := doorMenuHarness(t, "list", "q", 7)
		withDoorColumns(c, tc.cols)
		if _, _, err := runDoorMenu(c, ""); err != nil {
			t.Fatal(err)
		}
		out := ansi.StripAnsi(s.output())
		var heading string
		for _, l := range strings.Split(out, "\r\n") {
			if strings.Contains(l, "#") {
				heading = l
				break
			}
		}
		if !strings.Contains(heading, tc.want) || (tc.cols > 1 && strings.Count(heading, tc.want) != tc.cols) || strings.Contains(heading, tc.miss) {
			t.Errorf("%d columns: heading %q", tc.cols, heading)
		}
	}
}

// Categories are picked by number or bar; their codes are not shown.
func TestDoorMenuCategoryPickerHidesCodes(t *testing.T) {
	c, s, _ := doorMenuHarness(t, "list", "q", 2)
	cfg := c.e.GetServerConfig()
	cfg.DoorCategories = []config.DoorCategory{{Code: "GAMES", Name: "Fun Things"}}
	c.e.SetServerConfig(cfg)
	doors := c.e.DoorRegistry()
	d := doors["D01"]
	d.Category = "GAMES"
	doors["D01"] = d
	c.e.SetDoorRegistry(doors)
	if _, _, err := runDoorMenu(c, ""); err != nil {
		t.Fatal(err)
	}
	out := ansi.StripAnsi(s.output())
	if !strings.Contains(out, "Fun Things") || strings.Contains(out, "GAMES") || strings.Contains(out, "Code") {
		t.Fatalf("category picker shows codes:\n%s", out)
	}
}

// TestDoorMenuReloadsMNUAfterLaunch pins the MNU hot reload: an edit made
// while a caller is in a door (here a tighter ACS and a fallback) applies
// when they return, instead of the menu running on the file it first read.
func TestDoorMenuReloadsMNUAfterLaunch(t *testing.T) {
	c, s, calls := doorMenuHarness(t, "lightbar", "\r\rq", 1)
	root := filepath.Join(t.TempDir(), "menus", "v3")
	if err := os.CopyFS(root, os.DirFS(c.e.MenuSetPath)); err != nil {
		t.Fatal(err)
	}
	c.e.MenuSetPath = root
	launch := c.e.RunRegistry["DOOR:"]
	c.e.RunRegistry["DOOR:"] = func(c *cmdCtx, code string) (*user.User, string, error) {
		mnu := filepath.Join(root, "mnu", "DOORMENU.MNU")
		if err := os.WriteFile(mnu, []byte(`{"TITLE":"Doors","ACS":"s100","FALLBACK":"MAIN"}`), 0644); err != nil {
			t.Fatal(err)
		}
		return launch(c, code)
	}
	_, next, err := runDoorMenu(c, "")
	if err != nil || next != "GOTO:MAIN" {
		t.Fatalf("next=%q err=%v, want GOTO:MAIN", next, err)
	}
	if !reflect.DeepEqual(*calls, []string{"D01"}) {
		t.Errorf("launches = %v, want only the first", *calls)
	}
	if !strings.Contains(s.output(), "Denied") {
		t.Error("no denied message after the MNU tightened")
	}
}

// TestDoorMenuNoPagingAtOnePageBoundary pins that the paging lines are not
// what pushes a list onto a second page: the largest list that fits with
// the paging lines dropped is drawn on one page, without them.
func TestDoorMenuNoPagingAtOnePageBoundary(t *testing.T) {
	fits := func(n int) (onePage bool, out string) {
		c, s, _ := doorMenuHarness(t, "list", "q", n)
		if _, _, err := runDoorMenu(c, ""); err != nil {
			t.Fatal(err)
		}
		out = s.output()
		if strings.Count(ansi.StripAnsi(out), "[Q/ESC] Back") != 1 || strings.Contains(out, "Quit / Back") {
			t.Fatalf("%d doors: expected one Back hint in the header", n)
		}
		return !strings.Contains(out, "Page") && strings.Contains(out, fmt.Sprintf("D%02d", n)), out
	}
	n := 1
	for ok, _ := fits(n + 1); ok; ok, _ = fits(n + 1) {
		n++
	}
	// The stock 24-row layout keeps the quit reminder even when the page
	// count is dropped, leaving 14 rows for one-line doors.
	if n != 14 {
		_, out := fits(n + 1)
		t.Fatalf("largest one-page list = %d doors, want 14; %d doors drew:\n%q", n, n+1, out)
	}
	for _, count := range []int{n, n + 1} {
		_, out := fits(count)
		if rows, _ := ansi.ArtGeometry([]byte(out), 80); rows >= 24 {
			t.Errorf("%d-door page reaches row %d, want below 24", count, rows)
		}
	}
}

// The door menu's highlight follows a changed lightbarSelected, and a
// DOORMENUHI.BAR still wins over it, for the highlight and the rows.
func TestDoorMenuHighlightUnderChangedRole(t *testing.T) {
	theme := config.ThemeConfig{YesNoHighlightColor: 31, LightbarSelected: config.SetColor(78)}
	c, s, _ := doorMenuHarness(t, "lightbar", "q", 3)
	useInheritedDoorBar(t, c)
	c.e.SetTheme(theme)
	if _, _, err := runDoorMenu(c, ""); err != nil {
		t.Fatal(err)
	}
	if out := s.output(); !strings.Contains(out, colorCodeToAnsi(78)) || strings.Contains(out, colorCodeToAnsi(31)) {
		t.Errorf("highlight did not follow lightbarSelected:\n%q", out)
	}

	c, s, _ = doorMenuHarness(t, "lightbar", "q", 3)
	c.e.SetTheme(theme)
	set := t.TempDir()
	stock := c.e.MenuSetPath
	for _, dir := range []string{"mnu", "templates"} {
		if err := os.Symlink(filepath.Join(stock, dir), filepath.Join(set, dir)); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}
	if err := os.Mkdir(filepath.Join(set, "bar"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(set, "bar", "DOORMENUHI.BAR"), []byte("0,0,47,2,*,*,Highlight\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c.e.MenuSetPath = set
	if _, _, err := runDoorMenu(c, ""); err != nil {
		t.Fatal(err)
	}
	if out := s.output(); !strings.Contains(out, colorCodeToAnsi(47)) || !strings.Contains(out, colorCodeToAnsi(2)) || strings.Contains(out, colorCodeToAnsi(78)) {
		t.Errorf("DOORMENUHI.BAR did not win over lightbarSelected:\n%q", out)
	}
}

func TestDoorSearchMatchesVisibleFieldsAndExcludesRestrictedGroups(t *testing.T) {
	cfg := config.ServerConfig{DoorMenuSort: "code", DoorCategories: []config.DoorCategory{{Code: "G", Name: "Arcade"}, {Code: "PRIVATE", ACS: "DENY"}, {Code: "ADMIN", MinAccessLevel: 100}}}
	doors := map[string]config.DoorConfig{
		"ZZ": {Name: "Night Flight", Description: "Space pilot", Category: "G"},
		"AA": {Name: "Chess", Category: "G"},
		"BB": {Name: "Space", Category: "MISSING"},
		"CC": {Name: "Space", Hidden: true},
		"DD": {Name: "Space", MinAccessLevel: 100},
		"EE": {Name: "Space", ACS: "DENY"},
		"FF": {Name: "Space", Category: "PRIVATE"},
		"GG": {Name: "Space", Category: "ADMIN"},
	}
	for q, want := range map[string]string{"FLiG": "ZZ", "zz": "ZZ", "space": "BB,ZZ", "CaDe": "AA,ZZ", "misc": "BB", "missing": ""} {
		got := searchDoorEntries(doors, cfg, q, 10, func(s string) bool { return s != "DENY" }, "Misc")
		if codes := strings.Join(doorMenuCodes(got), ","); codes != want {
			t.Errorf("search %q got %s want %s", q, codes, want)
		}
	}
}

func TestDoorSearchLaunchAndBackFromAnotherCategory(t *testing.T) {
	for _, mode := range []string{"list", "lightbar"} {
		c, s, calls := doorMenuHarness(t, mode, "/nothing\r/d02\r1\rq1\rq", 2)
		cfg := c.e.GetServerConfig()
		cfg.DoorCategories = []config.DoorCategory{{Code: "G", Name: "Games"}}
		c.e.SetServerConfig(cfg)
		doors := c.e.DoorRegistry()
		d := doors["D01"]
		d.Category = "G"
		doors["D01"] = d
		c.e.SetDoorRegistry(doors)
		c.e.SetStrings(config.StringsConfig{DoorMenuSearchPrompt: "Find:", DoorMenuNoMatches: "No hits", DoorMenuSearch: "Matches"})
		_, _, err := runDoorMenu(c, "G")
		if err != nil || strings.Join(*calls, ",") != "D02,D01" || strings.Count(s.output(), "Find:") != 2 || !strings.Contains(s.output(), "No hits") {
			t.Fatalf("%s: %v %v %q", mode, err, *calls, s.output())
		}
	}
}

func TestDoorSearchDirectCommandAndCancel(t *testing.T) {
	for input, want := range map[string]string{" d03 \r\rq": "D03", "\r": "", "\x1b": ""} {
		c, _, calls := doorMenuHarness(t, "lightbar", input, 5)
		c.e.RunRegistry["DOORMENU"] = runDoorMenu
		kind, _, _, failed := c.e.executeCommandAction("DOORMENU:@SEARCH", c.s, c.terminal, nil, c.currentUser, 1, time.Now(), c.outputMode, 80, 24)
		if failed || kind != "CONTINUE" || strings.Join(*calls, ",") != want {
			t.Errorf("%q: %s %v %v", input, kind, failed, *calls)
		}
	}
}

func TestDoorSearchFromLastPageRestoresLightbarSelection(t *testing.T) {
	c, _, calls := doorMenuHarness(t, "lightbar", "\x1b[F/d01\r\rq\rq", 40)
	_, _, err := runDoorMenu(c, "")
	if err != nil || strings.Join(*calls, ",") != "D01,D40" {
		t.Fatalf("calls %v err %v", *calls, err)
	}
}

func TestDoorSearchFoldsGreekFinalSigma(t *testing.T) {
	for _, tc := range []struct{ name, query string }{{"ΤΕΤΡΙΣ", "τετρις"}, {"τετρις", "ΡΙΣ"}, {"τετρισ", "ρις"}} {
		doors := map[string]config.DoorConfig{"GAME": {Name: tc.name}}
		got := searchDoorEntries(doors, config.ServerConfig{}, tc.query, 10, func(string) bool { return true }, "Other")
		if len(got) != 1 {
			t.Errorf("%q failed to find %q", tc.query, tc.name)
		}
	}
}

func TestDoorSearchRestoresDoorAfterRegistryReload(t *testing.T) {
	for _, tc := range []struct{ removed, want string }{{"D01", "D02"}, {"D02", "D03"}} {
		c, _, calls := doorMenuHarness(t, "lightbar", "\x1b[B/d03\r/d04\r\rq\rq", 4)
		launch := c.e.RunRegistry["DOOR:"]
		c.e.RunRegistry["DOOR:"] = func(c *cmdCtx, code string) (*user.User, string, error) {
			doors := c.e.DoorRegistry()
			delete(doors, tc.removed)
			c.e.SetDoorRegistry(doors)
			return launch(c, code)
		}
		if _, _, err := runDoorMenu(c, ""); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(*calls, ","); got != "D04,"+tc.want {
			t.Errorf("removed %s: calls %s, want D04,%s", tc.removed, got, tc.want)
		}
	}
}

// TestShippedDoorCategories exercises the fresh-install picker before and
// after a sysop adds the first game.
func TestShippedDoorCategories(t *testing.T) {
	dir := filepath.Join("..", "..", "templates", "configs")
	cfg, err := config.LoadServerConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	doors, err := config.LoadDoors(filepath.Join(dir, "doors.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DoorMenuMode != "lightbar" || cfg.DoorMenuColumns != 2 || cfg.DoorMenuSort != "name" {
		t.Errorf("unexpected picker defaults: %s, %d columns, sort %s", cfg.DoorMenuMode, cfg.DoorMenuColumns, cfg.DoorMenuSort)
	}
	check := func(category string, want ...string) {
		t.Helper()
		entries := buildDoorMenuEntries(doors, cfg, category, 25, func(acs string) bool { return acs == "" || acs == "*" }, "Other")
		if got := doorMenuCodes(entries); !reflect.DeepEqual(got, want) {
			t.Errorf("category %q lists %v, want %v", category, got, want)
		}
	}
	check("", "COMMUNITY", "INFO", "EXAMPLES")
	check("COMMUNITY", "VOTING")
	check("INFO", "LAST10", "STATS", "USERSTATS")
	check("EXAMPLES", "HELLO")
	doors["GAME"] = config.DoorConfig{Name: "Example game", Category: "GAMES"}
	check("", "COMMUNITY", "GAMES", "INFO", "EXAMPLES")
	check("GAMES", "GAME")
}
