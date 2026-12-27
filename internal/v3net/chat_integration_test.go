package v3net_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/chat"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/dedup"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/hub"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/keystore"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/leaf"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func startChatBoard(t *testing.T, url, name string, key *keystore.Keystore, observe func(protocol.Event)) *leaf.Leaf {
	t.Helper()
	return startChatBoardWithReports(t, url, name, key, observe, nil)
}

func startChatBoardWithReports(t *testing.T, url, name string, key *keystore.Keystore, observe func(protocol.Event), deliver func(protocol.ChatReport) error) *leaf.Leaf {
	t.Helper()
	ix, err := dedup.Open(filepath.Join(t.TempDir(), "chat.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	l := leaf.New(leaf.Config{
		OnChatReport: deliver, HubURL: url, Network: "testnet", Keystore: key,
		BBSName: name, BBSHost: name + ".example", CentralChat: true,
		PollInterval: time.Hour, DedupIndex: ix, JAMWriter: &testJAMWriter{},
	})
	if observe != nil {
		l.SetOnEvent(observe)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); l.Start(ctx) }()
	t.Cleanup(func() { cancel(); <-done; l.Close(); ix.Close() })
	awaitChatState(t, name+" stream", l.SSEConnected)
	return l
}

func awaitChatState(t *testing.T, what string, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatalf("waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func joinLobby(t *testing.T, l *leaf.Leaf, handle string) *leaf.ChatSession {
	t.Helper()
	s := l.NewChatSession(handle)
	t.Cleanup(func() { _ = s.Close() })
	if _, _, err := s.Join("lobby"); err != nil {
		t.Fatal(err)
	}
	return s
}

// A later line on the same ordered stream is a barrier for negative checks.
// Never skip an unexpected message while waiting for the expected one.
func nextLobbyEvent(t *testing.T, s *leaf.ChatSession, kind chat.ChatEventType) chat.ChatEvent {
	t.Helper()
	timeout := time.After(20 * time.Second)
	for {
		select {
		case ev, ok := <-s.Events():
			if !ok {
				t.Fatal("chat closed")
			}
			if ev.Type == kind && (kind != chat.TypeSystem || ev.Reconnect) {
				return ev
			}
			if ev.Message != nil {
				t.Fatalf("unexpected message %+v before event %d", ev.Message, kind)
			}
		case <-timeout:
			t.Fatalf("missing event %d on %s", kind, s.NodeID())
		}
	}
}

func wantLine(t *testing.T, s *leaf.ChatSession, who chat.ChatUser, text string) {
	t.Helper()
	m := nextLobbyEvent(t, s, chat.TypeMessage).Message
	if m == nil || m.Text != text || m.Room != "lobby" || m.Handle != who.Handle || m.Node != who.Node || m.BBS != who.BBS {
		t.Fatalf("got %+v, want %q from %+v", m, text, who)
	}
}

func TestChatLobbyAcrossBoards(t *testing.T) {
	h, ts, _, _, coord, _, _ := setupIntegration(t)
	// Hold Beta's replacement stream until another board sees the offline
	// line, even if the test takes longer than the reconnect backoff.
	offline := make(chan struct{})
	resume, release := context.WithCancel(t.Context())
	defer release()
	mux := h.Mux()
	link := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/events") {
			select {
			case <-offline:
				select {
				case <-resume.Done():
				case <-r.Context().Done():
					return
				}
			default:
			}
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(link.Close)
	a := startChatBoard(t, ts.URL, "Alpha", coord, nil)
	svc, mm := newReloadFixture(t, "gen.general")
	svc.BBSName = "Beta"
	cfg := config.V3NetLeafConfig{HubURL: link.URL, Network: "testnet", Boards: []string{"gen.general"}}
	svc.ConfigureLeaves([]config.V3NetLeafConfig{cfg}, mm)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); svc.Start(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	b := svc.Leaves()[0]
	awaitChatState(t, "Beta stream", b.SSEConnected)
	c := startChatBoard(t, ts.URL, "Gamma", newActivityBoard(t, "Gamma", false, false).ks, nil)
	alice := joinLobby(t, a, "Alice")
	bob := joinLobby(t, b, "Bob")
	gina := joinLobby(t, c, "Gina")
	sessions := []*leaf.ChatSession{alice, bob, gina}
	users := []chat.ChatUser{
		{Handle: "Alice", BBS: "Alpha", Node: alice.NodeID()},
		{Handle: "Bob", BBS: "Beta", Node: bob.NodeID()},
		{Handle: "Gina", BBS: "Gamma", Node: gina.NodeID()},
	}
	for _, s := range sessions {
		awaitChatState(t, "complete lobby on "+s.NodeID(), func() bool {
			got := s.Users()
			return len(got) == len(users) && slices.Contains(got, users[0]) && slices.Contains(got, users[1]) && slices.Contains(got, users[2])
		})
	}
	for i, s := range sessions {
		text := "hello from " + users[i].Handle
		if err := s.Post("lobby", text); err != nil {
			t.Fatal(err)
		}
		for _, peer := range sessions {
			if peer != s {
				wantLine(t, peer, users[i], text)
			}
		}
	}
	// Alice's second line must clear the hub's one-second posting limit.
	time.Sleep(time.Second)
	close(offline)
	link.CloseClientConnections()
	left := nextLobbyEvent(t, alice, chat.TypeLeave).Leave
	if left.Node != bob.NodeID() || left.Handle != "Bob" || left.BBS != "Beta" {
		t.Fatalf("disconnect: %+v", left)
	}
	if err := alice.Post("lobby", "while away"); err != nil {
		t.Fatal(err)
	}
	aliceCanPost := time.Now().Add(time.Second)
	wantLine(t, gina, users[0], "while away")
	release()
	nextLobbyEvent(t, bob, chat.TypeSystem)
	history, err := bob.History("lobby", 10)
	if err != nil || len(history) != 4 || !slices.ContainsFunc(history, func(m chat.ChatMessage) bool { return m.Text == "while away" }) {
		t.Fatalf("history: %+v, %v", history, err)
	}
	if err := gina.Post("lobby", "back"); err != nil {
		t.Fatal(err)
	}
	wantLine(t, bob, users[2], "back")
	wantLine(t, alice, users[2], "back")
	if err := bob.Post("lobby", "restored"); err != nil {
		t.Fatal(err)
	}
	wantLine(t, alice, users[1], "restored")
	wantLine(t, gina, users[1], "restored")
	if err := gina.Leave("lobby"); err != nil {
		t.Fatal(err)
	}
	for _, s := range sessions[:2] {
		ev := nextLobbyEvent(t, s, chat.TypeLeave).Leave
		if ev.Handle != "Gina" || ev.Node != gina.NodeID() || ev.BBS != "Gamma" || slices.Contains(s.Users(), users[2]) {
			t.Fatalf("departure: %+v, members %v", ev, s.Users())
		}
	}
	off := false
	cfg.Central = &config.V3NetCentralConfig{Chat: &off}
	if err := svc.ReloadLeaves([]config.V3NetLeafConfig{cfg}, mm, nil); err != nil {
		t.Fatal(err)
	}
	if ev := nextLobbyEvent(t, alice, chat.TypeLeave).Leave; ev.Node != bob.NodeID() {
		t.Fatalf("switch off: %+v", ev)
	}
	if _, _, err := svc.Leaves()[0].NewChatSession("Late").Join("lobby"); err != leaf.ErrChatDisabled {
		t.Fatalf("disabled join: %v", err)
	}
	if bob.Post("lobby", "after shutdown") == nil {
		t.Fatal("retired session posted")
	}
	if _, _, err := b.NewChatSession("Late").Join("lobby"); err == nil {
		t.Fatal("retired leaf joined")
	}
	// The reconnect backoff may already have elapsed while Beta was offline.
	time.Sleep(time.Until(aliceCanPost))
	if err := alice.Post("lobby", "after shutdown"); err != nil {
		t.Fatal(err)
	}
	select {
	case ev, ok := <-bob.Events():
		if !ok || !strings.Contains(ev.Text, "no longer offered") {
			t.Fatalf("missing shutdown: %+v", ev)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("missing shutdown")
	}
	select {
	case ev, ok := <-bob.Events():
		if ok {
			t.Fatalf("delivery after shutdown: %+v", ev)
		}
	default:
		t.Fatal("session still open")
	}
}

// TestChatLegacyHubAndSignedReplay uses the real SSE writer so the hub can
// sign the stream even when it omits the originating board's signature.
func TestChatLegacyHubAndSignedReplay(t *testing.T) {
	h, ts, _, sender, coord, _, _ := setupIntegration(t)
	operator := startChatBoard(t, ts.URL, "Coordinator", coord, nil)
	stream := hub.NewBroadcaster()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/events") {
			nonce := protocol.RequestNonce(r.Header.Get(protocol.HeaderNonce))
			sig, err := protocol.SignResponse(coord, r.Header.Get("X-V3Net-Signature"), nonce, http.StatusOK, nil)
			if err != nil {
				t.Error(err)
				http.Error(w, "signature", 500)
				return
			}
			w.Header().Set(protocol.HeaderHubSignature, sig)
			stream.ServeSSE(w, r, "testnet", coord)
			return
		}
		h.Mux().ServeHTTP(w, r)
	}))
	t.Cleanup(proxy.Close)
	key := newActivityBoard(t, "Reader", false, false).ks
	reader := startChatBoard(t, proxy.URL, "Reader", key, nil)
	s := joinLobby(t, reader, "Reader")
	who := chat.ChatUser{Node: sender.NodeID(), Handle: "Alice", BBS: "Alpha"}
	emit := func(text string, signed *protocol.ChatSigned) {
		data, err := json.Marshal(protocol.ChatMsgPayload{
			Room: "lobby", FromHandle: who.Handle, FromBBS: who.BBS, FromNode: who.Node,
			Text: text, Timestamp: time.Now().UTC().Format(time.RFC3339), Signed: signed,
		})
		if err != nil {
			t.Fatal(err)
		}
		stream.Publish("testnet", protocol.Event{Type: protocol.EventChatMessage, Data: data})
	}
	sign := func(text string) *protocol.ChatSigned {
		sc, err := protocol.NewChatSigned(sender, protocol.ChatSignedLine, "testnet", who.Handle, func(c *protocol.ChatSigned) {
			c.Room = "lobby"
			c.Text = text
		})
		if err != nil {
			t.Fatal(err)
		}
		return sc
	}
	emit("legacy", nil)
	wantLine(t, s, who, "legacy")
	members := []protocol.CentralRosterMember{
		{NodeID: sender.NodeID(), PubKeyB64: sender.PubKeyBase64()},
		{NodeID: key.NodeID(), PubKeyB64: key.PubKeyBase64()},
	}
	if _, err := operator.PublishRoster(t.Context(), 0, members, false); err != nil {
		t.Fatal(err)
	}
	// A new connection fetches the roster even on a stream without roster events.
	proxy.CloseClientConnections()
	nextLobbyEvent(t, s, chat.TypeSystem)
	awaitChatState(t, "signed roster", func() bool { return reader.Roster() != nil })
	emit("unsigned", nil)
	line := sign("original")
	emit("original", line)
	wantLine(t, s, who, "original")
	// Replay the same board signature under a fresh stream signature.
	proxy.CloseClientConnections()
	nextLobbyEvent(t, s, chat.TypeSystem)
	emit("original", line)
	emit("new", sign("new"))
	wantLine(t, s, who, "new")
}

