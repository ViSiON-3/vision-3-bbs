package v3net_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/chat"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/dedup"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/keystore"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/leaf"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func TestChatModerationAcrossThreeBoards(t *testing.T) {
	_, ts, _, beta, operator, _, _ := setupIntegration(t)
	observed := make(chan protocol.ChatModeration, 20)
	start := func(name string, key *keystore.Keystore) *leaf.Leaf {
		t.Helper()
		ix, err := dedup.Open(filepath.Join(t.TempDir(), "chat.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		l := leaf.New(leaf.Config{HubURL: ts.URL, Network: "testnet", Keystore: key, BBSName: name, BBSHost: name + ".example", CentralChat: true, PollInterval: time.Hour, DedupIndex: ix, JAMWriter: &testJAMWriter{}})
		if name == "Gamma" {
			l.SetOnEvent(func(ev protocol.Event) {
				if ev.Type == protocol.EventChatModeration {
					var m protocol.ChatModeration
					if json.Unmarshal(ev.Data, &m) == nil {
						observed <- m
					}
				}
			})
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); l.Start(ctx) }()
		t.Cleanup(func() { cancel(); <-done; l.Close(); ix.Close() })
		deadline := time.Now().Add(10 * time.Second)
		for !l.SSEConnected() {
			if time.Now().After(deadline) {
				t.Fatalf("%s never connected", name)
			}
			time.Sleep(10 * time.Millisecond)
		}
		return l
	}
	alpha := start("Alpha", operator)
	b := start("Beta", beta)
	g := start("Gamma", newActivityBoard(t, "Gamma", false, false).ks)
	mod := alpha.NewChatSession("Operator")
	mod.SetChatStaff(true)
	bob := b.NewChatSession("Bob")
	observer := g.NewChatSession("Gina")
	join := func(s *leaf.ChatSession) {
		t.Helper()
		if _, _, err := s.Join("lobby"); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []*leaf.ChatSession{mod, bob, observer} {
		join(s)
		t.Cleanup(func() { _ = s.Close() })
	}
	notice := func(s *leaf.ChatSession, part string) {
		t.Helper()
		timer := time.After(5 * time.Second)
		for {
			select {
			case ev, ok := <-s.Events():
				if !ok {
					t.Fatal("closed chat")
				}
				if ev.Type == chat.TypeSystem {
					if !strings.Contains(ev.Text, part) {
						t.Fatalf("notice %q, want %q", ev.Text, part)
					}
					return
				}
				if ev.Type == chat.TypeLeave && !ev.Silent {
					t.Fatal("duplicate departure notice")
				}
			case <-timer:
				t.Fatalf("missing %q", part)
			}
		}
	}
	apply := func(action string, until *time.Time) {
		t.Helper()
		m := protocol.ChatModeration{Action: action, Reason: "slow down", Until: until}
		switch action {
		case "lock", "unlock":
			m.Room = "lobby"
		case "node-ban", "node-unban":
			m.Node = beta.NodeID()
		default:
			m.Handle = "Bob"
			m.Node = beta.NodeID()
			if action == "kick" {
				m.Room = "lobby"
			}
		}
		if err := mod.Moderate(m); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		select {
		case got := <-observed:
			if got.Action != action || got.By != "network" || got.Reason != m.Reason {
				t.Fatalf("third board saw %+v", got)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("missing %s", action)
		}
		if action == "lock" || action == "unlock" {
			notice(bob, "#lobby was ")
		} else {
			notice(bob, "slow down")
		}
		want := "was " + m.Description()
		if until != nil {
			want = strings.Split(want, " until")[0]
		}
		notice(observer, strings.TrimSuffix(want, ": slow down"))
	}
	refused := func(err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "slow down") {
			t.Fatalf("want reason, got %v", err)
		}
	}
	until := time.Now().Add(time.Hour)
	apply("mute", &until)
	refused(bob.Post("lobby", "quiet"))
	refused(bob.Private("Gina", observer.NodeID(), "quiet"))
	refused(bob.SetTopic("lobby", "quiet"))
	join(bob)
	if err := observer.Post("lobby", "still readable"); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(5 * time.Second)
read:
	for {
		select {
		case ev := <-bob.Events():
			if ev.Type == chat.TypeMessage && ev.Message != nil && ev.Message.Text == "still readable" {
				break read
			}
		case <-deadline:
			t.Fatal("muted caller could not read")
		}
	}
	apply("unmute", nil)
	if err := bob.SetTopic("lobby", "back"); err != nil {
		t.Fatal(err)
	}
	apply("lock", nil)
	refused(bob.Post("lobby", "locked"))
	if err := mod.SetTopic("lobby", "staff"); err != nil {
		t.Fatal(err)
	}
	apply("unlock", nil)
	until = time.Now().Add(2200 * time.Millisecond)
	apply("mute", &until)
	refused(bob.Post("lobby", "quiet"))
	time.Sleep(time.Until(until) + 10*time.Millisecond)
	if err := bob.Post("lobby", "expired"); err != nil {
		t.Fatal(err)
	}
	apply("kick", nil)
	if bob.CurrentRoom() != "" {
		t.Fatal("kick retained room")
	}
	join(bob)
	apply("ban", nil)
	_, _, err := bob.Join("lobby")
	refused(err)
	until = time.Now().Add(time.Hour)
	apply("ban", &until)
	apply("unban", nil)
	other := b.NewChatSession("Carol")
	defer other.Close()
	join(other)
	apply("node-ban", nil)
	if other.CurrentRoom() != "" || !b.SSEConnected() {
		t.Fatal("board ban did not isolate chat")
	}
	_, _, err = other.Join("lobby")
	refused(err)
	apply("node-ban", &until)
	apply("node-unban", nil)
	fresh := b.NewChatSession("Joe")
	defer fresh.Close()
	join(fresh)
}
