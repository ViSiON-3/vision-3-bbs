package menu

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// V3Net Central phase 3: network chat, and the caller's agreement to take
// part in it. The sysop's Chat switch decides which networks a caller can
// chat on at all (the leaf hides the rest; see ChatLeafProvider). On
// those, a caller joins only after agreeing to the notice below, once,
// and can withdraw under My Preferences. The notice says exactly what
// leaves the board: their handle and this board's name, with each line
// they type. No Callers Default applies to chat.

// centralChatOfferedNetworks returns the names of the networks where the
// SysOp offers network chat, served by the hub or not yet known to be.
func centralChatOfferedNetworks(p V3NetCentralProvider) (names []string) {
	if p == nil {
		return nil
	}
	for _, n := range p.CentralNetworks() {
		if n.ChatOffered() && (n.Chat.Supported || !n.SupportKnown) {
			names = append(names, n.Network)
		}
	}
	return names
}

// centralChatAvailable reports whether callers can use network chat on
// some network now: offered by the SysOp and served by the hub.
func centralChatAvailable(p V3NetCentralProvider) bool {
	if p == nil {
		return false
	}
	for _, n := range p.CentralNetworks() {
		if n.ChatAvailable() {
			return true
		}
	}
	return false
}

// chatConsentStored returns the caller's network chat agreement as the
// stored account has it: consent is owned by the stored record, so a
// withdrawal made on another node counts here. Without a user manager
// (tests), the session's copy is read.
func chatConsentStored(c *cmdCtx) bool {
	u := c.currentUser
	if u == nil {
		return false
	}
	if c.userManager != nil {
		if stored, ok := c.userManager.GetUserByID(u.ID); ok {
			centralConsentFrom(u, stored)
		}
	}
	return u.CentralChat
}

// setChatConsent records the caller's answer to the network chat notice
// on the stored account (or the session's copy without a user manager).
// Saving marks the account as having chosen, either way.
func setChatConsent(c *cmdCtx, agreed bool) error {
	mutate := func(x *user.User) {
		x.CentralChat = agreed
		x.CentralChatChosen = true
	}
	if c.userManager == nil {
		mutate(c.currentUser)
		return nil
	}
	saved, err := c.userManager.SetCentralConsent(c.currentUser.ID, mutate)
	if err != nil {
		slog.Error("failed to save V3Net chat consent", "node", c.nodeNumber, "error", err)
		return err
	}
	centralConsentFrom(c.currentUser, saved)
	return nil
}

// chatNoticeBoard is the board name the notice shows other boards seeing.
func chatNoticeBoard(e *MenuExecutor) string {
	board := strings.TrimSpace(e.GetServerConfig().BoardName)
	if board == "" {
		board = "this board"
	}
	return board
}

// chatConsentNoticeText is the network chat notice: what other boards see,
// what the hub keeps and who moderates, for a caller with handle on board.
// It ends without a prompt, and with the prompt fits an 80x24 screen
// without scrolling: chatNoticeRows is the most it may take.
// chatNoticeRows is the most rows the notice and its prompt may take,
// leaving a row under the prompt on a 24-row terminal for an error.
const chatNoticeRows = 23

func chatConsentNoticeText(handle, board string, width int, net ChatLeafInfo) string {
	var b strings.Builder
	b.WriteString(centralHeader("Network Chat", width))
	w := func(line string) { b.Write(ansi.ReplacePipeCodes([]byte(line + "\r\n"))) }
	w("|15  Network chat puts you in a room with callers on other boards.|07")
	w("")
	w("|03  What other boards see|07")
	w("|07  You appear as |15" + v3netClip(centralPreviewHandle(handle), 30) + "|07 @ |11" + v3netClip(board, 30) + "|07")
	w("|07  in the room's user list and on every line you type. Private messages go")
	w("|07  to the hub and the recipient's board.")
	w("|08  Never your real name, location, user number, or what you are doing.|07")
	w("")
	title := "What is kept"
	if net.NetworkName != "" {
		title += " on " + v3netClip(centralPreviewHandle(net.NetworkName), 40)
	}
	w("|03  " + title + "|07")
	p := net.History
	if p.Days > 0 && p.JoinLines > 0 && p.MaxLines >= p.JoinLines {
		w(fmt.Sprintf("|07  The hub keeps room and private messages for %d days.", p.Days))
		w(fmt.Sprintf("|07  Subscribed boards can read up to %d room lines per request.", p.MaxLines))
		w(fmt.Sprintf("|07  Joining replays up to %d lines. Private messages never replay.", p.JoinLines))
	} else {
		w("|07  The hub has not reported its retention or replay limits.")
		w("|07  Room history may be public. The hub can store private messages.")
		w("|07  Private messages are never replayed by ViSiON/3.")
	}
	w("")
	w("|03  Who moderates|07")
	w("|07  Your SysOp decides whether this board takes part and can turn chat off")
	w("|07  for you; the hub's operator decides which boards may. The hub limits how")
	w("|07  fast anyone can post. /mute hides someone this session, /block for good.")
	w("|08  Turn chat off any time in Preferences (V3Net Central, or V3Net Sharing")
	w("|08  in Konfig); leave a room with /q.|07")
	w("")
	return b.String()
}

// chatConsentNotice shows the network chat notice and asks the caller to
// take part. Y records their agreement and returns true; anything else
// returns false and records nothing, so they are asked again next time.
// next and err are as v3netPromptLine returns them.
func chatConsentNotice(c *cmdCtx) (agreed bool, next string, err error) {
	e, s, terminal, outputMode := c.e, c.s, c.terminal, c.outputMode
	var nets []ChatLeafInfo
	if e.ChatLeaves != nil {
		nets = e.ChatLeaves.ActiveChatLeaves()
	}
	if len(nets) == 0 {
		nets = []ChatLeafInfo{{}}
	}
	// Consent is board-wide. One page covers identical policies, but callers
	// must see every differing policy before the single consent prompt.
	if !slices.ContainsFunc(nets, func(n ChatLeafInfo) bool { return n.History != nets[0].History }) {
		nets = []ChatLeafInfo{{History: nets[0].History}}
	}
	for i, n := range nets {
		terminalio.WriteProcessedBytes(terminal, []byte(chatConsentNoticeText(c.currentUser.Handle, chatNoticeBoard(e), c.termWidth, n)), outputMode)
		if i+1 < len(nets) {
			line, next, err := v3netPromptLine(s, terminal, outputMode, "|07  Enter for next network, Q to cancel: ")
			if err != nil || line != "" {
				return false, next, err
			}
		}
	}
	line, next, err := v3netPromptLine(s, terminal, outputMode, "|07  Take part in network chat? |08(|07Y|08/|07N|08)|07: ")
	if err != nil {
		return false, next, err
	}
	if !strings.EqualFold(line, "y") && !strings.EqualFold(line, "yes") {
		return false, "", nil
	}
	if err := setChatConsent(c, true); err != nil {
		terminalio.WriteProcessedBytes(terminal, ansi.ReplacePipeCodes([]byte("|04  Could not save that; nothing changed.|07\r\n")), outputMode)
		return false, "", nil
	}
	return true, "", nil
}
