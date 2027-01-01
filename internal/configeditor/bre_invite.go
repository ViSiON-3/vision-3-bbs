package configeditor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/leagueinvite"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// breInvite is one private invitation, resolved and shown before it is
// sent.
type breInvite struct {
	*leagueinvite.Invite
	mm     *message.MessageManager
	from   string
	fromID int
	sent   bool
}

// resolveInvite opens the board's mail and accounts, as cmd/helper does when
// it posts from outside the BBS, and resolves what the SysOp typed.
func (m Model) resolveInvite(typed string) (*breInvite, error) {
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
	inv := &breInvite{mm: mm}
	if inv.from, inv.fromID = leagueinvite.Sender(um, m.configs.Server.SysOpName); inv.from == "" {
		return nil, errors.New("set the SysOp name in System Configuration first")
	}
	inv.Invite, err = leagueinvite.Resolve(mm, um, m.bre.announce.shared(), inv.from, typed)
	if err != nil {
		return nil, err
	}
	return inv, nil
}

func (w *breSetup) inviteRows() []string {
	inv, a := w.invite, w.announce.shared()
	rows := wrapAnnounce(inv.Route, "  ")
	rows = append(rows, "From: "+announceText(inv.from), "Subject: "+a.InviteSubject(), "")
	return append(rows, a.InviteBody(inv.Name)...)
}

// sendInvite writes the one message. Nothing is sent before the SysOp asks,
// and a second request cannot send a second copy.
func (w *breSetup) sendInvite() error {
	inv, a := w.invite, w.announce.shared()
	if inv.sent {
		return errors.New("already sent, press Esc to invite another board")
	}
	// An error can come after the message is written, so a failed send is
	// not offered again from this screen.
	inv.sent = true
	if err := inv.Send(inv.mm, inv.from, inv.fromID, a.InviteSubject(), strings.Join(a.InviteBody(inv.Name), "\n")); err != nil {
		return fmt.Errorf("check the mailbox before inviting again: %w", err)
	}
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
