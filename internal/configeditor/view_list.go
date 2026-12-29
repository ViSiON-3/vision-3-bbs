package configeditor

import (
	"fmt"
	"github.com/ViSiON-3/vision-3-bbs/internal/uitext"
	"strings"
)

// viewRecordList renders the scrollable record list.
func (m Model) viewRecordList() string {
	var b strings.Builder

	row := 0

	// Global header
	b.WriteString(m.globalHeaderLine())
	b.WriteByte('\n')
	row++

	boxW := 70
	listVisible := m.recordListVisible()

	// Fixed rows: globalheader(1) + border(1) + boxtitle(1) + colheader(1) + sep(1) + listVisible + border(1) + msg(1) + help(1)
	fixedRows := listVisible + 8
	extraV := maxInt(0, m.height-fixedRows)
	topPad := extraV / 2
	bottomPad := extraV - topPad

	for i := 0; i < topPad; i++ {
		b.WriteString(m.backdrop.Line(row))
		b.WriteByte('\n')
		row++
	}

	padL := maxInt(0, (m.width-boxW-2)/2)
	padR := maxInt(0, m.width-padL-boxW-2)

	// Top border
	b.WriteString(m.backdrop.Segment(row, 0, padL) +
		menuBorderStyle.Render("┌"+strings.Repeat("─", boxW)+"┐") +
		m.backdrop.Segment(row, m.width-maxInt(0, padR), maxInt(0, padR)))
	b.WriteByte('\n')
	row++

	// Box title (record type)
	boxTitle := menuBorderStyle.Render("│") +
		menuHeaderStyle.Render(centerText(m.recordTypeTitle(), boxW)) +
		menuBorderStyle.Render("│")
	b.WriteString(m.backdrop.Segment(row, 0, padL) + boxTitle +
		m.backdrop.Segment(row, m.width-maxInt(0, padR), maxInt(0, padR)))
	b.WriteByte('\n')
	row++

	// Column header
	colHeader := m.recordColumnHeader(boxW)
	headerLine := menuBorderStyle.Render("│") +
		menuHeaderStyle.Render(padRight(colHeader, boxW)) +
		menuBorderStyle.Render("│")
	b.WriteString(m.backdrop.Segment(row, 0, padL) + headerLine +
		m.backdrop.Segment(row, m.width-maxInt(0, padR), maxInt(0, padR)))
	b.WriteByte('\n')
	row++

	// Separator
	sepLine := m.backdrop.Segment(row, 0, padL) +
		menuBorderStyle.Render("│") +
		separatorStyle.Render(strings.Repeat("─", boxW)) +
		menuBorderStyle.Render("│") +
		m.backdrop.Segment(row, m.width-maxInt(0, padR), maxInt(0, padR))
	b.WriteString(sepLine)
	b.WriteByte('\n')
	row++

	// List rows
	total := m.recordCount()
	inReorder := m.mode == modeRecordReorder
	for i := 0; i < listVisible; i++ {
		idx := m.recordScroll + i
		isHighlight := idx == m.recordCursor
		// In reorder mode the item being moved travels with the cursor, so it is
		// painted green at its live position rather than its original one.
		isSource := inReorder && idx == m.recordCursor

		var rowContent string
		if idx < 0 || idx >= total {
			// An empty list is otherwise a blank box, leaving the only way
			// forward buried in the help bar at the foot of the screen.
			if i == 0 && total == 0 {
				if hint := m.emptyRecordListHint(); hint != "" {
					rowContent = listEmptyHintStyle.Render(padRight(" "+hint, boxW))
				} else {
					rowContent = menuItemStyle.Render(strings.Repeat(" ", boxW))
				}
			} else {
				rowContent = menuItemStyle.Render(strings.Repeat(" ", boxW))
			}
		} else {
			content := m.renderRecordRow(idx, boxW)
			switch {
			case isSource:
				// In reorder mode the moving item rides the cursor, so this is
				// also the highlighted row.
				rowContent = reorderSourceStyle.Render(content)
			case isHighlight:
				rowContent = menuHighlightStyle.Render(content)
			default:
				rowContent = menuItemStyle.Render(content)
			}
		}

		line := m.backdrop.Segment(row, 0, padL) +
			menuBorderStyle.Render("│") +
			rowContent +
			menuBorderStyle.Render("│") +
			m.backdrop.Segment(row, m.width-maxInt(0, padR), maxInt(0, padR))
		b.WriteString(line)
		b.WriteByte('\n')
		row++
	}

	// Bottom border
	b.WriteString(m.backdrop.Segment(row, 0, padL) +
		menuBorderStyle.Render("└"+strings.Repeat("─", boxW)+"┘") +
		m.backdrop.Segment(row, m.width-maxInt(0, padR), maxInt(0, padR)))
	b.WriteByte('\n')
	row++

	// Message/fill
	if m.message != "" {
		msgLine := m.backdrop.Segment(row, 0, padL) +
			flashMessageStyle.Render(" "+padRight(m.message, boxW)) +
			m.backdrop.Segment(row, m.width-(padR+1), padR+1)
		b.WriteString(msgLine)
	} else {
		b.WriteString(m.backdrop.Line(row))
	}
	b.WriteByte('\n')
	row++

	for i := 0; i < bottomPad; i++ {
		b.WriteString(m.backdrop.Line(row))
		b.WriteByte('\n')
		row++
	}

	var helpStr string
	if inReorder {
		helpStr = "Up/Down - Move  |  Enter - Confirm  |  ESC - Cancel"
		if m.recordType == "msgarea" && m.reorderSourceIdx >= 0 && m.reorderSourceIdx < len(m.configs.MsgAreas) {
			confID := m.configs.MsgAreas[m.reorderSourceIdx].ConferenceID
			cTag := confTagByID(m.configs.Conferences, confID)
			helpStr = fmt.Sprintf("Reorder within: %s  |  Up/Down - Move  |  Enter - Confirm  |  ESC - Cancel", cTag)
		}
	} else if m.recordTypeSupportsReorder() {
		helpStr = "Enter - Edit  |  I - Insert  |  D - Delete  |  P - Position  |  ESC - Return"
	} else if m.recordType == "ftn" {
		helpStr = "Enter - Edit  |  I - Insert  |  D - Delete  |  G - Global  |  ESC - Return"
	} else if m.recordType == "qwknet" {
		helpStr = "Enter - Edit  |  I - New (Wizard)  |  W - Wizard  |  D - Delete  |  G - Global  |  ESC - Return"
	} else if m.recordType == "v3netleaf" {
		helpStr = "Enter - Edit  |  I - New (Wizard)  |  B - Registry  |  D - Delete  |  S - Save  |  ESC - Return"
	} else if m.recordType == "v3nethub" {
		helpStr = "Enter - Edit  |  I - New (Wizard)  |  N - Nodes  |  D - Delete  |  S - Save  |  ESC - Return"
	} else if m.recordType == "ftnlink" {
		helpStr = "Enter - Edit  |  I - Insert  |  D - Delete  |  ESC - Return"
	} else {
		helpStr = "Enter - Edit  |  I - Insert  |  D - Delete  |  ESC - Return"
	}
	helpText := centerText(helpStr, m.width)
	b.WriteString(helpBarStyle.Render(helpText))

	return b.String()
}

