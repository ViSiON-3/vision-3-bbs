package menu

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/editor"
	"github.com/ViSiON-3/vision-3-bbs/internal/ftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// The Nodelist Browser (RUN:NODELIST, #579): the compiled FTN nodelists as
// a stack of screens, from the networks down through a network's zones, a
// zone's nets and a net's systems to one system. Search opens a screen of
// results, or goes straight to an address.

// nodelistRow is a line of a list screen.
type nodelistRow struct {
	network string
	address string
	node    ftn.CompiledNode // name, location, sysop and status
	under   bool             // listed under a hub
	list    *ftn.CompiledNodelist
	systems int // how many systems it holds; 0 for one system
	open    func() []*nodelistScreen
}

// nodelistScreen is one screen of the browser: a list with a highlight, or
// the lines describing one system.
type nodelistScreen struct {
	title    string
	network  string // the network it is in; "" for the network list
	variant  string // its own templates, NODELIST_<variant>.*, before NODELIST.*
	rows     []nodelistRow
	selected int
	lines    []string // a system's details, pipe-coded; selected is the first shown
	found    bool     // opened by a search
}

// nodelistBrowser is one caller's use of the browser.
type nodelistBrowser struct {
	c      *cmdCtx
	stack  []*nodelistScreen
	notice string // shown on the help row until the next key
}

const (
	nodelistNetworks = "NETWORKS" // the network list's templates
	nodelistNode     = "NODE"     // one system's templates

	nodelistQueryMax = 40
)

// Built-in templates for a menu set without its own.
var defaultNodelistTemplates = map[string]string{
	"NODELIST.TOP":          "|15@TITLE:79@",
	"NODELIST.MID":          "|11@AD:17@ |15@SN:22@ |07@LO:17@ |03@SO:13@ |12@ST:6@",
	"NODELIST.BOT":          "|08@PG@/@PT@",
	"NODELIST_NETWORKS.MID": "|15@NW:30@ |07@DT:12@ |11@CT:-7@",
	"NODELIST_NODE.TOP":     "|15@TITLE:66@ |08@MORE:-12@",
	"NODELIST_NODE.BOT":     "",
}

func runNodelist(c *cmdCtx, args string) (*user.User, string, error) {
	if c.currentUser == nil {
		return nil, "", nil
	}
	b := &nodelistBrowser{c: c}
	network := strings.TrimSpace(args)
	first := b.networksScreen()
	if network != "" {
		first = b.zonesScreen(network)
	}
	if first == nil || len(first.rows) == 0 {
		if network != "" {
			slog.Warn("NODELIST: the network has no compiled nodelist", "node", c.nodeNumber, "network", network)
		}
		if err := c.e.writeString(c.terminal, c.outputMode, c.e.Strings().NodelistNone); err != nil {
			return nil, "", err
		}
		c.e.holdScreen(c.s, c.terminal, c.outputMode, c.termWidth, c.termHeight)
		return c.currentUser, "", nil
	}
	b.stack = []*nodelistScreen{first}
	err := b.run()
	if errors.Is(err, io.EOF) || errors.Is(err, editor.ErrIdleTimeout) {
		return nil, "LOGOFF", err
	}
	return c.currentUser, "", err
}

// networks are the networks with a compiled nodelist.
func (b *nodelistBrowser) networks() []string {
	if b.c.e.Nodelists == nil {
		return nil
	}
	names, err := b.c.e.Nodelists.Networks()
	if err != nil {
		slog.Error("NODELIST: cannot list the nodelists", "node", b.c.nodeNumber, "error", err)
	}
	return names
}

func (b *nodelistBrowser) list(network string) *ftn.CompiledNodelist {
	if b.c.e.Nodelists == nil {
		return nil
	}
	return b.c.e.Nodelists.List(network)
}