// TestChatLegacyLeafWithAndWithoutRoster exercises older leaves that
// authenticate the HTTP request but omit the signed action and handle.
func TestChatLegacyLeafWithAndWithoutRoster(t *testing.T) {
	_, ts, _, old, coord, _, _ := setupIntegration(t)
	operator := startChatBoard(t, ts.URL, "Coordinator", coord, nil)
	s := joinLobby(t, operator, "Observer")
	send := func(action, body string, status int) {
		t.Helper()
		req := signedIntegrationPost(t, old, ts.URL+"/v3net/v1/testnet/chat/rooms/"+action, []byte(body))
		resp, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != status {
			t.Fatalf("%s: %s", action, resp.Status)
		}
	}
	send("join", `{"room":"lobby","handle":"Old"}`, 200)
	send("post", `{"room":"lobby","text":"before"}`, 204)
	wantLine(t, s, chat.ChatUser{Handle: "Old", Node: old.NodeID(), BBS: "Integration Test BBS"}, "before")
	send("leave", `{"room":"lobby","handle":"Old"}`, 204)
	nextLobbyEvent(t, s, chat.TypeLeave)
	members := []protocol.CentralRosterMember{
		{NodeID: old.NodeID(), PubKeyB64: old.PubKeyBase64()},
		{NodeID: coord.NodeID(), PubKeyB64: coord.PubKeyBase64()},
	}
	if _, err := operator.PublishRoster(t.Context(), 0, members, false); err != nil {
		t.Fatal(err)
	}
	awaitChatState(t, "coordinator roster", func() bool { return operator.Roster() != nil })
	send("join", `{"room":"lobby","handle":"Other"}`, 200)
	send("post", `{"room":"lobby","text":"after"}`, 204)
	peer := joinLobby(t, operator, "Peer")
	if err := peer.Post("lobby", "signed"); err != nil {
		t.Fatal(err)
	}
	wantLine(t, s, chat.ChatUser{Handle: "Peer", Node: coord.NodeID(), BBS: "Coordinator"}, "signed")
	for _, u := range s.Users() {
		if u.Node == old.NodeID() {
			t.Fatalf("unsigned join admitted: %+v", u)
		}
	}
}

