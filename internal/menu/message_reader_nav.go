package menu

import (
	"bufio"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/editor"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/perm"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"github.com/gliderlabs/ssh"
	"golang.org/x/term"
)

// replyAddressee returns who a reply to msg goes to: name for display in the
// editor header, and to for the message's To field.
//
// Netmail is delivered by FTN address, not by name. AddReply splits
// "user@zone:net/node" into the To and destination-address fields, and a To
// with no address leaves the JAM message without a DADDRESS subfield, so the
// tosser has nothing to address the outbound packet with — the reply is
// written but can never be delivered. Every other area type replies to the
// bare name.
//
// The addressee is normally the parent's author, at the address the message
// came from. Netmail the user sent themselves is the exception: its origin is
// this system, so the reply follows the parent to its addressee instead of
// looping back here.
func replyAddressee(area *message.MessageArea, msg *message.DisplayMessage) (name, to string) {
	if !isNetmailArea(area) {
		return msg.From, msg.From
	}

	name, addr := msg.From, msg.OrigAddr
	if msg.DestAddr != "" && area.OriginAddr != "" && addr == area.OriginAddr {
		name, addr = msg.To, msg.DestAddr
	}
	if addr == "" {
		return name, name // unaddressable, but the reply is still worth keeping
	}
	return name, fmt.Sprintf("%s@%s", name, addr)
}

// privateReplyHandle returns the handle a private reply to msg is addressed
// to, for mail outside netmail. Only the handle in To or From can read a
// private message (message.DisplayMessage.VisibleTo), so a reply addressed to
// anything else would be written for no one.
//
// The addressee is msg's sender, or its recipient when replier sent msg
// themselves, so a follow-up goes to the other party rather than back to the
// replier. The name is resolved with user.UserMgr.ResolveRecipient: a handle
// stands for itself, and mail signed with a real name before private mail was
// signed by handle resolves to the one account with that real name.
//
// ok is false when the name identifies no current account: it is unknown,
// shared by two accounts, anonymous, or belongs to a deleted account. reason
// then says why, for the caller to show.
func privateReplyHandle(um *user.UserMgr, msg *message.DisplayMessage, replier, anonymousName string) (handle, reason string, ok bool) {
	name := strings.TrimSpace(msg.From)
	if replier != "" && strings.EqualFold(name, strings.TrimSpace(replier)) {
		name = strings.TrimSpace(msg.To)
	}
	if name == "" {
		return "", "The sender of this message is anonymous, so it cannot be answered privately.", false
	}
	// An account's handle wins, even one spelled like the anonymous name:
	// private mail is signed by handle, so that is who sent it.
	if um != nil && um.HandleExists(name) {
		if u, found := um.ResolveRecipient(name); found {
			return u.Handle, "", true
		}
		return "", fmt.Sprintf("%s no longer has an account here, so the reply could not be sent.", name), false
	}
	// Otherwise a name matching the anonymous signature is an anonymous post:
	// COMPOSEMSG signed those with the configured name, or "Anonymous".
	anon := strings.TrimSpace(anonymousName)
	if strings.EqualFold(name, "Anonymous") || (anon != "" && strings.EqualFold(name, anon)) {
		return "", "The sender of this message is anonymous, so it cannot be answered privately.", false
	}
	if um != nil {
		if u, found := um.ResolveRecipient(name); found {
			return u.Handle, "", true
		}
	}
	return "", fmt.Sprintf("Can't tell which user '%s' is, so the reply could not be sent.", name), false
}

