package leagueinvite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

const boardJSON = `{"ftn":{"board":2,"secure_inbound":"/srv/private-value/in","bso":"/srv/private-value/out","links":{"1":true}},
"network":"lab","league":7,"boards":{"1":"21:400/101","2":"21:400/102","3":"21:400/103"},
"pin":"private-value-pin","key":"/srv/private-value/key","game":"/srv/private-value/game","spool":"/srv/private-value/spool"}`

func league(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "board.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// Catches a draft built from more than the allowlist, a member board
// claiming to coordinate, rows too wide for the wizard's preview, and Load
// accepting another game's league or a directory with none.
func TestLoadAndDraftCarryOnlyLeagueFacts(t *testing.T) {
	a, err := Load(league(t, boardJSON), "Night\x1b[31m Owl")
	if err != nil {
		t.Fatal(err)
	}
	if want := (Announcement{BBS: "Night?[31m Owl", Network: "lab", League: 7, Board: 2, Boards: 3, FTN: true}); a != want {
		t.Fatalf("loaded %+v, want %+v", a, want)
	}
	a.BBS, a.Contact, a.Note = "Night Owl", "https://example.org/"+strings.Repeat("signup-", 20), "Signups close 1 March"
	a.KitFile, a.KitArea = "BRE007.ZIP", "Door Games"
	for _, boards := range []bool{false, true} {
		rows := a.Draft(boards)
		text := strings.Join(rows, "\n")
		for _, secret := range []string{"private-value", "/srv", "21:400"} {
			if strings.Contains(text, secret) {
				t.Errorf("draft leaks %q:\n%s", secret, text)
			}
		}
		for _, row := range rows {
			if len(row) > Width {
				t.Errorf("row wider than the preview: %q", row)
			}
		}
		if !strings.Contains(strings.Join(rows, ""), a.Contact) || !strings.Contains(text, "Signups close 1 March") {
			t.Errorf("draft lost the contact or note:\n%s", text)
		}
	}
	boards := strings.Join(strings.Fields(strings.Join(a.Draft(true), " ")), " ")
	for _, want := range []string{"Night Owl is board 2.", "has 3 boards", "Press B, then F, then Enter", "download BRE007.ZIP from file area Door Games"} {
		if !strings.Contains(boards, want) {
			t.Errorf("board draft lacks %q:\n%s", want, boards)
		}
	}
	a.FTN, a.Board, a.Season = false, 0, 2
	v3 := strings.Join(strings.Fields(strings.Join(a.Draft(true), " ")), " ")
	if !strings.Contains(v3, "league 007, season 2") || !strings.Contains(v3, "verify the hub key") || strings.Contains(v3, "binkd") || strings.Contains(v3, "is board") {
		t.Errorf("V3Net draft with an unknown board number:\n%s", v3)
	}

	for body, want := range map[string]string{
		strings.Replace(boardJSON, `"league":7`, `"league":7,"globalwar":true`, 1): "does not hold a BRE league",
		strings.Replace(boardJSON, `"league":7`, `"league":1000`, 1):               "does not hold a BRE league",
	} {
		if _, err = Load(league(t, body), "Night Owl"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Load = %v, want %q", err, want)
		}
	}
	if _, err = Load(t.TempDir(), "Night Owl"); err == nil || !strings.Contains(err.Error(), "no installed BRE league") {
		t.Errorf("Load of an empty directory = %v", err)
	}
	if _, err = Load(league(t, boardJSON), " "); err == nil || !strings.Contains(err.Error(), "board name") {
		t.Errorf("Load without a board name = %v", err)
	}
}

func board(t *testing.T, privmail string) (*message.MessageManager, *user.UserMgr, map[string]int) {
	t.Helper()
	root := t.TempDir()
	cfg, data := filepath.Join(root, "configs"), filepath.Join(root, "data")
	for _, d := range []string{cfg, filepath.Join(data, "users")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	areas := []message.MessageArea{
		{ID: 1, Position: 1, Tag: "PRIVMAIL", Name: "Private Mail", BasePath: "msgbases/privmail", AreaType: privmail},
		{ID: 2, Position: 2, Tag: "OTHER_NET", Name: "Other Netmail", BasePath: "msgbases/othernet", AreaType: "netmail", OriginAddr: "21:9/9", Network: "other"},
		{ID: 3, Position: 3, Tag: "LAB_NET", Name: "Lab Netmail", BasePath: "msgbases/labnet", AreaType: "netmail", OriginAddr: "21:400/101", Network: "lab"},
		{ID: 4, Position: 4, Tag: "LAB_ECHO", Name: "Lab Chat", BasePath: "msgbases/labecho", AreaType: "echomail", EchoTag: "LAB_ECHO", OriginAddr: "21:400/101", Network: "lab"},
	}
	if _, err := message.WriteAreasFile(filepath.Join(cfg, "message_areas.json"), areas); err != nil {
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
	mm, err := message.NewMessageManager(data, cfg, "Night Owl", nil)
	if err != nil {
		t.Fatal(err)
	}
	return mm, um, ids
}

// Catches an invitation routed anywhere but the named account's mailbox or
// the league network's netmail area, a real-name SysOp signing mail nobody
// can find in sent mail, and Send accepting a route that is not private.
func TestResolveAndSendKeepInvitationsPrivate(t *testing.T) {
	mm, um, ids := board(t, "local")
	a := Announcement{BBS: "Night Owl", Network: "lab", League: 7, Board: 1, Boards: 3, FTN: true}
	from := Sender(um, "Owl Real")
	fromID := from.ID
	if from.Handle != "Owl" || fromID != ids["Owl"] {
		t.Fatalf("sender = %q %d, want the Owl account", from.Handle, fromID)
	}
	if u := Sender(um, "Stranger"); u.Handle != "Stranger" || u.ID != 0 {
		t.Fatalf("unknown sender = %q %d", u.Handle, u.ID)
	}
	for typed, want := range map[string]string{
		"":                                      "enter a local handle",
		"Gone":                                  "no local account has that handle",
		"Carol@nowhere":                         "not an FTN address",
		"@21:400/103":                           "not an FTN address",
		"Carol@3:1/2":                           "no netmail area covers zone 3",
		strings.Repeat("N", 36) + "@21:400/103": "35 characters at most",
	} {
		if _, err := Resolve(mm, um, a, from, typed); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Resolve(%q) = %v, want %q", typed, err, want)
		}
	}

	local, err := Resolve(mm, um, a, from, " bob ")
	if err != nil || local.Area.Tag != "PRIVMAIL" || local.To != "Bob" || local.RecipientID != ids["Bob"] {
		t.Fatalf("local invite = %+v, %v", local, err)
	}
	if err = local.Send(mm, fromID, a.InviteSubject(), strings.Join(a.InviteBody(local.Name), "\n")); err != nil {
		t.Fatal(err)
	}
	if m, e := mm.GetMessage(1, 1); e != nil || !m.IsPrivate || m.To != "Bob" || m.RecipientID != ids["Bob"] || m.SenderID != fromID || !strings.Contains(m.Body, "Hello Bob, Night Owl invites") {
		t.Fatalf("private mail = %+v, %v", m, e)
	}

	net, err := Resolve(mm, um, a, from, "Carol Jones@21:400/103")
	if err != nil || net.Area.Tag != "LAB_NET" || !strings.Contains(net.Route, "FTN netmail to Carol Jones at 21:400/103, from 21:400/101") {
		t.Fatalf("netmail invite = %+v, %v", net, err)
	}
	if err = net.Send(mm, fromID, a.InviteSubject(), "body"); err != nil {
		t.Fatal(err)
	}
	if m, e := mm.GetMessage(3, 1); e != nil || m.From != "Owl" || m.To != "Carol Jones" || m.DestAddr != "21:400/103" {
		t.Fatalf("netmail = %+v, %v", m, e)
	}
	for _, id := range []int{2, 4} {
		if n, _ := mm.GetMessageCountForArea(id); n != 0 {
			t.Errorf("area %d received %d invitations", id, n)
		}
	}

	echo, _ := mm.GetAreaByTag("LAB_ECHO")
	if err = (&Invite{Area: echo, To: "All"}).Send(mm, fromID, "s", "b"); err == nil {
		t.Fatal("Send accepted an echo area")
	}
	if err = (&Invite{Area: net.Area, To: "Carol Jones"}).Send(mm, fromID, "s", "b"); err == nil {
		t.Fatal("Send accepted netmail with no destination address")
	}

	mm, um, _ = board(t, "echomail")
	from = Sender(um, "Owl")
	if _, err = Resolve(mm, um, a, from, "Bob"); err == nil || !strings.Contains(err.Error(), "no local PRIVMAIL area") {
		t.Fatalf("networked PRIVMAIL accepted: %v", err)
	}
}

// Catches an invitation signed with the handle going out through a netmail
// area that requires real names, as FidoNet does, and a real name too long
// for a packet being cut on the way.
func TestNetmailInvitationIsSignedAsItsAreaRequires(t *testing.T) {
	mm, um, ids := board(t, "local")
	area, _ := mm.GetAreaByTag("LAB_NET")
	area.RealNameOnly = true
	a := Announcement{BBS: "Night Owl", Network: "lab", League: 7, Board: 1, Boards: 3, FTN: true}
	from := Sender(um, "Owl")

	inv, err := Resolve(mm, um, a, from, "Carol Jones@21:400/103")
	if err != nil || inv.From != "Owl Real" {
		t.Fatalf("netmail invite = %+v, %v", inv, err)
	}
	if err = inv.Send(mm, from.ID, "s", "b"); err != nil {
		t.Fatal(err)
	}
	if m, e := mm.GetMessage(area.ID, 1); e != nil || m.From != "Owl Real" || m.SenderID != ids["Owl"] || !m.VisibleTo("Owl", 0) {
		t.Fatalf("netmail = %+v, %v", m, e)
	}
	if local, e := Resolve(mm, um, a, from, "Bob"); e != nil || local.From != "Owl" {
		t.Fatalf("local mail must stay signed by handle: %+v, %v", local, e)
	}
	long := *from
	long.RealName = strings.Repeat("R", 36)
	if _, err = Resolve(mm, um, a, &long, "Carol Jones@21:400/103"); err == nil || !strings.Contains(err.Error(), "35 characters at most") {
		t.Fatalf("over-long real name accepted: %v", err)
	}
}
