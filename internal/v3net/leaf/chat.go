package leaf

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/ViSiON-3/vision-3-bbs/internal/chat"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

var (
	_ chat.ChatService    = (*ChatSession)(nil)
	_ chat.Pinger         = (*ChatSession)(nil)
	_ chat.NodeIdentifier = (*ChatSession)(nil)
)

// chatSessionRegistry tracks active ChatSessions on this leaf. A user can
// have chat open on more than one node, so several sessions may share a
// handle (#662).
type chatSessionRegistry struct {
	// leaf is the leaf the registry belongs to, for the roster's check on
	// what reaches its sessions; nil in tests that build one bare.
	leaf         *Leaf
	mu           sync.RWMutex
	sessions     map[*ChatSession]struct{}
	nodeID       string
	rejoinEchoes map[chatMembership]bool // protected by mu; cleared for each stream
	// retired is set by Leaf.CloseChatSessions: the leaf is being stopped,
	// so no session may be registered or act after it. Protected by mu.
	retired bool
	// blocked is the sysop's chat block list (Config.ChatBlocked) as
	// chatBlockKey keys; set once when the leaf is made.
	blocked map[string]bool

	// membership serializes Join and Leave requests to the hub. The hub keeps
	// one membership per handle on a node, so a session leaving a room must
	// not tell the hub while another session with its handle is still there,
	// and that check must not race a join by the other session.
	membership       sync.Mutex
	sanctions        []protocol.ChatModeration // protected by mu
	sanctionsChecked time.Time
	sanctionsVersion uint64
}

// newChatSessionRegistry returns an empty registry for the leaf whose node ID
// is nodeID. The ID is used to match events sent from or addressed to this
// leaf.
func newChatSessionRegistry(nodeID string) *chatSessionRegistry {
	return &chatSessionRegistry{sessions: make(map[*ChatSession]struct{}), nodeID: nodeID}
}

// register adds s to the sessions that dispatch delivers events to. Sessions
// sharing a handle are each registered on their own. On a retired registry
// the session is closed instead, with the reason its operations return.
func (r *chatSessionRegistry) register(s *ChatSession) {
	r.mu.Lock()
	retired := r.retired
	if !retired {
		r.sessions[s] = struct{}{}
	}
	r.mu.Unlock()
	if retired {
		s.endWith(ErrChatEnded.Error())
	}
}

// deregister removes s, leaving any other session with its handle in place.
// Removing a session that is not registered does nothing.
func (r *chatSessionRegistry) deregister(s *ChatSession) {
	r.mu.Lock()
	delete(r.sessions, s)
	r.mu.Unlock()
}

// sharesRoom reports whether a session other than s, with s's handle, is in
// room. The caller holds r.membership.
// localHandlesIn returns the handles of this board's sessions in room, and
// also, when it is not "", the handle of a session joining it: the callers
// here the hub may truly list as members. The caller must hold neither r.mu
// nor any session's lock.
func (r *chatSessionRegistry) localHandlesIn(room, joining string) map[string]bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.localHandlesInLocked(room, joining)
}

// localHandlesInLocked is localHandlesIn for a caller holding r.mu (read)
// and no session's lock.
func (r *chatSessionRegistry) localHandlesInLocked(room, joining string) map[string]bool {
	out := map[string]bool{}
	if joining != "" {
		out[joining] = true
	}
	for s := range r.sessions {
		s.mu.Lock()
		in := s.currentRoom == room
		s.mu.Unlock()
		if in {
			out[s.handle] = true
		}
	}
	return out
}

func (r *chatSessionRegistry) sharesRoom(s *ChatSession, room string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for o := range r.sessions {
		o.mu.Lock()
		shares := o != s && !o.closed && o.handle == s.handle && o.currentRoom == room
		o.mu.Unlock()
		if shares {
			return true
		}
	}
	return false
}

