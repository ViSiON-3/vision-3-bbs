package leaf

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

// SupportedFeatures returns the optional V3Net features (protocol.Feature*
// names) this leaf implements, which its software report names as its
// capabilities. A feature is listed because the code supports it, whether
// or not the sysop has it turned on. A new feature is added here when the
// leaf learns it, and to protocol.FeatureRequirements. The caller owns the
// returned slice.
func SupportedFeatures() []string {
	return []string{
		protocol.FeatureCentralDirectory,
		protocol.FeatureCentralPresence,
		protocol.FeatureCentralLastCallers,
		protocol.FeatureCentralChat,
		protocol.FeatureCentralAlerts,
		protocol.FeatureCentralRoster,
	}
}

// hubFeatureAdvice says, for a log line, what it takes for the hub to serve
// a feature it does not: the limit is the hub's, so upgrading this board
// would not help. It names the ViSiON/3 release with the feature when one
// is known (protocol.FeatureMinVersion).
func hubFeatureAdvice(feature string) string {
	if v := protocol.FeatureMinVersion(feature); v != "" {
		return "the hub running ViSiON/3 v" + v + " or later, or other software that serves it; ask the hub operator"
	}
	return "a hub whose software serves it; ask the hub operator"
}

// softwareReport returns the software report the subscribe request carries:
// Config.Software with SupportedFeatures as its capabilities, or nil when
// there is no Config.Software.
func (l *Leaf) softwareReport() *protocol.SoftwareReport {
	if l.cfg.Software == nil {
		return nil
	}
	r := *l.cfg.Software
	r.Capabilities = SupportedFeatures()
	return &r
}

