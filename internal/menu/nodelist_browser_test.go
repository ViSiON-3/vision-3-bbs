package menu

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/editor/testterm"
	"github.com/ViSiON-3/vision-3-bbs/internal/ftn"
	"github.com/gliderlabs/ssh"
	"golang.org/x/term"
)

const testNodelist = `;A fsxNet Nodelist for Friday, October 2, 2026 -- Day number 275 : 59569
Zone,21,fsxNet_ZC,Dunedin_NZL,Paul_Hayton,-Unpublished-,300,CM,INA:zc.example.org,IBN
Host,1,Net_One,Dunedin_NZL,Paul_Hayton,-Unpublished-,300
Host,4,Net_Four,Springfield_USA,Cy,-Unpublished-,300
Hub,100,Hub_One,Springfield_USA,Ed,-Unpublished-,300
,158,Example_BBS,Springfield_USA,Jane_Sysop,-Unpublished-,300,CM,INA:bbs.example.com,IBN:24555
Down,159,Gone_BBS,Ogdenville,Flo,-Unpublished-,300
`

// nodelistBoard is a board with nodelists compiled from texts, by network.
func nodelistBoard(t *testing.T, texts map[string]string) *menuEnv {
	t.Helper()
	env := newMenuEnv(t)
	dir := t.TempDir()
	for network, text := range texts {
		nl, err := ftn.ParseNodelist(strings.NewReader(text))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := ftn.SaveCompiledNodelist(dir, network, ftn.CompileNodelist(nl, network, "TEST"), false); err != nil {
			t.Fatal(err)
		}
	}
	env.e.Nodelists = ftn.NewNodelistIndex(dir)
	return env
}

// hangupSession is a caller who types keys and hangs up, so the screen is
// left as the last key left it.
type hangupSession struct {
	ssh.Session // nil; supplies the rest of the interface
	*testterm.Term
	keys *strings.Reader
}

func (s *hangupSession) Read(p []byte) (int, error)              { return s.keys.Read(p) }
func (s *hangupSession) Write(p []byte) (int, error)             { return s.Term.Write(p) }
func (s *hangupSession) Pty() (ssh.Pty, <-chan ssh.Window, bool) { return ssh.Pty{}, nil, false }

// browse types keys in the browser and returns the screen they leave, and
// whether the browser was still open. The screen must never have scrolled or
// wrapped, or been sent a sequence a terminal wouldn't know.
func browse(t *testing.T, env *menuEnv, args, keys string) (screen *testterm.Term, open bool) {
	t.Helper()
	var opts []testterm.Option
	if env.outputMode == ansi.OutputModeCP437 {
		opts = append(opts, testterm.CP437())
	}
	screen = testterm.New(80, 24, opts...)
	sess := &hangupSession{Term: screen, keys: strings.NewReader(keys)}
	SetSessionOutputMode(sess, env.outputMode)
	t.Cleanup(func() { resetSessionIH(sess); ClearSessionOutputMode(sess) })
	_, next, err := runNodelist(&cmdCtx{e: env.e, s: sess, terminal: term.NewTerminal(sess, ""), userManager: env.um,
		currentUser: env.um.GetAllUsers()[0], nodeNumber: 1, outputMode: env.outputMode, termWidth: 80, termHeight: 24}, args)
	open = errors.Is(err, io.EOF)
	if err != nil && !open {
		t.Fatal(err)
	}
	if open != (next == "LOGOFF") {
		t.Errorf("next = %q with the browser open: %v", next, open)
	}
	if d := append(screen.Doubts(), screen.Unhandled()...); len(d) > 0 {
		t.Errorf("keys %q: %v\n%s", keys, d, screen.Snapshot())
	}
	return screen, open
}