// emptyRecordListHint returns the line shown in place of the first list row
// when a record list has nothing in it, telling the operator what the empty
// box means and which key fills it. Returns "" for record types that need no
// explanation.
func (m Model) emptyRecordListHint() string {
	switch m.recordType {
	case "v3nethub":
		return "Only operators running their own hub/network will have entries here."
	case "ftn":
		return "No networks yet — press I to add one (FTN setup wizard)."
	case "ftnlink":
		return "No links yet — press I to add this network's uplink."
	case "qwknet":
		return "No QWK networks yet — press I to join one (QWK network wizard)."
	case "v3netleaf":
		return "No subscriptions yet — press I for the wizard, or B to browse the registry."
	case "doorcategory":
		return "No categories yet — press I to add one. Uncategorized doors list under Other."
	case "msgarea", "filearea", "conference", "door", "event", "protocol", "archiver", "login":
		return "Nothing configured yet — press I to insert the first entry."
	}
	return ""
}

// recordTypeTitle returns a human-readable title for the current record type.
func (m Model) recordTypeTitle() string {
	switch m.recordType {
	case "msgarea":
		return "Message Areas"
	case "filearea":
		return "File Areas"
	case "conference":
		return "Conferences"
	case "doorcategory":
		return "Door Categories"
	case "door":
		return "Doors"
	case "event":
		return "Event Scheduler"
	case "ftn":
		return "Echomail Networks"
	case "ftnlink":
		return "Echomail Links"
	case "protocol":
		return "Transfer Protocols"
	case "archiver":
		return "Archivers"
	case "login":
		return "Login Sequence"
	case "v3netleaf":
		return "V3Net Subscriptions"
	case "v3nethub":
		return "V3Net Hosted Networks"
	case "qwknet":
		return "QWK Networks"
	}
	return "Records"
}