// subscribe registers this leaf with the hub, or updates its registration,
// and sends the hub its software report (see protocol.SoftwareReport); the
// leaf subscribes each time it starts, so an upgrade reaches the hub's
// record on the first start after it. This is the bootstrap step that must
// succeed before any authenticated requests will work.
func (l *Leaf) subscribe(ctx context.Context) error {
	req := protocol.SubscribeRequest{
		Network:   l.cfg.Network,
		NodeID:    l.cfg.Keystore.NodeID(),
		PubKeyB64: l.cfg.Keystore.PubKeyBase64(),
		// Hubs refuse a name with pipes or control characters, which a board
		// name with colour codes has, so it goes cleaned.
		BBSName:  protocol.CleanBBSName(l.cfg.BBSName),
		BBSHost:  l.cfg.BBSHost,
		AreaTags: l.cfg.AreaTags,
		Software: l.softwareReport(),
	}
	data, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("leaf: marshal subscribe: %w", err)
	}

	// Signed so the hub accepts it as coming from this node, which lets a
	// re-subscribe update the hub's record of our name and host.
	resp, err := l.signedPostWithResponse(ctx, "/v3net/v1/subscribe", data)
	if err != nil {
		return fmt.Errorf("leaf: subscribe POST: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // read side

	body, err := readBody(resp.Body, maxRespBytes)
	if err != nil {
		return fmt.Errorf("leaf: read subscribe response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("leaf: subscribe returned %d: %s", resp.StatusCode, string(body))
	}

	var sr protocol.SubscribeWithAreasResponse
	if err := json.Unmarshal(body, &sr); err != nil {
		return fmt.Errorf("leaf: parse subscribe response: %w", err)
	}

	if sr.Status != "active" {
		return fmt.Errorf("leaf: subscription status %q (not active, hub may require manual approval)", sr.Status)
	}

	// Discovery is public. Only the verified subscription reply can
	// supply the policy that callers rely on when giving consent.
	l.central.mu.Lock()
	l.central.chatHistory = protocol.ChatHistoryPolicy{}
	if sr.ChatHistory != nil {
		l.central.chatHistory = *sr.ChatHistory
	}
	l.central.mu.Unlock()
	return nil
}

// SendMessage signs and POSTs a message to the hub.
func (l *Leaf) SendMessage(msg protocol.Message) error {
	return l.SendMessageCtx(context.Background(), msg)
}

// SendMessageCtx signs and POSTs a message to the hub with context. Invalid
// UTF-8 is replaced as it would be on the wire and an oversize body is
// truncated, then the message is signed with the node key
// (protocol.Message.Sign), so the signature covers exactly what the hub
// stores and relays. The message's OriginNode must be this node's ID.
func (l *Leaf) SendMessageCtx(ctx context.Context, msg protocol.Message) error {
	data, err := l.signMessage(msg)
	if err != nil {
		return err
	}
	return l.postMessage(ctx, data)
}

// signMessage prepares msg for the wire as SendMessageCtx describes and
// returns it signed and encoded. It fails, and nothing is sent, for a
// message whose OriginNode is not this node.
func (l *Leaf) signMessage(msg protocol.Message) ([]byte, error) {
	msg.NormalizeUTF8()
	if msg.NeedsTruncation() {
		msg.Kludges = maps.Clone(msg.Kludges) // Truncate writes to it; leave the caller's alone
		msg.Truncate()
	}
	if err := msg.Sign(l.cfg.Keystore); err != nil {
		return nil, fmt.Errorf("leaf: sign message: %w", err)
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("leaf: marshal message: %w", err)
	}
	return data, nil
}

// postMessage POSTs a message signMessage encoded to the hub.
func (l *Leaf) postMessage(ctx context.Context, data []byte) error {
	path := fmt.Sprintf("/v3net/v1/%s/messages", l.cfg.Network)
	return l.signedPostCtx(ctx, path, data)
}

// SendPost signs one of this BBS's posts, records it in the dedup index,
// then sends it as SendMessageCtx does, so this leaf's poll never imports it
// back. It signs first so a message signing refuses, such as one whose
// OriginNode is another node's, is not recorded: that record would make the
// poll skip the other node's genuine message with that UUID.
//
// The record comes first because the hub can store the post and serve it
// to a poll before the send returns, or store it and still fail the send on
// our side (a timeout, a dropped connection, an error after the write). A
// record made only after a successful send misses both, and the poll
// imports a second copy (#938, #947). If the record can't be made, the post
// is not sent: the caller keeps it and tries again.
//
// The record awaits the poll (dedup.MarkSent): it is not the poll cursor
// until the poll reaches the post in the hub's order, so posts from other
// nodes that the hub stored before it are still fetched. A post the hub
// never gets leaves a row that is seen but never the cursor; a retry sends
// the same UUID and finds it recorded.
func (l *Leaf) SendPost(ctx context.Context, msg protocol.Message) error {
	data, err := l.signMessage(msg)
	if err != nil {
		return err
	}
	if err := l.cfg.DedupIndex.MarkSent(l.cfg.Network, msg.OriginNode, msg.MsgUUID); err != nil {
		return fmt.Errorf("leaf: record post before sending: %w", err)
	}
	return l.postMessage(ctx, data)
}

// SendChat sends an inter-BBS chat message to the hub.
func (l *Leaf) SendChat(text, handle string) error {
	return l.SendChatCtx(context.Background(), text, handle)
}

// SendChatCtx sends an inter-BBS chat message to the hub with context.
// It joins the lobby room first, then posts the message.
func (l *Leaf) SendChatCtx(ctx context.Context, text, handle string) error {
	joinData, err := json.Marshal(protocol.ChatJoinRequest{Room: "lobby", Handle: handle})
	if err != nil {
		return fmt.Errorf("leaf: marshal chat join: %w", err)
	}
	joinPath := fmt.Sprintf("/v3net/v1/%s/chat/rooms/join", l.cfg.Network)
	joinResp, err := l.signedPostWithResponse(ctx, joinPath, joinData)
	if err != nil {
		return fmt.Errorf("leaf: chat join: %w", err)
	}
	drainBody(joinResp.Body)  // drain for connection reuse
	_ = joinResp.Body.Close() // read side
	if joinResp.StatusCode/100 != 2 {
		return fmt.Errorf("leaf: chat join returned %d", joinResp.StatusCode)
	}

	postData, err := json.Marshal(protocol.ChatPostRequest{Room: "lobby", Text: text, Handle: handle})
	if err != nil {
		return fmt.Errorf("leaf: marshal chat post: %w", err)
	}
	postPath := fmt.Sprintf("/v3net/v1/%s/chat/rooms/post", l.cfg.Network)
	postResp, err := l.signedPostWithResponse(ctx, postPath, postData)
	if err != nil {
		return fmt.Errorf("leaf: chat post: %w", err)
	}
	drainBody(postResp.Body)  // drain for connection reuse
	_ = postResp.Body.Close() // read side
	if postResp.StatusCode/100 != 2 {
		return fmt.Errorf("leaf: chat post returned %d", postResp.StatusCode)
	}
	return nil
}

// SendLogon notifies the hub of a user logon.
func (l *Leaf) SendLogon(handle string) error {
	return l.sendPresenceCtx(context.Background(), protocol.EventLogon, handle)
}

// SendLogonCtx notifies the hub of a user logon with context.
func (l *Leaf) SendLogonCtx(ctx context.Context, handle string) error {
	return l.sendPresenceCtx(ctx, protocol.EventLogon, handle)
}

// SendLogoff notifies the hub of a user logoff.
func (l *Leaf) SendLogoff(handle string) error {
	return l.sendPresenceCtx(context.Background(), protocol.EventLogoff, handle)
}

// SendLogoffCtx notifies the hub of a user logoff with context.
func (l *Leaf) SendLogoffCtx(ctx context.Context, handle string) error {
	return l.sendPresenceCtx(ctx, protocol.EventLogoff, handle)
}

func (l *Leaf) sendPresenceCtx(ctx context.Context, eventType, handle string) error {
	data, err := json.Marshal(protocol.PresenceRequest{Type: eventType, Handle: handle})
	if err != nil {
		return fmt.Errorf("leaf: marshal presence: %w", err)
	}
	path := fmt.Sprintf("/v3net/v1/%s/presence", l.cfg.Network)
	return l.signedPostCtx(ctx, path, data)
}

func (l *Leaf) signedPostCtx(ctx context.Context, path string, body []byte) error {
	resp, err := l.signedDo(ctx, http.MethodPost, path, body)
	if err != nil {
		return fmt.Errorf("leaf: POST %s: %w", path, err)
	}
	_ = resp.Body.Close() // read side; already read in full

	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("leaf: POST %s returned %d", path, resp.StatusCode)
	}
	return nil
}

// signedPostWithResponse is like signedPostCtx but returns the response, its
// hub signature checked, so the caller can parse the body. The caller must
// close resp.Body.
func (l *Leaf) signedPostWithResponse(ctx context.Context, path string, body []byte) (*http.Response, error) {
	return l.signedDo(ctx, http.MethodPost, path, body)
}

// Response-body size caps. Hub responses are JSON: subscribe/join/info
// payloads are small, and a message page is at most 100 messages of ≤32KB
// body each (~4MB). Reading is capped so a misbehaving or hostile hub
// cannot exhaust leaf memory.
const (
	// maxRespBytes bounds small JSON responses (info, NAL, subscribe,
	// chat join) and diagnostic error bodies.
	maxRespBytes = 1 << 20 // 1MB
	// maxPollRespBytes bounds a message-page response.
	maxPollRespBytes = 8 << 20 // 8MB
)

// drainBody discards a response body (capped at maxRespBytes) so the
// underlying connection can be reused without letting a slow or oversized
// hub response stall the request until the client timeout.
func drainBody(body io.Reader) {
	_, _ = io.Copy(io.Discard, io.LimitReader(body, maxRespBytes))
}

// readBody reads an HTTP response body capped at limit bytes, erroring if
// the body exceeds the cap (never parse truncated data as if complete).
// Errors carry no "leaf:" prefix — call sites add their own context.
func readBody(body io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("response body exceeds %d byte limit", limit)
	}
	return data, nil
}