// browseStack types keys in the browser and returns the titles it still has
// open, and how many closed screens its stack still refers to.
func browseStack(t *testing.T, env *menuEnv, network, keys string) (titles []string, kept int) {
	t.Helper()
	sess := &hangupSession{Term: testterm.New(80, 24), keys: strings.NewReader(keys)}
	t.Cleanup(func() { resetSessionIH(sess) })
	b := &nodelistBrowser{c: &cmdCtx{e: env.e, s: sess, terminal: term.NewTerminal(sess, ""), userManager: env.um,
		currentUser: env.um.GetAllUsers()[0], nodeNumber: 1, outputMode: env.outputMode, termWidth: 80, termHeight: 24}}
	b.stack = screens(b.zonesScreen(network))
	if err := b.run(); err != nil && !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	for _, scr := range b.stack {
		titles = append(titles, scr.title)
	}
	for _, scr := range b.stack[len(b.stack):cap(b.stack)] {
		if scr != nil {
			kept++
		}
	}
	return titles, kept
}

func wantOnScreen(t *testing.T, screen *testterm.Term, want ...string) {
	t.Helper()
	shown := screen.Snapshot()
	for _, w := range want {
		if !strings.Contains(shown, w) {
			t.Errorf("%q is not on the screen:\n%s", w, shown)
		}
	}
}

// Enter goes down from the networks to one system, and Esc back up to where
// the caller was.
func TestNodelistBrowserLevels(t *testing.T) {
	env := nodelistBoard(t, map[string]string{"fsxnet": testNodelist, "tqwnet": strings.ReplaceAll(testNodelist, "21,", "1337,")})
	for _, tc := range []struct {
		keys string
		want []string
	}{
		{"", []string{"Nodelists", "fsxnet", "Oct 2, 2026", "275", "tqwnet"}},
		{"\r", []string{"fsxnet Oct 2, 2026 (day 275)", "21:", "fsxNet ZC"}},
		{"\r\r", []string{"fsxnet 21: fsxNet ZC", "21:21", "21:1", "Net One", "21:4", "Net Four", "Host"}},
		{"\r\r" + keyDown + keyDown + "\r", []string{"fsxnet 21:4 Net Four", "21:4/0", "21:4/100          Hub One", "21:4/158            Example BBS", "Jane Sysop", "Down"}},
		{"\r\r" + keyDown + keyDown + "\r" + keyDown + keyDown + "\r", []string{
			"21:4/158 Example BBS", "Springfield USA", "Jane Sysop", "21:4/100 Hub One",
			"Internet  bbs.example.com", "BinkP  port 24555", "around the clock", "CM INA:bbs.example.com IBN:24555", "Points are not listed"}},
		{"\r\r" + keyDown + keyDown + "\r" + keyDown + keyDown + "\r" + keyDown + keyDown + "\r" + keyEsc + keyEsc, []string{"fsxnet 21: fsxNet ZC", "Net One"}},
		{keyDown + "\r", []string{"tqwnet Oct 2, 2026", "1337:"}},
	} {
		screen, open := browse(t, env, "", tc.keys)
		if !open {
			t.Errorf("keys %q closed the browser", tc.keys)
		}
		wantOnScreen(t, screen, tc.want...)
	}
	for _, keys := range []string{keyEsc, "\r" + keyEsc + keyEsc, "\r\r\r\rq"} {
		if _, open := browse(t, env, "", keys); open {
			t.Errorf("keys %q left the browser open", keys)
		}
	}
}

// An argument starts in one network, and Esc from its zones leaves.
func TestNodelistBrowserOneNetwork(t *testing.T) {
	env := nodelistBoard(t, map[string]string{"fsxnet": testNodelist})
	screen, _ := browse(t, env, "FSXnet", "")
	wantOnScreen(t, screen, "21:", "fsxNet ZC")
	if _, open := browse(t, env, "fsxnet", keyEsc); open {
		t.Error("Esc left the browser open")
	}
}

func TestNodelistBrowserNothingToShow(t *testing.T) {
	for name, tc := range map[string]struct {
		texts map[string]string
		args  string
	}{
		"no nodelists":    {nil, ""},
		"unknown network": {map[string]string{"fsxnet": testNodelist}, "othernet"},
	} {
		env := nodelistBoard(t, tc.texts)
		if out := env.runCmd("NODELIST", env.um.GetAllUsers()[0], tc.args, "\r").text(); !strings.Contains(out, "No nodelists available.") {
			t.Errorf("%s: %q", name, out)
		}
	}
	env := newMenuEnv(t)
	env.e.Nodelists = nil
	if out := env.runCmd("NODELIST", env.um.GetAllUsers()[0], "", "\r").text(); !strings.Contains(out, "No nodelists available.") {
		t.Errorf("no index: %q", out)
	}
}

