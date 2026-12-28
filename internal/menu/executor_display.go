package menu

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/scripting"
	"github.com/ViSiON-3/vision-3-bbs/internal/stringhook"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/ViSiON-3/vision-3-bbs/internal/timeleft"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"github.com/gliderlabs/ssh"
	"golang.org/x/term"
)

func (e *MenuExecutor) resolveCurrentAreaTokens(currentUser *user.User, currentAreaName string) (string, string) {
	areaTag := "None"
	areaName := strings.TrimSpace(currentAreaName)

	if currentUser == nil {
		if areaName == "" {
			areaName = "None"
		}
		return areaTag, areaName
	}

	if currentUser.CurrentMessageAreaTag != "" {
		areaTag = currentUser.CurrentMessageAreaTag
	}
	if e.MessageMgr != nil && currentUser.CurrentMessageAreaID > 0 {
		if area, found := e.MessageMgr.GetAreaByID(currentUser.CurrentMessageAreaID); found {
			if strings.TrimSpace(area.Tag) != "" {
				areaTag = area.Tag
			}
			if strings.TrimSpace(area.Name) != "" {
				areaName = area.Name
			}
		}
	}

	if areaName == "" {
		areaName = "None"
	}
	return areaTag, areaName
}

// resolveFileConferencePath returns "Conference > File Area Name" as plain text.
// Colors should be applied in the template surrounding the placeholder.
func (e *MenuExecutor) resolveFileConferencePath(currentUser *user.User) string {
	confName := "Local"
	areaName := "None"
	if currentUser == nil || e.FileMgr == nil {
		return confName + " > " + areaName
	}
	if currentUser.CurrentFileAreaID > 0 {
		if area, found := e.FileMgr.GetAreaByID(currentUser.CurrentFileAreaID); found {
			if strings.TrimSpace(area.Name) != "" {
				areaName = area.Name
			}
			if area.ConferenceID != 0 && e.ConferenceMgr != nil {
				if conf, found := e.ConferenceMgr.GetByID(area.ConferenceID); found && strings.TrimSpace(conf.Name) != "" {
					confName = conf.Name
				}
			}
		}
	}
	return confName + " > " + areaName
}

// resolveCurrentFileAreaTokens returns the tag and display name for the user's
// current file area. If no file area is set or the area cannot be found, it
// returns "None" for both values.
func (e *MenuExecutor) resolveCurrentFileAreaTokens(currentUser *user.User) (string, string) {
	areaTag := "None"
	areaName := "None"

	if currentUser == nil {
		return areaTag, areaName
	}

	if currentUser.CurrentFileAreaTag != "" {
		areaTag = currentUser.CurrentFileAreaTag
	}
	if e.FileMgr != nil && currentUser.CurrentFileAreaID > 0 {
		if area, found := e.FileMgr.GetAreaByID(currentUser.CurrentFileAreaID); found {
			if strings.TrimSpace(area.Tag) != "" {
				areaTag = area.Tag
			}
			if strings.TrimSpace(area.Name) != "" {
				areaName = area.Name
			}
		}
	}

	return areaTag, areaName
}

// callerText prepares text a caller set (a handle, a real name, a location, a
// note, a one-liner, a filename) to go into a pipe-coded line: its colour codes
// still colour and its screen codes print as typed, so it cannot clear or scroll
// someone else's screen. Formats and templates are the sysop's and keep every
// code, so escape the value, not the line, and only where the line is expanded
// afterwards. Cut the value to length first: a code cut in half is harmless once
// escaped, but escaping first could leave half of a doubled pipe.
func callerText(s string) string {
	return ansi.EscapeScreenPipeCodes(s)
}

