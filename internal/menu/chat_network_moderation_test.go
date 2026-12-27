package menu

import (
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/chat"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

type moderationScreen struct {
	chat.ChatService
	staff bool
	sent  *[]protocol.ChatModeration
}

func (s *moderationScreen) SetChatStaff(staff bool) { s.staff = staff }
func (s *moderationScreen) Moderate(m protocol.ChatModeration) error {
	if !s.staff {
		panic("ordinary caller reached moderation API")
	}
	*s.sent = append(*s.sent, m)
	return nil
}

func TestChatNetworkModerationKeepsLocalMuteAndChecksSysOp(t *testing.T) {
	env := newMenuEnv(t)
	n := chatcovFakeNet(env)
	n.events = nil
	n.users = []chat.ChatUser{{Handle: "Bob", Node: "abcdef0123456789", BBS: "SixteenCharBoard West"}}
	info := n.leaf()
	create := info.NewSession
	var sent []protocol.ChatModeration
	info.NewSession = func(handle string) chat.ChatService {
		return &moderationScreen{ChatService: create(handle), sent: &sent}
	}
	env.e.ChatLeaves = chatcovLeaves{info}
	r := chatcovChat(env, env.caller, "\r\r/mute Bob\r/ban @network Bob\r/moderate lock\r/q\r")
	if len(sent) != 0 || !chatcovHas(r, "Muted Bob", "requires a SysOp") {
		t.Fatalf("ordinary caller: %v %s", sent, chatcovText(r))
	}
	r = chatcovChat(env, env.sysop, "\r\r/mute Bob\r/mute @network Bob 30m flooding\r/moderate ban Bob@abcdef0123456789 for 1h spam\r/kick @network Bob@SixteenCharBoard West enough\r/lock @network pause\r/moderate node-ban abcdef0123456789 policy\r/moderate mute Bob invalid\r/q\r")
	if len(sent) != 5 || !chatcovHas(r, "Give a duration", "Network moderation accepted") {
		t.Fatalf("operator: %+v %s", sent, chatcovText(r))
	}
	for i, want := range []string{"mute", "ban", "kick", "lock", "node-ban"} {
		if sent[i].Action != want {
			t.Errorf("action %d: %+v", i, sent[i])
		}
	}
	if sent[0].Until == nil || time.Until(*sent[0].Until) < 29*time.Minute || sent[0].Reason != "flooding" || sent[1].Until == nil || sent[2].Node != "abcdef0123456789" || sent[2].Reason != "enough" || sent[2].Room != "lobby" || sent[3].Room != "lobby" || sent[4].Node != "abcdef0123456789" {
		t.Fatal(sent)
	}
	if !strings.Contains(chatModerate(nil, true, "lock", "", "lobby"), "network chat") {
		t.Error("local chat offered moderation")
	}
}
