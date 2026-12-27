package menu

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/chat"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

type reportTestSession struct {
	*chatcovSvc
	sent chan protocol.ChatReport
}

func (s *reportTestSession) Report(r protocol.ChatReport) error { s.sent <- r; return nil }

func TestChatReportRequiresConfirmationAndFreezesEvidence(t *testing.T) {
	env := newMenuEnv(t)
	n := chatModNet(env)
	n.node = "0123456789abcdef"
	target := "fedcba9876543210"
	n.users = []chat.ChatUser{{Handle: "Eve", Node: target, BBS: "Other BBS"}}
	sent := make(chan protocol.ChatReport, 4)
	info := n.leaf()
	makeSession := info.NewSession
	info.NewSession = func(handle string) chat.ChatService {
		return &reportTestSession{makeSession(handle).(*chatcovSvc), sent}
	}
	env.e.ChatLeaves = chatcovLeaves{info}
	live := startChatLive(env, env.caller)
	live.waitOutput("Select network [1]:")
	live.typeKeys("1\r")
	live.waitOutput("Select room [lobby]:")
	live.typeKeys("\r")
	live.waitOutput("Joined #lobby")
	svc := n.chatted()[0]
	send := func(kind chat.ChatEventType, text string) {
		ev := eveLine(kind, text)
		ev.Message.Node = target
		ev.Message.Room = "lobby"
		svc.events <- ev
		live.waitOutput(text)
	}
	send(chat.TypeMessage, "first message")
	send(chat.TypePrivate, "private evidence")
	live.typeKeys("/report Eve@Other BBS spam\r")
	live.waitOutput("Send report? [y/N]")
	live.typeKeys("\r")
	live.waitOutput("Report cancelled.")
	if len(sent) != 0 {
		t.Fatal("blank confirmation sent evidence")
	}
	live.typeKeys("/report Eve@Other BBS flooding\r")
	live.waitOutput("Reason: flooding")
	send(chat.TypeMessage, "after preview")
	live.typeKeys("y\r")
	select {
	case r := <-sent:
		if r.Node != target || r.Reason != "flooding" || len(r.Lines) != 2 || r.Lines[0].Room != "lobby" || r.Lines[1].Room != "" || r.Lines[1].Text != "private evidence" {
			t.Fatalf("unexpected report %+v", r)
		}
	case <-time.After(screenWait):
		t.Fatal("missing report")
	}
	live.typeKeys("/q\r")
	<-live.done
	if len(svc.log("post")) != 0 {
		t.Fatal("command or confirmation posted publicly")
	}
}

func TestChatReportEvidenceScopeAndLimits(t *testing.T) {
	b := chatScrollback{capacity: 30}
	home := "0123456789abcdef"
	a := chat.ChatUser{Handle: "Bob", Node: "1111111111111111", BBS: "One"}
	other := chat.ChatUser{Handle: "Bob", Node: "2222222222222222", BBS: "Two"}
	users := []chat.ChatUser{a, other}
	add := func(u chat.ChatUser, text string) {
		b.remember(chat.ChatMessage{Handle: u.Handle, Node: u.Node, BBS: u.BBS, Room: "lobby", Text: text}, false)
		b.add(text)
	}
	for i := 0; i < 12; i++ {
		add(a, fmt.Sprint(i))
		add(other, "wrong board")
	}
	if _, err := b.report("Bob", users, home, "Alice", "lobby"); err == nil {
		t.Fatal("ambiguous report")
	}
	get := func() protocol.ChatReport {
		r, err := b.report("Bob@One", users, home, "Alice", "lobby")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := get(); len(r.Lines) != 10 || r.Lines[0].Text != "2" || r.Lines[9].Text != "11" {
		t.Fatalf("last ten %+v", r)
	}
	add(a, strings.Repeat("é", 500))
	add(a, strings.Repeat("ß", 500))
	if r := get(); len(r.Lines) != 1 || !strings.HasPrefix(r.Lines[0].Text, "ß") {
		t.Fatalf("byte limit %+v", r)
	}
	b.add(make([]string, 30)...)
	if len(get().Lines) != 0 {
		t.Fatal("evidence survived scrollback eviction")
	}
	add(a, "previous network")
	b.reset()
	if len(get().Lines) != 0 {
		t.Fatal("evidence survived network switch")
	}
}

func TestChatReportNoticesOnlyReachStaff(t *testing.T) {
	op, co, caller := sess(1, 255), sess(2, 250), sess(3, 10)
	op.User.Handle, co.User.Handle, caller.User.Handle = "Sysop", "CoSysop", "Caller"
	e := notifyFixture(t, false, op, co, caller)
	setServerField(e, func(c *config.ServerConfig) { c.DataDir = t.TempDir() })
	um := user.NewUserMgrForTest(op.User, co.User, caller.User)
	r := protocol.ChatReport{Network: "testnet", Handle: "Bob", Reporter: "Alice", Lines: []protocol.ChatReportLine{{At: time.Now(), Text: "private |CL text"}}}
	if err := e.DeliverChatReport(r, um); err != nil {
		t.Fatal(err)
	}
	path := sysopNoticesPath(e.GetServerConfig().DataDir)
	for _, id := range []int{1, 2} {
		notices, err := peekSysopNotices(path, id)
		if err != nil || len(notices) != 1 || !strings.Contains(notices[0].Text, "private ||CL text") {
			t.Fatalf("staff %d: %+v, %v", id, notices, err)
		}
	}
	if notices, err := peekSysopNotices(path, 3); err != nil || len(notices) != 0 || len(caller.DrainPages()) != 0 {
		t.Fatal("non-staff notice")
	}
	if len(op.DrainPages()) != 1 || len(co.DrainPages()) != 1 {
		t.Fatal("missing staff page")
	}
}

func TestChatReportNormalizesPrivateEvidenceBeforeValidation(t *testing.T) {
	b := chatScrollback{capacity: 10}
	msg := chat.ChatMessage{Handle: "Bob", Node: "fedcba9876543210", Text: "first\tsecond\r\nthird\x1b\u009b|CL"}
	b.remember(msg, true)
	b.add("displayed")
	r, err := b.report("Bob", nil, "0123456789abcdef", "Alice", "lobby")
	if err != nil || len(r.Lines) != 1 || r.Lines[0].Text != "first second  third  |CL" || r.Lines[0].Room != "" {
		t.Fatalf("private evidence %+v: %v", r.Lines, err)
	}
	r.Lines[0].Text = msg.Text
	if r.Validate() == nil {
		t.Fatal("wire validation accepted controls")
	}
}

func TestChatReportExplicitTargetPreservesIdentityAndReason(t *testing.T) {
	const home = "0123456789abcdef"
	const remote = "fedcba9876543210"
	for _, tc := range []struct {
		name, handle, arg string
		prefix            bool
	}{
		{"different case", "Bob", "bob@" + remote, false},
		{"multiword", "Bob Smith", "Bob Smith@" + remote, false},
		{"shorter local name", "Bob Smith", "bob smith@" + remote, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := chatScrollback{capacity: 10}
			users := []chat.ChatUser{{Handle: tc.handle, Node: remote, BBS: "Other BBS"}}
			if tc.prefix {
				users = append(users, chat.ChatUser{Handle: "Bob", Node: home})
			}
			for _, node := range []string{remote, home} {
				b.remember(chat.ChatMessage{Handle: tc.handle, Node: node, BBS: "Other BBS", Room: "lobby", Text: node}, false)
				b.add(node)
			}
			r, err := b.report(tc.arg+" repeated spam", users, home, "Alice", "lobby")
			if err != nil || r.Node != remote || !strings.EqualFold(r.Handle, tc.handle) || r.Reason != "repeated spam" || len(r.Lines) != 1 || r.Lines[0].Text != remote {
				t.Fatalf("report %+v: %v", r, err)
			}
		})
	}
}

