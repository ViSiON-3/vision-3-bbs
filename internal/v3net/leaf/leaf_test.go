package leaf

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/dedup"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/keystore"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

// mockJAMWriter records messages written to it.
type mockJAMWriter struct {
	mu       sync.Mutex
	messages []protocol.Message
	nextNum  int64
}

func (m *mockJAMWriter) WriteMessage(msg protocol.Message) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextNum++
	m.messages = append(m.messages, msg)
	return m.nextNum, nil
}

func (m *mockJAMWriter) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.messages)
}

// mockHub simulates a V3Net hub for testing. It serves its key on /info and
// signs its replies as a hub does, unless unsigned is set, which stands for
// a hub from before hub signing.
type mockHub struct {
	ks       *keystore.Keystore
	messages []protocol.Message
	unsigned bool
}

// mockHubKeys maps a test hub's URL to its key, so setupLeaf can pin it as
// a v3net.json that has talked to the hub before would. An entry goes when
// its server closes, before the port can be reused by another.
var mockHubKeys sync.Map

// registerHubKey records key for the hub at ts until ts closes.
func registerHubKey(t *testing.T, ts *httptest.Server, key string) {
	t.Helper()
	mockHubKeys.Store(ts.URL, key)
	t.Cleanup(func() { mockHubKeys.Delete(ts.URL) })
}

func newMockHub(t *testing.T, messages []protocol.Message) (*httptest.Server, *keystore.Keystore) {
	t.Helper()
	return newMockHubSigning(t, messages, true)
}

// newUnsignedMockHub is a mock hub that signs nothing: a hub older than
// v0.9.6.
func newUnsignedMockHub(t *testing.T, messages []protocol.Message) (*httptest.Server, *keystore.Keystore) {
	t.Helper()
	return newMockHubSigning(t, messages, false)
}

func newMockHubSigning(t *testing.T, messages []protocol.Message, signs bool) (*httptest.Server, *keystore.Keystore) {
	t.Helper()
	hubKS, _, err := keystore.Load(filepath.Join(t.TempDir(), "hub.key"))
	if err != nil {
		t.Fatalf("load hub keystore: %v", err)
	}

	mh := &mockHub{ks: hubKS, messages: messages, unsigned: !signs}
	ts := httptest.NewServer(http.HandlerFunc(mh.handler))
	t.Cleanup(ts.Close)
	registerHubKey(t, ts, hubKS.PubKeyBase64())
	return ts, hubKS
}

func (mh *mockHub) handler(w http.ResponseWriter, r *http.Request) {
	// Skip auth validation in mock — just serve messages.
	if r.Method == http.MethodGet && contains(r.URL.Path, "/info") {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(protocol.NetworkInfo{Name: "testnet", HubNodeID: mh.ks.NodeID(), HubPubKeyB64: mh.ks.PubKeyBase64()})
		return
	}
	req := reqBinding{sig: r.Header.Get("X-V3Net-Signature"), nonce: r.Header.Get(protocol.HeaderNonce)}
	reply := func(status int, body []byte) {
		if !mh.unsigned {
			sig, _ := protocol.SignResponse(mh.ks, req.sig, req.nonce, status, body)
			w.Header().Set(protocol.HeaderHubSignature, sig)
		}
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}
	switch {
	case r.Method == http.MethodGet && contains(r.URL.Path, "/messages"):
		data, _ := json.Marshal(mh.messages)
		w.Header().Set("Content-Type", "application/json")
		reply(http.StatusOK, data)

	case r.Method == http.MethodPost && contains(r.URL.Path, "/messages"):
		w.Header().Set("Content-Type", "application/json")
		reply(http.StatusOK, []byte(`{"ok":true,"msg_uuid":"test"}`))

	case r.Method == http.MethodGet && contains(r.URL.Path, "/events"):
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "no flusher", 500)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		reply(http.StatusOK, nil)
		flusher.Flush()
		// Keep connection open until client disconnects.
		<-r.Context().Done()

	default:
		http.NotFound(w, r)
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsStr(s, substr))
}