// dispatch applies leaf-side filtering and delivers events to matching sessions.
func (r *chatSessionRegistry) dispatch(ev protocol.Event) {
	if ev.Type == protocol.EventChatModeration {
		r.moderated(ev)
		return
	}
	if r.skipRejoinEcho(ev) {
		return
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	switch ev.Type {
	case protocol.EventChatMessage, protocol.EventChatJoin,
		protocol.EventChatLeave, protocol.EventChatTopic:
		var msg struct {
			Room       string               `json:"room"`
			FromHandle string               `json:"from_handle"`
			FromNode   string               `json:"from_node"`
			Origin     string               `json:"origin"`
			Text       string               `json:"text"`
			Handle     string               `json:"handle"`
			Node       string               `json:"node"`
			Signed     *protocol.ChatSigned `json:"signed"`
		}
		if err := json.Unmarshal(ev.Data, &msg); err != nil {
			return // drop malformed event rather than routing it to the wrong room
		}
		// With a roster in force, lines and joins reach no session here
		// unless signed by a board on it (chat_signed.go).
		if r.leaf != nil {
			switch ev.Type {
			case protocol.EventChatMessage:
				if !r.leaf.chatAdmits(chatClaim{kind: protocol.ChatSignedLine, fromNode: msg.FromNode, handle: msg.FromHandle,
					room: msg.Room, text: msg.Text, live: true}, msg.Signed) {
					return
				}
			case protocol.EventChatJoin:
				if !r.leaf.chatAdmits(chatClaim{kind: protocol.ChatSignedJoin, fromNode: msg.Node, handle: msg.Handle,
					room: msg.Room, live: true}, msg.Signed) {
					return
				}
			}
		}
		// The sysop's block list: a line from those callers reaches no
		// session here. Their joins and leaves go on to deliver, which
		// keeps the member list right and then withholds the notice; a
		// topic change names its setter but is the room's, so it is kept.
		if ev.Type == protocol.EventChatMessage && r.isBlocked(msg.FromHandle, msg.FromNode) {
			return
		}
		for s := range r.sessions {
			// The hub sends a post back to its author too. The chat screen
			// showed the line when Post returned, so this copy would show it
			// twice (#658).
			if ev.Type == protocol.EventChatMessage && s.ownPost(msg.Origin, msg.FromNode, msg.FromHandle) {
				continue
			}
			// Membership events can race the join response. Route them under the session lock.
			if ev.Type == protocol.EventChatJoin || ev.Type == protocol.EventChatLeave || s.room() == msg.Room {
				s.deliver(ev)
			}
		}

	case protocol.EventChatPrivate:
		var msg protocol.ChatMsgPayload
		if err := json.Unmarshal(ev.Data, &msg); err != nil {
			return // drop malformed event rather than delivering partial data
		}
		if msg.ToNode != "" && msg.ToNode != r.nodeID {
			return
		}
		if r.isBlocked(msg.FromHandle, msg.FromNode) {
			return
		}
		if r.leaf != nil && !r.leaf.chatAdmits(chatClaim{kind: protocol.ChatSignedPrivate, fromNode: msg.FromNode,
			handle: msg.FromHandle, text: msg.Text, toHandle: msg.ToHandle, live: true}, msg.Signed) {
			return
		}
		for s := range r.sessions {
			if s.handle == msg.ToHandle {
				s.deliver(ev)
			}
		}
	}
}

// notifyReconnect tells each session whether its room was restored.
func (r *chatSessionRegistry) notifyReconnect(refused map[chatMembership]string) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for s := range r.sessions {
		s.mu.Lock()
		if !s.closed {
			if reason, ok := refused[chatMembership{s.currentRoom, s.handle}]; ok {
				s.noticeLocked(reason + ". Use /JOIN to choose a room.")
				s.currentRoom, s.currentTopic = "", ""
				s.currentUsers = nil
				s.recovering = false
			} else {
				ev := chat.ChatEvent{Type: chat.TypeSystem, Reconnect: true, Text: "reconnected"}
				if s.currentRoom != "" {
					ev.Topic = &chat.ChatTopic{Room: s.currentRoom, Topic: s.currentTopic}
				}
				select {
				case s.events <- ev:
				default:
				}
			}
		}
		s.mu.Unlock()
	}
}

