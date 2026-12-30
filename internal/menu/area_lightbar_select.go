package menu

import (
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// runSelectMessageAreaLightbar is the lightbar version of runSelectMessageArea.
// It uses arrow-key navigation and paging for large area lists, with left/right
// arrows switching the conference filter. When more than one conference has
// areas for the caller they pick the conference first, unless args is CURRENT.
func runSelectMessageAreaLightbar(c *cmdCtx, args string) (*user.User, string, error) {
	e := c.e
	s := c.s
	terminal := c.terminal
	userManager := c.userManager
	currentUser := c.currentUser
	nodeNumber := c.nodeNumber
	sessionStartTime := c.sessionStartTime
	outputMode := c.outputMode

	slog.Debug("running SELECTMSGAREA (lightbar)", "node", nodeNumber)

	termWidth, termHeight := resolveTermDims(currentUser, c.termWidth, c.termHeight)

	if currentUser == nil {
		msg := "\r\n|01Error: You must be logged in to select a message area.|07\r\n"
		_ = terminalio.WriteProcessedBytes(terminal, ansi.ReplacePipeCodes([]byte(msg)), outputMode)
		uiPause(1 * time.Second)
		return nil, "", nil
	}

	topBytes, errTop := readTemplateFile(e.templateFile("MSGAREA.TOP"))
	midBytes, errMid := readTemplateFile(e.templateFile("MSGAREA.MID"))

	if errTop != nil || errMid != nil {
		slog.Warn("MSGAREA templates unavailable, using text mode", "node", nodeNumber, "topError", errTop, "midError", errMid)
		return runSelectMessageArea(&cmdCtx{e: e, s: s, terminal: terminal, userManager: userManager, currentUser: currentUser, nodeNumber: nodeNumber, sessionStartTime: sessionStartTime, outputMode: outputMode, termWidth: termWidth, termHeight: termHeight}, args)
	}

	topBytes = injectAreaColumnHeader(topBytes)
	processedMidTemplate := string(ansi.ReplacePipeCodes(midBytes))

	// Build accessible conference list for left/right navigation.
	var accessibleConfs []accessibleConf
	var withAreas []confPickItem // the ones with an area the caller can read
	if e.ConferenceMgr != nil {
		for _, conf := range e.ConferenceMgr.ListConferences() {
			if checkACS(conf.ACS, currentUser, s, terminal, sessionStartTime) {
				accessibleConfs = append(accessibleConfs, accessibleConf{id: conf.ID, name: conf.Name})
				if findFirstAccessibleAreaInConference(e, s, terminal, currentUser, conf.ID, sessionStartTime) != nil {
					withAreas = append(withAreas, confPickItem{id: conf.ID, name: conf.Name, description: conf.Description})
				}
			}
		}
	}

	filterConfID := currentUser.CurrentMsgConferenceID

	// Message counts are read once per area list, not per rendered row: each
	// lookup opens the area's JAM base.
	var areaCounts map[int]message.AreaCounts

	buildAreaList := func(confID int) []*message.MessageArea {
		var areas []*message.MessageArea
		for _, area := range e.MessageMgr.ListAreas() {
			if area.ConferenceID != confID {
				continue
			}
			if !checkACS(area.ACSRead, currentUser, s, terminal, sessionStartTime) {
				continue
			}
			areas = append(areas, area)
		}
		sort.Slice(areas, func(i, j int) bool {
			return areas[i].Position < areas[j].Position
		})
		areaCounts = collectAreaCounts(e, areas, currentUser, nodeNumber)
		return areas
	}

	confNameFor := func(confID int) string {
		if e.ConferenceMgr != nil {
			if conf, ok := e.ConferenceMgr.GetByID(confID); ok {
				return conf.Name
			}
		}
		return "None"
	}

	p := &areaLightbarPicker[*message.MessageArea]{
		e:           e,
		terminal:    terminal,
		outputMode:  outputMode,
		currentUser: currentUser,
		nodeNumber:  nodeNumber,
		buildItemLine: func(area *message.MessageArea, displayIdx int) string {
			counts := areaCounts[area.ID]
			// The picker has no visible row numbers, so the ^ID gutter carries
			// the NEW flag for areas holding unread messages.
			gutter := padRight("", areaGutterWidth)
			if counts.New > 0 {
				gutter = string(ansi.ReplacePipeCodes([]byte(newFlagColor))) + padRight(areaNewFlag, areaGutterWidth)
			}
			line := renderAreaRow(processedMidTemplate, e, area, counts, gutter)
			return strings.TrimRight(line, "\r\n")
		},
		hint:       "|08[ |15Up|08/|15Dn|08 ] Nav  [ |15Lt|08/|15Rt|08 ] Conf  [ |15PgUp|08/|15PgDn|08 ] Page  [ |15Enter|08 ] Select  [ |15Q|08 ] Quit",
		topBytes:   topBytes,
		hiColorSeq: resolveAreaHiColor(e, c.currentUser, "MSGAREAHI", nodeNumber),
		termWidth:  termWidth,
		termHeight: termHeight,
	}
	p.computeLayout(measureAreaHeaderRows(e, topBytes, currentUser, nodeNumber))

	showConf := func(confID int) {
		filterConfID = confID
		p.items = buildAreaList(filterConfID)
		p.headerName = confNameFor(filterConfID)
		p.selectedIndex, p.topIndex = 0, 0
		p.needFullRedraw = true
	}
	p.onSideNav = func(left bool) {
		if left {
			showConf(prevConf(accessibleConfs, filterConfID))
		} else {
			showConf(nextConf(accessibleConfs, filterConfID))
		}
	}

	p.onSelect = func(idx int) (bool, *user.User, string, error) {
		area := p.items[idx]
		if !checkACS(area.ACSRead, currentUser, s, terminal, sessionStartTime) {
			return false, nil, "", nil
		}
		currentUser.CurrentMessageAreaID = area.ID
		currentUser.CurrentMessageAreaTag = area.Tag
		e.setUserMsgConference(currentUser, area.ConferenceID)
		if err := userManager.UpdateUser(currentUser); err != nil {
			slog.Error("failed to save user after area change", "node", nodeNumber, "error", err)
		}

		p.showConfirm("|08[ |15" + area.Name + " |08] |15Area Joined!|07")

		slog.Info("user changed message area",
			"node", nodeNumber, "handle", currentUser.Handle, "id", area.ID, "tag", area.Tag)
		return true, currentUser, "", nil
	}

	if len(withAreas) < 2 || strings.EqualFold(strings.TrimSpace(args), "CURRENT") {
		showConf(filterConfID)
		return p.run(s)
	}
	confTop, errTop := readTemplateFile(e.templateFile("MSGCONF.TOP"))
	confMid, errMid := readTemplateFile(e.templateFile("MSGCONF.MID"))
	if errTop != nil || errMid != nil {
		slog.Warn("MSGCONF templates unavailable, showing the current conference's areas", "node", nodeNumber, "topError", errTop, "midError", errMid)
		showConf(filterConfID)
		return p.run(s)
	}
	p.hint = "|08[ |15Up|08/|15Dn|08 ] Nav  [ |15Lt|08/|15Rt|08 ] Conf  [ |15Enter|08 ] Select  [ |15Esc|08 ] Back  [ |15Q|08 ] Quit"
	confs := newMsgConfPicker(c, withAreas, confNameFor(filterConfID), confTop, confMid)
	for {
		selectConf(confs, filterConfID)
		chosen := 0
		confs.onSelect = func(idx int) (bool, *user.User, string, error) {
			chosen = withAreas[idx].id
			return true, currentUser, "", nil
		}
		if u, next, err := confs.run(s); chosen == 0 {
			return u, next, err
		}
		showConf(chosen)
		if u, next, err := p.run(s); !p.backedOut {
			return u, next, err
		}
	}
}
