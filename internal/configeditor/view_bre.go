package configeditor

import (
	"cmp"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Subscriber descriptions and errors can include remote text. Keep them
// inside the 80-column panel, without terminal controls.
func breLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r > 126 {
			return '?'
		}
		return r
	}, s)
	if len(s) > 68 {
		return s[:31] + " ... " + s[len(s)-32:]
	}
	return s
}

func (m Model) viewBRE() string {
	w := m.bre
	var lines []string
	line := func(s string) { lines = append(lines, menuItemStyle.Render(fmt.Sprintf(" %-69s", breLine(s)))) }
	choice := func(selected bool, s string) {
		if selected {
			lines = append(lines, menuHighlightStyle.Render(fmt.Sprintf("> %-68s", breLine(s))))
		} else {
			line(" " + s)
		}
	}
	input := func() { lines = append(lines, lipgloss.NewStyle().Width(70).Render(" "+w.input.View())) }
	help := "Enter Next   Esc Back"
	switch w.step {
	case "diagnostics":
		line("Check status in the game directory")
		input()
	case "announce":
		line("Announce the league installed in this game directory")
		input()
	case "announceContact":
		line("Public contact for questions, or leave empty")
		line("For example: netmail to the SysOp, or an email address.")
		input()
		line("Never enter a password or league secret here.")
	case "announceNote":
		line("Rules, deadline or other note to add, or leave empty")
		input()
	case "announceDraft":
		rows := w.announce.draft(w.forBoards)
		for _, row := range rows[w.cursor:min(len(rows), w.cursor+11)] {
			line(row)
		}
		line("")
		audience := "For players here"
		if w.forBoards {
			audience = "For SysOps of other boards"
		}
		if w.notice != "" {
			audience = w.notice
		}
		line(audience)
		help = "T Audience  C Copy  X Export  K Kit  I Invite  Up/Down  Esc Done"
	case "inviteTo":
		line("Invite a board's SysOp privately")
		line("A local handle, or Name@zone:net/node for FTN netmail.")
		input()
		line("Nothing is sent until you press S on the next screen.")
		help = "Enter Preview   Esc Cancel"
	case "invitePreview":
		rows := w.inviteRows()
		for _, row := range rows[w.cursor:min(len(rows), w.cursor+11)] {
			line(row)
		}
		line("")
		state := "Not sent yet. Passwords and keys never go in an invitation."
		if w.invite.sent {
			state = "Sent. Press Esc to go back."
		}
		line(cmp.Or(w.notice, state))
		help = "S Send   Up/Down Scroll   Esc Cancel"
	case "announceKit":
		rows := w.announce.kitPreview()
		for _, row := range rows[w.cursor:min(len(rows), w.cursor+11)] {
			line(row)
		}
		line("")
		line(cmp.Or(w.notice, "Setup kit for SysOps joining. Nothing is published."))
		help = "P Publish to Files   X Export ZIP   Up/Down Scroll   Esc Back"
	case "kitArea":
		name, _ := w.announce.kitName()
		line("Publish " + name + " to a file area")
		areas := w.kitAreas()
		at := min(w.areaCursor, max(0, len(areas)-1))
		start := min(max(0, at-2), max(0, len(areas)-5))
		for i := start; i < min(len(areas), start+5); i++ {
			a, mark := areas[i], " "
			if ours, _ := w.kitIn(a, name); ours != nil {
				mark = "*"
			}
			choice(i == at, fmt.Sprintf("%s %-40.40s %s", mark, announceText(a.Name), announceText(a.Tag)))
		}
		line("")
		if len(areas) > 0 {
			// Shown whole: a cut restriction could hide who can reach the kit.
			for _, row := range wrapWidth("Can list: "+kitAccess(areas[at].ACSList), "  ", announceWidth) {
				line(row)
			}
			for _, row := range wrapWidth("Can download: "+kitAccess(areas[at].ACSDownload), "  ", announceWidth) {
				line(row)
			}
		}
		line(cmp.Or(w.notice, "* holds this kit."))
		help = "Enter Publish   R Retire   Up/Down Select   Esc Back"
	case "report":
		for _, row := range w.report[w.cursor:min(len(w.report), w.cursor+11)] {
			line(row)
		}
		help = "Up/Down Scroll   Enter Refresh directory   Esc Back"
	case "sre":
		line("One caller per galaxy. Host runs daily maintenance when idle.")
		line("Host needs a reset galaxy in doors/sre/game (year minus 44).")
		line("N  Native C++ executable at doors/sre/sre-native")
		line("H  DOSBox-X with game/SRE.EXE")
		line("J  Join with a private invitation from the host")
	case "sreNative", "sreHost", "sreJoin":
		if w.step == "sreJoin" {
			line("Private invitation JSON path (absolute or BBS-relative)")
		} else {
			line("Listen address reachable by all boards (IP:port)")
		}
		input()
		line("Enter creates credentials in doors/sre and registers SRE.")
		help = "Enter Install   Esc Cancel"
	case "sreReady":
		line("Solar Realms Elite registered. Restart the BBS.")
		if w.installed {
			line("From doors/sre run ../../v3interbbs sre host")
			line("Send invite2.json and invite3.json privately, one per board.")
		}
		help = "Enter Return"
	case "pit":
		line("One shared game, three concurrent callers over TLS.")
		line("N  Host native The PIT 4.21 in doors/pit/native (Linux/macOS)")
		line("H  Host with DOSBox-X and configured doors/pit/drive/PIT4")
		line("J  Join with a private invitation file from the host")
	case "pitNative", "pitHost", "pitJoin":
		if w.step == "pitNative" {
			line("CONTROL: multiline, nodes 1-3 active, DOOR.SYS on each.")
		}
		if w.step != "pitJoin" {
			line("Listen address reachable by all boards (IP:port)")
		} else {
			line("Path to private invitation JSON (absolute or BBS-relative)")
		}
		input()
		line("Enter creates credentials in doors/pit and registers PIT.")
		help = "Enter Install   Esc Cancel"
	case "pitReady":
		line("The Pit registered. Restart the BBS.")
		if w.installed {
			line("From doors/pit run ../../v3interbbs pit host")
			line("Send invite2.json and invite3.json privately, one per board.")
		}
		help = "Enter Return"
	case "network":
		heading := func(text string) { lines = append(lines, menuHeaderStyle.Render(fmt.Sprintf(" %-69s", text))) }
		heading("Supported league games   Press a letter to select")
		line("[B] BRE             [E] Falcon's Eye       [L] Inter-LORD")
		line("Global War          [G] DOSBox-X           [W] DOSEMU2")
		line("Iron Ox             [O] DOSBox-X           [U] DOSEMU2   [R] Rust")
		line("")
		heading("Shared games   Host or join by invitation")
		line("[P] The Pit         [S] Solar Realms Elite")
		line("")
		heading("Selected league game   " + w.leagueName())
		switch {
		case w.gw:
			line("Put game files in doors/globalwar/source/ and league.secret")
			line("in doors/globalwar/. Use the same secret on all boards.")
		case w.ox && w.engine == "rust":
			line("Put ironox and its data/ directory in doors/ironox/.")
		case w.ox:
			line("Unpack Iron Ox 3.10 into doors/ironox/drive/OX/.")
		case w.lord:
			line("Install LORD and Inter-LORD in doors/lord/ first.")
		default:
			line("Get your board number N from the league, then unpack the game")
			line("in " + w.realmHome() + "/drive/N/ before the directory step.")
		}
		line("At review, press A to register the door. No need to add it first.")
		line("")
		v := m.configs.V3Net
		if !v.Enabled || len(v.Leaves) == 0 {
			heading("League network")
			line("Enable a V3Net subscription in section 6 or press F for FTN.")
			help = "F FTN/binkd    D Status    A Announce    Esc Back"
		} else {
			heading(fmt.Sprintf("V3Net subscriptions   %d of %d     Up/Down to select", w.network+1, len(v.Leaves)))
			start := min(max(0, w.network-1), max(0, len(v.Leaves)-3))
			for i := start; i < min(len(v.Leaves), start+3); i++ {
				sub := v.Leaves[i]
				choice(i == w.network, fmt.Sprintf("%-18s %s", sub.Network, sub.HubURL))
			}
			line("Create on the hub first. Then join on each board.")
			help = "C Create  Enter Join  F FTN/binkd  D Status  A Announce  Esc Back"
		}
	case "ftn":
		if w.gw {
			line("Global War via binkd. Board 1 hosts.")
		} else if w.ox {
			line("Iron Ox via binkd. Board 1 hosts, all others join.")
		} else if w.lord {
			line("Inter-LORD via binkd. DOS roster sets hub and member roles.")
		} else {
			if w.fe {
				line("Falcon's Eye via binkd. Board 1 hosts, all others join.")
			} else {
				line("BRE via binkd. Join with a coordinator's roster, or press C to")
				line("create a league or update its roster.")
			}
		}
		for i := max(0, w.cursor-6); i < min(len(w.domains), max(0, w.cursor-6)+7); i++ {
			domain := w.domains[i]
			choice(i == w.cursor, domain+"   "+m.configs.FTN.Networks[domain].OwnAddress)
		}
		help = "Up/Down Select FTN network   Enter Next   Esc Back"
		if !w.gw && !w.fe && !w.ox && !w.lord {
			help = "Up/Down Select network   Enter Join   C Create/Update   Esc Back"
		}
	case "ftnLeague":
		if w.create {
			line("League number (1-999). Keep it for the life of the league.")
		} else {
			line("League number supplied by the coordinator (1-999)")
		}
		input()
	case "rosterHome":
		line("League home under the BBS root. The roster is kept here and the")
		line("game installs here. Use the home of a league you already run.")
		input()
	case "rosterEdit":
		line(fmt.Sprintf("League %03d roster   %s", w.config.League, filepath.ToSlash(w.rosterFile())))
		line("  No  Name                  Address          Hosts")
		start := min(max(0, w.cursor2-4), max(0, len(w.entries)-9))
		for i := start; i < min(len(w.entries), start+9); i++ {
			e := w.entries[i]
			choice(i == w.cursor2, fmt.Sprintf("%3d  %-20.20s  %-15.15s  %s", e.Board, e.Name, e.Address, strings.Trim(fmt.Sprint(e.Hosts), "[]")))
		}
		line("Hosts are the boards that send everything through that board.")
		help = "A Add   E Edit   D Delete   Enter Export   Esc Back"
	case "rosterEntry":
		line("board; name; address; city; state; country; hosted boards")
		input()
		line("Example: 2; Pier 7; 21:1/102; Houston; TX; USA; 3 4")
		line("Only the first three are required. Use full FTN addresses.")
		help = "Enter Save   Esc Cancel"
	case "rosterDone":
		line("Exported " + filepath.ToSlash(w.rosterFile()))
		line("Send this file and the league number to every board. It holds")
		line("names and addresses only. Exchange passwords privately.")
		line("")
		switch {
		case w.roster.Local == 0:
			line("This board is not on the roster yet.")
		case len(w.entries) < 2:
			line("Add the other boards, then export again.")
		case len(w.missing) > 0:
			line("This board exchanges files with: " + strings.Trim(fmt.Sprint(w.roster.NextHops()), "[]"))
			line("No password-protected binkd link yet for: " + strings.Trim(fmt.Sprint(w.missing), "[]"))
		default:
			line("Authenticated binkd links found for boards " + strings.Trim(fmt.Sprint(w.roster.NextHops()), "[]") + ".")
		}
		if w.roster.Local != 0 && len(w.entries) > 1 {
			line("This follows HOST routing. Check a ROUTE.CFG override yourself.")
		}
		if w.held {
			line("The installed game keeps its old roster until those links exist.")
		}
		if w.live {
			line("The installed game and board.json now use this roster.")
			help = "Esc Back"
		} else if w.roster.Local == 0 || len(w.entries) < 2 || len(w.missing) > 0 {
			help = "Esc Back to the roster"
		} else {
			help = "Enter Install this board   Esc Back"
		}
	case "roster":
		if w.gw {
			line("Comma-separated FTN addresses, coordinator first, include yours")
			input()
			break
		}
		if w.ox {
			line("Path to the coordinator's OXNODES.DAT (board 1 hosts)")
		} else {
			line("Path to the coordinator's " + w.config.RosterName())
		}
		input()
		line("Your configured FTN address selects your board automatically.")
		line("Use only trusted leagues. Packets may contain reset commands.")
	case "loading":
		line("Waiting for the signed hub response...")
		help = "Esc Cancel"
	case "league":
		line("Create a private league on " + w.config.Network)
		line("League number (1-999)")
		input()
	case "season", "ftnSeason":
		line(fmt.Sprintf("League %03d", w.config.League))
		line("Season number (use a new number after each reset)")
		input()
	case "members":
		line("Board 1 is this hub. Select trusted boards in joining order.")
		line("Selected boards can send game commands, including resets.")
		for i := max(0, w.cursor-7); i < min(len(w.nodes), max(0, w.cursor-7)+8); i++ {
			n := w.nodes[i]
			label := "[   ]"
			if num := w.member(n.NodeID); num > 0 {
				label = fmt.Sprintf("[%3d]", num)
			}
			choice(i == w.cursor, fmt.Sprintf("%s %s  %s", label, n.NodeID, n.BBSName))
		}
		help = "Up/Down Select   Space Include   Enter Review   Esc Back"
	case "directory":
		if w.gw {
			line("Global War home with source/ and league.secret (32+ characters)")
			input()
			break
		}
		if w.ox {
			line("Iron Ox home directory under the BBS root")
			input()
			if w.engine == "rust" {
				line("Place the ironox binary and upstream data/ here.")
			} else {
				line("Unpack fresh Iron Ox 3.10 into drive/OX.")
			}
			break
		}
		if w.lord {
			line("Installed LORD directory (absolute or relative to BBS root)")
			input()
			line("Read NODE1.DAT, INTRLORD.CFG and the coordinator roster.")
			line("The first INTERBBS.CFG link routes all traffic.")
			if w.hubFile != "" {
				line("Match selected subscriber numbers to DOS LinkNumber values.")
			}
			break
		}
		board := w.board()
		line(w.summary())
		line(w.config.DOSName() + " home directory (absolute or relative to BBS root)")
		input()
		line(fmt.Sprintf("Install %s.EXE, %s.OVR and GAME/ under drive/%d.", w.config.DOSName(), w.config.DOSName(), board))
		if w.config.FTN != nil {
			line("Place any required ROUTE.CFG alongside the executable.")
		} else {
			line("Use a fresh game. The DOS drive folder must be mounted as C:.")
		}
	case "review", "done":
		line(w.summary())
		if l := w.config.InterLORD; l != nil {
			line(fmt.Sprintf("Inter-LORD %s   Local %s   Routing hub %d   Season %d", l.Tag, l.Addresses[w.board()], l.HubBoard, w.config.Season))
		}
		if f := w.config.FTN; f != nil {
			line(fmt.Sprintf("%s  %d binkd links for %d other boards", w.roster.Name, len(f.Links), len(w.config.Boards)-1))
			line("Secure inbound " + f.Inbound)
			line("BSO " + f.Outbound)
			if !w.gw && !w.lord && len(f.Links) < len(w.config.Boards)-1 {
				line("Check HOST/ROUTE.CFG for boards without direct links.")
			}
		}
		line("")
		if w.gw && w.hubFile == "" {
			line(fmt.Sprintf("Board %d   Global War   %s", w.board(), w.warEngineName()))
			line(w.files[len(w.files)-1].path)
			if w.installed {
				line("Installed door and minute exchange. Restart the board.")
			} else {
				help = "A Install door and minute exchange   Esc Cancel"
			}
			break
		}
		for _, f := range w.files {
			line(f.path)
		}
		line("")
		if w.ox && w.hubFile == "" {
			if w.installed {
				line("Iron Ox ready. Restart BBS for minute exchange and daily MAINT.")
				help = "Enter Return"
			} else {
				if w.board() == 1 {
					line("Initialize new league with zero protection turns.")
				} else {
					line("Wait for board 1 reset after restart.")
				}
				line("Only join trusted leagues. Peers can send reset packets.")
				help = "A Auto-install   Esc Back"
			}
			break
		}
		if w.step == "review" {
			if !w.ox || w.hubFile != "" {
				line("S saves matching or new files only.")
			}
			if w.hubFile != "" {
				for i := 1; i <= min(4, len(w.config.Boards)); i++ {
					line(fmt.Sprintf("Board %d   %s", i, w.config.Boards[i]))
				}
				if len(w.config.Boards) > 4 {
					line("Esc to review the full list.")
				}
			}
			if w.hubFile == "" {
				if w.lord {
					line("A registers LORD and a five-minute cycle. No DOS reset.")
				} else if w.fe {
					line("A initializes local FE 1.06 only. Use DOSBox Staging.")
					line("Registers the door, staggered exchange and daily PLANETARY.")
				} else {
					line("A initializes fresh BRE 0.988 with DOSBox Staging.")
					line("Registers BRE and minute exchange with daily PLANETARY.")
				}
				line("Backs up changed files. Restart BBS afterward.")
			}
			help = "S Save   Esc Back"
			if w.hubFile == "" {
				help = "A Auto-install   S Files only   Esc Back"
			}
		} else {
			help = "Enter Return"
			if w.hubFile != "" {
				line("League ready. Run Join on each board, including this hub.")
			} else {
				if w.lord {
					if w.installed {
						line("LORD ready. Restart the BBS. Exchange runs every five minutes.")
					} else {
						line("Files saved. Register interlord play and interlord cycle.")
					}
					break
				}
				if w.fe {
					if w.installed {
						line("Falcon's Eye ready. Restart the BBS for play and exchange.")
					} else {
						line("Files ready. Initialize locally before v3interbbs fe cycle.")
					}
					break
				}
				if w.installed {
					line("BRE ready. Restart BBS and select Barren Realms Elite in Doors.")
					line("Exchange every minute. Daily maintenance at first idle poll.")
					break
				}
				line("Files ready. Run BRE TEST in DOS and check RESULTS.TXT.")
				line("Configure door and maintenance separately. Sync using:")
				line("v3bre " + w.files[len(w.files)-1].path)
			}
		}
	}
	for len(lines) < 12 {
		line("")
	}
	if w.problem != "" {
		lines = append(lines, menuHighlightStyle.Render(fmt.Sprintf(" %-69s", breLine(w.problem))))
	} else {
		line("")
	}
	line(help)
	title := w.leagueName() + " League Setup"
	if w.step == "network" {
		title = "InterBBS League Setup"
	}
	if strings.HasPrefix(w.step, "sre") {
		title = "Solar Realms Elite - Shared Sessions"
	}
	if strings.HasPrefix(w.step, "pit") {
		title = "The Pit - Shared Sessions"
	}
	box := lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Render(menuHeaderStyle.Render(centerText(title, 70)) + "\n" + strings.Join(lines, "\n"))
	return m.globalHeaderLine() + "\n" + lipgloss.Place(m.width, m.height-1, lipgloss.Center, lipgloss.Center, box)
}

func (w *breSetup) leagueName() string {
	switch {
	case w.gw:
		return "Global War - " + w.warEngineName()
	case w.fe:
		return "Falcon's Eye"
	case w.ox:
		return "Iron Ox - " + map[string]string{"": "DOSBox-X", "rust": "Rust", "dosemu2": "DOSEMU2"}[w.engine]
	case w.lord:
		return "Inter-LORD"
	default:
		return "BRE"
	}
}