func containsStr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func setupLeaf(t *testing.T, hubURL string, writer JAMWriter) (*Leaf, *dedup.Index) {
	t.Helper()
	dir := t.TempDir()

	ks, _, err := keystore.Load(filepath.Join(dir, "leaf.key"))
	if err != nil {
		t.Fatalf("load keystore: %v", err)
	}

	ix, err := dedup.Open(filepath.Join(dir, "dedup.sqlite"))
	if err != nil {
		t.Fatalf("open dedup: %v", err)
	}
	t.Cleanup(func() { ix.Close() })

	cfg := Config{
		HubURL:       hubURL,
		Network:      "testnet",
		PollInterval: 100 * time.Millisecond,
		Keystore:     ks,
		DedupIndex:   ix,
		JAMWriter:    writer,
	}
	// A mock hub's key is pinned up front, as a board that has talked to
	// the hub before holds it in v3net.json.
	if key, ok := mockHubKeys.Load(hubURL); ok {
		cfg.HubPubKeyB64 = key.(string)
	}

	return New(cfg), ix
}

// testSigner signs test messages as testAuthor, a fixed node standing in
// for another board on the network. It implements protocol.MessageSigner.
type testSigner struct{ key ed25519.PrivateKey }

func (s testSigner) pub() ed25519.PublicKey { return s.key.Public().(ed25519.PublicKey) }

// NodeID implements protocol.MessageSigner.
func (s testSigner) NodeID() string { return keystore.NodeIDFromPubKey(s.pub()) }

// PubKeyBase64 implements protocol.MessageSigner.
func (s testSigner) PubKeyBase64() string { return base64.StdEncoding.EncodeToString(s.pub()) }

// SignRaw implements protocol.MessageSigner.
func (s testSigner) SignRaw(payload []byte) ([]byte, error) { return ed25519.Sign(s.key, payload), nil }

// testAuthor is the author of testMessage, and testOrigin its node ID.
var (
	testAuthor = testSigner{ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))}
	testOrigin = testAuthor.NodeID()
)

// testMessage returns a message authored and signed by testAuthor. A test
// that changes a signed field afterwards re-signs it with resign.
func testMessage(uuid string) protocol.Message {
	return resign(protocol.Message{
		V3Net:       "1.0",
		Network:     "testnet",
		AreaTag:     "gen.general",
		MsgUUID:     uuid,
		ThreadUUID:  uuid,
		OriginNode:  testOrigin,
		OriginBoard: "General",
		From:        "Tester",
		To:          "All",
		Subject:     "Test",
		DateUTC:     "2026-03-16T04:20:00Z",
		Body:        "Hello!",
		Kludges:     map[string]any{},
	})
}

// unsignedMessage returns testMessage(uuid) without its signature, as a
// node older than v0.9.6 posted it.
func unsignedMessage(uuid string) protocol.Message {
	msg := testMessage(uuid)
	msg.OriginPubKeyB64, msg.SignatureB64 = "", ""
	return msg
}

// resign signs msg again as testAuthor, as it now stands, and returns it.
// It panics if msg cannot be signed (a body over the limit, say).
func resign(msg protocol.Message) protocol.Message {
	msg.OriginNode = testOrigin
	if err := msg.Sign(testAuthor); err != nil {
		panic(err)
	}
	return msg
}

// ownMessage returns testMessage(uuid) authored by l's node, which is what
// SendMessage requires before it signs.
func ownMessage(l *Leaf, uuid string) protocol.Message {
	msg := testMessage(uuid)
	msg.OriginNode = l.cfg.Keystore.NodeID()
	return msg
}

func TestPoll_ReceivesMessages(t *testing.T) {
	msgs := []protocol.Message{
		testMessage("550e8400-e29b-41d4-a716-446655440000"),
		testMessage("550e8400-e29b-41d4-a716-446655440001"),
	}
	ts, _ := newMockHub(t, msgs)
	writer := &mockJAMWriter{}
	l, _ := setupLeaf(t, ts.URL, writer)

	ctx := context.Background()
	count, err := l.poll(ctx)
	if err != nil {
		t.Fatalf("poll error: %v", err)
	}
	if count != 2 {
		t.Errorf("expected 2 messages, got %d", count)
	}
	if writer.count() != 2 {
		t.Errorf("expected 2 JAM writes, got %d", writer.count())
	}
}