// networksScreen lists the networks.
func (b *nodelistBrowser) networksScreen() *nodelistScreen {
	scr := &nodelistScreen{title: b.c.e.Strings().NodelistTitle, variant: nodelistNetworks}
	for _, name := range b.networks() {
		list := b.list(name)
		if list == nil {
			continue // removed since it was listed
		}
		scr.rows = append(scr.rows, nodelistRow{
			network: name, list: list, systems: len(list.Nodes),
			open: func() []*nodelistScreen { return screens(b.zonesScreen(name)) },
		})
	}
	return scr
}

// screens is the screens to open for scr, none for nil.
func screens(scr *nodelistScreen) []*nodelistScreen {
	if scr == nil {
		return nil
	}
	return []*nodelistScreen{scr}
}

// zonesScreen lists a network's zones, or is nil when it has no nodelist.
func (b *nodelistBrowser) zonesScreen(network string) *nodelistScreen {
	list := b.list(network)
	if list == nil {
		return nil
	}
	title := network
	if !list.Date.IsZero() {
		title += " " + list.Date.Format("Jan 2, 2006")
	}
	if list.DayNumber > 0 {
		title += fmt.Sprintf(" (day %d)", list.DayNumber)
	}
	scr := &nodelistScreen{title: title, network: network}
	for _, z := range list.Zones() {
		scr.rows = append(scr.rows, nodelistRow{
			network: network, address: zoneAddress(z.Head), node: z.Head, systems: z.Systems(),
			open: func() []*nodelistScreen { return screens(b.netsScreen(network, z)) },
		})
	}
	return scr
}

// netsScreen lists a zone's regions and nets.
func (b *nodelistBrowser) netsScreen(network string, z ftn.NodelistZone) *nodelistScreen {
	scr := &nodelistScreen{title: network + " " + zoneAddress(z.Head) + " " + z.Head.Name, network: network}
	for _, n := range z.Nets {
		scr.rows = append(scr.rows, nodelistRow{
			network: network, address: netAddress(n.Head), node: n.Head, systems: n.Systems(),
			open: func() []*nodelistScreen { return screens(b.nodesScreen(network, n)) },
		})
	}
	return scr
}

// nodesScreen lists a net's systems: the entry that opens it, then the rest.
func (b *nodelistBrowser) nodesScreen(network string, n ftn.NodelistNet) *nodelistScreen {
	scr := &nodelistScreen{title: network + " " + netAddress(n.Head) + " " + n.Head.Name, network: network}
	add := func(node ftn.CompiledNode, hub string) {
		scr.rows = append(scr.rows, nodelistRow{
			network: network, address: node.Address, node: node, under: hub != "",
			open: func() []*nodelistScreen { return screens(b.nodeScreen(network, node, hub)) },
		})
	}
	add(n.Head, "")
	for _, m := range n.Nodes {
		add(m.CompiledNode, m.Hub)
	}
	return scr
}

// zoneAddress is a Zone entry's zone, "21:".
func zoneAddress(n ftn.CompiledNode) string {
	zone, _, _ := strings.Cut(n.Address, ":")
	return zone + ":"
}

// netAddress is a net's opening entry's net, "21:4".
func netAddress(n ftn.CompiledNode) string {
	net, _, _ := strings.Cut(n.Address, "/")
	return net
}

// nodelistStatus says what a nodelist keyword means for a caller.
var nodelistStatus = map[string]string{
	"Zone":   "Zone coordinator",
	"Region": "Region coordinator",
	"Host":   "Host: coordinates its net",
	"Hub":    "Hub: passes mail on to the systems under it",
	"Pvt":    "Private: its mail goes through its host",
	"Hold":   "Hold: its mail waits at its host",
	"Down":   "Down: not working at the moment",
}