// get returns a signed GET response after checking the hub signature.
func (l *Leaf) get(path string) ([]byte, error) {
	resp, err := l.signedDoLimit(context.Background(), http.MethodGet, path, nil, maxRespBytes)
	if err != nil {
		return nil, fmt.Errorf("leaf: GET %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }() // read side
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: status %d", path, resp.StatusCode)
	}
	data, err := readBody(resp.Body, maxRespBytes)
	if err != nil {
		return nil, fmt.Errorf("leaf: GET %s: %w", path, err)
	}
	return data, nil
}

func (l *Leaf) signedGetCtx(ctx context.Context, path string) (*http.Response, error) {
	return l.signedDo(ctx, http.MethodGet, path, nil)
}

// signedGetSSE opens the SSE stream at path. It returns the request's
// signature and nonce, which the stream's signatures are bound to; the
// caller checks them (newEventVerifier).
func (l *Leaf) signedGetSSE(ctx context.Context, path string) (*http.Response, reqBinding, error) {
	return l.signedRequest(ctx, l.sseClient, http.MethodGet, path, nil)
}

// signedDo sends a signed request and reads the response in full (up to
// maxPollRespBytes), checking the hub's signature on it before returning it
// with the body replaced by what was read. A bad signature returns an error
// wrapping ErrHubSignature and pauses syncing.
func (l *Leaf) signedDo(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	return l.signedDoLimit(ctx, method, path, body, maxPollRespBytes)
}

func (l *Leaf) signedDoLimit(ctx context.Context, method, path string, body []byte, limit int64) (*http.Response, error) {
	resp, req, err := l.signedRequest(ctx, l.client, method, path, body)
	if err != nil {
		return nil, err
	}
	data, err := readBody(resp.Body, limit)
	_ = resp.Body.Close() // read side
	if err != nil {
		return nil, fmt.Errorf("leaf: read %s response: %w", path, err)
	}
	if err := l.verifyHubResponse(ctx, resp, path, req, data); err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(data))
	return resp, nil
}

