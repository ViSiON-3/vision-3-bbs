package menu

import (
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/editor"
	"github.com/ViSiON-3/vision-3-bbs/internal/leagueinvite"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// runLeagueInvite is LEAGUEINVITE: the SysOp invites another board's SysOp
// to the BRE league installed on this board. args is the BRE home, relative
// to the BBS root, and defaults to doors/bre.
//
// It asks for a local handle or Name@zone:net/node, shows how the mail will
// travel, opens the editor on the same invitation the config editor's league
// wizard sends, and sends only after the SysOp saves and confirms. The mail
// goes to a private mailbox or the netmail queue, never an echo, and sending
// changes nothing about the league.
func runLeagueInvite(c *cmdCtx, args string) (*user.User, string, error) {
	e, s, currentUser := c.e, c.s, c.currentUser
	say := func(text string) {
		if err := e.writeString(c.terminal, c.outputMode, text); err != nil {
			slog.Debug("LEAGUEINVITE write", "node", c.nodeNumber, "error", err)
		}
	}
	refuse := func(text string) (*user.User, string, error) {
		say("\r\n|01" + callerText(text) + "|07\r\n")
		uiPause(1 * time.Second)
		return currentUser, "", nil
	}
	hungUp := func(err error) (*user.User, string, error) {
		if errors.Is(err, io.EOF) || errors.Is(err, editor.ErrIdleTimeout) {
			return nil, "LOGOFF", err
		}
		return currentUser, "", nil
	}
	if currentUser == nil || !e.isSysOpOrAbove(currentUser) {
		return refuse("Only the SysOp can send league invitations.")
	}
	if e.MessageMgr == nil {
		return currentUser, "", nil
	}
	home := strings.TrimSpace(args)
	if home == "" {
		home = "doors/bre"
	}
	if !filepath.IsAbs(home) {
		home = filepath.Join(filepath.Dir(e.RootConfigPath), home)
	}
	league, err := leagueinvite.Load(home, e.GetServerConfig().BoardName)
	if err != nil {
		return refuse("League invitation: " + err.Error() + ".")
	}

	// The field starts its own row: it and the question do not fit one, and
	// a wrapped field leaves the cursor on the wrong row.
	say("\r\n|07Invite which SysOp? |08(|07handle or Name@zone:net/node|08)|07\r\n|15")
	// 60 fits a full netmail name, "@" and a five-dimensional address.
	typed, err := styledInput(c.terminal, s, c.outputMode, 60, "")
	if err != nil {
		return hungUp(err)
	}
	if strings.TrimSpace(typed) == "" {
		return currentUser, "", nil
	}
	invite, err := leagueinvite.Resolve(e.MessageMgr, c.userManager, league, currentUser, typed)
	if err != nil {
		return refuse("League invitation: " + err.Error() + ".")
	}
	say("\r\n|07" + callerText(invite.Route) + "\r\n")
	uiPause(1 * time.Second)

	subject := league.InviteSubject()
	ctx := editor.EditorContext{NodeNumber: c.nodeNumber, ConfArea: invite.Area.Name}
	// The editor opens with the cursor at the end, so the draft ends on an
	// empty line for the SysOp's own words.
	body, saved, err := editor.RunEditorWithMetadata(strings.Join(league.InviteBody(invite.Name), "\n")+"\n\n", s, sessionOutput(s), c.outputMode,
		subject, invite.Name, invite.From, false, "", "", "", "", false, nil, getSessionIH(s),
		withAutocorrect(e, ctx, invite.Area, currentUser, c.userManager))
	if err != nil {
		if errors.Is(err, editor.ErrIdleTimeout) || errors.Is(err, io.EOF) {
			return nil, "LOGOFF", err
		}
		slog.Error("LEAGUEINVITE: editor", "node", c.nodeNumber, "error", err)
		say(e.Strings().MsgEditorError)
		return currentUser, "", nil
	}
	say(ansi.ClearScreen())
	if body = strings.TrimRight(body, " \r\n"); !saved || body == "" {
		return refuse("Nothing was sent.")
	}
	send, err := e.PromptYesNo(s, c.terminal, "|07Send this invitation now? @", c.outputMode, c.nodeNumber, c.termWidth, c.termHeight, false)
	if err != nil {
		return hungUp(err)
	}
	if !send {
		return refuse("Nothing was sent.")
	}
	if err = invite.Send(e.MessageMgr, currentUser.ID, subject, body); err != nil {
		slog.Error("LEAGUEINVITE: saving", "node", c.nodeNumber, "error", err)
		return refuse("The invitation could not be saved. Check the mailbox before inviting again.")
	}
	currentUser.MessagesPosted++
	if err = c.userManager.UpdateUser(currentUser); err != nil {
		slog.Error("LEAGUEINVITE: updating MessagesPosted", "node", c.nodeNumber, "error", err)
	}
	slog.Info("league invitation sent", "node", c.nodeNumber, "handle", currentUser.Handle, "area", invite.Area.Tag)
	say("\r\n|07Invitation sent. The roster and board numbers are unchanged.|07\r\n")
	uiPause(1 * time.Second)
	return currentUser, "", nil
}