func TestChatReportAcrossBoards(t *testing.T) {
	_, ts, _, _, _, _, _ := setupIntegration(t)
	start := func(name string) (*leaf.ChatSession, chan protocol.ChatReport) {
		notices := make(chan protocol.ChatReport, 8)
		key := newActivityBoard(t, name, false, false).ks
		l := startChatBoardWithReports(t, ts.URL, name, key, nil, func(r protocol.ChatReport) error { notices <- r; return nil })
		return joinLobby(t, l, name), notices
	}
	alice, a := start("Alice")
	bob, b := start("Bob")
	gina, g := start("Gina")
	r := protocol.ChatReport{Handle: "Bob", Node: bob.NodeID(), Room: "lobby", Lines: []protocol.ChatReportLine{{Text: "room", Room: "lobby", At: time.Now().UTC()}, {Text: "private", At: time.Now().UTC()}}}
	if err := alice.Report(r); err != nil {
		t.Fatal(err)
	}
	want := func(ch chan protocol.ChatReport) {
		t.Helper()
		select {
		case got := <-ch:
			if got.Reporter != "Alice" || got.ReporterNode != alice.NodeID() || got.Node != bob.NodeID() || !slices.Equal(got.Lines, r.Lines) {
				t.Fatalf("wrong report %+v", got)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("missing report")
		}
	}
	want(a)
	want(b)
	if err := alice.Report(r); err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("limit: %v", err)
	}
	want(a)
	if err := alice.Post("lobby", "barrier"); err != nil {
		t.Fatal(err)
	}
	from := chat.ChatUser{Handle: "Alice", BBS: "Alice", Node: alice.NodeID()}
	wantLine(t, bob, from, "barrier")
	wantLine(t, gina, from, "barrier")
	if len(g) != 0 || len(b) != 0 || len(a) != 0 {
		t.Fatal("duplicate or third-board notice")
	}
}