// ChatSession is the V3Net-backed implementation of chat.ChatService for one
// user handle. Commands go to the hub as HTTP requests (signed POSTs for
// anything that changes state); incoming chat events reach the session
// through the leaf's chatSessionRegistry and are delivered on Events.
type ChatSession struct {
	leaf           *Leaf
	handle         string
	origin         string // sent with posts to recognise their echo; see ownPost
	currentRoom    string
	joinedSeq      uint64 // This handle’s accepted join.
	membersSeq     uint64 // The room snapshot may include later joins during recovery.
	currentUsers   []chat.ChatUser
	joiningRoom    string
	pendingMembers []memberChange
	currentTopic   string
	recovering     bool
	events         chan chat.ChatEvent
	mu             sync.Mutex
	closed         bool
	staff          atomic.Bool
}

// CurrentRoom reports the active room, or an empty string after a refused recovery.
func (s *ChatSession) CurrentRoom() string { return s.room() }

// room returns the session's current room. Join and Leave change it from
// user goroutines while the SSE loop dispatches events, so it is read under
// s.mu.
func (s *ChatSession) room() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.currentRoom
}

// ownPost reports whether a room message is this session's own post coming
// back from the hub. A hub that relays the post's origin identifies the
// session exactly, so another session of the same user on this BBS still
// gets the line. Otherwise the message is matched on node and handle, as the
// join echo is: users on other BBSes can share a handle.
func (s *ChatSession) ownPost(origin, fromNode, fromHandle string) bool {
	if origin != "" {
		return origin == s.origin
	}
	return fromNode != "" && fromNode == s.leaf.chatSessions.nodeID && fromHandle == s.handle
}

type memberChange struct {
	user  chat.ChatUser
	seq   uint64
	leave bool
}

// updateMember returns whether to announce the change in the current room.
// A same-room rejoin still needs live updates in case the request fails.
func (s *ChatSession) updateMember(room string, change memberChange) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	if room != "" && room == s.joiningRoom {
		s.pendingMembers = append(s.pendingMembers, change)
	}
	return room == s.currentRoom && s.applyMemberLocked(change)
}

// applyMemberLocked skips events already reflected in the hub snapshot.
func (s *ChatSession) applyMemberLocked(change memberChange) bool {
	if change.seq != 0 && change.seq <= s.membersSeq {
		return false
	}
	u := change.user
	if change.leave {
		s.currentUsers = removeMember(s.currentUsers, u.Handle, u.Node)
		return true
	}
	// The snapshot counts our own join. Other boards can share our handle.
	ownEcho := u.Handle == s.handle && u.Node != "" && u.Node == s.leaf.chatSessions.nodeID
	if !ownEcho && !slices.ContainsFunc(s.currentUsers, func(other chat.ChatUser) bool {
		return u.Node != "" && other.Node == u.Node && other.Handle == u.Handle
	}) {
		s.currentUsers = append(s.currentUsers, u)
	}
	return true
}