func TestNodelistBrowserSearch(t *testing.T) {
	env := nodelistBoard(t, map[string]string{
		"fsxnet": testNodelist,
		"tqwnet": strings.ReplaceAll(strings.ReplaceAll(testNodelist, "Zone,21,", "Zone,1337,"), "Jane_Sysop", "Joe"),
		"alsofs": testNodelist,
	})
	for _, tc := range []struct {
		name, args, keys string
		want             []string
	}{
		{"text in every network", "", "sexample bbs\r", []string{"Search: example bbs", "21:4/158", "1337:4/158", "Joe"}},
		{"text in one network", "fsxnet", "/EXAMPLE\r", []string{"Search: EXAMPLE", "21:4/158", "Jane Sysop"}},
		{"a result shows its hub", "fsxnet", "sexample\r\r", []string{"21:4/158 Example BBS", "Hub  21:4/100 Hub One"}},
		{"an address opens the system", "", "s1337:4/158\r", []string{"1337:4/158 Example BBS", "Network  tqwnet"}},
		{"Esc goes up from there", "", "s1337:4/158\r" + keyEsc, []string{"tqwnet 1337:4 Net Four", "Gone BBS"}},
		{"and up again", "", "s1337:4/158\r" + keyEsc + keyEsc, []string{"tqwnet 1337: fsxNet ZC", "Net One"}},
		{"and back to where it started", "", "s1337:4/158\r" + keyEsc + keyEsc + keyEsc, []string{"Nodelists"}},
		{"part of an address opens the net", "fsxnet", "s21:4/\r", []string{"fsxnet 21:4 Net Four", "Example BBS"}},
		{"a zone", "fsxnet", "s21:\r", []string{"fsxnet 21: fsxNet ZC", "Net One"}},
		{"an address in two networks", "", "s21:4/158\r", []string{"Search: 21:4/158", "Example BBS"}},
		{"no such address", "", "s21:4/999\r", []string{"Nodelists", "Nothing here matches 21:4/999."}},
		{"no such text", "", "snobody|CL\r", []string{"Nothing here matches nobody|CL."}},
		{"given up", "", "sfoo" + keyEsc, []string{"Nodelists", "Search"}},
		{"blank", "", "s\r", []string{"Nodelists", "Search"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			screen, open := browse(t, env, tc.args, tc.keys)
			if !open {
				t.Error("the browser closed")
			}
			wantOnScreen(t, screen, tc.want...)
		})
	}
	// The notice goes with the next key.
	screen, _ := browse(t, env, "", "snobody\r"+keyDown)
	if strings.Contains(screen.Snapshot(), "Nothing here") {
		t.Errorf("notice still shown:\n%s", screen.Snapshot())
	}
}

// Searching again takes the place of the last search and what was opened from
// it, so a caller who keeps searching holds one set of results, and Esc from
// them is back where the searching began.
func TestNodelistBrowserRepeatedSearch(t *testing.T) {
	env := nodelistBoard(t, map[string]string{"fsxnet": testNodelist})
	const zones, zone = "fsxnet Oct 2, 2026 (day 275)", "fsxnet 21: fsxNet ZC"
	for name, tc := range map[string]struct {
		keys string
		want []string
	}{
		"from the results":            {strings.Repeat("/e\r", 50), []string{zones, "Search: e"}},
		"from a result":               {strings.Repeat("/example\r\r", 50) + "/hub\r", []string{zones, "Search: hub"}},
		"addresses":                   {strings.Repeat("/21:4/158\r", 50), []string{zones, zone, "fsxnet 21:4 Net Four", "21:4/158 Example BBS"}},
		"Esc":                         {strings.Repeat("/e\r", 50) + keyEsc, []string{zones}},
		"Esc to a list further down":  {"\r" + strings.Repeat("/e\r", 50) + keyEsc, []string{zones, zone}},
		"no match keeps the results":  {"/example\r/nobody\r", []string{zones, "Search: example"}},
		"given up keeps the results":  {"/example\r/foo" + keyEsc, []string{zones, "Search: example"}},
		"Esc from a result to others": {"/example\r\r" + keyEsc, []string{zones, "Search: example"}},
	} {
		titles, kept := browseStack(t, env, "fsxnet", tc.keys)
		if !slices.Equal(titles, tc.want) {
			t.Errorf("%s: open screens %q, want %q", name, titles, tc.want)
		}
		if kept > 0 {
			t.Errorf("%s: %d closed screens are still held", name, kept)
		}
	}
}