// nodeScreen describes one system.
func (b *nodelistBrowser) nodeScreen(network string, n ftn.CompiledNode, hub string) *nodelistScreen {
	scr := &nodelistScreen{title: n.Address + " " + n.Name, network: network, variant: nodelistNode}
	const labelWidth = 10
	width := min(b.c.termWidth, ansi.ArtWidth) - labelWidth - 3
	line := func(label, value string) {
		if value = nodelistPlain(value); value == "" {
			return
		}
		for i, part := range wrapNodelistValue(value, width, b.c.outputMode) {
			if i > 0 {
				label = ""
			}
			scr.lines = append(scr.lines, fmt.Sprintf("|08%*s  |15%s", labelWidth, label, ansi.EscapePipes(part)))
		}
	}
	line("Address", n.Address)
	line("Network", network)
	line("System", n.Name)
	line("Location", n.Location)
	line("Sysop", n.Sysop)
	line("Status", nodelistStatus[n.Status])
	if hub != "" {
		if a, err := ftn.ParseAddress(hub); err == nil {
			if h, ok := b.c.e.Nodelists.Lookup(network, a); ok {
				hub += " " + h.Name
			}
		}
		line("Hub", hub)
	}
	if len(n.Flags) > 0 {
		scr.lines = append(scr.lines, "")
		for _, f := range n.DescribeFlags() {
			line(f.Label, f.Value)
		}
		line("Flags", strings.Join(n.Flags, " "))
	}
	scr.lines = append(scr.lines, "", b.c.e.Strings().NodelistPoints)
	return scr
}

// fitNodelistText is as much of s, which is valid UTF-8, as fits in width
// columns of the caller's terminal, and how many it takes.
func fitNodelistText(s string, width int, mode ansi.OutputMode) (fits string, columns int) {
	for i := 0; i < len(s); {
		_, size := utf8.DecodeRuneInString(s[i:])
		w := columnWidth(s[i:i+size], true, mode)
		if columns+w > width {
			return s[:i], columns
		}
		columns += w
		i += size
	}
	return s, columns
}

// wrapNodelistValue breaks s into lines of at most width columns, at spaces
// where it can.
func wrapNodelistValue(s string, width int, mode ansi.OutputMode) []string {
	var lines []string
	for width > 0 {
		fits, _ := fitNodelistText(s, width, mode)
		if fits == "" && s != "" { // one character wider than the line
			_, size := utf8.DecodeRuneInString(s)
			fits = s[:size]
		}
		if fits == s {
			break
		}
		if s[len(fits)] != ' ' {
			if i := strings.LastIndexByte(fits, ' '); i > 0 {
				fits = fits[:i]
			}
		}
		rest := strings.TrimLeft(s[len(fits):], " ")
		lines = append(lines, strings.TrimRight(fits, " "))
		if s = rest; s == "" {
			return lines
		}
	}
	return append(lines, s)
}

// search looks query up in the screen's network, or in every network from
// the network list, and returns the screens to open: none when nothing
// matches, the place itself for an address found once, else the results.
func (b *nodelistBrowser) search(query, network string) []*nodelistScreen {
	networks := []string{network}
	if network == "" {
		networks = b.networks()
	}
	results := &nodelistScreen{title: fmt.Sprintf(b.c.e.Strings().NodelistResults, query), network: network}
	q, isAddress := ftn.ParseAddressQuery(query)
	for _, name := range networks {
		list := b.list(name)
		switch {
		case list == nil:
		case isAddress:
			results.rows = append(results.rows, b.findAddress(name, list, q)...)
		default:
			for _, n := range list.Search(query) {
				results.rows = append(results.rows, nodelistRow{network: name, address: n.Address, node: n.CompiledNode, open: func() []*nodelistScreen {
					return screens(b.nodeScreen(name, n.CompiledNode, n.Hub))
				}})
			}
		}
	}
	switch {
	case len(results.rows) == 0:
		return nil
	case isAddress && len(results.rows) == 1:
		return results.rows[0].open()
	}
	return []*nodelistScreen{results}
}