// deliver converts a protocol.Event into a chat.ChatEvent and sends it
// to the session's events channel (non-blocking; drops if full).
func (s *ChatSession) deliver(ev protocol.Event) {
	var ce chat.ChatEvent
	switch ev.Type {
	case protocol.EventChatMessage:
		var p protocol.ChatMsgPayload
		if err := json.Unmarshal(ev.Data, &p); err != nil {
			return // drop malformed event rather than delivering partial data
		}
		ce = chat.ChatEvent{Type: chat.TypeMessage, Message: protoMsgToDomain(p)}
	case protocol.EventChatPrivate:
		var p protocol.ChatMsgPayload
		if err := json.Unmarshal(ev.Data, &p); err != nil {
			return // drop malformed event rather than delivering partial data
		}
		ce = chat.ChatEvent{Type: chat.TypePrivate, Message: protoMsgToDomain(p)}
	case protocol.EventChatJoin:
		var p protocol.ChatJoinPayload
		if err := json.Unmarshal(ev.Data, &p); err != nil {
			return // drop malformed event rather than corrupting the user list
		}
		if !s.updateMember(p.Room, memberChange{user: chat.ChatUser{Handle: p.Handle, Node: p.Node, BBS: p.BBS}, seq: p.ModerationSeq}) {
			return
		}
		// A caller on the sysop's block list is counted, since they are in
		// the room, but not announced: the event is silent.
		ce = chat.ChatEvent{Type: chat.TypeJoin, Join: &chat.ChatJoin{Room: p.Room, Handle: p.Handle, BBS: p.BBS, Node: p.Node},
			Silent: s.leaf.chatSessions.isBlocked(p.Handle, p.Node)}
	case protocol.EventChatLeave:
		var p protocol.ChatLeavePayload
		if err := json.Unmarshal(ev.Data, &p); err != nil {
			return // drop malformed event rather than corrupting the user list
		}
		if !s.updateMember(p.Room, memberChange{user: chat.ChatUser{Handle: p.Handle, Node: p.Node}, seq: p.ModerationSeq, leave: true}) {
			return
		}
		ce = chat.ChatEvent{Type: chat.TypeLeave, Leave: &chat.ChatLeave{Room: p.Room, Handle: p.Handle, BBS: p.BBS, Node: p.Node},
			Silent: p.Moderated || s.leaf.chatSessions.isBlocked(p.Handle, p.Node)}
	case protocol.EventChatTopic:
		var p protocol.ChatTopicPayload
		if err := json.Unmarshal(ev.Data, &p); err != nil {
			return // drop malformed event rather than delivering partial data
		}
		ce = chat.ChatEvent{Type: chat.TypeTopic, Topic: &chat.ChatTopic{Room: p.Room, Topic: p.Topic, SetBy: p.SetBy}}
		s.mu.Lock()
		s.currentTopic = p.Topic
		s.mu.Unlock()
	default:
		return
	}
	s.mu.Lock()
	if !s.closed {
		select {
		case s.events <- ce:
		default:
		}
	}
	s.mu.Unlock()
}

func protoMsgToDomain(p protocol.ChatMsgPayload) *chat.ChatMessage {
	t, _ := time.Parse(time.RFC3339, p.Timestamp)
	return &chat.ChatMessage{
		Room: p.Room, Handle: p.FromHandle, Node: p.FromNode,
		BBS: p.FromBBS, Text: p.Text, Timestamp: t,
	}
}

// chatBlockKey is how the block list keys a caller: the handle folded,
// since boards are not consistent about case, and the node as it is.
func chatBlockKey(handle, node string) string {
	return strings.ToLower(strings.TrimSpace(handle)) + "@" + strings.TrimSpace(node)
}

// chatBlockSet turns a sysop's block list, entries of handle@node, into
// chatBlockKey keys. Entries that are not handle@node are skipped.
func chatBlockSet(entries []string) map[string]bool {
	if len(entries) == 0 {
		return nil
	}
	set := make(map[string]bool, len(entries))
	for _, e := range entries {
		if handle, node, ok := protocol.ParseChatTarget(e); ok {
			set[chatBlockKey(handle, node)] = true
		}
	}
	return set
}

// isBlocked reports whether the sysop's block list names handle on node.
// A caller the hub reports without a node cannot be matched.
func (r *chatSessionRegistry) isBlocked(handle, node string) bool {
	return node != "" && r.blocked[chatBlockKey(handle, node)]
}

