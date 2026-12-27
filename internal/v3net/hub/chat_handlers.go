package hub

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/chat"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

// Chat rate limits. Each user has one allowance for room posts and another
// for private messages, so users on the same BBS do not throttle each other.
// The node-wide cap stops one node flooding the hub by spreading messages
// over many handles; it is loose enough that a busy board never reaches it
// in normal use.
const (
	chatUserInterval = time.Second            // per user, per kind of message
	chatNodeInterval = 200 * time.Millisecond // per node, sustained...
	chatNodeBurst    = 10                     // ...after a burst of this many
)

// Message kinds with separate per-user chat allowances.
const (
	chatKindPost    = "post"
	chatKindPrivate = "private"
)

// allowChat reports whether handle on nodeID may send a chat message of the
// given kind now. The message must fit both the user's own allowance and
// the node-wide one, and is taken from both or neither: a user sending too
// fast does not use up the allowance the node's other users share, and a
// message refused by the node cap does not count against the user.
func (h *Hub) allowChat(kind, nodeID, handle string) bool {
	return allowBoth(h.chatLimiter, kind+"\x00"+nodeID+"\x00"+handle, h.chatNodeLimiter, nodeID)
}

// roomSender returns the handle a room request from nodeID is sent as, or ""
// if it is not joined to the room. A request without a handle comes from an
// older leaf and is credited to the node's first handle in the room.
func (h *Hub) roomSender(network, room, nodeID, handle string) string {
	if handle == "" {
		return h.chatRooms.HandleForNode(network, room, nodeID)
	}
	if !h.chatRooms.IsJoined(network, room, nodeID, handle) {
		return ""
	}
	return handle
}

// checkSignedChat checks a board's signed chat action (protocol.ChatSigned)
// sent with a request: it is valid for the network and of kind, it is the
// authenticated node's, and it verifies under the key the node subscribed
// with. Whether it says what the request says is for the handler to check.
// It returns 0 when it passes, else the status and message to refuse with.
// A request with no signed action, from a board that predates signed chat,
// is not checked here and passes as before.
func (h *Hub) checkSignedChat(sc *protocol.ChatSigned, nodeID, network, kind string) (int, string) {
	if sc == nil {
		return 0, ""
	}
	if err := sc.Validate(network); err != nil {
		return http.StatusUnprocessableEntity, "signed chat: " + err.Error()
	}
	if sc.Kind != kind {
		return http.StatusUnprocessableEntity, "signed chat is a " + sc.Kind + ", not a " + kind
	}
	if sc.NodeID != nodeID {
		return http.StatusForbidden, "signed chat is not the authenticated node's"
	}
	if err := sc.Verify(); err != nil {
		return http.StatusForbidden, "signed chat signature invalid: " + err.Error()
	}
	pub, err := base64.StdEncoding.DecodeString(sc.OriginPubKeyB64)
	if registered := h.subscribers.GetPubKey(nodeID, network); err != nil || registered == nil || !registered.Equal(ed25519.PublicKey(pub)) {
		return http.StatusForbidden, "signed chat is not signed by the node's registered key"
	}
	return 0, ""
}