// findAddress finds a zone, a net or a system in a list. Each row opens the
// place with the screens above it, so Esc goes up from there.
func (b *nodelistBrowser) findAddress(network string, list *ftn.CompiledNodelist, q ftn.AddressQuery) []nodelistRow {
	var found []nodelistRow
	for _, z := range list.Zones() {
		if a, err := ftn.ParseAddress(z.Head.Address); err != nil || a.Zone != q.Zone {
			continue
		}
		if q.Net < 0 {
			found = append(found, nodelistRow{network: network, address: zoneAddress(z.Head), node: z.Head,
				open: func() []*nodelistScreen { return screens(b.netsScreen(network, z)) }})
			continue
		}
		for ni, n := range z.Nets {
			if a, err := ftn.ParseAddress(n.Head.Address); err != nil || a.Net != q.Net {
				continue
			}
			net := func(selected int) []*nodelistScreen {
				nets, nodes := b.netsScreen(network, z), b.nodesScreen(network, n)
				nets.selected, nodes.selected = ni, selected
				return []*nodelistScreen{nets, nodes}
			}
			if q.Node < 0 {
				found = append(found, nodelistRow{network: network, address: netAddress(n.Head), node: n.Head,
					open: func() []*nodelistScreen { return net(0) }})
				continue
			}
			for i, row := range b.nodesScreen(network, n).rows {
				if a, err := ftn.ParseAddress(row.address); err == nil && a.Node == q.Node {
					found = append(found, nodelistRow{network: network, address: row.address, node: row.node,
						open: func() []*nodelistScreen { return append(net(i), row.open()...) }})
				}
			}
		}
	}
	return found
}

// template reads part (TOP, MID or BOT) of the screen's templates: its own,
// else the browser's, else the built-in one.
func (b *nodelistBrowser) template(scr *nodelistScreen, part string) string {
	names := []string{"NODELIST." + part}
	if scr.variant != "" {
		names = append([]string{"NODELIST_" + scr.variant + "." + part}, names...)
	}
	for _, name := range names {
		path := b.c.e.templateFile(name)
		data, err := readTemplateFile(path)
		if err == nil {
			return strings.TrimRight(string(normalizePipeCodeDelimiters(data)), "\r\n")
		}
		if !os.IsNotExist(err) {
			slog.Warn("failed to read template", "node", b.c.nodeNumber, "path", path, "error", err)
		}
	}
	for _, name := range names {
		if text, ok := defaultNodelistTemplates[name]; ok {
			return text
		}
	}
	return ""
}

// renderNodelistTokens fills a template's @CODE@ and @CODE:width@ tokens from
// values. A width is in columns of the caller's terminal, and a negative one
// aligns right. The values come from other systems' nodelists, so they are
// cut to width as plain text and then escaped.
func renderNodelistTokens(template string, values map[string]string, mode ansi.OutputMode) string {
	return lastCallerATTokenRegex.ReplaceAllStringFunc(template, func(match string) string {
		parts := lastCallerATTokenRegex.FindStringSubmatch(match)
		value, ok := values[strings.ToUpper(parts[1])]
		if !ok {
			return match
		}
		value = nodelistPlain(value)
		if width, err := strconv.Atoi(parts[2]); err == nil && width != 0 {
			fits, columns := fitNodelistText(value, max(width, -width), mode)
			pad := strings.Repeat(" ", max(width, -width)-columns)
			if value = fits + pad; width < 0 {
				value = pad + fits
			}
		}
		return ansi.EscapePipes(value)
	})
}

// tokens are the row's template values.
func (r nodelistRow) tokens() map[string]string {
	v := map[string]string{
		"NW": r.network, "AD": r.address, "SN": r.node.Name, "LO": r.node.Location,
		"SO": r.node.Sysop, "ST": r.node.Status, "CT": "", "DT": "", "DY": "",
	}
	if r.under {
		v["SN"] = "  " + v["SN"]
	}
	if r.systems > 0 {
		v["CT"] = strconv.Itoa(r.systems)
	}
	if r.list != nil {
		if !r.list.Date.IsZero() {
			v["DT"] = r.list.Date.Format("Jan 2, 2006")
		}
		if r.list.DayNumber > 0 {
			v["DY"] = strconv.Itoa(r.list.DayNumber)
		}
	}
	return v
}