// removeMember returns users without the first member with handle on node,
// or, when node is empty, as a leave from a hub that predates nodes in them
// is, without the first member with handle. The user list has one entry per
// membership, so when one of several users sharing a handle leaves, the
// others stay listed.
func removeMember(users []chat.ChatUser, handle, node string) []chat.ChatUser {
	i := slices.IndexFunc(users, func(u chat.ChatUser) bool {
		return u.Handle == handle && (node == "" || u.Node == node)
	})
	if i >= 0 {
		return slices.Delete(users, i, i+1)
	}
	return users
}

// membersOf returns the members a join response lists. A hub that predates
// Members sends only handles; those members have no node or BBS, and show
// as this board's until the hub is updated.
func membersOf(resp protocol.ChatJoinResponse) []chat.ChatUser {
	if len(resp.Members) > 0 {
		out := make([]chat.ChatUser, len(resp.Members))
		for i, m := range resp.Members {
			out[i] = chat.ChatUser{Handle: m.Handle, Node: m.Node, BBS: m.BBS}
		}
		return out
	}
	out := make([]chat.ChatUser, len(resp.Users))
	for i, h := range resp.Users {
		out[i] = chat.ChatUser{Handle: h}
	}
	return out
}

// Join implements chat.ChatService. It normalizes room, asks the hub to add
// this handle to it, and on success records it as the current room so hub
// events for that room are delivered here. It returns the hub's room list and
// recent history. A failed switch preserves the previous membership.
func (s *ChatSession) Join(room string) ([]chat.RoomInfo, []chat.ChatMessage, error) {
	if err := s.chatAllowed(); err != nil {
		return nil, nil, err
	}
	room, err := chat.NormalizeRoom(room)
	if err != nil {
		return nil, nil, err
	}
	s.leaf.chatSessions.membership.Lock()
	defer s.leaf.chatSessions.membership.Unlock()
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return nil, nil, fmt.Errorf("join chat: session closed")
	}
	// A recovery join may have found an existing membership and produced no
	// echo. It must not suppress this later, explicitly requested join.
	s.leaf.chatSessions.mu.Lock()
	delete(s.leaf.chatSessions.rejoinEchoes, chatMembership{room, s.handle})
	s.leaf.chatSessions.mu.Unlock()
	if err := s.sanctionError(room, true); err != nil {
		return nil, nil, err
	}
	signed, err := s.leaf.signChat(protocol.ChatSignedJoin, s.handle, func(c *protocol.ChatSigned) { c.Room = room })
	if err != nil {
		return nil, nil, fmt.Errorf("join chat: %w", err)
	}
	body, _ := json.Marshal(protocol.ChatJoinRequest{Room: room, Handle: s.handle, Signed: signed})
	// SSE can deliver later joins and leaves before the HTTP snapshot arrives.
	s.mu.Lock()
	s.joiningRoom = room
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.joiningRoom = ""
		s.pendingMembers = nil
		s.mu.Unlock()
	}()
	resp, err := s.leaf.signedPostWithResponse(context.Background(),
		fmt.Sprintf("/v3net/v1/%s/chat/rooms/join", s.leaf.cfg.Network), body)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }() // read side
	if resp.StatusCode/100 != 2 {
		return nil, nil, chatResponseError(resp, "chat join")
	}
	// The hub has joined us to the room and announced it. If its reply can't
	// be read, leave again so the error means "not in the room", as the
	// ChatService contract says.
	respBytes, err := readBody(resp.Body, maxRespBytes)
	if err != nil {
		s.releaseRoom(room)
		return nil, nil, fmt.Errorf("join chat: %w", err)
	}
	var joinResp protocol.ChatJoinResponse
	if err := json.Unmarshal(respBytes, &joinResp); err != nil {
		s.releaseRoom(room)
		return nil, nil, fmt.Errorf("join chat: %w", err)
	}
	// Filtered before this session's lock is taken: the check reads the
	// other sessions' rooms under theirs.
	users := s.leaf.chatAdmitsMembers(s.leaf.chatSessions.localHandlesIn(room, s.handle), membersOf(joinResp))
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		s.releaseRoom(room)
		return nil, nil, fmt.Errorf("join chat: session closed")
	}
	oldRoom := s.currentRoom
	s.currentRoom = room
	s.joinedSeq = joinResp.ModerationSeq
	s.membersSeq = joinResp.ModerationSeq
	s.currentUsers = users
	for _, change := range s.pendingMembers {
		s.applyMemberLocked(change)
	}
	s.joiningRoom = ""
	s.currentTopic = roomTopic(joinResp.Rooms, room)
	s.recovering = false
	s.mu.Unlock()
	if oldRoom != "" && oldRoom != room {
		s.releaseRoom(oldRoom)
	}
	joinResp.History = s.leaf.chatAdmitsHistory(room, joinResp.History)

	rooms := make([]chat.RoomInfo, len(joinResp.Rooms))
	for i, r := range joinResp.Rooms {
		rooms[i] = chat.RoomInfo{Name: r.Name, Topic: r.Topic, UserCount: r.UserCount}
	}
	msgs := make([]chat.ChatMessage, 0, len(joinResp.History))
	for _, m := range joinResp.History {
		if s.leaf.chatSessions.isBlocked(m.FromHandle, m.FromNode) {
			continue
		}
		msg := *protoMsgToDomain(m)
		msg.Room = room
		msgs = append(msgs, msg)
	}
	return rooms, msgs, nil
}

