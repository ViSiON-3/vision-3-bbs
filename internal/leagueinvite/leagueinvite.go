// Package leagueinvite writes what a BRE league's host says to other people:
// the announcement for players, the one for SysOps of other boards, and the
// private invitation sent to one of them. The config editor's league wizard
// and the BBS's LEAGUEINVITE command both use it, so they say the same thing
// and deliver it the same way.
package leagueinvite

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/ftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/jam"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/keystore"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

// Width is the widest row of a draft. It fits the wizard's panel, so a
// preview shows the exact text, and stays inside the 79 columns echomail and
// BBS messages allow.
const Width = 68

// Announcement is the allowlist of what a public draft may say. Nothing else
// from board.json, such as the hub pin, key path or local directories, can
// reach the text.
type Announcement struct {
	BBS, Network, Contact, Note string
	// KitFile and KitArea name a published setup kit, when there is one.
	KitFile, KitArea string
	// Board is this board's number in the league, or 0 when it is not known.
	Board                  int
	League, Season, Boards int
	FTN                    bool
}

// Text keeps typed and configured text printable in any code page.
func Text(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r < 32 || r > 126 {
			return '?'
		}
		return r
	}, s)), " ")
}

func wrap(text, indent string) []string { return Wrap(text, indent, Width) }

// Wrap breaks text into rows of at most width columns. Rows after the first
// start with indent.
func Wrap(text, indent string, width int) []string {
	var lines []string
	row := ""
	for _, word := range strings.Fields(text) {
		// A token with no space, such as a URL, is cut to keep the width.
		for room := width - len(indent); len(word) > room; word = word[room:] {
			if row != "" {
				lines = append(lines, row)
			}
			if row = ""; len(lines) > 0 {
				row = indent
			}
			lines = append(lines, row+word[:room])
			row = ""
		}
		if row == "" && len(lines) > 0 {
			row = indent + word
			continue
		}
		switch {
		case row == "":
			row = word
		case len(row)+1+len(word) > width-len(indent):
			lines = append(lines, row)
			row = indent + word
		default:
			row += " " + word
		}
	}
	return append(lines, row)
}

// Draft returns the announcement for players on this BBS, or for SysOps of
// other boards when boards is set.
func (a Announcement) Draft(boards bool) []string {
	var out []string
	para := func(format string, args ...any) {
		out = append(append(out, wrap(fmt.Sprintf(format, args...), "")...), "")
	}
	step := func(n int, format string, args ...any) {
		out = append(out, wrap(fmt.Sprintf("%d. ", n)+fmt.Sprintf(format, args...), "   ")...)
	}
	league := fmt.Sprintf("league %03d", a.League)
	if a.Season > 0 {
		league += fmt.Sprintf(", season %d", a.Season)
	}
	transport := "V3Net network " + a.Network
	if a.FTN {
		transport = "FTN network " + a.Network + " with binkd"
	}
	if !boards {
		para("Barren Realms Elite InterBBS league on %s", a.BBS)
		para("%s plays Barren Realms Elite in %s, against %d other boards over %s.", a.BBS, league, a.Boards-1, transport)
		para("To play, log in to %s, open Doors and choose Barren Realms Elite. Your empire plays for this board. Messages and moves travel between the boards automatically.", a.BBS)
	} else {
		para("Barren Realms Elite InterBBS %s is looking for boards", league)
		role := fmt.Sprintf(" %s is board %d.", a.BBS, a.Board)
		if a.Board == 1 {
			role = fmt.Sprintf(" %s coordinates the league as board 1.", a.BBS)
		} else if a.Board < 1 {
			role = ""
		}
		para("The league runs over %s and has %d boards.%s", transport, a.Boards, role)
		para("To join with ViSiON/3:")
		out = out[:len(out)-1]
		if a.FTN {
			step(1, "Hold an authenticated binkd link in FTN network %s to the boards the coordinator names.", a.Network)
			step(2, "Ask the coordinator for a board number N and the league roster, BRNODES.DAT. The roster is sent privately.")
			step(3, "Unpack Barren Realms Elite 0.988 into doors/bre/drive/N/.")
			step(4, "Run ./config, Door Programs, InterBBS League Setup. Press B, then F, then Enter, and A at the review.")
		} else {
			step(1, "Subscribe to V3Net network %s and verify the hub key.", a.Network)
			step(2, "Ask the coordinator to add your board to the league roster. You are told your board number N.")
			step(3, "Unpack Barren Realms Elite 0.988 into doors/bre/drive/N/.")
			step(4, "Run ./config, Door Programs, InterBBS League Setup. Press B, then Enter, and A at the review.")
		}
		out = append(out, "")
		para("The game itself is not supplied. Passwords and keys are never part of an announcement. Exchange them privately.")
		para("Guide: https://vision3bbs.com/sysop/ under How-to guides, BRE league.")
		if a.KitFile != "" {
			para("Setup kit: download %s from file area %s on %s.", a.KitFile, a.KitArea, a.BBS)
		}
	}
	if a.Contact != "" {
		para("Contact: %s", a.Contact)
	}
	if a.Note != "" {
		para("%s", a.Note)
	}
	return out[:len(out)-1]
}