// privateReplyAccount is who a private reply to msg goes to: the other
// account of the letter, by the ID it recorded (#1048), so a reply reaches
// the account that wrote or received it even after a rename, and never
// whoever holds its old handle now. A recorded account that is gone or
// deleted refuses the reply. A letter that records no ID falls back to
// privateReplyHandle, by name.
func privateReplyAccount(um *user.UserMgr, msg *message.DisplayMessage, replier *user.User, anonymousName string) (handle string, id int, reason string, ok bool) {
	other := msg.SenderID
	replierSent := replier != nil && msg.SentBy(replier.Handle, replier.ID) && !msg.MailFor(replier.Handle, replier.ID)
	if replierSent {
		other = msg.RecipientID
	}
	if other > 0 && um != nil {
		u, found := um.GetUserByID(other)
		if !found || u.DeletedUser {
			return "", 0, "That account no longer exists here, so the reply could not be sent.", false
		}
		return u.Handle, u.ID, "", true
	}
	name := ""
	if replier != nil {
		name = replier.Handle
	}
	// The replier sent this (decided by ID above), so the reply goes to its
	// To: privateReplyHandle picks To when the replier's name is the From.
	// Comparing a renamed sender's current handle with the old From would
	// pick From instead, and reach whoever holds that name now.
	if replierSent {
		name = msg.From
	}
	handle, reason, ok = privateReplyHandle(um, msg, name, anonymousName)
	if ok {
		id = accountIDOf(um, handle)
	}
	return handle, id, reason, ok
}