// Hold the hub snapshot until Alpha has processed both changes over SSE.
func TestChatSimultaneousJoinPreservesMembershipChanges(t *testing.T) {
	h, ts, _, _, _, _, _ := setupIntegration(t)
	ready, release, seen := make(chan struct{}), make(chan struct{}), make(chan struct{})
	markSeen := sync.OnceFunc(func() { close(seen) })
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	mux := h.Mux()
	link := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/rooms/join") {
			mux.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		close(ready)
		<-release
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
	}))
	t.Cleanup(link.Close)
	alpha := startChatBoard(t, link.URL, "Alpha", newActivityBoard(t, "Alpha", false, false).ks, func(ev protocol.Event) {
		var payload protocol.ChatJoinPayload
		if ev.Type == protocol.EventChatJoin && json.Unmarshal(ev.Data, &payload) == nil && payload.Handle == "Bob" {
			markSeen()
		}
	})
	beta := startChatBoard(t, ts.URL, "Beta", newActivityBoard(t, "Beta", false, false).ks, nil)
	carol := joinLobby(t, beta, "Carol")
	a := alpha.NewChatSession("Alice")
	defer a.Close()
	done := make(chan error, 1)
	go func() { _, _, err := a.Join("lobby"); done <- err }()
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("join timeout")
	}
	if err := carol.Leave("lobby"); err != nil {
		t.Fatal(err)
	}
	b := joinLobby(t, beta, "Bob")
	select {
	case <-seen:
	case <-time.After(5 * time.Second):
		t.Fatal("join event not processed")
	}
	unblock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := b.Post("lobby", "hello"); err != nil {
		t.Fatal(err)
	}
	bob := chat.ChatUser{Handle: "Bob", Node: b.NodeID(), BBS: "Beta"}
	wantLine(t, a, bob, "hello")
	if users := a.Users(); len(users) != 2 || !slices.Contains(users, bob) || !slices.Contains(users, chat.ChatUser{Handle: "Alice", Node: a.NodeID(), BBS: "Alpha"}) {
		t.Fatalf("Alice received Bob's message but sees %v, Bob sees %v", a.Users(), b.Users())
	}
}