// recordColumnHeader returns the column header text for the current record type.
func (m Model) recordColumnHeader(boxW int) string {
	switch m.recordType {
	case "msgarea":
		return "  #  Conf      Tag              Name                        Type"
	case "filearea":
		return "  #  Tag                  Name                         Path"
	case "conference":
		return " Pos  #  Tag               Name                         ACS"
	case "doorcategory":
		return "  Code              Name                              Access"
	case "door":
		// Code is capped at 16 chars and type labels at 6 ("SyncJS"/"Native"),
		// so both columns are sized tight and Name gets the remaining width.
		// Widths leave a 2-space margin on each side of the 70-col box.
		return fmt.Sprintf("  %-16s  %-40s  %-6s", "Code", "Name", "Type")
	case "event":
		return fmt.Sprintf(" %3s  %-34s %-25s %s", "#", "Name", "Runs", "On")
	case "ftn":
		return "  Network                 Own Address                  Tosser"
	case "ftnlink":
		return "  Network        Address                  Name                Flavour"
	case "protocol":
		return "  Key    Name                           Send Cmd"
	case "archiver":
		return "  ID     Name                  Ext      Enabled"
	case "login":
		return "  #  Command          Data"
	case "v3netleaf":
		return fmt.Sprintf("   #  %-30s %-14s %s", "Hub URL", "Network", "Board")
	case "v3nethub":
		return fmt.Sprintf("   #  %-16s %s", "Network", "Description")
	case "qwknet":
		return fmt.Sprintf("  %-14s %-8s %-30s %s", "Network", "Hub", "Host", "Enabled")
	}
	return ""
}