// handleReply manages the reply flow matching Pascal's reply handling.
//
// The reader goes on showing the message that was replied to, so a reply
// leaves the current message number alone and the next N moves on from the
// message replied to. The reply is appended to the area, so totalMsgCount
// grows by one.
func handleReply(e *MenuExecutor, s ssh.Session, ih *editor.InputHandler, terminal *term.Terminal,
	userManager *user.UserMgr, currentUser *user.User, nodeNumber int,
	outputMode ansi.OutputMode, currentMsg *message.DisplayMessage,
	currentAreaID int, totalMsgCount *int, confName, areaName string, termWidth, termHeight int,
	sessionStartTime time.Time) string {

	// Prepare quote data for /Q command
	// Split message body into lines for quoting
	quoteLines := strings.Split(currentMsg.Body, "\n")

	// Format date/time from message
	quoteDate := boardTime(currentMsg.DateTime).Format("01/02/2006")
	quoteTime := boardTime(currentMsg.DateTime).Format("3:04 PM")

	// Auto-generate subject with "RE: " prefix (no prompt needed)
	newSubject := generateReplySubject(currentMsg.Subject)
	if strings.TrimSpace(newSubject) == "" {
		e.writeString(terminal, outputMode, e.Strings().MsgReplySubjectEmpty)
		uiPause(1 * time.Second)
		return ""
	}

	// Work out who the reply is addressed to before opening the editor, so the
	// header shows the reply's own addressee rather than the parent's.
	replyArea, _ := e.MessageMgr.GetAreaByID(currentAreaID)
	replyName, replyTo := replyAddressee(replyArea, currentMsg)

	// A member's copy of group mail (#1036) may be answered to the whole
	// group. Its sender always answers the group: their copy names one member,
	// and a private reply to them would show who that is. That is decided by
	// the copy's own marker, not by the group as roles.json has it now, so a
	// group removed or renamed since refuses the sender's reply rather than
	// sending it to the member.
	group, toGroup := perm.Group{}, false
	if currentMsg.IsPrivate && currentMsg.MailGroup != "" {
		senderCopy := currentMsg.SentBy(currentUser.Handle, currentUser.ID) && !currentMsg.MailFor(currentUser.Handle, currentUser.ID)
		g, ok := findMailGroup(currentMsg.MailGroup)
		if !ok && senderCopy {
			terminalio.WriteProcessedBytes(terminal, ansi.ReplacePipeCodes([]byte("\r\n"+groupMailRefusal(perm.Group{Name: currentMsg.MailGroup}, errGroupMailGone)+"\r\n")), outputMode)
			uiPause(1 * time.Second)
			return ""
		}
		toGroup = ok && senderCopy
		// Few may mail everyone, so a caller who can't isn't asked.
		if ok && !toGroup && (!isEveryone(g) || e.mayMailGroup(userManager, currentUser, g, s, sessionStartTime)) {
			all, err := e.PromptYesNo(s, terminal, fmt.Sprintf("\r\n|07Reply to all of |15@%s|07 (No: only %s)? @", g.Name, callerText(currentMsg.From)), outputMode, nodeNumber, termWidth, termHeight, false)
			if err != nil {
				return ""
			}
			toGroup = all
		}
		group = g
	}
	if toGroup {
		if refusal := e.checkGroupMail(userManager, currentUser, group, s, sessionStartTime); refusal != "" {
			terminalio.WriteProcessedBytes(terminal, ansi.ReplacePipeCodes([]byte("\r\n"+refusal+"\r\n")), outputMode)
			uiPause(1 * time.Second)
			return ""
		}
		replyName, replyTo = "@"+group.Name, "@"+group.Name
	}

	// A private reply outside netmail is addressed by handle, the only name
	// private mail is delivered to (and signed by one: the reply's From is
	// always the replier's handle). A reply no account could read is refused
	// before the editor opens, so no typing is lost.
	replyToID := 0
	if currentMsg.IsPrivate && !isNetmailArea(replyArea) && !toGroup {
		handle, id, reason, ok := privateReplyAccount(userManager, currentMsg, currentUser, e.Strings().AnonymousName)
		replyToID = id
		if !ok {
			slog.Info("private reply refused: addressee not identified", "node", nodeNumber,
				"handle", currentUser.Handle, "area", currentAreaID, "msg", currentMsg.MsgNum, "from", currentMsg.From)
			terminalio.WriteProcessedBytes(terminal, ansi.ReplacePipeCodes([]byte("\r\n|01"+reason+"|07\r\n")), outputMode)
			uiPause(1 * time.Second)
			return ""
		}
		replyName, replyTo = handle, handle
	}

	// Sign the reply the way compose signs a new post: the real name where
	// the area requires one, the handle on private mail outside netmail.
	fromName := postingName(replyArea, currentUser, currentMsg.IsPrivate && !isNetmailArea(replyArea))

	e.writeString(terminal, outputMode, e.Strings().MsgLaunchingEditor)

	// Start with empty editor - user will use /Q command to quote if desired
	// Pass message metadata for quoting (from, title, date, time, isAnon, lines)
	replyNextMsg := *totalMsgCount + 1
	replyCtx := editor.EditorContext{
		NodeNumber: nodeNumber,
		NextMsgNum: replyNextMsg,
		ConfArea:   fmt.Sprintf("%s > %s", confName, areaName),
		Networked:  isNetworkedArea(replyArea),
		QuoteTo:    mailTo(currentMsg),
	}
	replyBody, saved, editErr := editor.RunEditorWithMetadata("", s, sessionOutput(s), outputMode, newSubject, replyName, fromName, false,
		currentMsg.From, currentMsg.Subject, quoteDate, quoteTime, false, quoteLines, ih, withAutocorrect(e, replyCtx, replyArea, currentUser, userManager))
	if editErr != nil {
		slog.Error("editor failed", "node", nodeNumber, "error", editErr)
		e.writeString(terminal, outputMode, e.Strings().MsgEditorError)
		uiPause(2 * time.Second)
		return ""
	}

	if !saved {
		e.writeString(terminal, outputMode, e.Strings().MsgReplyCancelled)
		uiPause(1 * time.Second)
		return ""
	}

	// Append auto-signature if user has one
	replyBody = e.appendAutoSig(s, terminal, currentUser, replyBody, outputMode, nodeNumber, termWidth, termHeight)

	// Save reply, recording the parent message number for threading. A reply to
	// a private message stays private so it remains visible to its recipient,
	// and records the replier's handle so a reply signed with the real name
	// (netmail) stays visible to its sender too.
	if toGroup {
		sent, gerr := e.sendGroupMail(userManager, currentUser, group, currentAreaID, fromName, newSubject, replyBody, s, sessionStartTime)
		e.reportGroupMail(terminal, outputMode, userManager, currentUser, group, sent, gerr)
		if sent > 0 {
			*totalMsgCount += sent
		}
		return ""
	}
	_, err := e.MessageMgr.Post(currentAreaID, fromName, replyTo, newSubject, replyBody, message.PostOptions{
		Private:      currentMsg.IsPrivate,
		ReplyToNum:   currentMsg.MsgNum,
		ReplyToMsgID: currentMsg.MsgID,
		SenderHandle: currentUser.Handle,
		SenderID:     currentUser.ID,
		RecipientID:  replyToID,
	})
	if err != nil {
		slog.Error("failed to save reply", "node", nodeNumber, "error", err)
		e.writeString(terminal, outputMode, e.Strings().MsgReplyError)
		uiPause(2 * time.Second)
	} else {
		currentUser.MessagesPosted++
		if err := userManager.UpdateUser(currentUser); err != nil {
			slog.Error("failed to update MessagesPosted", "node", nodeNumber, "handle", currentUser.Handle, "error", err)
		}
		if area, ok := e.MessageMgr.GetAreaByID(currentAreaID); ok {
			e.AnnouncePost(userManager, e.nodeSession(nodeNumber), currentUser, area, fromName, currentMsg.IsPrivate, false)
			e.sendPostAlert(userManager, nodeNumber, currentUser, area.ID, area.Tag, currentMsg.IsPrivate, false)
		}
		e.writeString(terminal, outputMode, e.Strings().MsgReplySuccess)
		uiPause(1 * time.Second)
		*totalMsgCount++
	}
	return ""
}