// nodelistLayout is where a screen's parts go on the caller's terminal.
type nodelistLayout struct {
	top, mid, bot string
	first         int // the first row of the list
	size          int // rows of list on a page
	botRow        int
	helpRow       int
}

func (b *nodelistBrowser) layout(scr *nodelistScreen) nodelistLayout {
	w, h := b.c.liveTermDims()
	b.c.termWidth, b.c.termHeight = w, h
	l := nodelistLayout{top: b.template(scr, "TOP"), bot: b.template(scr, "BOT"), helpRow: h}
	l.mid, _, _ = strings.Cut(b.template(scr, "MID"), "\n")
	l.mid = strings.TrimRight(l.mid, "\r")
	// Measured with the longest values a page can put in them.
	longest := map[string]string{"TITLE": scr.title, "PG": "9999", "PT": "9999", "MORE": b.c.e.Strings().NodelistMore}
	lines := func(template string) int {
		return doorMenuLines(string(oneBytePerGlyph([]byte(renderNodelistTokens(template, longest, b.c.outputMode)))), w)
	}
	l.first = 1 + lines(l.top)
	l.botRow = h - lines(l.bot)
	l.size = max(1, l.botRow-l.first)
	return l
}

func (s *nodelistScreen) len() int {
	if s.lines != nil {
		return len(s.lines)
	}
	return len(s.rows)
}

