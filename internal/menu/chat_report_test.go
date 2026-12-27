package menu

import (
	"fmt"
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