// Text from another system is shown as text: a pipe code in it doesn't clear
// the screen, and an escape sequence doesn't reach the terminal.
func TestNodelistBrowserShowsNodelistTextAsText(t *testing.T) {
	list := &ftn.CompiledNodelist{Nodes: []ftn.CompiledNode{
		{Address: "21:21/0", Status: "Zone", Name: "Top |CL\x1b[2J", Location: "|04Red", Sysop: "\x07Bell"},
		{Address: "21:21/1", Name: strings.Repeat("|", 30), Flags: []string{"INA:|CL\x1b[2J.example"}},
	}}
	dir := t.TempDir()
	if _, _, err := ftn.SaveCompiledNodelist(dir, "badnet", list, false); err != nil {
		t.Fatal(err)
	}
	env := newMenuEnv(t)
	env.e.Nodelists = ftn.NewNodelistIndex(dir)
	screen, _ := browse(t, env, "badnet", "\r\r") // the zone's own net
	wantOnScreen(t, screen, "badnet 21:21 Top |CL[2J", "Top |CL[2J", "|04Red", "Bell")
	if row := screen.Row(5); row != "21:21/1           "+strings.Repeat("|", 22) {
		t.Errorf("a name of pipes is drawn as %q", row)
	}
	screen, _ = browse(t, env, "badnet", "\r\r"+keyDown+"\r")
	wantOnScreen(t, screen, "Internet  |CL[2J.example", "INA:|CL[2J.example")
}

// A big net is paged, and the highlight stays on the system it names.
func TestNodelistBrowserPages(t *testing.T) {
	var text strings.Builder
	text.WriteString("Zone,1,Big,Here,Me,-,300\n")
	for i := 1; i <= 1200; i++ {
		fmt.Fprintf(&text, ",%d,System_%d,Here,Me,-,300\n", i, i)
	}
	for _, mode := range []ansi.OutputMode{ansi.OutputModeUTF8, ansi.OutputModeCP437} {
		env := nodelistBoard(t, map[string]string{"bignet": text.String()})
		env.outputMode = mode
		screen, _ := browse(t, env, "bignet", "\r\r")
		wantOnScreen(t, screen, "Page 1 of 64", "1:1/18 ")
		if strings.Contains(screen.Snapshot(), "1:1/19 ") {
			t.Errorf("too much on a page:\n%s", screen.Snapshot())
		}
		screen, _ = browse(t, env, "bignet", "\r\r"+keyDown+strings.Repeat("\x1b[6~", 2)+"\r")
		wantOnScreen(t, screen, "1:1/39 System 39")
		screen, _ = browse(t, env, "bignet", "\r\r\x1b[F")
		wantOnScreen(t, screen, "Page 64 of 64", "1:1/1200", "─────")
		var highlighted []string
		for row := 1; row <= 24; row++ {
			if screen.Cell(row, 1).Bg > 0 {
				highlighted = append(highlighted, screen.Row(row))
			}
		}
		if len(highlighted) != 1 || !strings.Contains(highlighted[0], "1:1/1200") {
			t.Errorf("highlighted rows %q, want 1:1/1200 alone", highlighted)
		}
	}
}

