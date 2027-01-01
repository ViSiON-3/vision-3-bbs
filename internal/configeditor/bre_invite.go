package configeditor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/ftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/jam"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// breInvite is one private invitation, resolved and shown before it is
// sent. It goes to a private mailbox or the netmail queue, never an echo.
type breInvite struct {
	area        *message.MessageArea
	mm          *message.MessageManager
	to, route   string
	from        string
	fromID      int
	recipientID int
	sent        bool
}

func (a breAnnouncement) inviteSubject() string {
	return fmt.Sprintf("Barren Realms Elite league %03d invitation", a.league)
}

// inviteBody is the board-facing draft with a short opening. It is built
// from the announcement allowlist, so it carries no credential.
func (a breAnnouncement) inviteBody(name string) []string {
	rows := wrapAnnounce(fmt.Sprintf("Hello %s, %s invites your board to join its Barren Realms Elite InterBBS league. Reply to this message to ask for a board number.", name, a.bbs), "")
	return append(append(rows, ""), a.draft(true)...)
}

// resolveInvite turns what the SysOp typed into a delivery: a local handle
// becomes private mail to that account, and Name@zone:net/node becomes
// netmail through the netmail area of that zone.
func (m Model) resolveInvite(typed string) (*breInvite, error) {
	w := m.bre
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return nil, errors.New("enter a local handle, or Name@zone:net/node for netmail")
	}
	mm, err := message.NewMessageManager(m.dataPath(), m.configPath, m.configs.Server.BoardName, m.configs.FTN.NetworkOrigins())
	if err != nil {
		return nil, err
	}
	// Opening a users directory that has no list would start a new one.
	users := filepath.Join(m.dataPath(), "users")
	if _, e := os.Stat(filepath.Join(users, "users.json")); e != nil {
		return nil, errors.New("this board has no accounts yet, start the BBS once first")
	}
	um, err := user.NewUserManager(users)
	if err != nil {
		return nil, err
	}
	inv := &breInvite{mm: mm, from: announceText(m.configs.Server.SysOpName)}
	if inv.from == "" {
		return nil, errors.New("set the SysOp name in System Configuration first")
	}
	// The configured name may be a real name. Mail signed with the account's
	// handle and ID stays visible to its sender.
	if sysop, ok := um.ResolveRecipient(inv.from); ok && !sysop.DeletedUser {
		inv.from, inv.fromID = sysop.Handle, sysop.ID
	}
	name, addr := message.SplitNetmailTo(typed)
	if addr == "" {
		if strings.Contains(typed, "@") {
			return nil, errors.New("that is not an FTN address, use Name@zone:net/node")
		}
		recipient, ok := um.GetUser(typed)
		if !ok || recipient.DeletedUser {
			return nil, errors.New("no local account has that handle")
		}
		area, ok := mm.GetAreaByTag("PRIVMAIL")
		if !ok || area.AreaType != "local" {
			return nil, errors.New("this board has no local PRIVMAIL area")
		}
		inv.area, inv.to, inv.recipientID = area, recipient.Handle, recipient.ID
		inv.route = fmt.Sprintf("Local private mail to %s (account %d)", recipient.Handle, recipient.ID)
		return inv, nil
	}
	dest, err := jam.ParseAddress(addr)
	if err != nil {
		return nil, err
	}
	if name = announceText(name); name == "" {
		return nil, errors.New("name the recipient before the @")
	}
	// A packet cuts a longer name, and the mail may then reach nobody.
	if limit := ftn.NameFieldLen - 1; len(name) > limit || len(inv.from) > limit {
		return nil, fmt.Errorf("netmail names hold %d characters at most", limit)
	}
	// A netmail area of the league's own network wins when two share a zone.
	for _, area := range mm.ListAreas() {
		origin, e := jam.ParseAddress(area.OriginAddr)
		if area.AreaType != "netmail" || e != nil || origin.Zone != dest.Zone {
			continue
		}
		if inv.area == nil || w.announce.ftn && strings.EqualFold(area.Network, w.announce.network) {
			inv.area = area
		}
	}
	if inv.area == nil {
		return nil, fmt.Errorf("no netmail area covers zone %d", dest.Zone)
	}
	inv.to = name + "@" + addr
	inv.route = fmt.Sprintf("FTN netmail to %s at %s, from %s in %s", name, addr, inv.area.OriginAddr, announceText(inv.area.Tag))
	return inv, nil
}

func (w *breSetup) inviteRows() []string {
	inv := w.invite
	name, _ := message.SplitNetmailTo(inv.to)
	rows := []string{}
	rows = append(rows, wrapAnnounce(inv.route, "  ")...)
	rows = append(rows, "From: "+announceText(inv.from), "Subject: "+w.announce.inviteSubject(), "")
	return append(rows, w.announce.inviteBody(name)...)
}

// sendInvite writes the one message. Nothing is sent before the SysOp asks,
// and a second request cannot send a second copy.
func (w *breSetup) sendInvite() error {
	inv := w.invite
	if inv.sent {
		return errors.New("already sent, press Esc to invite another board")
	}
	name, addr := message.SplitNetmailTo(inv.to)
	opts := message.PostOptions{SenderID: inv.fromID}
	switch {
	case inv.area.AreaType == "netmail" && addr != "":
	case inv.area.AreaType == "local" && strings.EqualFold(inv.area.Tag, "PRIVMAIL") && inv.recipientID > 0:
		opts.Private, opts.RecipientID = true, inv.recipientID
	default:
		return errors.New("invitations go by private mail or netmail only")
	}
	body := strings.Join(w.announce.inviteBody(name), "\n")
	// An error can come after the message is written, so a failed send is
	// not offered again from this screen.
	inv.sent = true
	if _, err := inv.mm.Post(inv.area.ID, inv.from, inv.to, w.announce.inviteSubject(), body, opts); err != nil {
		return fmt.Errorf("check the mailbox before inviting again: %w", err)
	}
	inv.sent = true
	w.notice = "Invitation sent. The roster and board numbers are unchanged."
	return nil
}

func (m Model) updateInvite(key string) {
	w := m.bre
	w.notice = ""
	switch key {
	case "up":
		w.cursor = max(0, w.cursor-1)
	case "down":
		w.cursor = min(max(0, len(w.inviteRows())-11), w.cursor+1)
	case "s", "S":
		if err := w.sendInvite(); err != nil {
			w.problem = err.Error()
		}
	}
}