// signedRequest signs a request with the node key over its method, path,
// Date and body hash, and sends it with c, with a fresh nonce for the hub
// to bind its reply to. The nonce is not part of the request signature,
// whose form older hubs check. It returns the response unread and what the
// reply's signatures are bound to, or ErrHubPaused without sending anything
// while syncing with the hub is paused.
func (l *Leaf) signedRequest(ctx context.Context, c *http.Client, method, path string, body []byte) (*http.Response, reqBinding, error) {
	if l.HubPaused() {
		return nil, reqBinding{}, ErrHubPaused
	}
	nonce, err := protocol.NewNonce()
	if err != nil {
		return nil, reqBinding{}, fmt.Errorf("leaf: request nonce: %w", err)
	}
	bodyHash := sha256.Sum256(body)
	bodySHA := hex.EncodeToString(bodyHash[:])
	dateStr := time.Now().UTC().Format(http.TimeFormat)

	sig, err := l.cfg.Keystore.Sign(method, path, dateStr, bodySHA)
	if err != nil {
		return nil, reqBinding{}, fmt.Errorf("leaf: sign request: %w", err)
	}

	var rdr io.Reader
	if method != http.MethodGet {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, l.cfg.HubURL+path, rdr)
	if err != nil {
		return nil, reqBinding{}, fmt.Errorf("leaf: create request: %w", err)
	}
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Date", dateStr)
	req.Header.Set("X-V3Net-Node-ID", l.cfg.Keystore.NodeID())
	req.Header.Set("X-V3Net-Signature", sig)
	req.Header.Set(protocol.HeaderNonce, nonce)

	resp, err := c.Do(req)
	if err != nil {
		return nil, reqBinding{}, err
	}
	return resp, reqBinding{sig: sig, nonce: nonce}, nil
}
