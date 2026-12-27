package menu

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/chat"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/dedup"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/hub"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/keystore"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/leaf"
)

// TestChatLobbyAccountWithdrawal checks consent withdrawal and the sysop
// bar through the menu, observing membership from another board on the hub.
func TestChatLobbyAccountWithdrawal(t *testing.T) {
	for _, reason := range []string{"preferences", "bar"} {
		t.Run(reason, func(t *testing.T) { testLobbyWithdrawal(t, reason) })
	}
}

func testLobbyWithdrawal(t *testing.T, reason string) {
	key := func() *keystore.Keystore {
		k, _, err := keystore.Load(filepath.Join(t.TempDir(), "key"))
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	h, err := hub.New(hub.Config{
		ListenAddr: ":0", DataDir: t.TempDir(), Keystore: key(), AutoApprove: true,
		Networks: []hub.NetworkConfig{{Name: "testnet"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	ts := httptest.NewServer(h.Mux())
	t.Cleanup(ts.Close)
	start := func(name string) *leaf.Leaf {
		t.Helper()
		ix, err := dedup.Open(filepath.Join(t.TempDir(), "dedup.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ix.Close() })
		l := leaf.New(leaf.Config{
			DedupIndex: ix, HubURL: ts.URL, Network: "testnet", Keystore: key(),
			BBSName: name, BBSHost: name + ".example", CentralChat: true,
			PollInterval: time.Hour,
		})
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); l.Start(ctx) }()
		t.Cleanup(func() { cancel(); <-done; l.Close() })
		for deadline := time.Now().Add(10 * time.Second); !l.SSEConnected(); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s offline", name)
			}
		}
		return l
	}
	home := start("Home")
	remote := start("Remote").NewChatSession("Watcher")
	defer func() { _ = remote.Close() }()
	if _, _, err := remote.Join("lobby"); err != nil {
		t.Fatal(err)
	}
	next := func(kind chat.ChatEventType) chat.ChatEvent {
		t.Helper()
		select {
		case ev, ok := <-remote.Events():
			if !ok || ev.Type != kind {
				t.Fatalf("remote saw %+v, want type %d", ev, kind)
			}
			return ev
		case <-time.After(handlerWait):
			t.Fatalf("missing remote event %d", kind)
		}
		return chat.ChatEvent{}
	}
	env := newMenuEnv(t)
	var opened atomic.Pointer[leaf.ChatSession]
	env.e.ChatLeaves = chatcovLeaves{{NetworkName: "testnet", NewSession: func(handle string) chat.ChatService {
		s := home.NewChatSession(handle)
		opened.Store(s)
		return s
	}}}
	chatcovDisagree(env, env.caller)
	result := chatcovChat(env, env.caller, "n\rlocal only\r/q\r")
	if opened.Load() != nil || !chatcovHas(result, "<Caller> local only") {
		t.Fatal("decline did not stay local")
	}
	chatcovAgree(env, env.caller)
	live := startChatLive(env, env.caller)
	live.waitOutput("Select network [1]:")
	live.typeKeys("1\r")
	live.waitOutput("Select room [lobby]:")
	live.typeKeys("\r")
	live.waitOutput("Joined #lobby")
	joined := next(chat.TypeJoin).Join
	if joined.Handle != env.caller.Handle || joined.BBS != "Home" {
		t.Fatalf("join: %+v", joined)
	}
	if _, err := env.um.SetCentralConsent(env.caller.ID, func(u *user.User) {
		if reason == "bar" {
			u.CentralChatBarred = true
		} else {
			u.CentralChat = false
			u.CentralChatChosen = true
		}
	}); err != nil {
		t.Fatal(err)
	}
	live.typeKeys("must stay private\r")
	live.waitOutput("Network chat has ended.")
	select {
	case <-live.done:
	case <-time.After(handlerWait):
		t.Fatal("chat still running")
	}
	left := next(chat.TypeLeave).Leave
	if left.Handle != joined.Handle || left.Node != joined.Node || len(remote.Users()) != 1 {
		t.Fatalf("leave: %+v, members %v", left, remote.Users())
	}
	history, err := remote.History("lobby", 10)
	if err != nil || len(history) != 0 {
		t.Fatalf("unexpected published lines %v, %v", history, err)
	}
	if err := remote.Post("lobby", "after withdrawal"); err != nil {
		t.Fatal(err)
	}
	select {
	case ev, ok := <-opened.Load().Events():
		if ok {
			t.Fatalf("delivery after withdrawal: %+v", ev)
		}
	default:
		t.Fatal("chat session still receiving")
	}
}
