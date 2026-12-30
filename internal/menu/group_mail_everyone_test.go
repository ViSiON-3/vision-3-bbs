package menu

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// A letter to @everyone reaches every account but the sender's and the
// deleted and banned ones, whatever groups they are in, and behaves as other
// group mail does: headers say @everyone, and sent mail lists and unsends it
// as one letter.
func TestMailEveryone(t *testing.T) {
	env := newGroupMailEnv(t)
	r := env.runCmd("SENDPRIVMAIL", env.sysop, "", "@Everyone\rNews\rDoors are up.\x1a")
	if !r.has("handle, @group or @everyone", "Private message sent to @everyone!") {
		t.Fatalf("output:\n%s", r.text())
	}
	copies := privmailCopies(env)
	if got := recipients(copies); got != "Caller,Ann,Bob,Outsider" {
		t.Errorf("copies to %s", got)
	}
	for _, m := range copies {
		if !m.IsPrivate || m.From != "Sysop" || m.GroupAddress() != "@everyone" || m.MailGroupID != copies[0].MailGroupID {
			t.Errorf("copy = %+v", m)
		}
	}
	env.markRead(privmailAreaID, "Ann", copies[1].MsgNum)
	r = env.sub(t).run(runSentPrivateMail, env.sysop, "", "DYQ")
	if !r.has("Posted to @everyone", "Unsent from 3 member(s) of @everyone; 1 had already read it.") {
		t.Errorf("sent mail:\n%s", r.text())
	}
	if got := recipients(privmailCopies(env)); got != "Ann" {
		t.Errorf("copies left for %s, want Ann", got)
	}
}

// Only co-sysops and up may use it. A caller is refused before writing
// anything, and isn't told of it at the prompt.
func TestMailEveryoneRefused(t *testing.T) {
	env := newGroupMailEnv(t)
	r := env.runCmd("SENDPRIVMAIL", env.caller, "", "@everyone\rNews\rHi.\x1a")
	if !r.has("You may not send mail to @everyone.") || r.has("or @everyone") || env.msgCount(privmailAreaID) != 0 {
		t.Errorf("%d messages; output:\n%s", env.msgCount(privmailAreaID), r.text())
	}
	users := env.um.GetAllUsers()
	i := slices.IndexFunc(users, func(u *user.User) bool { return u.Handle == "Outsider" })
	users[i].AccessLevel = env.e.GetServerConfig().CoSysOpLevel
	env.writeUsers(users...)
	cosysop, _ := env.um.GetUserByID(7)
	if r = env.sub(t).runCmd("SENDPRIVMAIL", cosysop, "", "@everyone\rNews\rHi.\x1a"); !r.has("sent to @everyone!") {
		t.Errorf("co-sysop:\n%s", r.text())
	}
}

// A caller answering a letter to everyone writes to its sender without being
// asked about the rest; someone who may mail everyone is asked.
func TestMailEveryoneReply(t *testing.T) {
	env := newGroupMailEnv(t)
	env.runCmd("SENDPRIVMAIL", env.sysop, "", "@everyone\rNews\rDoors are up.\x1a")
	ann, _ := env.um.GetUserByID(3)
	r := env.sub(t).runCmd("READPRIVMAIL", ann, "", "R"+"Thanks.\x1a"+"Q")
	last := privmailCopies(env)[env.msgCount(privmailAreaID)-1]
	if r.has("Reply to all") || last.From != "Ann" || last.To != "Sysop" || last.MailGroup != "" {
		t.Errorf("reply = %+v\n%s", last, r.text())
	}

	// The sender's own reply, from sent mail, goes to everyone again.
	before := env.msgCount(privmailAreaID)
	env.sub(t).run(runSentPrivateMail, env.sysop, "", "R"+"More.\x1a"+"Q")
	if got := recipients(privmailCopies(env)[before:]); got != "Caller,Ann,Bob,Outsider" {
		t.Errorf("the sender's reply went to %q", got)
	}
}

// Check the cap where recipients are selected. Writing hundreds of JAM
// copies can exhaust the menu handler's timeout on Windows.
func TestMailEveryoneExceedsGroupRecipientLimit(t *testing.T) {
	useRoles(t, groupRoles)
	env := newMsgEnv(t)
	users := env.um.GetAllUsers()
	for i := range maxGroupMailRecipients + 1 {
		users = append(users, &user.User{ID: 100 + i, Handle: "member" + strconv.Itoa(i), AccessLevel: 10, Validated: true})
	}
	env.writeUsers(users...)
	group, ok := findMailGroup("everyone")
	if !ok {
		t.Fatal("missing built-in @everyone group")
	}
	members, err := groupMailMembers(env.um, group, env.sysop)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(members), len(users)-1; got != want {
		t.Errorf("selected %d recipients, want %d", got, want)
	}
}

func TestMailEveryoneComposeDeliversToEligibleUsers(t *testing.T) {
	env := newGroupMailEnv(t)
	r := env.runCmd("COMPOSEMSG", env.sysop, "PRIVMAIL", "News\r@everyone\rHi.\x1a")
	if !r.has("sent to @everyone!") {
		t.Fatalf("output:\n%s", r.text())
	}
	if got := recipients(privmailCopies(env)); got != "Caller,Ann,Bob,Outsider" {
		t.Errorf("copies to %s", got)
	}
}

// A board that already has a group of that name keeps it, members, mail_acs
// and all.
func TestMailEveryoneIsTheSysopsGroupWhenDefined(t *testing.T) {
	env := newGroupMailEnv(t)
	useRoles(t, strings.Replace(groupRoles, `{"name": "ops"}`, `{"name": "ops"}, {"name": "everyone", "mail_acs": "S10"}`, 1))
	users := env.um.GetAllUsers()
	for _, u := range users {
		if u.Handle == "Bob" {
			u.Groups = append(u.Groups, "everyone")
		}
	}
	env.writeUsers(users...)
	r := env.runCmd("SENDPRIVMAIL", env.caller, "", "@everyone\rHi\rHi.\x1a")
	if got := recipients(privmailCopies(env)); got != "Bob" || !r.has("sent to @everyone!") {
		t.Errorf("copies to %q\n%s", got, r.text())
	}
}