// A menu set without the templates still shows every level.
func TestNodelistBrowserWithoutTemplates(t *testing.T) {
	env := nodelistBoard(t, map[string]string{"fsxnet": testNodelist})
	env.e.MenuSetPath = t.TempDir()
	for keys, want := range map[string][]string{
		"":                     {"Nodelists", "fsxnet"},
		"\r\r":                 {"fsxnet 21: fsxNet ZC", "21:4", "Net Four"},
		"s21:4/158\r":          {"21:4/158 Example BBS", "Jane Sysop"},
		"s21:4/158\r" + keyEsc: {"fsxnet 21:4 Net Four", "Example BBS"},
	} {
		screen, _ := browse(t, env, "", keys)
		wantOnScreen(t, screen, want...)
		if strings.Contains(screen.Snapshot(), "Page 1 of") {
			t.Errorf("the shipped templates were used:\n%s", screen.Snapshot())
		}
	}
}

// Two systems can share an address: under a net listed twice, or twice in one
// net. Enter opens the one highlighted, with its own hub, and an address
// search offers each.
func TestNodelistBrowserRepeatedAddresses(t *testing.T) {
	env := nodelistBoard(t, map[string]string{"dupnet": `Zone,21,Dup_ZC,Here,Me,-,300
Host,4,Net_Four,Here,Me,-,300
Hub,100,Hub_One,Here,Me,-,300
,1,First_System,Here,Ann,-,300
Host,4,Net_Four_Again,Here,Me,-,300
Hub,200,Hub_Two,Here,Me,-,300
,1,Second_System,Here,Bob,-,300
,1,Third_System,Here,Cy,-,300
`})
	for query, want := range map[string][]string{
		"first":  {"21:4/1 First System", "Ann", "21:4/100 Hub One"},
		"second": {"21:4/1 Second System", "Bob", "21:4/200 Hub Two"},
		"third":  {"21:4/1 Third System", "Cy", "21:4/200 Hub Two"},
	} {
		screen, _ := browse(t, env, "dupnet", "/"+query+"\r\r")
		wantOnScreen(t, screen, want...)
	}
	// The hubs can share an address as well.
	hubs := nodelistBoard(t, map[string]string{"dupnet": `Zone,21,Dup_ZC,Here,Me,-,300
Host,4,Net_Four,Here,Me,-,300
Hub,100,Hub_One,Here,Me,-,300
,1,First_System,Here,Ann,-,300
Host,4,Net_Four_Again,Here,Me,-,300
Hub,100,Hub_Two,Here,Me,-,300
,1,Second_System,Here,Bob,-,300
`})
	for keys, want := range map[string][]string{
		"/first\r\r":                            {"First System", "21:4/100 Hub One"},
		"/second\r\r":                           {"Second System", "21:4/100 Hub Two"},
		"/21:4/1\r" + keyDown + "\r":            {"Second System", "21:4/100 Hub Two"},
		"\r" + keyDown + keyDown + "\r\x1b[F\r": {"Second System", "21:4/100 Hub Two"},
	} {
		screen, _ := browse(t, hubs, "dupnet", keys)
		wantOnScreen(t, screen, want...)
	}
	screen, _ := browse(t, env, "dupnet", "/21:4/1\r")
	wantOnScreen(t, screen, "First System", "Second System", "Third System")
	screen, _ = browse(t, env, "dupnet", "/21:4/1\r"+keyDown+keyDown+"\r")
	wantOnScreen(t, screen, "21:4/1 Third System", "Cy")
}

// Double-width text keeps to its columns, in lists and in a system's page. A
// CP437 terminal gets one '?' for each character, so it has room for more.
func TestNodelistBrowserWideText(t *testing.T) {
	const mid = "@AD:17@ @SN:22@ @LO:-9@|"
	n := ftn.CompiledNode{Address: "21:21/1", Name: strings.Repeat("日", 60), Location: "東京"}
	for _, tc := range []struct {
		mode ansi.OutputMode
		row  string
	}{
		{ansi.OutputModeUTF8, "21:21/1           " + strings.Repeat("日", 11) + "      東京|"},
		{ansi.OutputModeCP437, "21:21/1           " + strings.Repeat("日", 22) + "        東京|"},
	} {
		if got := renderNodelistTokens(mid, nodelistRow{address: n.Address, node: n}.tokens(), tc.mode); got != tc.row {
			t.Errorf("mode %v: row\n%q, want\n%q", tc.mode, got, tc.row)
		}
		env := newMenuEnv(t)
		b := &nodelistBrowser{c: &cmdCtx{e: env.e, outputMode: tc.mode, termWidth: 80, termHeight: 24}}
		for _, line := range b.nodeScreen("widenet", n, nil).lines {
			if w := columnWidth(stripEscapes(string(ansi.ReplacePipeCodes([]byte(line)))), true, tc.mode); w > 80 {
				t.Errorf("mode %v: %d columns: %q", tc.mode, w, line)
			}
		}
	}
	// A character that would straddle the edge is left out, and its column padded.
	if got := renderNodelistTokens("[@SN:5@]", map[string]string{"SN": "日本語"}, ansi.OutputModeUTF8); got != "[日本 ]" {
		t.Errorf("odd width: %q", got)
	}
}