func TestChatReportUnknownCallerSuggestsUsersCommand(t *testing.T) {
	_, err := new(chatScrollback).report("unknown", nil, "0123456789abcdef", "Alice", "lobby")
	if err == nil || !strings.Contains(err.Error(), "/users") || strings.Contains(err.Error(), "/who") {
		t.Fatalf("guidance: %v", err)
	}
}

func TestChatReportFailedStaffSaveNeverPages(t *testing.T) {
	op, co := sess(1, 255), sess(2, 250)
	op.User.Handle, co.User.Handle = "Sysop", "CoSysop"
	e := notifyFixture(t, false, op, co)
	dir := t.TempDir()
	setServerField(e, func(c *config.ServerConfig) { c.DataDir = dir })
	um := user.NewUserMgrForTest(op.User, co.User)
	path := sysopNoticesPath(dir)
	if err := os.WriteFile(path, []byte("invalid queue"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := e.DeliverChatReport(protocol.ChatReport{Network: "testnet"}, um); err == nil {
		t.Fatal("failed save reported success")
	}
	if len(op.DrainPages()) != 0 || len(co.DrainPages()) != 0 {
		t.Fatal("paged staff for an unsaved report")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "invalid queue" {
		t.Fatal("existing queue changed")
	}
}

func TestChatReportKeepsNodeReferencesInReason(t *testing.T) {
	const home = "0123456789abcdef"
	users := []chat.ChatUser{{Handle: "Bob", Node: home}}
	for _, target := range []string{"Bob", "Bob@" + home} {
		const reason = "see Eve@fedcba9876543210"
		r, err := new(chatScrollback).report(target+" "+reason, users, home, "Alice", "lobby")
		if err != nil || r.Node != home || r.Handle != "Bob" || r.Reason != reason {
			t.Fatalf("%s: report %+v: %v", target, r, err)
		}
	}
}

func TestChatReportBatchFailurePreservesAllQueues(t *testing.T) {
	path := sysopNoticesPath(t.TempDir())
	staff := map[int]bool{1: true, 2: true}
	if err := enqueueStaffNotices(path, staff, sysopNotice{Text: "original"}); err != nil {
		t.Fatal(err)
	}
	// An out-of-range timestamp fails JSON encoding after all queues are updated in memory.
	bad := sysopNotice{Text: "invalid", CreatedAt: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}
	if err := enqueueStaffNotices(path, staff, bad); err == nil {
		t.Fatal("batch save failure ignored")
	}
	for id := range staff {
		notices, err := peekSysopNotices(path, id)
		if err != nil || len(notices) != 1 || notices[0].Text != "original" {
			t.Fatalf("staff %d: %+v, %v", id, notices, err)
		}
	}
}