// releaseRoom drops an unused membership after switching rooms or failing
// to read a join reply. The caller holds the registry's membership lock.
func (s *ChatSession) releaseRoom(room string) {
	if s.room() == room || s.leaf.chatSessions.isRetired() || s.leaf.chatSessions.sharesRoom(s, room) {
		return
	}
	body, _ := json.Marshal(protocol.ChatLeaveRequest{Room: room, Handle: s.handle})
	if err := s.leaf.signedPostCtx(context.Background(),
		fmt.Sprintf("/v3net/v1/%s/chat/rooms/leave", s.leaf.cfg.Network), body); err != nil {
		slog.Warn("leaf: could not release chat membership", "network", s.leaf.cfg.Network, "room", room, "error", err)
	}
}

// Leave implements chat.ChatService, telling the hub this handle has left
// room. The current room is cleared if the hub accepted the request. During
// recovery, room intent is abandoned immediately, even if the hub is offline.
// While another session with this handle is still in room, the hub is not
// told, since its membership is shared by both, and the room is just cleared.
// Nor is it told from a leaf a reload has stopped: the leaf that replaced it
// has the same node, and the hub keeps one membership per handle and node,
// so the leave would take the replacement's caller with this handle out of
// the room (its next post would be refused). The hub drops what is left of
// the old leaf's memberships itself when its stream closes unreplaced.
func (s *ChatSession) Leave(room string) error {
	// Abandon recovery before waiting for its in-flight request. Recovery
	// checks this intent again before accepting a join or marking us ready.
	s.mu.Lock()
	abandoned := s.recovering && s.currentRoom == room
	if abandoned {
		s.currentRoom = ""
		s.currentUsers = nil
	}
	s.mu.Unlock()
	s.leaf.chatSessions.membership.Lock()
	defer s.leaf.chatSessions.membership.Unlock()
	var err error
	if !s.leaf.chatSessions.isRetired() && !s.leaf.chatSessions.sharesRoom(s, room) {
		body, _ := json.Marshal(protocol.ChatLeaveRequest{Room: room, Handle: s.handle})
		err = s.leaf.signedPostCtx(context.Background(),
			fmt.Sprintf("/v3net/v1/%s/chat/rooms/leave", s.leaf.cfg.Network), body)
	}
	if err == nil || abandoned {
		s.mu.Lock()
		s.currentRoom = ""
		s.mu.Unlock()
	}
	return err
}

