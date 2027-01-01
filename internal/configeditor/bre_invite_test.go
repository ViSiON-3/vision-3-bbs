package configeditor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// inviteModel is an installed league on a board with private mail, a
// netmail area per zone, a public echo, and two accounts, at the draft.
func inviteModel(t *testing.T) (Model, *message.MessageManager, map[string]int) {
	t.Helper()
	m, home := announceModel(t, ftnLeague())
	root := filepath.Dir(filepath.Dir(home))
	m.configs.Server.SysOpName = "Owl Real"
	areas := []message.MessageArea{
		{ID: 1, Position: 1, Tag: "PRIVMAIL", Name: "Private Mail", BasePath: "msgbases/privmail", AreaType: "local"},
		{ID: 2, Position: 2, Tag: "LAB_ECHO", Name: "Lab Chat", BasePath: "msgbases/labecho", AreaType: "echomail", EchoTag: "LAB_ECHO", OriginAddr: "21:400/101", Network: "lab"},
		{ID: 3, Position: 3, Tag: "OTHER_NET", Name: "Other Netmail", BasePath: "msgbases/othernet", AreaType: "netmail", OriginAddr: "21:9/9", Network: "other"},
		{ID: 4, Position: 4, Tag: "LAB_NET", Name: "Lab Netmail", BasePath: "msgbases/labnet", AreaType: "netmail", OriginAddr: "21:400/101", Network: "lab"},
	}
	if _, err := message.WriteAreasFile(filepath.Join(root, "configs", "message_areas.json"), areas); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(filepath.Join(data, "users"), 0o700); err != nil {
		t.Fatal(err)
	}
	um, err := user.NewUserManager(filepath.Join(data, "users"))
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int{}
	for _, handle := range []string{"Owl", "Bob", "Gone"} {
		u, e := um.AddUser("private-value", handle, handle+" Real", "Lab")
		if e != nil {
			t.Fatal(e)
		}
		ids[handle] = u.ID
	}
	gone, _ := um.GetUserByID(ids["Gone"])
	gone.DeletedUser = true
	if err = um.UpdateUserByID(gone); err != nil {
		t.Fatal(err)
	}
	mm, err := message.NewMessageManager(data, filepath.Join(root, "configs"), "Night Owl", nil)
	if err != nil {
		t.Fatal(err)
	}
	return press(t, m, "7", "3", "a", "enter", "enter", "enter"), mm, ids
}

func areaCounts(t *testing.T, mm *message.MessageManager) map[string]int {
	t.Helper()
	counts := map[string]int{}
	for _, a := range mm.ListAreas() {
		n, err := mm.GetMessageCountForArea(a.ID)
		if err != nil {
			t.Fatal(err)
		}
		counts[a.Tag] = n
	}
	return counts
}