// applyCommonTemplateTokens replaces pipe-style tokens (|CFAN, |CFA, |CAN, |CA,
// |UH, |NODE, |DATE, |TIME, etc.) in template bytes before ANSI pipe-code
// processing.  This mirrors the substitution that displayMenuPrompt performs so
// templates behave consistently with prompts.  Longer tokens are replaced first
// to avoid prefix collisions (e.g. |CFAN before |CFA, |CAN before |CA).
func (e *MenuExecutor) applyCommonTemplateTokens(data []byte, currentUser *user.User, nodeNumber int) []byte {
	now := config.NowIn(e.GetServerConfig().Timezone)
	fileAreaTag, fileAreaName := e.resolveCurrentFileAreaTokens(currentUser)
	msgAreaTag, msgAreaName := e.resolveCurrentAreaTokens(currentUser, "")

	tokens := map[string]string{
		"|NODE":      strconv.Itoa(nodeNumber),
		"|DATE":      now.Format("01/02/06"),
		"|TIME":      now.Format("3:04 pm"),
		"|CA":        msgAreaTag,
		"|CAN":       msgAreaName,
		"|CFA":       fileAreaTag,
		"|CFAN":      fileAreaName,
		"|FCONFPATH": e.resolveFileConferencePath(currentUser),
		"|UH":        "Guest",
		"|ALIAS":     "Guest",
		"|HANDLE":    "Guest",
		"|LEVEL":     "0",
		"|CC":        "None",
		"|CCN":       "None",
		"|FC":        "None",
		"|FCN":       "None",
	}
	// No caller colours (|C1-|C7) here: templates are menu-set art, which
	// draws the board's defaults (ansi.SetColorSlotDefaults). A session on
	// a caller's own theme draws that theme's defaults instead.
	if e.parent != nil && !e.sharesTheme {
		e.addColorSlots(tokens, nil)
	}
	if currentUser != nil {
		handle := callerText(currentUser.Handle)
		tokens["|UH"] = handle
		tokens["|ALIAS"] = handle
		tokens["|HANDLE"] = handle
		tokens["|LEVEL"] = strconv.Itoa(currentUser.AccessLevel)
		if currentUser.CurrentMsgConferenceTag != "" {
			tokens["|CC"] = currentUser.CurrentMsgConferenceTag
		}
		if currentUser.CurrentFileConferenceTag != "" {
			tokens["|FC"] = currentUser.CurrentFileConferenceTag
		}
		if e.ConferenceMgr != nil {
			if currentUser.CurrentMsgConferenceID != 0 {
				if conf, ok := e.ConferenceMgr.GetByID(currentUser.CurrentMsgConferenceID); ok {
					tokens["|CCN"] = conf.Name
					if tokens["|CC"] == "None" {
						tokens["|CC"] = conf.Tag
					}
				}
			}
			if currentUser.CurrentFileConferenceID != 0 {
				if conf, ok := e.ConferenceMgr.GetByID(currentUser.CurrentFileConferenceID); ok {
					tokens["|FCN"] = conf.Name
					if tokens["|FC"] == "None" {
						tokens["|FC"] = conf.Tag
					}
				}
			}
		}
	}

	// Sort longest-key-first so |CFAN is replaced before |CFA, etc.
	keys := make([]string, 0, len(tokens))
	for k := range tokens {
		keys = append(keys, k)
	}
	sort.SliceStable(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	pairs := make([]string, 0, len(tokens)*2)
	for _, k := range keys {
		pairs = append(pairs, k, tokens[k])
	}
	return []byte(strings.NewReplacer(pairs...).Replace(string(data)))
}

// displayFile reads and displays an ANSI file from the MENU SET's ansi directory.
// If clearFirst is true, prepends the ANSI clear sequence so clear and content go out in one write.
//
// termHeight is the session's negotiated terminal height; pass 0 when it is not
// known. When it is known, the art's rendered geometry is checked first and a
// warning is logged if drawing it would scroll the screen. That is worth
// catching because a scroll shifts the whole image up a row while absolute
// cursor positioning (BAR lightbar overlays, field coordinates) stays put, so
// the two silently desynchronise on short terminals — e.g. SyncTERM at 24 rows
// with its status line showing.
func (e *MenuExecutor) displayFile(terminal *term.Terminal, filename string, outputMode ansi.OutputMode, termWidth, termHeight int, clearFirst ...bool) error {
	// Construct full path using MenuSetPath
	filePath := e.menuFile("ansi", filename)

	// Read ANSI content via helper (strips SAUCE metadata)
	data, err := ansi.GetAnsiFileContent(filePath)
	if err != nil {
		slog.Error("failed to read ANSI file", "path", filePath, "error", err)
		writeErr := e.writeStringf(terminal, outputMode, e.Strings().ExecFileLoadError, filename)
		if writeErr != nil {
			slog.Error("failed writing displayFile error message", "error", writeErr)
			return fmt.Errorf("read: %w; write error: %w", err, writeErr)
		}
		return err
	}
	return e.writeDisplayFile(terminal, filename, filePath, data, outputMode, termWidth, termHeight, len(clearFirst) > 0 && clearFirst[0])
}

// displayFileIfPresent is displayFile for a screen with a fallback of its
// own: when the file cannot be read it writes nothing and returns the read
// error, so the caller shows only its fallback instead of displayFile's load
// error text followed by the fallback.
func (e *MenuExecutor) displayFileIfPresent(terminal *term.Terminal, filename string, outputMode ansi.OutputMode, termWidth, termHeight int) error {
	filePath := e.menuFile("ansi", filename)
	data, err := ansi.GetAnsiFileContent(filePath)
	if err != nil {
		return err
	}
	return e.writeDisplayFile(terminal, filename, filePath, data, outputMode, termWidth, termHeight, false)
}

// A display hangup leaves the transport open until session cleanup. Dispatch
// must skip the usual logoff message after the last screen.
var errDisplayHangup = fmt.Errorf("display hangup: %w", io.EOF)

// cutHangup runs on trusted art before substitutions so a caller's rumor
// cannot end another caller's session.
func cutHangup(data []byte) ([]byte, bool) {
	before, _, found := bytes.Cut(data, []byte("@HANGUP@"))
	return before, found
}

// writeDisplayFile writes the loaded contents of filename (at filePath) for
// displayFile and displayFileIfPresent, expanding AT and pipe codes.
func (e *MenuExecutor) writeDisplayFile(terminal *term.Terminal, filename, filePath string, data []byte, outputMode ansi.OutputMode, termWidth, termHeight int, clearFirst bool) error {
	// Decide the encoding from the whole file, even when the prefix alone is valid UTF-8.
	data, hangup := cutHangup(ansi.ArtForOutput(data, outputMode))
	if err := e.writeDisplayArt(terminal, filename, filePath, data, outputMode, termWidth, termHeight, clearFirst); err != nil {
		return err
	}
	if hangup {
		return errDisplayHangup
	}
	return nil
}

// String includes can run inside a prompt with no session control.
func (e *MenuExecutor) displayStringFile(terminal *term.Terminal, filename string, outputMode ansi.OutputMode, width, height int) error {
	path := e.menuFile("ansi", filename)
	data, err := ansi.GetAnsiFileContent(path)
	if err != nil {
		return err
	}
	return e.writeDisplayArt(terminal, filename, path, ansi.ArtForOutput(data, outputMode), outputMode, width, height, false)
}

func (e *MenuExecutor) writeDisplayArt(terminal *term.Terminal, filename, filePath string, data []byte, outputMode ansi.OutputMode, termWidth, termHeight int, clearFirst bool) error {
	if clearFirst {
		data = append([]byte(ansi.ClearScreen()), data...)
	}

	// Expand AT-codes before pipe code processing.
	// Use level 1 (default MinLevel) since displayFile lacks user context.
	// The art is still CP437 on a CP437 terminal, so the rumor must be too.
	data = expandRandomRumorATCode(data, e.dataDir(), 1, outputMode == ansi.OutputModeCP437)

	// Process pipe codes before output — ANSI escape sequences produced are
	// ASCII-safe and work correctly in both CP437 and UTF-8 output modes.
	data = ansi.ReplacePipeCodes(data)

	// Measured from the home position, so this under-reports for art drawn
	// without clearing first — it warns on art that is too tall no matter where
	// it starts, and stays quiet otherwise rather than crying wolf.
	if ansi.ArtOverflowsHeight(data, 80, termHeight) {
		rows, lastCols := ansi.ArtGeometry(data, 80)
		slog.Warn("ANSI art extends past the bottom of the terminal and will scroll or be clipped",
			"file", filename, "termHeight", termHeight, "artRows", rows, "lastRowCols", lastCols)
	}

	if writeErr := writeArt(terminal, data, outputMode, termWidth); writeErr != nil {
		slog.Error("failed to write ANSI file", "path", filePath, "error", writeErr)
		return writeErr
	}

	return nil
}

// writeArt writes ANSI art to the terminal, making its line breaks explicit on
// terminals wider than the art (see fitArt). On a UTF-8 terminal CP437 art is
// converted first (see ansi.ArtForOutput); CP437 output is written raw.
func writeArt(terminal *term.Terminal, data []byte, outputMode ansi.OutputMode, termWidth int) error {
	data = ansi.ArtForOutput(data, outputMode)
	data = fitArt(terminal, data, termWidth, outputMode == ansi.OutputModeUTF8)
	if outputMode == ansi.OutputModeCP437 {
		_, err := terminal.Write(data)
		return err
	}
	return terminalio.WriteProcessedBytes(terminal, data, outputMode)
}

// displayPrompt handles rendering the menu prompt, including file includes and placeholder substitution.
// Added currentAreaName parameter
// applyUserPlaceholders fills in the placeholders taken straight off the user
// record. Callers seed the map with logged-out defaults first; every key set
// here overwrites one of those defaults, except |LCALL, which is deliberately
// left at "Never" when there is no previous call to report.
func applyUserPlaceholders(placeholders map[string]string, u *user.User) {
	if u == nil {
		return
	}
	handle := callerText(u.Handle)
	placeholders["|UH"] = handle
	placeholders["|ALIAS"] = handle
	placeholders["|HANDLE"] = handle
	placeholders["|LEVEL"] = strconv.Itoa(u.AccessLevel)
	placeholders["|NAME"] = callerText(u.RealName)
	placeholders["|GL"] = callerText(u.GroupLocation)
	placeholders["|UN"] = callerText(u.PrivateNote)
	placeholders["|UPLDS"] = strconv.Itoa(u.NumUploads)
	placeholders["|DNLDS"] = strconv.Itoa(u.NumDownloads)
	placeholders["|POSTS"] = strconv.Itoa(u.MessagesPosted)
	placeholders["|CALLS"] = strconv.Itoa(u.TimesCalled)
	// PreviousLogin, not LastLogin: Authenticate() stamps LastLogin with "now"
	// at the start of the session, so |LCALL would otherwise always read as
	// today. A first-time caller has no previous visit and keeps "Never".
	if !u.PreviousLogin.IsZero() {
		placeholders["|LCALL"] = boardTime(u.PreviousLogin).Format("01/02/06")
	}
}

func (e *MenuExecutor) displayPrompt(s ssh.Session, terminal *term.Terminal, menu *MenuRecord, currentUser *user.User, userManager *user.UserMgr, nodeNumber int, currentMenuName string, sessionStartTime time.Time, outputMode ansi.OutputMode, currentAreaName string) error {
	// Display only: these callers read the caller's input themselves, so a
	// script in place of the prompt is given no prompt kind to answer.
	_, err := e.displayPromptKind(s, terminal, menu, currentUser, userManager, nodeNumber, currentMenuName, sessionStartTime, outputMode, currentAreaName, "")
	return err
}

// displayMenuPrompt is displayPrompt for the run loop. When the default
// prompt is a strings.json value that runs a script, the script stands in for
// a menu prompt (scripting.PromptMenu) and may answer it; the answer comes
// back for the loop to act on (see runLoopState.menuPromptAnswer).
func (e *MenuExecutor) displayMenuPrompt(s ssh.Session, terminal *term.Terminal, menu *MenuRecord, currentUser *user.User, userManager *user.UserMgr, nodeNumber int, currentMenuName string, sessionStartTime time.Time, outputMode ansi.OutputMode, currentAreaName string) (promptAnswer, error) {
	return e.displayPromptKind(s, terminal, menu, currentUser, userManager, nodeNumber, currentMenuName, sessionStartTime, outputMode, currentAreaName, scripting.PromptMenu)
}

// displayPromptKind is the body of displayPrompt and displayMenuPrompt; kind
// is the prompt kind a script in place of the default prompt is given.
func (e *MenuExecutor) displayPromptKind(s ssh.Session, terminal *term.Terminal, menu *MenuRecord, currentUser *user.User, userManager *user.UserMgr, nodeNumber int, currentMenuName string, sessionStartTime time.Time, outputMode ansi.OutputMode, currentAreaName string, kind string) (promptAnswer, error) {
	var none promptAnswer
	// In the run loop, a caller's custom prompt is the whole prompt, in
	// place of PROMPT1 and PROMPT2. It is rendered on its own (see
	// renderCustomPrompt), so it never reaches the default prompt's hooks.
	custom := ""
	if kind == scripting.PromptMenu {
		custom = e.customPromptFor(currentUser, s, sessionStartTime)
	}
	promptParts := make([]string, 0, 2)
	if custom == "" && strings.TrimSpace(menu.Prompt1) != "" {
		promptParts = append(promptParts, menu.Prompt1)
	}
	if custom == "" && strings.TrimSpace(menu.Prompt2) != "" {
		promptParts = append(promptParts, menu.Prompt2)
	}

	if currentMenuName == "MAIN" {
		isAdmin := currentUser != nil && currentUser.AccessLevel >= 100
		pendingCount := pendingValidationCount(userManager)
		showValidationLine := isAdmin && pendingCount > 0
		if !showValidationLine {
			filtered := make([]string, 0, len(promptParts))
			for _, part := range promptParts {
				if strings.Contains(part, "|PV") {
					continue
				}
				filtered = append(filtered, part)
			}
			promptParts = filtered
		}
	}

	promptString := strings.Join(promptParts, "\r\n")

	leadWritten := false // the prompt's leading line break is already written
	if promptString == "" && custom == "" {
		if e.Strings().DefPrompt != "" { // Use loaded strings
			promptString = e.Strings().DefPrompt
		} else {
			slog.Warn("default prompt empty and menu prompt fields empty, no prompt will be displayed", "menu", currentMenuName)
			return none, nil // Explicitly return nil if no prompt string can be determined
		}
		// The default prompt is a strings.json value, so it can run a script
		// or show a file (see string_hooks.go). The hook is read before any
		// placeholder is expanded, so a substituted handle cannot start one;
		// text after a file is expanded as usual below.
		switch h := stringhook.Parse(promptString); h.Kind {
		case stringhook.Script:
			_ = terminalio.WriteProcessedBytes(terminal, []byte("\r\n"), outputMode)
			return e.renderPrompt(terminal, outputMode, promptString, nil, kind)
		case stringhook.File:
			// A missing file leaves the whole value to be printed as written.
			width, height := stringHookTermSize(terminal)
			_ = terminalio.WriteProcessedBytes(terminal, []byte("\r\n"), outputMode)
			if err := e.displayStringFile(terminal, h.Target, outputMode, width, height); err != nil {
				warnStringHookOnce(promptString, "file not found", "file", h.Target, "error", err)
				leadWritten = true // the line break is already written
				break
			}
			if h.Rest == "" {
				return none, nil
			}
			// The text continues where the file left the cursor.
			promptString, leadWritten = h.Rest, true
		case stringhook.Escaped:
			promptString = h.Rest
		}
	}

	slog.Debug("displaying menu prompt", "menu", currentMenuName)

	// The prompt gets every placeholder; |PV is counted when the menu and
	// the caller's level call for it (see sessionPlaceholders).
	placeholders := e.sessionPlaceholders(s, currentUser, userManager, nodeNumber, currentMenuName, sessionStartTime, currentAreaName, true)

	rumorLevel := 1 // default MinLevel when no user context
	if currentUser != nil {
		rumorLevel = currentUser.AccessLevel
	}
	userCount := 0
	if userManager != nil {
		userCount = userManager.GetUserCount()
	}
	var rawPromptBytes []byte
	if promptString != "" {
		rawPromptBytes = e.renderPromptText(promptString, placeholders,
			userCount, e.activeNodeCount(), rumorLevel)
	}
	if custom != "" {
		// In the caller's prompt colour unless the text sets its own, and
		// what they type after it in their input colour, a space on.
		line := []byte(placeholders[ansi.ColorSlotCode(1)])
		line = append(line, renderCustomPrompt(custom, placeholders)...)
		line = append(line, placeholders[ansi.ColorSlotCode(2)]+" "...)
		rawPromptBytes = append(line, rawPromptBytes...)
	}

	// 4. Process character encoding based on outputMode (Reverted to manual loop)
	var finalBuf bytes.Buffer
	if !leadWritten {
		finalBuf.Write([]byte("\r\n")) // Add newline prefix
	}

	for i := 0; i < len(rawPromptBytes); i++ {
		b := rawPromptBytes[i]
		if b < 128 || outputMode == ansi.OutputModeCP437 {
			// ASCII or CP437 mode, write raw byte
			finalBuf.WriteByte(b)
		} else {
			// UTF-8 mode, convert extended characters
			r := ansi.Cp437ToUnicode[b] // Use the exported map
			if r == 0 && b != 0 {
				finalBuf.WriteByte('?') // Fallback
			} else if r != 0 {
				finalBuf.WriteRune(r)
			}
		}
	}

	// 5. Write the final processed bytes using the terminal's standard Write (Reverted)
	err := terminalio.WriteProcessedBytes(terminal, finalBuf.Bytes(), outputMode)
	if err != nil {
		slog.Error("failed writing processed prompt", "menu", currentMenuName, "error", err)
		return none, err
	}

	return none, nil
}

// includeTagRe matches %%filename.ext%% include tags. Package-level so menu
// renders don't recompile it on every call and recursion level.
var includeTagRe = regexp.MustCompile(`%%[a-zA-Z0-9_\-]+\.[a-zA-Z0-9]+%%`)

// renderPromptText turns a raw prompt into the bytes to write, applying every
// expansion in the order they must happen.
//
// Extracted from displayPrompt so the ordering can be tested directly: it is
// load-bearing and fails quietly when wrong. Includes used to run last, which
// meant nothing inside an included file was ever expanded and the markup
// reached the screen verbatim.
//
// The order is:
//
//  1. %%file.ans%% includes, so included content is treated exactly like text
//     written inline. First rather than last for safety too: a placeholder
//     whose value happens to contain an include tag cannot pull in a file,
//     and |GL and |UN are user-settable.
//  2. |{...|} optional groups, while the placeholder tokens are still present
//     to test for emptiness.
//  3. |XX placeholders, longest first so |CAN is not eaten by |CA.
//  4. @CODE@ AT-codes.
//  5. @RR@ random rumor.
//  6. Pipe colour codes, once everything else has resolved.
func (e *MenuExecutor) renderPromptText(prompt string, placeholders map[string]string,
	userCount, activeCount, rumorLevel int) []byte {

	prompt = e.processFileIncludes(prompt, 0)
	prompt = expandOptionalGroups(prompt, placeholders)

	// Longest key first, so |CAN is matched before |CA, and "||" left alone,
	// as optional-group scanning does: the two have to agree on how prefix
	// collisions and escapes resolve, and one copy stops them drifting apart.
	prompt = replacePlaceholders(prompt, placeholders)

	out := replaceMenuATCode([]byte(prompt), "UC", strconv.Itoa(userCount))
	out = replaceMenuATCode(out, "U", strconv.Itoa(activeCount))
	if hasNetOnlineCode(out) {
		out = replaceMenuATCode(out, "UN", strconv.Itoa(e.v3netOnlineCount()))
	}
	out = expandRandomRumorATCode(out, e.dataDir(), rumorLevel, false)

	return ansi.ReplacePipeCodes(out)
}

// maxIncludeRounds bounds how many times processFileIncludes will expand.
//
// depth counts rounds already completed, so the bound is exclusive: rounds 0
// through maxIncludeRounds-1 run. Named for what it counts, because "maxDepth"
// with a `>` test read as one lower than it actually allowed. The value is
// unchanged from that version -- an include nested this far is already a
// mistake, and the cap exists to stop a cycle rather than to be a useful limit.
const maxIncludeRounds = 6

// processFileIncludes recursively replaces %%filename.ans tags with file content.
// It now looks for included files within the MENU SET's ansi directory.
func (e *MenuExecutor) processFileIncludes(prompt string, depth int) string {
	if depth >= maxIncludeRounds {
		slog.Warn("exceeded maximum file inclusion rounds, stopping processing", "maxRounds", maxIncludeRounds)
		return prompt
	}

	result := includeTagRe.ReplaceAllStringFunc(prompt, func(match string) string {
		// match is "%%name.ext%%"; strip the delimiters instead of re-matching.
		fileName := strings.TrimSuffix(strings.TrimPrefix(match, "%%"), "%%")
		// Look for included file in MenuSetPath/ansi
		filePath := e.menuFile("ansi", fileName)

		slog.Debug("including file in prompt", "path", filePath, "depth", depth)
		data, err := os.ReadFile(filePath)
		if err != nil {
			slog.Warn("failed to read included file, skipping inclusion", "path", filePath, "error", err)
			return ""
		}
		return string(data)
	})

	// Recurse on what is left to do, not on what was just done. Recursing
	// because this round expanded something costs a wasted scan on every
	// prompt with includes, and worse, a legitimate nest exactly at the cap
	// would expand its last tag and then recurse once more purely to trip the
	// limit -- logging "exceeded maximum" about a file set that was fine.
	if includeTagRe.MatchString(result) {
		return e.processFileIncludes(result, depth+1)
	}

	return result
}

// timeLeftPlaceholder is the |TL value for u: whole minutes left, with sysop
// chat time credited back, or "Unlimited".
func (e *MenuExecutor) timeLeftPlaceholder(s ssh.Session, u *user.User, sessionStart time.Time) string {
	mins, limited := timeleft.Minutes(e.timeLimit(u), sessionStart, time.Now(), chatCredit(s))
	if !limited {
		return "Unlimited"
	}
	return strconv.Itoa(mins)
}