// Load reads the BRE league installed in dir for the board named bbs.
func Load(dir, bbs string) (Announcement, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "board.json"))
	if errors.Is(err, os.ErrNotExist) {
		return Announcement{}, errors.New("no installed BRE league there, set one up first")
	}
	if err != nil {
		return Announcement{}, err
	}
	var c protocol.BREConfig
	if err = json.Unmarshal(raw, &c); err != nil {
		return Announcement{}, err
	}
	a := Announcement{BBS: Text(bbs), Network: Text(c.Network), League: c.League, Season: c.Season, Boards: len(c.Boards), FTN: c.FTN != nil}
	if c.FTN != nil {
		a.Board = c.FTN.Board
	} else if _, e := os.Stat(c.Key); e == nil {
		// Loading a keystore that is not there would create one.
		if ks, _, e := keystore.Load(c.Key); e == nil {
			a.Board = c.Board(ks.NodeID())
		}
	}
	if c.GlobalWar || c.FalconsEye || c.IronOx || c.InterLORD != nil || a.League < 1 || a.League > 999 || a.Boards < 2 || a.Network == "" {
		return Announcement{}, errors.New("that directory does not hold a BRE league")
	}
	if a.BBS == "" {
		return Announcement{}, errors.New("set the board name in System Configuration first")
	}
	return a, nil
}

// InviteSubject is the subject line of a private invitation.
func (a Announcement) InviteSubject() string {
	return fmt.Sprintf("Barren Realms Elite league %03d invitation", a.League)
}

// InviteBody is the board-facing draft with a short opening addressed to
// name. It is built from the allowlist, so it carries no credential.
func (a Announcement) InviteBody(name string) []string {
	rows := wrap(fmt.Sprintf("Hello %s, %s invites your board to join its Barren Realms Elite InterBBS league. Reply to this message to ask for a board number.", name, a.BBS), "")
	return append(append(rows, ""), a.Draft(true)...)
}

// Invite is one private invitation's delivery, resolved before anything is
// sent. It goes to a private mailbox or the netmail queue, never an echo.
type Invite struct {
	// Area is the local PRIVMAIL area or a netmail area.
	Area *message.MessageArea
	// To is the recipient as the message base stores it: a handle, or
	// "Name@zone:net/node" for netmail. Name is the recipient alone.
	To, Name string
	// From is the name the mail is signed with: the sender's handle, or
	// their real name where a netmail area requires one.
	From string
	// Route describes the delivery for the SysOp to check.
	Route string
	// RecipientID is the local account's ID, 0 for netmail.
	RecipientID int
	// handle is the sending account's handle, stored with mail signed by a
	// real name so it stays visible to its sender.
	handle string
}

// Sender returns the account that mail from the configured SysOp name comes
// from. The name may be a real name; mail sent from the account it resolves
// to stays visible to its sender. An unknown name is returned as a handle
// with no ID.
func Sender(um *user.UserMgr, name string) *user.User {
	name = Text(name)
	if u, ok := um.ResolveRecipient(name); ok && !u.DeletedUser {
		return u
	}
	return &user.User{Handle: name}
}

// Resolve turns what the SysOp typed into a delivery: a local handle becomes
// private mail to that account, and Name@zone:net/node becomes netmail
// through the netmail area of that zone. from is the sending account.
func Resolve(mm *message.MessageManager, um *user.UserMgr, a Announcement, from *user.User, typed string) (*Invite, error) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return nil, errors.New("enter a local handle, or Name@zone:net/node for netmail")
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
		return &Invite{Area: area, To: recipient.Handle, Name: recipient.Handle, RecipientID: recipient.ID, From: from.Handle, handle: from.Handle,
			Route: fmt.Sprintf("Local private mail to %s (account %d)", recipient.Handle, recipient.ID)}, nil
	}
	dest, err := jam.ParseAddress(addr)
	if err != nil {
		return nil, err
	}
	if name = Text(name); name == "" {
		return nil, errors.New("name the recipient before the @")
	}
	inv := &Invite{To: name + "@" + addr, Name: name, handle: from.Handle}
	// A netmail area of the league's own network wins when two share a zone.
	for _, area := range mm.ListAreas() {
		origin, e := jam.ParseAddress(area.OriginAddr)
		if area.AreaType != "netmail" || e != nil || origin.Zone != dest.Zone {
			continue
		}
		if inv.Area == nil || a.FTN && strings.EqualFold(area.Network, a.Network) {
			inv.Area = area
		}
	}
	if inv.Area == nil {
		return nil, fmt.Errorf("no netmail area covers zone %d", dest.Zone)
	}
	inv.From = Text(inv.Area.PostingName(from.Handle, from.RealName))
	// A packet cuts a longer name, and the mail may then reach nobody.
	if limit := ftn.NameFieldLen - 1; len(name) > limit || len(inv.From) > limit {
		return nil, fmt.Errorf("netmail names hold %d characters at most", limit)
	}
	inv.Route = fmt.Sprintf("FTN netmail to %s at %s, from %s in %s", name, addr, inv.Area.OriginAddr, Text(inv.Area.Tag))
	return inv, nil
}

// Send writes the invitation as one message from the account with ID fromID.
// It refuses any route that is not a local PRIVMAIL mailbox or addressed
// netmail.
func (inv *Invite) Send(mm *message.MessageManager, fromID int, subject, body string) error {
	_, addr := message.SplitNetmailTo(inv.To)
	opts := message.PostOptions{SenderID: fromID, SenderHandle: inv.handle}
	switch {
	case inv.Area.AreaType == "netmail" && addr != "":
	case inv.Area.AreaType == "local" && strings.EqualFold(inv.Area.Tag, "PRIVMAIL") && inv.RecipientID > 0:
		opts.Private, opts.RecipientID = true, inv.RecipientID
	default:
		return errors.New("invitations go by private mail or netmail only")
	}
	_, err := mm.Post(inv.Area.ID, inv.From, inv.To, subject, body, opts)
	return err
}
