package menu

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// seedLeague installs a three-board FTN BRE league in doors/bre, with a
// marker in every field an invitation must not carry.
func seedLeague(env *menuEnv) {
	env.t.Helper()
	home := filepath.Join(env.root, "doors", "bre")
	if err := os.MkdirAll(home, 0o700); err != nil {
		env.t.Fatal(err)
	}
	board := `{"ftn":{"board":1,"secure_inbound":"/srv/private-value/in","bso":"/srv/private-value/out","links":{"2":true}},
"network":"lab","league":7,"season":0,"boards":{"1":"21:400/101","2":"21:400/102","3":"21:400/103"},
"hub":"","pin":"private-value-pin","key":"/srv/private-value/key","game":"/srv/private-value/game","spool":"/srv/private-value/spool"}`
	if err := os.WriteFile(filepath.Join(home, "board.json"), []byte(board), 0o600); err != nil {
		env.t.Fatal(err)
	}
}

// Catches LEAGUEINVITE sending before the SysOp saves and confirms, mailing
// anyone but the named account, dropping the SysOp's edits, or carrying what
// the invitation allowlist keeps out.
func TestLeagueInviteSendsEditedInvitationOnlyWhenConfirmed(t *testing.T) {
	env := newMsgEnv(t)
	seedLeague(env)

	r := env.run(runLeagueInvite, env.sysop, "", "Caller\r\x1aN")
	if !r.has("Local private mail to Caller", "Nothing was sent.") || env.msgCount(privmailAreaID) != 0 {
		t.Fatalf("declined confirm sent mail (%d):\n%s", env.msgCount(privmailAreaID), r.text())
	}

	r = env.run(runLeagueInvite, env.sysop, "", "caller\rSee you in orbit.\r\r\x1aY")
	if !r.has("Invitation sent.") || env.msgCount(privmailAreaID) != 1 {
		t.Fatalf("confirmed invitation not sent (%d):\n%s", env.msgCount(privmailAreaID), r.text())
	}
	m := env.mustMsg(privmailAreaID, 1)
	if !m.IsPrivate || m.From != "Sysop" || m.To != "Caller" || m.SenderID != 1 || m.RecipientID != 2 || m.Subject != "Barren Realms Elite league 007 invitation" {
		t.Fatalf("invitation = private %v, %q to %q (%d to %d), subject %q", m.IsPrivate, m.From, m.To, m.SenderID, m.RecipientID, m.Subject)
	}
	// The SysOp's words start on a line of their own and nothing trails them.
	if !strings.HasSuffix(m.Body, "league.\n\nSee you in orbit.") {
		t.Errorf("invitation ends %q", m.Body[max(0, len(m.Body)-60):])
	}
	body := strings.Join(strings.Fields(m.Body), " ")
	for _, want := range []string{"See you in orbit.", "Hello Caller,", "invites your board", "Press B, then F, then Enter"} {
		if !strings.Contains(body, want) {
			t.Errorf("invitation lacks %q:\n%s", want, m.Body)
		}
	}
	for _, secret := range []string{"private-value", "/srv", "21:400/102"} {
		if strings.Contains(m.Body, secret) {
			t.Errorf("invitation leaks %q:\n%s", secret, m.Body)
		}
	}
	if got := env.mustDiskUser(1).MessagesPosted; got != 1 {
		t.Errorf("MessagesPosted = %d after one sent and one declined invitation, want 1", got)
	}
	if env.msgCount(generalAreaID) != 0 {
		t.Fatalf("invitation reached a public area")
	}
}

// Catches a caller below SysOp sending league invitations, and the command
// mailing when there is no league, no such account or no netmail route.
func TestLeagueInviteRefusesCallersAndUnroutableRecipients(t *testing.T) {
	env := newMsgEnv(t)
	if r := env.run(runLeagueInvite, env.sysop, "", "Caller\r"); !r.has("no installed BRE league there") {
		t.Fatalf("missing league:\n%s", r.text())
	}
	seedLeague(env)
	for input, want := range map[string]string{
		"Nobody\r":               "no local account has that handle",
		"Carol Jones@3:1/2\r":    "no netmail area covers zone 3",
		"Carol@not-an-address\r": "that is not an FTN address",
	} {
		if r := env.run(runLeagueInvite, env.sysop, "", input); !r.has(want) {
			t.Errorf("input %q: want %q in\n%s", input, want, r.text())
		}
	}
	if r := env.run(runLeagueInvite, env.caller, "", "Sysop\r\x1aY"); !r.has("Only the SysOp can send league invitations.") {
		t.Fatalf("caller was not refused:\n%s", r.text())
	}
	if n := env.msgCount(privmailAreaID); n != 0 {
		t.Fatalf("refused invitations sent %d messages", n)
	}
}