// handleJump prompts the user for a message number to jump to.
func (e *MenuExecutor) handleJump(reader *bufio.Reader, terminal *term.Terminal, outputMode ansi.OutputMode,
	currentMsgNum *int, totalMsgs int) {

	terminalio.WriteProcessedBytes(terminal, []byte("\r\n"), outputMode)
	e.writeStringf(terminal, outputMode, e.Strings().MsgJumpPrompt, totalMsgs)

	input, err := readLineInput(reader, terminal, outputMode, 6)
	if err != nil {
		return
	}

	if input == "" {
		return
	}

	num, parseErr := strconv.Atoi(input)
	if parseErr != nil || num < 1 || num > totalMsgs {
		e.writeString(terminal, outputMode, e.Strings().MsgInvalidMsgNum)
		uiPause(500 * time.Millisecond)
		return
	}

	*currentMsgNum = num
}

// displayReaderHelp shows the help screen for message reader commands.
func displayReaderHelp(terminal *term.Terminal, outputMode ansi.OutputMode, isSysop, canDelete, canMove, canEdit, twitOn bool) {
	help := "\r\n" +
		"|15Message Reader Help|07\r\n" +
		"|08" + strings.Repeat("-", 40) + "|07\r\n" +
		"|15N|07ext Message          |15#|07 Read Message #\r\n" +
		"|15R|07eply to Message       |15P|07ost a Message\r\n" +
		"|15S|07 Prev Message        |15T|07hread Menu (or Tab)\r\n" +
		"|15J|07ump to Message #     |15M|07ail Reply\r\n" +
		"|15L|07ist Titles           |15Q|07uit Reader\r\n" +
		"|15W|07rite to a File\r\n"
	if twitOn {
		help += "|15I|07gnore Author (Twit List)\r\n"
	}
	if isSysop {
		help += "|01D|07elete Message        |01K|07ludges / Control Info\r\n"
	} else if canDelete {
		help += "|01D|07elete Message\r\n"
	}
	if canMove {
		help += "|15V|07 Move to Another Area\r\n"
	}
	if canEdit {
		help += "|15E|07dit Message\r\n"
	}
	help += "|08" + strings.Repeat("-", 40) + "|07\r\n"

	terminalio.WriteProcessedBytes(terminal, ansi.ReplacePipeCodes([]byte(help)), outputMode)
	uiPause(2 * time.Second)
}
