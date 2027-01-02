package menu

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/editor"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// runNewscanConfig allows users to tag/untag message areas for their personal
// newscan. Areas that don't fit on one screen are listed by conference first.
func runNewscanConfig(c *cmdCtx, args string) (*user.User, string, error) {
	e := c.e
	s := c.s
	terminal := c.terminal
	userManager := c.userManager
	currentUser := c.currentUser
	nodeNumber := c.nodeNumber
	sessionStartTime := c.sessionStartTime
	outputMode := c.outputMode
	termWidth := c.termWidth
	termHeight := c.termHeight

	if currentUser == nil {
		e.writeString(terminal, outputMode, e.Strings().ScanConfigLoginRequired)
		uiPause(1 * time.Second)
		return nil, "", nil
	}

	sessionIH := getSessionIH(s)

	// Get all accessible message areas
	allAreas := e.MessageMgr.ListAreas()
	if len(allAreas) == 0 {
		e.writeString(terminal, outputMode, e.Strings().ScanNoAreasAvailable)
		uiPause(1 * time.Second)
		return nil, "", nil
	}

	// Build conference lookup maps for name and position.
	confNameMap := make(map[int]string)
	confPosMap := make(map[int]int)
	if e.ConferenceMgr != nil {
		for _, conf := range e.ConferenceMgr.ListConferences() {
			confNameMap[conf.ID] = conf.Name
			confPosMap[conf.ID] = conf.Position
		}
	}

	// Sort areas by conference Position, then by area Position within each conference.
	// Missing or zero-position conferences sort after known ones.
	sort.Slice(allAreas, func(i, j int) bool {
		ai, aj := allAreas[i], allAreas[j]
		ci, oki := confPosMap[ai.ConferenceID]
		cj, okj := confPosMap[aj.ConferenceID]
		if !oki || ci <= 0 {
			ci = 1<<31 - 1 // sort unknown/unset last
		}
		if !okj || cj <= 0 {
			cj = 1<<31 - 1
		}
		if ci != cj {
			return ci < cj
		}
		// Break conference-position ties by ConferenceID to prevent interleaving
		if ai.ConferenceID != aj.ConferenceID {
			return ai.ConferenceID < aj.ConferenceID
		}
		if ai.Position != aj.Position {
			return ai.Position < aj.Position
		}
		return ai.ID < aj.ID
	})

	// Build the area list with conference headers, and the same areas by
	// conference.
	var accessibleAreas, conferences []areaListItem
	currentConfID := -1
	for _, area := range allAreas {
		// Check read access
		if !checkACS(area.ACSRead, currentUser, s, terminal, sessionStartTime) {
			continue
		}

		// Add conference header if changed
		if area.ConferenceID != currentConfID {
			currentConfID = area.ConferenceID
			confName := confNameMap[area.ConferenceID]
			if confName == "" {
				confName = "General"
			}
			accessibleAreas = append(accessibleAreas, areaListItem{
				confName: confName,
				isHeader: true,
			})
			conferences = append(conferences, areaListItem{confName: confName})
		}

		item := areaListItem{area: area, confName: confNameMap[area.ConferenceID]}
		accessibleAreas = append(accessibleAreas, item)
		conf := &conferences[len(conferences)-1]
		conf.areas = append(conf.areas, item)
	}

	if len(accessibleAreas) == 0 {
		e.writeString(terminal, outputMode, e.Strings().ScanNoAccessibleAreas)
		uiPause(1 * time.Second)
		return nil, "", nil
	}

	// Create tagged map for quick lookups
	taggedMap := make(map[string]bool)
	for _, tag := range currentUser.TaggedMessageAreaTags {
		taggedMap[tag] = true
	}

	// Get terminal dimensions: prefer passed params, then user prefs, then defaults
	if termHeight <= 0 {
		termHeight = currentUser.ScreenHeight
	}
	if termHeight <= 0 {
		termHeight = 24
	}
	if termWidth <= 0 {
		termWidth = currentUser.ScreenWidth
	}
	if termWidth <= 0 {
		termWidth = 80
	}

	// Calculate horizontal centering
	// Content width: prefix(3) + name(40) + " [" (2) + icon(1) + "]" (1) + space(1) = 48 chars
	contentWidth := 48
	leftPadding := (termWidth - contentWidth) / 2
	if leftPadding < 0 {
		leftPadding = 0
	}

	// Calculate viewport dimensions
	headerLines := 6  // ANSI art header (subscribe.ans is 6 lines)
	spacingLines := 2 // Blank line after header, blank line before footer
	footerLines := 1  // Command line at bottom
	availableRows := termHeight - headerLines - spacingLines - footerLines
	if availableRows < 5 {
		availableRows = 5
	}

	// UI state. rows is what is on the screen: every area, the conferences, or
	// the areas of the conference at openConf.
	rows := accessibleAreas
	byConference := len(conferences) > 1 && len(accessibleAreas) > availableRows
	if byConference {
		rows = conferences
	}
	openConf := -1
	currentIdx := 0
	// Skip to first non-header
	for currentIdx < len(rows) && rows[currentIdx].isHeader {
		currentIdx++
	}
	viewportOffset := 0
	previousIdx := -1
	previousViewportOffset := 0

	// Helper to pad string to width
	padRight := func(s string, width int) string {
		n := utf8.RuneCountInString(s)
		if n >= width {
			return s
		}
		return s + strings.Repeat(" ", width-n)
	}

	// countTagged is how many of a conference's areas are tagged.
	countTagged := func(areas []areaListItem) int {
		n := 0
		for _, a := range areas {
			if taggedMap[a.area.Tag] {
				n++
			}
		}
		return n
	}

	// Format a single line to match the menu layout
	formatLine := func(item areaListItem, selected bool) string {
		paddingStr := strings.Repeat(" ", leftPadding)

		if item.isHeader {
			// Conference header - cyan color with one space before name
			return fmt.Sprintf("%s\x1b[0;1;36m %s\x1b[0m", paddingStr, item.confName)
		}

		prefix := "   "
		if selected {
			prefix = " > "
		}

		nameWidth, areaName, statusIcon, tagged := 40, item.confName, " ", false
		if item.area != nil {
			areaName, tagged = item.area.Name, taggedMap[item.area.Tag]
			if tagged {
				statusIcon = "\xFB" // CP437 checkmark (√)
			}
		} else {
			n := countTagged(item.areas)
			statusIcon, tagged = fmt.Sprintf("%d/%d", n, len(item.areas)), n > 0
			nameWidth -= len(statusIcon) - 1
		}

		// Use plain grey for unselected, dark cyan bg + white text for selected
		colorSeq := "\x1b[0;37m" // Plain grey (ANSI 37)
		if selected {
			colorSeq = "\x1b[1;37;46m" // Bright white text on cyan background
		}

		// Truncate area name if too long. Runes, not bytes: area names are
		// sysop-editable UTF-8 JSON and can hold multi-byte characters.
		if nameRunes := []rune(areaName); len(nameRunes) > nameWidth {
			areaName = string(nameRunes[:nameWidth-3]) + "..."
		}

		var builder strings.Builder
		builder.WriteString(paddingStr) // Add left padding for centering
		builder.WriteString(colorSeq)
		builder.WriteString(prefix)
		builder.WriteString(padRight(areaName, nameWidth))
		builder.WriteString(" [")

		if tagged {
			builder.WriteString("\x1b[1;36m") // Bright cyan for checkmark
			builder.WriteString(statusIcon)
			builder.WriteString(colorSeq)
		} else {
			builder.WriteString(statusIcon)
		}

		builder.WriteString("]")
		builder.WriteString(" ")
		builder.WriteString("\x1b[0m")

		return builder.String()
	}

	adjustViewport := func() {
		viewportOffset = scrollTop(viewportOffset, currentIdx, availableRows, len(rows))
	}

	itemStartLine := headerLines + 2 // after the header and a blank line

	// drawRow draws rows[i] in its place on the screen.
	drawRow := func(i int) {
		line := fmt.Sprintf("\x1b[%d;1H\x1b[2K", itemStartLine+i-viewportOffset) + formatLine(rows[i], i == currentIdx)
		terminalio.WriteProcessedBytes(terminal, ansi.ReplacePipeCodes([]byte(line)), outputMode)
	}

	// Draw only the viewport items
	drawItems := func() {
		for i := viewportOffset; i < viewportOffset+availableRows; i++ {
			if i < len(rows) {
				drawRow(i)
				continue
			}
			clearLine := fmt.Sprintf("\x1b[%d;1H\x1b[2K", itemStartLine+i-viewportOffset)
			terminalio.WriteProcessedBytes(terminal, []byte(clearLine), outputMode)
		}
		previousIdx, previousViewportOffset = currentIdx, viewportOffset
	}

	// Smart redraw - only updates changed lines
	smartRedraw := func() {
		if previousViewportOffset != viewportOffset {
			drawItems()
			return
		}
		drawRow(previousIdx)
		drawRow(currentIdx)
		previousIdx = currentIdx
	}

	// Initial screen draw
	terminalio.WriteProcessedBytes(terminal, []byte(ansi.ClearScreen()), outputMode)

	// Try to display ANSI header
	ansPath := e.menuFile("ansi", "NEWSCAN.ANS")
	headerContent, ansErr := ansi.GetAnsiFileContent(ansPath)
	if ansErr == nil {
		_ = writeArt(terminal, headerContent, outputMode, termWidth) // best-effort display
	} else {
		// Fallback to text header
		header := "|15Newscan Configuration|07\r\n" +
			"|08" + strings.Repeat("-", 40) + "|07\r\n" +
			"|07Tag areas to scan for new messages|07\r\n"
		terminalio.WriteProcessedBytes(terminal, ansi.ReplacePipeCodes([]byte(header)), outputMode)
	}

	// Find next selectable index (skip headers)
	findNextSelectable := func(startIdx int, direction int) int {
		idx := startIdx
		for {
			idx += direction
			if idx < 0 || idx >= len(rows) {
				return startIdx // Can't move
			}
			if !rows[idx].isHeader {
				return idx
			}
		}
	}

	// Hide cursor for cleaner display
	terminalio.WriteProcessedBytes(terminal, []byte("\x1b[?25l"), outputMode)

	// Ensure cursor is restored when we exit
	defer terminalio.WriteProcessedBytes(terminal, []byte("\x1b[?25h"), outputMode)

	adjustViewport()
	drawItems()

	// drawFooter draws the keys on the last line, centered.
	// Match footer style: Cyan command + Yellow colon + White description
	drawFooter := func() {
		keys := [][2]string{{"SPACE", "Toggle"}, {"A", "All"}, {"N", "None"}, {"ESC", "Exit"}}
		switch {
		case openConf >= 0:
			keys = [][2]string{{"SPACE", "Toggle"}, {"A", "All"}, {"N", "None"}, {"ESC", "Conferences"}, {"Q", "Exit"}}
		case byConference:
			keys = append([][2]string{{"ENTER", "Open"}}, keys...)
		}
		var parts []string
		for _, k := range keys {
			parts = append(parts, "\x1b[36m"+k[0]+"\x1b[1;33m:\x1b[0;37m"+k[1])
		}
		text := strings.Join(parts, "  ")
		padding := max(0, (termWidth-utf8.RuneCountInString(stripAreaAnsi(text)))/2)
		line := fmt.Sprintf("\x1b[%d;1H\x1b[2K", termHeight) + strings.Repeat(" ", padding) + text + "\x1b[0m"
		terminalio.WriteProcessedBytes(terminal, []byte(line), outputMode)
	}
	drawFooter()

	// showRows replaces the list, with the highlight on idx.
	showRows := func(items []areaListItem, idx int) {
		rows, currentIdx, viewportOffset = items, idx, 0
		adjustViewport()
		drawItems()
		drawFooter()
	}

	// setTagged tags or untags every area of items.
	setTagged := func(items []areaListItem, on bool) {
		for _, a := range items {
			if a.area == nil {
				continue
			}
			if on {
				taggedMap[a.area.Tag] = true
			} else {
				delete(taggedMap, a.area.Tag)
			}
		}
	}

	for {
		key, err := sessionIH.ReadKey()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, "LOGOFF", io.EOF
			}
			return nil, "", err
		}

		switch key {
		case editor.KeyArrowUp, editor.KeyCtrlE: // Up arrow
			newIdx := findNextSelectable(currentIdx, -1)
			if newIdx != currentIdx {
				currentIdx = newIdx
				adjustViewport()
				smartRedraw()
			}

		case editor.KeyArrowDown, editor.KeyCtrlX: // Down arrow
			newIdx := findNextSelectable(currentIdx, 1)
			if newIdx != currentIdx {
				currentIdx = newIdx
				adjustViewport()
				smartRedraw()
			}

		case editor.KeyPageUp, editor.KeyCtrlR: // Page Up
			moved := 0
			newIdx := currentIdx
			for moved < availableRows && newIdx > 0 {
				testIdx := findNextSelectable(newIdx, -1)
				if testIdx == newIdx {
					break
				}
				newIdx = testIdx
				moved++
			}
			if newIdx != currentIdx {
				currentIdx = newIdx
				adjustViewport()
				drawItems()
			}

		case editor.KeyPageDown, editor.KeyCtrlC: // Page Down
			moved := 0
			newIdx := currentIdx
			for moved < availableRows && newIdx < len(rows)-1 {
				testIdx := findNextSelectable(newIdx, 1)
				if testIdx == newIdx {
					break
				}
				newIdx = testIdx
				moved++
			}
			if newIdx != currentIdx {
				currentIdx = newIdx
				adjustViewport()
				drawItems()
			}

		case ' ', editor.KeyEnter: // Space or Enter - toggle; Enter opens a conference
			item := rows[currentIdx]
			switch {
			case item.area != nil:
				setTagged(rows[currentIdx:currentIdx+1], !taggedMap[item.area.Tag])
			case key == editor.KeyEnter:
				openConf = currentIdx
				showRows(item.areas, 0)
				continue
			default:
				setTagged(item.areas, countTagged(item.areas) < len(item.areas))
			}
			drawRow(currentIdx)

		case 'A', 'a': // Tag all
			if openConf >= 0 {
				setTagged(rows, true)
			} else {
				setTagged(accessibleAreas, true)
			}
			drawItems()

		case 'N', 'n': // Untag all
			if openConf >= 0 {
				setTagged(rows, false)
			} else {
				taggedMap = make(map[string]bool)
			}
			drawItems()

		case editor.KeyEsc, 'Q', 'q': // ESC or Q - exit; ESC leaves a conference
			if key == editor.KeyEsc && openConf >= 0 {
				back := openConf
				openConf = -1
				showRows(conferences, back)
				continue
			}
			// Save tagged areas to user
			var taggedTags []string
			for tag := range taggedMap {
				taggedTags = append(taggedTags, tag)
			}
			currentUser.TaggedMessageAreaTags = taggedTags

			terminalio.WriteProcessedBytes(terminal, []byte(ansi.ClearScreen()), outputMode)
			if err := userManager.UpdateUser(currentUser); err != nil {
				slog.Error("failed to save newscan config", "node", nodeNumber, "error", err)
				e.writeString(terminal, outputMode, e.Strings().ScanConfigError)
			} else {
				e.writeStringf(terminal, outputMode, e.Strings().ScanConfigSaved, len(taggedTags))
			}
			uiPause(1 * time.Second)
			return currentUser, "", nil
		}
	}
}