// handleChatJoin: POST /v3net/v1/{network}/chat/rooms/join
func (h *Hub) handleChatJoin(w http.ResponseWriter, r *http.Request, network string) {
	h.chatPolicyMu.Lock()
	defer h.chatPolicyMu.Unlock()
	nodeID := r.Header.Get(headerNodeID)
	bbsName := h.subscriberBBSName(nodeID, network)

	var req protocol.ChatJoinRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	room, err := chat.NormalizeRoom(req.Room)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	if utf8.RuneCountInString(req.Handle) > 40 || strings.Contains(req.Handle, "@") || strings.IndexFunc(req.Handle, unicode.IsControl) >= 0 {
		jsonError(w, "handle limit is 40 characters, without @ or control characters", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Handle) == "" {
		jsonError(w, "handle required", http.StatusBadRequest)
		return
	}
	if code, msg := h.checkSignedChat(req.Signed, nodeID, network, protocol.ChatSignedJoin); code != 0 {
		jsonError(w, msg, code)
		return
	}
	if req.Signed != nil && (req.Signed.Room != room || req.Signed.Handle != req.Handle) {
		jsonError(w, "signed join does not match the request", http.StatusUnprocessableEntity)
		return
	}

	if h.denyChat(w, network, nodeID, req.Handle, room, true, false) {
		return
	}
	members, added, refusal := h.chatRooms.Join(network, room, nodeID, req.Handle)
	if refusal != "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		if refusal == joinCooldown {
			_ = json.NewEncoder(w).Encode(map[string]any{"error": refusal, "retry_after": 2})
		} else {
			_ = json.NewEncoder(w).Encode(map[string]string{"error": refusal, "code": "chat_capacity"})
		}
		return
	}
	for i := range members {
		members[i].BBS = h.subscriberBBSName(members[i].Node, network)
	}

	// A handle already in the room is not announced again: leaves add one
	// user-list entry per join event, so a repeat would list it twice.
	if added {
		h.chatModerationSeq++
		broadcastChatEvent(h.broadcaster, network, protocol.EventChatJoin, protocol.ChatJoinPayload{
			ModerationSeq: h.chatModerationSeq,
			Room:          room, Handle: req.Handle, BBS: bbsName, Node: nodeID, Signed: req.Signed,
		})
	}

	history, _ := h.chatStore.RoomHistory(network, room, chatReplayLines)
	resp := protocol.ChatJoinResponse{
		ModerationSeq: h.chatModerationSeq,
		Rooms:         h.chatRooms.RoomList(network),
		History:       history,
		Users:         handlesOf(members),
		Members:       members,
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp) // best-effort response write
}

// handleChatLeave: POST /v3net/v1/{network}/chat/rooms/leave
func (h *Hub) handleChatLeave(w http.ResponseWriter, r *http.Request, network string) {
	h.chatPolicyMu.Lock()
	defer h.chatPolicyMu.Unlock()
	nodeID := r.Header.Get(headerNodeID)
	bbsName := h.subscriberBBSName(nodeID, network)

	var req protocol.ChatLeaveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	room, err := chat.NormalizeRoom(req.Room)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}

	if h.chatRooms.Leave(network, room, nodeID, req.Handle) {
		h.chatModerationSeq++
		broadcastChatEvent(h.broadcaster, network, protocol.EventChatLeave, protocol.ChatLeavePayload{
			ModerationSeq: h.chatModerationSeq,
			Room:          room, Handle: req.Handle, BBS: bbsName, Node: nodeID,
		})
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleChatPost: POST /v3net/v1/{network}/chat/rooms/post
func (h *Hub) handleChatPost(w http.ResponseWriter, r *http.Request, network string) {
	h.chatPolicyMu.RLock()
	defer h.chatPolicyMu.RUnlock()
	nodeID := r.Header.Get(headerNodeID)
	bbsName := h.subscriberBBSName(nodeID, network)

	var req protocol.ChatPostRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	room, err := chat.NormalizeRoom(req.Room)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}

	if utf8.RuneCountInString(req.Text) > 500 || strings.IndexFunc(req.Text, unicode.IsControl) >= 0 {
		jsonError(w, "room line limit is 500 characters without control characters", http.StatusRequestEntityTooLarge)
		return
	}
	handle := h.roomSender(network, room, nodeID, req.Handle)
	sender := req.Handle
	if sender == "" {
		sender = handle
	}
	if h.denyChat(w, network, nodeID, sender, room, false, req.Staff) {
		return
	}
	if handle == "" {
		jsonError(w, "not joined to room", http.StatusForbidden)
		return
	}
	if code, msg := h.checkSignedChat(req.Signed, nodeID, network, protocol.ChatSignedLine); code != 0 {
		jsonError(w, msg, code)
		return
	}
	if req.Signed != nil && (req.Signed.Room != room || req.Signed.Handle != handle || req.Signed.Text != req.Text) {
		jsonError(w, "signed line does not match the request", http.StatusUnprocessableEntity)
		return
	}

	// Take the rate-limit token only once the request is known to be valid,
	// so a rejected request does not throttle the user's next real message.
	if !h.allowChat(chatKindPost, nodeID, handle) {
		jsonError(w, "rate limit exceeded", http.StatusTooManyRequests)
		return
	}

	if err := h.chatStore.SaveMessage(network, room, handle, nodeID, bbsName, req.Text, req.Signed); err != nil {
		jsonError(w, "storage error", http.StatusInternalServerError)
		return
	}
	broadcastChatEvent(h.broadcaster, network, protocol.EventChatMessage, protocol.ChatMsgPayload{
		Room: room, FromHandle: handle, FromNode: nodeID, FromBBS: bbsName,
		Text: req.Text, Timestamp: time.Now().UTC().Format(time.RFC3339), Origin: req.Origin,
		Signed: req.Signed,
	})
	w.WriteHeader(http.StatusNoContent)
}

