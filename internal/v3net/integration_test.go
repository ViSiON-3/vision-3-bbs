package v3net_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/dedup"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/hub"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/keystore"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/leaf"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/nal"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

// testJAMWriter records messages written to it for verification.
type testJAMWriter struct {
	mu       sync.Mutex
	messages []protocol.Message
	nextNum  int64
}

func (w *testJAMWriter) WriteMessage(msg protocol.Message) (int64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.nextNum++
	w.messages = append(w.messages, msg)
	return w.nextNum, nil
}

func (w *testJAMWriter) count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.messages)
}

func (w *testJAMWriter) get(i int) *protocol.Message {
	w.mu.Lock()
	defer w.mu.Unlock()
	if i < 0 || i >= len(w.messages) {
		return nil
	}
	return &w.messages[i]
}

// setupIntegration creates a hub with httptest.NewServer, a registered leaf,
// and returns all the pieces needed for end-to-end testing.
func setupIntegration(t *testing.T) (
	h *hub.Hub,
	ts *httptest.Server,
	l *leaf.Leaf,
	leafKS *keystore.Keystore,
	hubKS *keystore.Keystore,
	dedupIx *dedup.Index,
	writer *testJAMWriter,
) {
	t.Helper()
	dir := t.TempDir()

	// Create hub.
	hubKS, _, err := keystore.Load(filepath.Join(dir, "hub.key"))
	if err != nil {
		t.Fatalf("load hub keystore: %v", err)
	}

	hubCfg := hub.Config{
		ListenAddr:  ":0",
		DataDir:     dir,
		Keystore:    hubKS,
		AutoApprove: true,
		Networks: []hub.NetworkConfig{
			{Name: "testnet", Description: "Integration test network"},
		},
	}

	h, err = hub.New(hubCfg)
	if err != nil {
		t.Fatalf("create hub: %v", err)
	}
	t.Cleanup(func() { h.Close() })

	ts = httptest.NewServer(h.Mux())
	t.Cleanup(ts.Close)

	// Seed NAL so POST enforcement and GET filtering work.
	hubNAL := &protocol.NAL{
		V3NetNAL:       "1.0",
		Network:        "testnet",
		CoordNodeID:    hubKS.NodeID(),
		CoordPubKeyB64: hubKS.PubKeyBase64(),
		Areas: []protocol.Area{{
			Tag:              "gen.general",
			Name:             "General",
			Language:         "en",
			ManagerNodeID:    hubKS.NodeID(),
			ManagerPubKeyB64: hubKS.PubKeyBase64(),
			Access:           protocol.AreaAccess{Mode: protocol.AccessModeOpen},
			Policy:           protocol.AreaPolicy{MaxBodyBytes: 65536, AllowANSI: true},
		}},
	}
	if err := nal.Sign(hubNAL, hubKS); err != nil {
		t.Fatalf("sign hub NAL: %v", err)
	}
	if err := h.NALStore().Put("testnet", hubNAL); err != nil {
		t.Fatalf("seed hub NAL: %v", err)
	}

	// Create leaf keystore and register with hub (including area subscription).
	leafKS, _, err = keystore.Load(filepath.Join(dir, "leaf.key"))
	if err != nil {
		t.Fatalf("load leaf keystore: %v", err)
	}

	registerBody, _ := json.Marshal(protocol.SubscribeRequest{
		Network:   "testnet",
		NodeID:    leafKS.NodeID(),
		PubKeyB64: leafKS.PubKeyBase64(),
		BBSName:   "Integration Test BBS",
		BBSHost:   "test.example.net",
		AreaTags:  []string{"gen.general"},
	})
	resp, err := ts.Client().Do(signedSubscribeRequest(t, leafKS, ts.URL, registerBody))
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("subscribe status: %d", resp.StatusCode)
	}

	// Create dedup index and JAM writer.
	dedupIx, err = dedup.Open(filepath.Join(dir, "dedup.sqlite"))
	if err != nil {
		t.Fatalf("open dedup: %v", err)
	}
	t.Cleanup(func() { dedupIx.Close() })

	writer = &testJAMWriter{}

	leafCfg := leaf.Config{
		HubURL:       ts.URL,
		Network:      "testnet",
		PollInterval: 50 * time.Millisecond,
		Keystore:     leafKS,
		DedupIndex:   dedupIx,
		JAMWriter:    writer,
		HubPubKeyB64: hubKS.PubKeyBase64(), // pinned, as after a first start
	}

	l = leaf.New(leafCfg)
	return
}