// run shows the top screen and acts on keys until the caller leaves.
func (b *nodelistBrowser) run() error {
	c := b.c
	if err := b.write("\x1b[?25l"); err != nil {
		return err
	}
	defer func() { _ = b.write("\x1b[?25h") }()
	ih := getSessionIH(c.s)
	for len(b.stack) > 0 {
		scr := b.stack[len(b.stack)-1]
		l := b.layout(scr)
		// A system's lines scroll; a list moves its highlight.
		last := scr.len() - 1
		if scr.lines != nil {
			last = scr.len() - l.size
		}
		last = max(0, last)
		scr.selected = max(0, min(scr.selected, last))
		if err := b.draw(scr, l); err != nil {
			return err
		}
		for redraw := false; !redraw; {
			key, err := ih.ReadKey()
			if err != nil {
				return err
			}
			if b.notice != "" {
				b.notice = ""
				if err := b.drawHelp(scr, l); err != nil {
					return err
				}
			}
			to := scr.selected
			switch key {
			case editor.KeyArrowUp:
				to--
			case editor.KeyArrowDown:
				to++
			case editor.KeyPageUp:
				to -= l.size
			case editor.KeyPageDown:
				to += l.size
			case editor.KeyHome:
				to = 0
			case editor.KeyEnd:
				to = last
			case editor.KeyEnter:
				if scr.rows == nil {
					continue
				}
				b.stack = append(b.stack, scr.rows[scr.selected].open()...)
				redraw = true
				continue
			case editor.KeyEsc:
				b.closeFrom(len(b.stack) - 1)
				redraw = true
				continue
			case 'q', 'Q':
				return nil
			case 's', 'S', '/':
				if err := b.askSearch(scr, l); err != nil {
					return err
				}
				redraw = true
				continue
			}
			from := scr.selected
			scr.selected = max(0, min(to, last))
			switch {
			case scr.selected == from:
			case scr.lines != nil || from/l.size != scr.selected/l.size:
				redraw = true
			default:
				if err := b.write(b.row(scr, l, from) + b.row(scr, l, scr.selected)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// closeFrom closes the screens from i up, and drops the stack's references
// to them.
func (b *nodelistBrowser) closeFrom(i int) {
	b.stack = slices.Delete(b.stack, i, len(b.stack))
}

func (b *nodelistBrowser) write(s string) error {
	return terminalio.WriteProcessedBytes(b.c.terminal, ansi.ReplacePipeCodes([]byte(s)), b.c.outputMode)
}

// draw paints the whole screen.
func (b *nodelistBrowser) draw(scr *nodelistScreen, l nodelistLayout) error {
	page := map[string]string{
		"TITLE": scr.title,
		"PG":    strconv.Itoa(scr.selected/l.size + 1),
		"PT":    strconv.Itoa(max(1, (scr.len()+l.size-1)/l.size)),
		"MORE":  "",
	}
	if scr.lines != nil && scr.selected+l.size < len(scr.lines) {
		page["MORE"] = b.c.e.Strings().NodelistMore
	}
	var out strings.Builder
	out.WriteString("\x1b[0m" + ansi.ClearScreen() + ansi.MoveCursor(1, 1) + renderNodelistTokens(l.top, page, b.c.outputMode) + "\x1b[0m")
	start := scr.selected / l.size * l.size
	if scr.lines != nil {
		start = scr.selected
	}
	for i := start; i < min(start+l.size, scr.len()); i++ {
		if scr.lines != nil {
			out.WriteString(ansi.MoveCursor(l.first+i-start, 1) + scr.lines[i])
		} else {
			out.WriteString(b.row(scr, l, i))
		}
	}
	out.WriteString("\x1b[0m" + ansi.MoveCursor(l.botRow, 1) + renderNodelistTokens(l.bot, page, b.c.outputMode))
	if err := b.write(out.String()); err != nil {
		return err
	}
	return b.drawHelp(scr, l)
}

// row is entry i of a list, drawn in its place on its page.
func (b *nodelistBrowser) row(scr *nodelistScreen, l nodelistLayout, i int) string {
	// Its colour codes are done here, so that the highlight can replace them.
	text := string(ansi.ReplacePipeCodes([]byte(renderNodelistTokens(l.mid, scr.rows[i].tokens(), b.c.outputMode))))
	if i == scr.selected {
		text = b.c.e.barAnsi(b.c.currentUser) + doorMenuSGR.ReplaceAllString(text, "")
	}
	return ansi.MoveCursor(l.first+i%l.size, 1) + "\x1b[0m" + ansi.EscapePipes(text) + "\x1b[0m"
}

// drawHelp paints the bottom row: the notice when there is one, else the keys.
func (b *nodelistBrowser) drawHelp(scr *nodelistScreen, l nodelistLayout) error {
	str := b.c.e.Strings()
	help := str.NodelistHelp
	if scr.lines != nil {
		help = str.NodelistNodeHelp
	}
	help = b.c.e.lightbarHint(help)
	if b.notice != "" {
		help = b.notice
	}
	return b.write(ansi.MoveCursor(l.helpRow, 1) + "\x1b[0m\x1b[2K" + help + "\x1b[0m")
}

// askSearch asks what to look for on the bottom row and opens what it finds.
func (b *nodelistBrowser) askSearch(scr *nodelistScreen, l nodelistLayout) error {
	c := b.c
	str := c.e.Strings()
	if err := b.write(ansi.MoveCursor(l.helpRow, 1) + "\x1b[0m\x1b[2K\x1b[?25h" + str.NodelistSearchPrompt); err != nil {
		return err
	}
	query, err := readLineFromSessionIHImpl(c.s, c.terminal, lineOpts{allowAbort: true, maxLen: nodelistQueryMax, stayOnRow: true})
	if werr := b.write("\x1b[?25l"); werr != nil {
		return werr
	}
	if errors.Is(err, errInputAborted) {
		return nil
	}
	if err != nil {
		return err
	}
	if query = strings.TrimSpace(query); query == "" {
		return nil
	}
	found := b.search(query, scr.network)
	if len(found) == 0 {
		b.notice = fmt.Sprintf(str.NodelistNoMatch, nodelistText(query))
		return nil
	}
	// These take the place of the last search and what was opened from it, so
	// the stack can't grow with every search.
	if i := slices.IndexFunc(b.stack, func(s *nodelistScreen) bool { return s.found }); i >= 0 {
		b.closeFrom(i)
	}
	for _, s := range found {
		s.found = true
	}
	b.stack = append(b.stack, found...)
	return nil
}