// handleChatPrivate: POST /v3net/v1/{network}/chat/rooms/private
func (h *Hub) handleChatPrivate(w http.ResponseWriter, r *http.Request, network string) {
	h.chatPolicyMu.RLock()
	defer h.chatPolicyMu.RUnlock()
	nodeID := r.Header.Get(headerNodeID)
	bbsName := h.subscriberBBSName(nodeID, network)

	var req protocol.ChatPrivateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if utf8.RuneCountInString(req.Text) > 500 {
		jsonError(w, "private message limit is 500 characters", http.StatusRequestEntityTooLarge)
		return
	}
	if req.ToHandle == "" {
		jsonError(w, "to_handle required", http.StatusBadRequest)
		return
	}
	if code, msg := h.checkSignedChat(req.Signed, nodeID, network, protocol.ChatSignedPrivate); code != 0 {
		jsonError(w, msg, code)
		return
	}
	// The signed message names the recipient as the board asked for it:
	// with no node, the hub resolves one below.
	if req.Signed != nil && (req.Signed.ToHandle != req.ToHandle || req.Signed.ToNode != req.ToNode ||
		req.Signed.Text != req.Text || (req.Handle != "" && req.Signed.Handle != req.Handle)) {
		jsonError(w, "signed message does not match the request", http.StatusUnprocessableEntity)
		return
	}
	// The node vouches for its own users, so the handle need not be joined
	// to a room: users can send private messages from outside any room.
	fromHandle := req.Handle
	if req.Signed != nil {
		fromHandle = req.Signed.Handle
	}
	// A legacy display-name fallback cannot establish who is sending.
	if h.denyChat(w, network, nodeID, fromHandle, "", false, false) {
		return
	}
	if fromHandle == "" {
		fromHandle = h.chatRooms.AnyHandleForNode(network, nodeID)
	}
	if fromHandle == "" {
		fromHandle = bbsName
	}

	if req.ToNode == "" {
		var targets []string
		for _, node := range h.chatRooms.nodesForHandle(network, req.ToHandle) {
			if sub := h.subscribers.Get(node, network); sub != nil && sub.Status == "active" {
				targets = append(targets, node)
			}
		}
		switch len(targets) {
		case 0:
			jsonError(w, fmt.Sprintf("recipient %q is not joined to chat on this network; use handle@node for an explicit destination", req.ToHandle), http.StatusNotFound)
			return
		case 1:
			req.ToNode = targets[0]
		default:
			for i, node := range targets {
				targets[i] = req.ToHandle + "@" + node + " (" + h.subscriberBBSName(node, network) + ")"
			}
			jsonError(w, fmt.Sprintf("recipient %q is ambiguous; use handle@node: %s", req.ToHandle, strings.Join(targets, ", ")), http.StatusConflict)
			return
		}
	}

	if sub := h.subscribers.Get(req.ToNode, network); sub == nil || sub.Status != "active" {
		jsonError(w, "target node not found or inactive", http.StatusNotFound)
		return
	}

	// As for room posts, only a valid request takes the rate-limit token.
	if !h.allowChat(chatKindPrivate, nodeID, fromHandle) {
		jsonError(w, "rate limit exceeded", http.StatusTooManyRequests)
		return
	}

	if err := h.chatStore.SavePrivate(network, fromHandle, nodeID, req.ToHandle, req.ToNode, req.Text); err != nil {
		jsonError(w, "storage error", http.StatusInternalServerError)
		return
	}
	ev, err := protocol.NewEvent(protocol.EventChatPrivate, protocol.ChatMsgPayload{
		FromHandle: fromHandle, FromNode: nodeID, FromBBS: bbsName,
		ToHandle: req.ToHandle, ToNode: req.ToNode,
		Text: req.Text, Timestamp: time.Now().UTC().Format(time.RFC3339),
		Signed: req.Signed,
	})
	if err != nil {
		jsonError(w, "event encoding error", http.StatusInternalServerError)
		return
	}
	// Only the destination BBS receives the payload. Its leaf dispatches to
	// matching local sessions; there is no separate sender-node echo.
	h.broadcaster.publishToNode(network, req.ToNode, ev)
	w.WriteHeader(http.StatusNoContent)
}

