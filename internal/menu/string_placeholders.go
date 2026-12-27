package menu

// The |XX placeholders a caller's session fills in: the handle, the node, the
// time left, the current areas. They were expanded in menu prompts only; this
// file expands them in strings.json values too, through the shared writer in
// string_hooks.go, so the same code means the same thing in both (#622).

import (
	"strconv"
	"strings"
	"time"

	"github.com/gliderlabs/ssh"
	"golang.org/x/term"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/session"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// sessionPlaceholderKeys lists every placeholder sessionPlaceholders resolves.
// It is the gate for strings: a value naming none of them is written without
// building the map. TestSessionPlaceholderKeys keeps it in step with the map.
var sessionPlaceholderKeys = append(terminalPlaceholderKeys(), []string{
	"|NODE", "|DATE", "|TIME", "|MN", "|PV", "|NEWUSERS",
	"|UH", "|ALIAS", "|HANDLE", "|LEVEL", "|NAME", "|GL", "|UN",
	"|UPLDS", "|DNLDS", "|POSTS", "|CALLS", "|LCALL", "|TL",
	"|CA", "|CAN", "|CFA", "|CFAN", "|CC", "|CCN", "|FC", "|FCN",
	"|C1", "|C2", "|C3", "|C4", "|C5", "|C6", "|C7", // the caller's colour slots
}...)

func terminalPlaceholderKeys() []string {
	keys := session.TerminalKeys()
	for i := range keys {
		keys[i] = "|" + keys[i]
	}
	return keys
}

func (e *MenuExecutor) terminalFields(node int) map[string]string {
	if e != nil {
		if sess := e.nodeSession(node); sess != nil {
			return sess.Capabilities.Fields()
		}
	}
	return map[string]string{}
}

// sessionPlaceholders returns the |XX placeholders for a caller, as a menu
// prompt and a strings.json value expand them. Before login, or with no user,
// the user values are the Guest defaults the prompt has always shown.
// currentAreaName overrides the message area name when the caller gives one.
//
// |PV, the pending-validation count, scans every user, so it is counted only
// when countPending is set and the caller is at CoSysOp level on the MAIN
// menu; otherwise it reads 0.
func (e *MenuExecutor) sessionPlaceholders(s ssh.Session, currentUser *user.User, userManager *user.UserMgr, nodeNumber int, currentMenuName string, sessionStartTime time.Time, currentAreaName string, countPending bool) map[string]string {
	newUsersStatus := "NO"
	if e.GetServerConfig().AllowNewUsers {
		newUsersStatus = "YES"
	}

	now := config.NowIn(e.GetServerConfig().Timezone)
	currentAreaTag, currentAreaDisplayName := e.resolveCurrentAreaTokens(currentUser, currentAreaName)
	currentFileAreaTag, currentFileAreaDisplayName := e.resolveCurrentFileAreaTokens(currentUser)

	placeholders := map[string]string{
		"|NODE":     strconv.Itoa(nodeNumber),
		"|DATE":     now.Format("01/02/06"),
		"|TIME":     now.Format("3:04 pm"),
		"|MN":       currentMenuName,
		"|PV":       "0",
		"|UH":       "Guest",
		"|NEWUSERS": newUsersStatus,
		"|ALIAS":    "Guest",
		"|HANDLE":   "Guest",
		"|LEVEL":    "0",
		"|NAME":     "Guest User",
		"|GL":       "",
		"|UN":       "",
		"|UPLDS":    "0",
		"|DNLDS":    "0",
		"|POSTS":    "0",
		"|CALLS":    "0",
		"|LCALL":    "Never",
		"|TL":       "N/A",
		"|CA":       currentAreaTag,
		"|CAN":      currentAreaDisplayName,
		"|CFA":      currentFileAreaTag,
		"|CFAN":     currentFileAreaDisplayName,
		"|CC":       "None",
		"|CCN":      "None",
		"|FC":       "None",
		"|FCN":      "None",
	}
	fields := e.terminalFields(nodeNumber)
	for _, key := range session.TerminalKeys() {
		placeholders["|"+key] = fields[key]
	}
	e.addColorSlots(placeholders, currentUser)
	if currentUser == nil {
		return placeholders
	}

	applyUserPlaceholders(placeholders, currentUser)

	if currentUser.CurrentMsgConferenceTag != "" {
		placeholders["|CC"] = currentUser.CurrentMsgConferenceTag
	}
	if e.ConferenceMgr != nil && currentUser.CurrentMsgConferenceID != 0 {
		if conf, ok := e.ConferenceMgr.GetByID(currentUser.CurrentMsgConferenceID); ok {
			placeholders["|CCN"] = conf.Name
		}
	}
	if currentUser.CurrentFileConferenceTag != "" {
		placeholders["|FC"] = currentUser.CurrentFileConferenceTag
	}
	if e.ConferenceMgr != nil && currentUser.CurrentFileConferenceID != 0 {
		if conf, ok := e.ConferenceMgr.GetByID(currentUser.CurrentFileConferenceID); ok {
			placeholders["|FCN"] = conf.Name
		}
	}

	placeholders["|TL"] = e.timeLeftPlaceholder(s, currentUser, sessionStartTime)

	if countPending && currentMenuName == "MAIN" && currentUser.AccessLevel >= 100 {
		placeholders["|PV"] = strconv.Itoa(pendingValidationCount(userManager))
	}
	return placeholders
}

// namedSessionPlaceholders returns the placeholders text names, in the order
// of sessionPlaceholderKeys, or nil when it names none.
func namedSessionPlaceholders(text string) []string {
	if !strings.Contains(text, "|") {
		return nil
	}
	var named []string
	for _, k := range sessionPlaceholderKeys {
		if strings.Contains(text, k) {
			named = append(named, k)
		}
	}
	return named
}

// expandStringPlaceholders expands the session placeholders, the call site's
// own codes and the |{...|} optional groups in a strings.json value written
// to terminal, the way the menu prompt expands them (see renderPromptText).
// The text has its format verbs filled in already; the values put there and
// the call site's values are escaped (callerText), and "||" is left for the
// pipe-code renderer, so none of them can be read as a code.
//
// pairs are the call site's old, new codes (|UN as the new user's number,
// say). They are matched in the same pass as the session placeholders, so a
// code the call site owns keeps its meaning, a longer code is never eaten by
// a shorter session one, and a group is judged with the call site's value.
//
// The caller is found from the terminal's registered session: the user the
// menu loop is working with where it has published one (SetStringHookUser),
// else the session's. With no session (a terminal outside one) only the call
// site's codes are filled in.
func (e *MenuExecutor) expandStringPlaceholders(terminal *term.Terminal, text string, pairs []string) string {
	placeholders := make(map[string]string, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		placeholders[pairs[i]] = pairs[i+1]
	}
	named := namedSessionPlaceholders(text)
	hasGroup := strings.Contains(text, optGroupOpen)
	if len(named) > 0 || hasGroup {
		if hs := lookupStringHookSession(terminal); hs != nil && hs.bbs != nil {
			u := hs.currentUser()
			// Only colour slots (a list row, say): fill in just those,
			// without the area, conference and time-left lookups.
			if !hasGroup && onlyColorSlots(named) {
				colours := make(map[string]string, user.ColorSlots)
				e.addColorSlots(colours, u)
				for k, v := range colours {
					if _, owned := placeholders[k]; !owned {
						placeholders[k] = v
					}
				}
				return replacePlaceholders(text, placeholders)
			}
			hs.bbs.Mutex.RLock()
			menuName := hs.bbs.CurrentMenu
			hs.bbs.Mutex.RUnlock()
			countPending := false
			for _, k := range named {
				if k == "|PV" {
					countPending = true
				}
			}
			for k, v := range e.sessionPlaceholders(hs.s, u, hs.userMgr, hs.bbs.NodeID, menuName, hs.bbs.StartTime, "", countPending) {
				if _, owned := placeholders[k]; !owned {
					placeholders[k] = v
				}
			}
		}
	}
	if len(placeholders) == 0 && !hasGroup {
		return text
	}
	return replacePlaceholders(expandOptionalGroups(text, placeholders), placeholders)
}

// onlyColorSlots reports whether every one of named is a caller colour slot.
func onlyColorSlots(named []string) bool {
	for _, k := range named {
		if !isColorSlotKey(k) {
			return false
		}
	}
	return len(named) > 0
}
