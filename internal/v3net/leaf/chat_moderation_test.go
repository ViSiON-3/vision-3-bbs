package leaf

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func TestChatSanctionCacheUsesSignedSnapshotAndReversals(t *testing.T) {
	ts, _, ks := newTestHub(t, true)
	b := subscribedLeaf(t, ts, "beta")
	op, _ := setupLeaf(t, ts.URL, &mockJAMWriter{})
	op.cfg.Keystore = ks
	offerChat(op)
	ctx := context.Background()
	if err := op.checkHubKey(ctx); err != nil {
		t.Fatal(err)
	}
	if err := op.subscribe(ctx); err != nil {
		t.Fatal(err)
	}
	mod := op.NewChatSession("admin")
	defer mod.Close()
	s := b.NewChatSession("Bob")
	defer s.Close()
	change := protocol.ChatModeration{Action: "ban", Node: s.NodeID(), Handle: "Bob", Reason: "test ban"}
	if err := mod.Moderate(change); err == nil {
		t.Fatal("ordinary caller moderated")
	}
	mod.SetChatStaff(true)
	if err := mod.Moderate(change); err != nil {
		t.Fatal(err)
	}
	b.refreshChatSanctions(ctx)
	b.sseConnected.Store(true)
	if err := s.sanctionError("lobby", true); err == nil || !strings.Contains(err.Error(), "test ban") {
		t.Fatalf("missing cached ban: %v", err)
	}
	// A dropped reversal must not make an indefinite ban permanent locally.
	b.chatSessions.sanctionsChecked = time.Now().Add(-2 * time.Minute)
	change.Action = "unban"
	if err := mod.Moderate(change); err != nil {
		t.Fatal(err)
	}
	if err := s.sanctionError("lobby", true); err != nil {
		t.Fatalf("stale ban after refresh: %v", err)
	}
	change.Action = "ban"
	change.By = "network"
	applied, _ := json.Marshal(change)
	b.chatSessions.dispatch(protocol.Event{Type: protocol.EventChatModeration, Data: applied})
	if s.sanctionError("lobby", true) == nil {
		t.Fatal("ban event not cached")
	}
	change.Action = "unban"
	change.By = "network"
	raw, _ := json.Marshal(change)
	b.chatSessions.dispatch(protocol.Event{Type: protocol.EventChatModeration, Data: raw})
	if err := s.sanctionError("lobby", true); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	change.Action = "mute"
	change.Until = &past
	raw, _ = json.Marshal(change)
	b.chatSessions.dispatch(protocol.Event{Type: protocol.EventChatModeration, Data: raw})
	if err := s.sanctionError("lobby", false); err != nil {
		t.Fatal(err)
	}
}

func TestChatDelayedRemovalDoesNotUndoNewMembership(t *testing.T) {
	ts, _, ks := newTestHub(t, true)
	b := subscribedLeaf(t, ts, "beta")
	op, _ := setupLeaf(t, ts.URL, &mockJAMWriter{})
	op.cfg.Keystore = ks
	offerChat(op)
	ctx := context.Background()
	if err := op.checkHubKey(ctx); err != nil {
		t.Fatal(err)
	}
	if err := op.subscribe(ctx); err != nil {
		t.Fatal(err)
	}
	mod := op.NewChatSession("admin")
	defer mod.Close()
	mod.SetChatStaff(true)
	events := watchEvents(t, op)
	s := join(t, b, "Bob")
	change := protocol.ChatModeration{Action: "kick", Node: s.NodeID(), Handle: "Bob", Room: "lobby"}
	if err := mod.Moderate(change); err != nil {
		t.Fatal(err)
	}
	next := func(kind string) protocol.Event {
		t.Helper()
		timeout := time.After(5 * time.Second)
		for {
			select {
			case ev := <-events:
				if ev.Type == kind {
					return ev
				}
			case <-timeout:
				t.Fatal("missing " + kind)
			}
		}
	}
	kick := next(protocol.EventChatModeration)
	leave := next(protocol.EventChatLeave)
	change.Action, change.Room = "ban", ""
	if err := mod.Moderate(change); err != nil {
		t.Fatal(err)
	}
	ban := next(protocol.EventChatModeration)
	change.Action = "unban"
	if err := mod.Moderate(change); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
	if err := b.recoverChat(ctx); err != nil {
		t.Fatal(err)
	}
	for _, ev := range []protocol.Event{kick, leave, ban} {
		b.chatSessions.dispatch(ev)
		if s.CurrentRoom() != "lobby" || len(s.Users()) != 1 {
			t.Errorf("%s undid recovery", ev.Type)
		}
	}
	b.sseConnected.Store(true)
	if err := s.Post("lobby", "restored"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Join("lobby"); err != nil {
		t.Fatal(err)
	}
	b.chatSessions.dispatch(kick)
	if s.CurrentRoom() != "lobby" {
		t.Fatal("old kick undid explicit join")
	}
	past := time.Now().Add(-time.Minute)
	change.Action, change.By, change.Until = "node-ban", "network", &past
	raw, _ := json.Marshal(change)
	b.chatSessions.dispatch(protocol.Event{Type: protocol.EventChatModeration, Data: raw})
	if s.CurrentRoom() != "lobby" {
		t.Fatal("expired ban removed membership")
	}
}