// handleChatTopic: POST /v3net/v1/{network}/chat/rooms/topic
func (h *Hub) handleChatTopic(w http.ResponseWriter, r *http.Request, network string) {
	h.chatPolicyMu.RLock()
	defer h.chatPolicyMu.RUnlock()
	nodeID := r.Header.Get(headerNodeID)

	var req protocol.ChatTopicRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	room, err := chat.NormalizeRoom(req.Room)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	handle := h.roomSender(network, room, nodeID, req.Handle)
	sender := req.Handle
	if sender == "" {
		sender = handle
	}
	if h.denyChat(w, network, nodeID, sender, room, false, req.Staff) {
		return
	}
	if handle == "" {
		jsonError(w, "not joined to room", http.StatusForbidden)
		return
	}

	if utf8.RuneCountInString(req.Topic) > 120 {
		jsonError(w, "topic limit is 120 characters", http.StatusRequestEntityTooLarge)
		return
	}
	if !h.chatRooms.SetTopic(network, room, nodeID, handle, req.Topic) {
		jsonError(w, "not joined to room", http.StatusForbidden)
		return
	}
	broadcastChatEvent(h.broadcaster, network, protocol.EventChatTopic, protocol.ChatTopicPayload{
		Room: room, Topic: req.Topic, SetBy: handle,
	})
	w.WriteHeader(http.StatusNoContent)
}

// handleChatRooms: GET /v3net/v1/{network}/chat/rooms
func (h *Hub) handleChatRooms(w http.ResponseWriter, r *http.Request, network string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(h.chatRooms.RoomList(network)) // best-effort response write
}

// handleChatHistory: GET /v3net/v1/{network}/chat/rooms/{room}/history
func (h *Hub) handleChatHistory(w http.ResponseWriter, r *http.Request, network string) {
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 2 {
		jsonError(w, "bad path", http.StatusBadRequest)
		return
	}
	room := parts[len(parts)-2]
	room, err := chat.NormalizeRoom(room)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	limit := chatReplayLines
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			if n > chatMaxLines {
				n = chatMaxLines
			}
			limit = n
		}
	}
	msgs, err := h.chatStore.RoomHistory(network, room, limit)
	if err != nil {
		jsonError(w, "query error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(msgs) // best-effort response write
}

// subscriberBBSName looks up the BBS name for a node, falling back to nodeID.
func (h *Hub) subscriberBBSName(nodeID, network string) string {
	if sub := h.subscribers.Get(nodeID, network); sub != nil && sub.BBSName != "" {
		return sub.BBSName
	}
	return nodeID
}

// jsonError writes a JSON error response.
func jsonError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg}) // best-effort response write
}