// Any address an FTN network can give fits its column whole.
func TestNodelistBrowserFullAddresses(t *testing.T) {
	env := nodelistBoard(t, map[string]string{"bignet": "Zone,1337,Z,Here,Me,-,300\nHost,12345,N,Here,Me,-,300\n,12340,A_BBS,Here,Me,-,300\n,12341,B_BBS,Here,Me,-,300\n"})
	screen, _ := browse(t, env, "bignet", "\r"+keyDown+"\r")
	wantOnScreen(t, screen, "1337:12345/12340 ", "1337:12345/12341 ")
	if row := screen.Row(4); !strings.HasPrefix(row, "1337:12345/0      N                      Here              Me            Host") {
		t.Errorf("row = %q", row)
	}
}

func TestWrapNodelistValue(t *testing.T) {
	for _, tc := range []struct {
		s     string
		width int
		want  []string
	}{
		{"short", 10, []string{"short"}},
		{"one two three", 8, []string{"one two", "three"}},
		{"one  two", 4, []string{"one", "two"}},
		{"abcdefghij", 4, []string{"abcd", "efgh", "ij"}},
		{"日本語 日本", 6, []string{"日本語", "日本"}},
		{"日本語", 5, []string{"日本", "語"}},
		{"日", 1, []string{"日"}},
		{"any", 0, []string{"any"}},
		{"", 5, []string{""}},
	} {
		if got := wrapNodelistValue(tc.s, tc.width, ansi.OutputModeUTF8); !slices.Equal(got, tc.want) {
			t.Errorf("%q at %d: %q, want %q", tc.s, tc.width, got, tc.want)
		}
	}
	// ParseNodelist takes names up to 256 KB, which must not take seconds.
	long := strings.Repeat("x", 256<<10)
	if n := testing.AllocsPerRun(1, func() { wrapNodelistValue(long, 67, ansi.OutputModeUTF8) }); n > 1000 {
		t.Errorf("%v allocations", n)
	}
}

// A system's page says when there is more of it below, and which keys show it.
func TestNodelistBrowserSaysMoreBelow(t *testing.T) {
	flags := strings.Repeat(",INA:host.example.com", 30)
	env := nodelistBoard(t, map[string]string{"fsxnet": "Zone,21,Z,Here,Me,-,300" + flags + "\n", "short": "Zone,1,Z,Here,Me,-,300\n"})
	open := "\r\r\r\r"
	screen, _ := browse(t, env, "", open)
	wantOnScreen(t, screen, "more below", "[Arrows]Scroll")
	screen, _ = browse(t, env, "", open+"\x1b[F")
	if strings.Contains(screen.Snapshot(), "more below") || !strings.Contains(screen.Snapshot(), "Points are not listed") {
		t.Errorf("at the end:\n%s", screen.Snapshot())
	}
	screen, _ = browse(t, env, "", keyDown+open)
	wantOnScreen(t, screen, "1:1/0 Z", "Points are not listed")
	if strings.Contains(screen.Snapshot(), "more below") {
		t.Errorf("a page that fits:\n%s", screen.Snapshot())
	}
	env.e.MenuSetPath = t.TempDir() // the built-in templates
	screen, _ = browse(t, env, "", open)
	wantOnScreen(t, screen, "more below")
}
