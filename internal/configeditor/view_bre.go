package configeditor

import (
	"fmt"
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
	case "network":
		line("Choose an existing V3Net subscription")
		v := m.configs.V3Net
		if !v.Enabled || len(v.Leaves) == 0 {
			line("Enable V3Net and subscribe first in section 6.")
		} else {
			for i := max(0, w.network-6); i < min(len(v.Leaves), max(0, w.network-6)+7); i++ {
				sub := v.Leaves[i]
				choice(i == w.network, fmt.Sprintf("%-18s %s", sub.Network, sub.HubURL))
			}
			line("")
			line("Create on the hub first. Each invited board then chooses Join.")
		}
		help = "Up/Down Select   C Create   Enter Join   Esc Cancel"
	case "loading":
		line("Waiting for the signed hub response...")
		help = "Esc Cancel"
	case "league":
		line("Create a private league on " + w.config.Network)
		line("League number (1-999)")
		input()
	case "season":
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
		board := w.config.Board(w.node)
		line(fmt.Sprintf("%s   League %03d   Season %d   Board %d", w.config.Network, w.config.League, w.config.Season, board))
		line("BRE home directory (absolute or relative to BBS root)")
		input()
		line(fmt.Sprintf("Install BRE.EXE and BRE.OVR under drive/%d in this directory.", board))
		line("Use a fresh game. The DOS drive folder must be mounted as C:.")
	case "review", "done":
		line(fmt.Sprintf("%s   League %03d   Season %d   Board %d of %d", w.config.Network, w.config.League, w.config.Season, w.config.Board(w.node), len(w.config.Boards)))
		line("")
		for _, f := range w.files {
			line(f.path)
		}
		line("")
		if w.step == "review" {
			line("S saves matching or new files only.")
			if w.hubFile != "" {
				for i := 1; i <= min(4, len(w.config.Boards)); i++ {
					line(fmt.Sprintf("Board %d   %s", i, w.config.Boards[i]))
				}
				if len(w.config.Boards) > 4 {
					line("Esc to review the full list.")
				}
			}
			if w.hubFile == "" {
				line("A initializes fresh BRE 0.988 with DOSBox Staging.")
				line("Adds Doors B and minute exchange with daily PLANETARY.")
				line("Backs up doors, events and v3 DOORSM. Restart BBS afterward.")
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
				if w.installed {
					line("BRE ready. Restart BBS and select Doors, B.")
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
	box := lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Render(menuHeaderStyle.Render(centerText("BRE League Setup", 70)) + "\n" + strings.Join(lines, "\n"))
	return m.globalHeaderLine() + "\n" + lipgloss.Place(m.width, m.height-1, lipgloss.Center, lipgloss.Center, box)
}