// renderRecordRow renders a single row in the record list.
func (m Model) renderRecordRow(idx, boxW int) string {
	var content string

	switch m.recordType {
	case "msgarea":
		if idx < len(m.configs.MsgAreas) {
			a := m.configs.MsgAreas[idx]
			cTag := confTagByID(m.configs.Conferences, a.ConferenceID)
			content = fmt.Sprintf(" %3d  %-8s  %-16s %-27s %s", a.ID, padRight(cTag, 8), padRight(a.Tag, 16), padRight(a.Name, 27), a.AreaType)
		}
	case "filearea":
		if idx < len(m.configs.FileAreas) {
			a := m.configs.FileAreas[idx]
			content = fmt.Sprintf(" %3d  %-20s %-28s %s", a.ID, padRight(a.Tag, 20), padRight(a.Name, 28), a.Path)
		}
	case "conference":
		if idx < len(m.configs.Conferences) {
			c := m.configs.Conferences[idx]
			content = fmt.Sprintf(" %3d %3d  %-17s %-28s %s", c.Position, c.ID, padRight(c.Tag, 17), padRight(c.Name, 28), c.ACS)
		}
	case "doorcategory":
		if idx < len(m.configs.Server.DoorCategories) {
			c := m.configs.Server.DoorCategories[idx]
			content = fmt.Sprintf("  %-16s  %-32s  %d %s", padRight(c.Code, 16), padRight(c.Name, 32), c.MinAccessLevel, c.ACS)
		}
	case "door":
		keys := m.doorKeys()
		if idx < len(keys) {
			k := keys[idx]
			d := m.configs.Doors[k]
			content = fmt.Sprintf("  %-16s  %-40s  %-6s", padRight(k, 16), padRight(d.Name, 40), doorTypeLabel(&d))
		}
	case "event":
		if idx < len(m.configs.Events.Events) {
			e := m.configs.Events.Events[idx]
			runs := truncateWithEllipsis(eventRuns(m.configs.Events.Events, e), 25)
			content = fmt.Sprintf(" %3d  %s %s %s", idx+1, padRight(truncateWithEllipsis(e.Name, 34), 34), padRight(runs, 25), uitext.BoolToYN(e.Enabled))
		}
	case "ftn":
		keys := m.ftnNetworkKeys()
		if idx < len(keys) {
			k := keys[idx]
			n := m.configs.FTN.Networks[k]
			content = fmt.Sprintf("  %-22s %-28s %s", padRight(k, 22), padRight(n.OwnAddress, 28), uitext.BoolToYN(n.InternalTosserEnabled))
		}
	case "ftnlink":
		refs := m.ftnAllLinkRefs()
		if idx < len(refs) {
			ref := refs[idx]
			nc := m.configs.FTN.Networks[ref.networkKey]
			lnk := nc.Links[ref.linkIdx]
			flavour := lnk.Flavour
			if flavour == "" {
				flavour = "Normal"
			}
			content = fmt.Sprintf("  %-14s %-24s %-20s %s",
				padRight(ref.networkKey, 14), padRight(lnk.Address, 24), padRight(lnk.Name, 20), flavour)
		}
	case "protocol":
		if idx < len(m.configs.Protocols) {
			p := m.configs.Protocols[idx]
			content = fmt.Sprintf("  %-6s  %-30s %s", padRight(p.Key, 6), padRight(p.Name, 30), p.SendCmd)
		}
	case "archiver":
		if idx < len(m.configs.Archivers.Archivers) {
			a := m.configs.Archivers.Archivers[idx]
			content = fmt.Sprintf("  %-6s  %-20s %-8s %s", padRight(a.ID, 6), padRight(a.Name, 20), padRight(a.Extension, 8), uitext.BoolToYN(a.Enabled))
		}
	case "login":
		if idx < len(m.configs.LoginSeq) {
			l := m.configs.LoginSeq[idx]
			content = fmt.Sprintf(" %3d  %-16s %s", idx+1, padRight(l.Command, 16), l.Data)
		}
	case "v3netleaf":
		if idx < len(m.configs.V3Net.Leaves) {
			l := m.configs.V3Net.Leaves[idx]
			boards := ""
			if len(l.Boards) > 0 {
				boards = l.Boards[0]
				if len(l.Boards) > 1 {
					boards += fmt.Sprintf(" (+%d)", len(l.Boards)-1)
				}
			}
			content = fmt.Sprintf(" %3d  %-30s %-14s %s", idx+1, padRight(l.HubURL, 30), padRight(l.Network, 14), boards)
		}
	case "v3nethub":
		if idx < len(m.configs.V3Net.Hub.Networks) {
			n := m.configs.V3Net.Hub.Networks[idx]
			content = fmt.Sprintf(" %3d  %-16s %s", idx+1, padRight(n.Name, 16), n.Description)
		}
	case "qwknet":
		keys := m.qwkNetworkKeys()
		if idx < len(keys) {
			k := keys[idx]
			n := m.configs.QWKNet.Networks[k]
			content = fmt.Sprintf("  %-14s %-8s %-30s %s", padRight(k, 14), padRight(n.HubID, 8), padRight(n.HostPort(), 30), uitext.BoolToYN(n.Enabled))
		}
	}

	if content == "" {
		content = strings.Repeat(" ", boxW)
	}

	// Ensure content fills the box width
	content = padRight(content, boxW) // rune-aware: pads or cuts to boxW columns

	return content
}

// ftnNetworkKeys returns sorted keys of the FTN networks map.
func (m Model) ftnNetworkKeys() []string {
	keys := make([]string, 0, len(m.configs.FTN.Networks))
	for k := range m.configs.FTN.Networks {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}