func TestIntegration_PostAndPoll(t *testing.T) {
	_, _, l, leafKS, _, _, writer := setupIntegration(t)

	// Leaf sends a message to the hub.
	msg := protocol.Message{
		V3Net:       "1.0",
		Network:     "testnet",
		AreaTag:     "gen.general",
		MsgUUID:     "550e8400-e29b-41d4-a716-446655440000",
		ThreadUUID:  "550e8400-e29b-41d4-a716-446655440000",
		OriginNode:  leafKS.NodeID(),
		OriginBoard: "General",
		From:        "Tester",
		To:          "All",
		Subject:     "Integration test message",
		DateUTC:     "2026-03-16T04:20:00Z",
		Body:        "Hello from the integration test!",
		Kludges:     map[string]any{},
	}

	if err := l.SendMessage(msg); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}

	// Leaf polls and should receive the message back.
	ctx := context.Background()
	count, err := l.Poll(ctx)
	if err != nil {
		t.Fatalf("poll: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 message from poll, got %d", count)
	}
	if writer.count() != 1 {
		t.Fatalf("expected 1 JAM write, got %d", writer.count())
	}

	got := writer.get(0)
	if got.MsgUUID != msg.MsgUUID {
		t.Errorf("wrong UUID: got %s, want %s", got.MsgUUID, msg.MsgUUID)
	}
	if got.Subject != msg.Subject {
		t.Errorf("wrong subject: got %q, want %q", got.Subject, msg.Subject)
	}
	// The author's signature survives the hub and verifies on the leaf.
	if got.OriginPubKeyB64 != leafKS.PubKeyBase64() {
		t.Errorf("origin_pubkey_b64 = %q, want the author's key", got.OriginPubKeyB64)
	}
	if err := got.VerifySignature(); err != nil {
		t.Errorf("polled message does not verify: %v", err)
	}
}

func TestIntegration_DedupPreventsDoubleWrite(t *testing.T) {
	_, _, l, leafKS, _, _, writer := setupIntegration(t)

	msg := protocol.Message{
		V3Net:       "1.0",
		Network:     "testnet",
		AreaTag:     "gen.general",
		MsgUUID:     "660e8400-e29b-41d4-a716-446655440001",
		ThreadUUID:  "660e8400-e29b-41d4-a716-446655440001",
		OriginNode:  leafKS.NodeID(),
		OriginBoard: "General",
		From:        "Tester",
		To:          "All",
		Subject:     "Dedup test",
		DateUTC:     "2026-03-16T04:20:00Z",
		Body:        "This should only appear once.",
		Kludges:     map[string]any{},
	}

	if err := l.SendMessage(msg); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}

	ctx := context.Background()

	// First poll: should write the message.
	count, err := l.Poll(ctx)
	if err != nil {
		t.Fatalf("first poll: %v", err)
	}
	if count != 1 {
		t.Fatalf("first poll: expected 1, got %d", count)
	}

	// Second poll: same message is already in dedup index, should skip.
	count, err = l.Poll(ctx)
	if err != nil {
		t.Fatalf("second poll: %v", err)
	}
	if count != 0 {
		t.Errorf("second poll: expected 0 new messages (dedup), got %d", count)
	}

	// JAM writer should have exactly 1 message, not 2.
	if writer.count() != 1 {
		t.Errorf("expected exactly 1 JAM write after 2 polls, got %d", writer.count())
	}
}