// Post implements chat.ChatService by sending text to room through the hub.
// The hub's copy sent back to this session is dropped by dispatch, so the
// caller shows its own line once, when Post returns.
func (s *ChatSession) Post(room, text string) error {
	if err := s.chatReady(); err != nil {
		return err
	}
	// Signed as the hub will name it: the hub normalizes the room and
	// refuses a signature naming it otherwise.
	room, err := chat.NormalizeRoom(room)
	if err != nil {
		return err
	}
	if err := s.sanctionError(room, false); err != nil {
		return err
	}
	signed, err := s.leaf.signChat(protocol.ChatSignedLine, s.handle, func(c *protocol.ChatSigned) { c.Room, c.Text = room, text })
	if err != nil {
		return fmt.Errorf("chat post: %w", err)
	}
	// The text goes as signed, so the hub's check that they match holds.
	body, _ := json.Marshal(protocol.ChatPostRequest{Staff: s.staff.Load(), Room: room, Text: signed.Text, Handle: s.handle, Origin: s.origin, Signed: signed})
	return s.leaf.chatPost(context.Background(), "post", body)
}

// Private implements chat.ChatService by asking the hub to deliver text
// privately to handle on the given node. With an empty node, the hub resolves
// an unambiguous joined handle; its error explains unavailable or ambiguous
// targets, including explicit handle@node choices.
func (s *ChatSession) Private(handle, node, text string) error {
	if err := s.chatAllowed(); err != nil {
		return err
	}
	if err := s.sanctionError("", false); err != nil {
		return err
	}
	signed, err := s.leaf.signChat(protocol.ChatSignedPrivate, s.handle, func(c *protocol.ChatSigned) {
		c.ToHandle, c.ToNode, c.Text = handle, node, text
	})
	if err != nil {
		return fmt.Errorf("private chat: %w", err)
	}
	body, _ := json.Marshal(protocol.ChatPrivateRequest{ToHandle: signed.ToHandle, ToNode: signed.ToNode, Text: signed.Text, Handle: s.handle, Signed: signed})
	return s.leaf.chatPost(context.Background(), "private", body)
}