// Catches a local invitation reaching anyone but the named account, going
// to a public area, being sent before the SysOp asks or twice, or carrying
// what the announcement allowlist keeps out.
func TestBREInviteByLocalMailReachesOnlyTheNamedAccount(t *testing.T) {
	m, mm, ids := inviteModel(t)
	m = typeText(t, press(t, m, "i"), "nobody")
	m = press(t, m, "enter")
	wantScreen(t, m, "no local account has that handle")
	m = typeText(t, press(t, m, "esc", "i"), "bob")
	m = press(t, m, "enter")
	wantScreen(t, m, "Local private mail to Bob", "From: Owl", "Subject: Barren Realms Elite league 007 invitation", "Not sent yet")
	if got := areaCounts(t, mm); got["PRIVMAIL"]+got["LAB_ECHO"]+got["LAB_NET"]+got["OTHER_NET"] != 0 {
		t.Fatalf("preview sent mail: %v", got)
	}
	m = press(t, m, "esc", "i")
	m = typeText(t, m, "Bob")
	m = press(t, m, "enter", "s")
	wantScreen(t, m, "Invitation sent. The roster and board numbers are unchanged.")
	m = press(t, m, "s")
	wantScreen(t, m, "already sent, press Esc to invite another board")
	if strings.Contains(m.View(), "Not sent yet") {
		t.Fatalf("screen says not sent after sending:\n%s", m.View())
	}
	if got := areaCounts(t, mm); got["PRIVMAIL"] != 1 || got["LAB_ECHO"]+got["LAB_NET"]+got["OTHER_NET"] != 0 {
		t.Fatalf("messages after one send = %v, want one in PRIVMAIL only", got)
	}
	msg, err := mm.GetMessage(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !msg.IsPrivate || msg.To != "Bob" || msg.From != "Owl" || msg.RecipientID != ids["Bob"] || msg.SenderID != ids["Owl"] {
		t.Fatalf("invitation = private %v, %q to %q, ids %d to %d", msg.IsPrivate, msg.From, msg.To, msg.SenderID, msg.RecipientID)
	}
	body := strings.Join(strings.Fields(msg.Body), " ")
	for _, want := range []string{"Hello Bob, Night Owl invites your board", "Reply to this message to ask for a board number", "Press B, then F, then Enter"} {
		if !strings.Contains(body, want) {
			t.Errorf("invitation lacks %q:\n%s", want, msg.Body)
		}
	}
	for _, secret := range []string{"private-value", "/srv", "21:400/102"} {
		if strings.Contains(msg.Body, secret) {
			t.Errorf("invitation leaks %q:\n%s", secret, msg.Body)
		}
	}
	if raw, e := os.ReadFile(filepath.Join(m.bre.home, "board.json")); e != nil || !strings.Contains(string(raw), `"3":"21:400/103"`) {
		t.Fatalf("sending changed the roster (%v): %s", e, raw)
	}
}

// Catches an FTN invitation falling back to an echo, leaving through the
// wrong network's netmail area, or losing its destination address.
func TestBREInviteByNetmailUsesTheLeagueNetworksNetmailArea(t *testing.T) {
	m, mm, _ := inviteModel(t)
	m = typeText(t, press(t, m, "i"), "Carol Jones@3:1/2")
	m = press(t, m, "enter")
	wantScreen(t, m, "no netmail area covers zone 3")
	m = typeText(t, press(t, m, "esc", "i"), "Carol@not-an-address")
	m = press(t, m, "enter")
	wantScreen(t, m, "that is not an FTN address, use Name@zone:net/node")
	m = typeText(t, press(t, m, "esc", "i"), "Carol Jones@21:400/103")
	m = press(t, m, "enter")
	wantScreen(t, m, "FTN netmail to Carol Jones at 21:400/103, from 21:400/101 in", "LAB_NET")
	m = press(t, m, "esc")
	wantScreen(t, m, "For players here")
	if got := areaCounts(t, mm); got["LAB_NET"]+got["OTHER_NET"]+got["LAB_ECHO"]+got["PRIVMAIL"] != 0 {
		t.Fatalf("cancel sent mail: %v", got)
	}
	m = typeText(t, press(t, m, "i"), "Carol Jones@21:400/103")
	m = press(t, m, "enter", "s")
	wantScreen(t, m, "Invitation sent.")
	if got := areaCounts(t, mm); got["LAB_NET"] != 1 || got["OTHER_NET"]+got["LAB_ECHO"]+got["PRIVMAIL"] != 0 {
		t.Fatalf("messages after one send = %v, want one in LAB_NET only", got)
	}
	msg, err := mm.GetMessage(4, 1)
	if err != nil {
		t.Fatal(err)
	}
	if msg.To != "Carol Jones" || msg.DestAddr != "21:400/103" || msg.OrigAddr != "21:400/101" || !strings.Contains(msg.Body, "Hello Carol Jones") {
		t.Fatalf("netmail = to %q at %q from %q:\n%s", msg.To, msg.DestAddr, msg.OrigAddr, msg.Body)
	}
}

// Catches the wizard reading accounts from the wrong place and starting a
// second account list there, a deleted account accepted as a recipient, a
// PRIVMAIL tag on a networked area treated as a private mailbox, and a
// netmail name the packet would cut.
func TestBREInviteRefusesRoutesThatWouldNotStayPrivate(t *testing.T) {
	m, mm, _ := inviteModel(t)
	root := filepath.Dir(filepath.Dir(m.bre.home))
	m = typeText(t, press(t, m, "i"), "Gone")
	m = press(t, m, "enter")
	wantScreen(t, m, "no local account has that handle")
	m = typeText(t, press(t, m, "esc", "i"), strings.Repeat("N", 36)+"@21:400/103")
	m = press(t, m, "enter")
	wantScreen(t, m, "netmail names hold 35 characters at most")
	if _, err := os.Stat(filepath.Join(root, "data", "users.json")); !os.IsNotExist(err) {
		t.Fatalf("a second account list was started: %v", err)
	}

	areas := []message.MessageArea{{ID: 1, Position: 1, Tag: "PRIVMAIL", Name: "Private Mail", BasePath: "msgbases/privmail", AreaType: "echomail", EchoTag: "PRIVMAIL", OriginAddr: "21:400/101", Network: "lab"}}
	if _, err := message.WriteAreasFile(filepath.Join(root, "configs", "message_areas.json"), areas); err != nil {
		t.Fatal(err)
	}
	m = typeText(t, press(t, m, "esc", "i"), "Bob")
	m = press(t, m, "enter")
	wantScreen(t, m, "this board has no local PRIVMAIL area")
	if got := areaCounts(t, mm); got["PRIVMAIL"] != 0 {
		t.Fatalf("invitation reached an echo: %v", got)
	}

	if err := os.Rename(filepath.Join(root, "data", "users"), filepath.Join(root, "data", "users.moved")); err != nil {
		t.Fatal(err)
	}
	m = press(t, m, "enter")
	wantScreen(t, m, "this board has no accounts yet, start the BBS once first")
	if _, err := os.Stat(filepath.Join(root, "data", "users")); !os.IsNotExist(err) {
		t.Fatalf("looking up a recipient created an account list: %v", err)
	}
}