func TestIntegration_SSEReceivesEvents(t *testing.T) {
	_, _, l, leafKS, _, _, _ := setupIntegration(t)

	events := make(chan protocol.Event, 10)
	l.SetOnEvent(func(ev protocol.Event) {
		events <- ev
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start SSE in a goroutine.
	go l.RunSSE(ctx)

	// Give SSE time to connect.
	time.Sleep(200 * time.Millisecond)

	// Send a message which should trigger a new_message SSE event.
	msg := protocol.Message{
		V3Net:       "1.0",
		Network:     "testnet",
		AreaTag:     "gen.general",
		MsgUUID:     "770e8400-e29b-41d4-a716-446655440002",
		ThreadUUID:  "770e8400-e29b-41d4-a716-446655440002",
		OriginNode:  leafKS.NodeID(),
		OriginBoard: "General",
		From:        "Tester",
		To:          "All",
		Subject:     "SSE event test",
		DateUTC:     "2026-03-16T04:20:00Z",
		Body:        "This should trigger an SSE event.",
		Kludges:     map[string]any{},
	}

	if err := l.SendMessage(msg); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}

	select {
	case ev := <-events:
		if ev.Type != "new_message" {
			t.Errorf("expected new_message event, got %q", ev.Type)
		}
	case <-time.After(3 * time.Second):
		t.Error("timed out waiting for SSE event")
	}
}

func TestIntegration_ChatEvent(t *testing.T) {
	_, _, l, _, _, _, _ := setupIntegration(t)

	events := make(chan protocol.Event, 10)
	l.SetOnEvent(func(ev protocol.Event) {
		events <- ev
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go l.RunSSE(ctx)
	time.Sleep(200 * time.Millisecond)

	if err := l.SendChat("Hello from integration test!", "Tester"); err != nil {
		t.Fatalf("SendChat: %v", err)
	}

	deadline := time.After(3 * time.Second)
	for {
		select {
		case ev := <-events:
			if ev.Type == protocol.EventChatMessage {
				return // success
			}
			// Ignore other events (e.g. chat_join) and keep waiting.
		case <-deadline:
			t.Error("timed out waiting for chat_message event")
			return
		}
	}
}

func TestIntegration_AreaFilteredPolling(t *testing.T) {
	h, ts, l, leafKS, hubKS, _, writer := setupIntegration(t)

	// Post a message to gen.general via leaf 1.
	msg := protocol.Message{
		V3Net: "1.0", Network: "testnet", AreaTag: "gen.general",
		MsgUUID:    "880e8400-e29b-41d4-a716-446655440010",
		ThreadUUID: "880e8400-e29b-41d4-a716-446655440010",
		OriginNode: leafKS.NodeID(), OriginBoard: "General",
		From: "Tester", To: "All", Subject: "Area filtered test",
		DateUTC: "2026-03-16T04:20:00Z", Body: "Should be received.",
		Kludges: map[string]any{},
	}
	if err := l.SendMessage(msg); err != nil {
		t.Fatalf("SendMessage gen.general: %v", err)
	}

	// Update NAL to include gen.coding.
	updatedNAL := &protocol.NAL{
		V3NetNAL: "1.0", Network: "testnet",
		CoordNodeID: hubKS.NodeID(), CoordPubKeyB64: hubKS.PubKeyBase64(),
		Areas: []protocol.Area{
			{
				Tag: "gen.general", Name: "General", Language: "en",
				ManagerNodeID: hubKS.NodeID(), ManagerPubKeyB64: hubKS.PubKeyBase64(),
				Access: protocol.AreaAccess{Mode: protocol.AccessModeOpen},
				Policy: protocol.AreaPolicy{MaxBodyBytes: 65536, AllowANSI: true},
			},
			{
				Tag: "gen.coding", Name: "Coding", Language: "en",
				ManagerNodeID: hubKS.NodeID(), ManagerPubKeyB64: hubKS.PubKeyBase64(),
				Access: protocol.AreaAccess{Mode: protocol.AccessModeOpen},
				Policy: protocol.AreaPolicy{MaxBodyBytes: 65536, AllowANSI: true},
			},
		},
	}
	if err := nal.Sign(updatedNAL, hubKS); err != nil {
		t.Fatalf("sign updated NAL: %v", err)
	}
	if err := h.NALStore().Put("testnet", updatedNAL); err != nil {
		t.Fatalf("put updated NAL: %v", err)
	}

	// Register leaf 2 subscribed to gen.coding.
	leaf2KS, _, err := keystore.Load(filepath.Join(t.TempDir(), "leaf2.key"))
	if err != nil {
		t.Fatalf("load leaf2 keystore: %v", err)
	}
	registerBody2, err := json.Marshal(protocol.SubscribeRequest{
		Network: "testnet", NodeID: leaf2KS.NodeID(),
		PubKeyB64: leaf2KS.PubKeyBase64(),
		BBSName:   "Leaf 2 BBS", BBSHost: "leaf2.example.net",
		AreaTags: []string{"gen.coding"},
	})
	if err != nil {
		t.Fatalf("marshal leaf2 subscribe: %v", err)
	}
	resp2, err := ts.Client().Do(signedSubscribeRequest(t, leaf2KS, ts.URL, registerBody2))
	if err != nil {
		t.Fatalf("subscribe leaf2: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("subscribe leaf2 expected 200, got %d", resp2.StatusCode)
	}

	// Create leaf 2 instance and post a gen.coding message.
	leaf2Writer := &testJAMWriter{}
	leaf2Dedup, err := dedup.Open(filepath.Join(t.TempDir(), "dedup2.sqlite"))
	if err != nil {
		t.Fatalf("open leaf2 dedup: %v", err)
	}
	t.Cleanup(func() { leaf2Dedup.Close() })
	l2 := leaf.New(leaf.Config{
		HubURL:       ts.URL,
		Network:      "testnet",
		AreaTags:     []string{"gen.coding"},
		PollInterval: 50 * time.Millisecond,
		Keystore:     leaf2KS,
		DedupIndex:   leaf2Dedup,
		JAMWriter:    leaf2Writer,
		HubPubKeyB64: hubKS.PubKeyBase64(),
	})

	codingMsg := protocol.Message{
		V3Net: "1.0", Network: "testnet", AreaTag: "gen.coding",
		MsgUUID:    "990e8400-e29b-41d4-a716-446655440011",
		ThreadUUID: "990e8400-e29b-41d4-a716-446655440011",
		OriginNode: leaf2KS.NodeID(), OriginBoard: "Coding",
		From: "Leaf2 User", To: "All", Subject: "Coding msg",
		DateUTC: "2026-03-16T04:20:00Z", Body: "Should NOT be received by leaf 1.",
		Kludges: map[string]any{},
	}
	if err := l2.SendMessage(codingMsg); err != nil {
		t.Fatalf("SendMessage gen.coding: %v", err)
	}

	// Poll with leaf 1 (gen.general only).
	ctx := context.Background()
	count, err := l.Poll(ctx)
	if err != nil {
		t.Fatalf("poll: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 message from poll (gen.general only), got %d", count)
	}
	if writer.count() != 1 {
		t.Fatalf("expected 1 JAM write, got %d", writer.count())
	}
	got := writer.get(0)
	if got.AreaTag != "gen.general" {
		t.Errorf("expected area_tag gen.general, got %q", got.AreaTag)
	}
}

func TestIntegration_PresenceEvents(t *testing.T) {
	_, _, l, _, _, _, _ := setupIntegration(t)

	events := make(chan protocol.Event, 10)
	l.SetOnEvent(func(ev protocol.Event) {
		events <- ev
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go l.RunSSE(ctx)
	time.Sleep(200 * time.Millisecond)

	// Send logon.
	if err := l.SendLogon("Darkstar"); err != nil {
		t.Fatalf("SendLogon: %v", err)
	}

	select {
	case ev := <-events:
		if ev.Type != "logon" {
			t.Errorf("expected logon event, got %q", ev.Type)
		}
	case <-time.After(3 * time.Second):
		t.Error("timed out waiting for logon event")
	}

	// Send logoff.
	if err := l.SendLogoff("Darkstar"); err != nil {
		t.Fatalf("SendLogoff: %v", err)
	}

	select {
	case ev := <-events:
		if ev.Type != "logoff" {
			t.Errorf("expected logoff event, got %q", ev.Type)
		}
	case <-time.After(3 * time.Second):
		t.Error("timed out waiting for logoff event")
	}
}

func signedSubscribeRequest(t *testing.T, ks *keystore.Keystore, hubURL string, body []byte) *http.Request {
	t.Helper()
	return signedIntegrationPost(t, ks, hubURL+"/v3net/v1/subscribe", body)
}

func signedIntegrationPost(t *testing.T, ks *keystore.Keystore, url string, body []byte) *http.Request {
	t.Helper()
	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	date := time.Now().UTC().Format(http.TimeFormat)
	hash := sha256.Sum256(body)
	sig, err := ks.Sign("POST", req.URL.Path, date, hex.EncodeToString(hash[:]))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Date", date)
	req.Header.Set("X-V3Net-Node-ID", ks.NodeID())
	req.Header.Set("X-V3Net-Signature", sig)
	return req
}