func TestPoll_SkipsDuplicates(t *testing.T) {
	uuid := "550e8400-e29b-41d4-a716-446655440000"
	msgs := []protocol.Message{testMessage(uuid)}
	ts, _ := newMockHub(t, msgs)
	writer := &mockJAMWriter{}
	l, ix := setupLeaf(t, ts.URL, writer)

	// Pre-mark as seen.
	if err := ix.MarkSeen("testnet", msgs[0].OriginNode, uuid, nil); err != nil {
		t.Fatalf("mark seen: %v", err)
	}

	ctx := context.Background()
	count, err := l.poll(ctx)
	if err != nil {
		t.Fatalf("poll error: %v", err)
	}
	if count != 0 {
		t.Errorf("expected 0 new messages (duplicate), got %d", count)
	}
	if writer.count() != 0 {
		t.Errorf("expected 0 JAM writes for duplicate, got %d", writer.count())
	}
}

func TestSendMessage_Signs(t *testing.T) {
	var receivedNodeID string
	var receivedSig string

	ts := signedHub(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedNodeID = r.Header.Get("X-V3Net-Node-ID")
		receivedSig = r.Header.Get("X-V3Net-Signature")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true,"msg_uuid":"test"}`)
	}))
	defer ts.Close()

	writer := &mockJAMWriter{}
	l, _ := setupLeaf(t, ts.URL, writer)

	msg := ownMessage(l, "550e8400-e29b-41d4-a716-446655440000")
	if err := l.SendMessage(msg); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}

	if receivedNodeID == "" {
		t.Error("expected X-V3Net-Node-ID header")
	}
	if receivedSig == "" {
		t.Error("expected X-V3Net-Signature header")
	}
}

func TestSSE_ReconnectsOnDisconnect(t *testing.T) {
	// Shorten backoff for testing.
	origBase := sseBackoffBase
	origMax := sseBackoffMax
	sseBackoffBase = 50 * time.Millisecond
	sseBackoffMax = 200 * time.Millisecond
	t.Cleanup(func() {
		sseBackoffBase = origBase
		sseBackoffMax = origMax
	})

	connectCount := 0
	var mu sync.Mutex

	ts := signedHub(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if containsStr(r.URL.Path, "/events") {
			mu.Lock()
			connectCount++
			count := connectCount
			mu.Unlock()

			flusher, ok := w.(http.Flusher)
			if !ok {
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(200)
			flusher.Flush()

			if count == 1 {
				// First connection: close immediately to trigger reconnect.
				return
			}
			// Second connection: keep alive until client disconnects.
			<-r.Context().Done()
			return
		}
		http.NotFound(w, r)
	}))

	writer := &mockJAMWriter{}
	l, _ := setupLeaf(t, ts.URL, writer)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		l.runSSE(ctx)
	}()
	// The loop reads the backoff settings until it exits, so it must be
	// gone before Cleanup restores them.
	stop := func() {
		cancel()
		ts.Close()
		<-done
	}

	// Wait for at least 2 connections (initial + reconnect).
	deadline := time.After(2500 * time.Millisecond)
	for {
		mu.Lock()
		c := connectCount
		mu.Unlock()
		if c >= 2 {
			stop()
			return
		}
		select {
		case <-deadline:
			stop()
			t.Fatalf("expected at least 2 SSE connections, got %d", c)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func TestGetRejectsOversizedResponse(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		big := make([]byte, 64*1024)
		// Stream well past the response cap.
		for written := 0; written <= maxRespBytes; written += len(big) {
			if _, err := w.Write(big); err != nil {
				return
			}
		}
	}))
	defer ts.Close()

	l, _ := setupLeaf(t, ts.URL, &mockJAMWriter{})
	if _, err := l.get("/v3net/v1/testnet/chat/rooms"); err == nil || !strings.Contains(err.Error(), "response body exceeds") {
		t.Fatalf("expected response size error, got %v", err)
	}
}