func (l *Leaf) chatPost(ctx context.Context, action string, body []byte) error {
	resp, err := l.signedPostWithResponse(ctx, fmt.Sprintf("/v3net/v1/%s/chat/rooms/%s", l.cfg.Network, action), body)
	if err != nil {
		return fmt.Errorf("chat %s: %w", action, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 == 2 {
		drainBody(resp.Body)
		return nil
	}
	return chatResponseError(resp, "chat "+action)
}

type chatJoinRefusal string

func (c chatJoinRefusal) Error() string { return string(c) }

type chatCooldown string

func (c chatCooldown) Error() string { return string(c) }

func chatResponseError(resp *http.Response, operation string) error {
	message := fmt.Sprintf("%s returned %d", operation, resp.StatusCode)
	var detail struct {
		Error      string `json:"error"`
		RetryAfter int    `json:"retry_after"`
		Code       string `json:"code"`
	}
	data, err := readBody(resp.Body, maxRespBytes)
	if err == nil && json.Unmarshal(data, &detail) == nil && detail.Error != "" {
		message += ": " + strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, protocol.TrimField(detail.Error, 2048))
		if (resp.StatusCode == http.StatusTooManyRequests && detail.Code == "chat_capacity") || (resp.StatusCode == http.StatusForbidden && detail.Code == "chat_sanction") {
			return chatJoinRefusal(message)
		}
		if resp.StatusCode == http.StatusTooManyRequests && detail.RetryAfter == 2 {
			return chatCooldown(message)
		}
	}
	return errors.New(message)
}

// SetTopic implements chat.ChatService by asking the hub to change room's
// topic; the change arrives back as a topic event.
func (s *ChatSession) SetTopic(room, topic string) error {
	if err := s.chatReady(); err != nil {
		return err
	}
	if err := s.sanctionError(room, false); err != nil {
		return err
	}
	body, _ := json.Marshal(protocol.ChatTopicRequest{Staff: s.staff.Load(), Room: room, Topic: topic, Handle: s.handle})
	return s.leaf.chatPost(context.Background(), "topic", body)
}

// Rooms implements chat.ChatService, fetching the network's active rooms
// from the hub on every call.
func (s *ChatSession) Rooms() ([]chat.RoomInfo, error) {
	data, err := s.leaf.get(fmt.Sprintf("/v3net/v1/%s/chat/rooms", s.leaf.cfg.Network))
	if err != nil {
		return nil, err
	}
	var protoRooms []protocol.ProtoChatRoomInfo
	if err := json.Unmarshal(data, &protoRooms); err != nil {
		return nil, err
	}
	rooms := make([]chat.RoomInfo, len(protoRooms))
	for i, r := range protoRooms {
		rooms[i] = chat.RoomInfo{Name: r.Name, Topic: r.Topic, UserCount: r.UserCount}
	}
	return rooms, nil
}

// History implements chat.ChatService, fetching up to limit recent messages
// for room from the hub. The limit is passed through; the hub enforces any cap.
func (s *ChatSession) History(room string, limit int) ([]chat.ChatMessage, error) {
	// Checked against the room as the hub names it in its signed lines.
	room, err := chat.NormalizeRoom(room)
	if err != nil {
		return nil, err
	}
	url := fmt.Sprintf("/v3net/v1/%s/chat/rooms/%s/history?limit=%d",
		s.leaf.cfg.Network, room, limit)
	data, err := s.leaf.get(url)
	if err != nil {
		return nil, err
	}
	var protoMsgs []protocol.ChatMsgPayload
	if err := json.Unmarshal(data, &protoMsgs); err != nil {
		return nil, err
	}
	protoMsgs = s.leaf.chatAdmitsHistory(room, protoMsgs)
	msgs := make([]chat.ChatMessage, len(protoMsgs))
	for i, m := range protoMsgs {
		msgs[i] = *protoMsgToDomain(m)
	}
	return msgs, nil
}

// Users implements chat.ChatService, returning a copy of the members of the
// current room: the list from Join, kept up to date by join and leave events.
func (s *ChatSession) Users() []chat.ChatUser {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.currentUsers)
}

// NodeID implements chat.NodeIdentifier: this board's node ID on the
// session's network, which members and messages from this board carry.
func (s *ChatSession) NodeID() string { return s.leaf.chatSessions.nodeID }

// Events implements chat.ChatService. Delivery is non-blocking, so events are
// dropped when the channel's buffer is full. The channel is closed by Close.
func (s *ChatSession) Events() <-chan chat.ChatEvent { return s.events }

// Close implements chat.ChatService. It closes the Events channel and removes
// the session from the leaf's registry; it does not send a leave to the hub.
// Calling it more than once is safe and always returns nil.
func (s *ChatSession) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	close(s.events)
	s.mu.Unlock()
	s.leaf.chatSessions.deregister(s)
	return nil
}

// Ping measures a signed room listing round trip, including verification.
func (s *ChatSession) Ping(ctx context.Context) (time.Duration, error) {
	path := fmt.Sprintf("/v3net/v1/%s/chat/rooms", s.leaf.cfg.Network)
	start := time.Now()
	resp, err := s.leaf.signedDoLimit(ctx, http.MethodGet, path, nil, maxRespBytes)
	if err != nil {
		return 0, fmt.Errorf("leaf: ping: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // read side
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("leaf: ping: status %d", resp.StatusCode)
	}
	return time.Since(start), nil
}

// ChatHistoryPolicy returns the policy from the signed subscription. Zero values
// mean the hub has not advertised subscriber-only history.
func (l *Leaf) ChatHistoryPolicy() protocol.ChatHistoryPolicy {
	l.central.mu.Lock()
	defer l.central.mu.Unlock()
	return l.central.chatHistory
}
