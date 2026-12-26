package hub

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/chat"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func (h *Hub) chatRole(network, node string) (moderator, manager bool) {
	if node == h.cfg.Keystore.NodeID() {
		return true, true
	}
	n, err := h.nalStore.Get(network)
	if err != nil || n == nil {
		return false, false
	}
	if n.CoordNodeID == node {
		return true, true
	}
	for _, area := range n.Areas {
		if area.ManagerNodeID == node {
			return false, true
		}
	}
	return false, false
}

func validateModeration(m *protocol.ChatModeration, now time.Time) error {
	if utf8.RuneCountInString(m.Reason) > 240 || strings.ContainsFunc(m.Reason, unicode.IsControl) {
		return errors.New("reason must be at most 240 characters without controls")
	}
	switch m.Action {
	case "mute", "unmute", "ban", "unban", "kick":
		if strings.TrimSpace(m.Handle) == "" || strings.Contains(m.Handle, "@") || strings.ContainsFunc(m.Handle, unicode.IsControl) || utf8.RuneCountInString(m.Handle) > 40 {
			return errors.New("valid handle required")
		}
	case "lock", "unlock", "node-ban", "node-unban":
		if m.Handle != "" {
			return errors.New("unexpected handle")
		}
	default:
		return errors.New("unknown moderation action")
	}
	if m.Action == "lock" || m.Action == "unlock" {
		if m.Node != "" {
			return errors.New("unexpected node")
		}
	} else if _, err := hex.DecodeString(m.Node); err != nil || len(m.Node) != 16 || m.Node != strings.ToLower(m.Node) {
		return errors.New("valid node ID required")
	}
	if m.Action == "kick" || m.Action == "lock" || m.Action == "unlock" {
		room, err := chat.NormalizeRoom(m.Room)
		if err != nil {
			return err
		}
		m.Room = room
	} else if m.Room != "" {
		return errors.New("unexpected room")
	}
	if m.Action == "mute" && (m.Until == nil || m.Until.After(now.Add(7*24*time.Hour))) {
		return errors.New("mute requires an expiry within seven days")
	}
	if m.Until != nil {
		if m.Action != m.Sanction() || !m.Until.After(now) {
			return errors.New("invalid sanction expiry")
		}
	}
	return nil
}

func (h *Hub) sanctions(network, node, room string) ([]protocol.ChatModeration, error) {
	query := "SELECT payload FROM chat_sanctions WHERE network=? AND (expires IS NULL OR expires>=?)"
	args := []any{network, time.Now().Unix()}
	if node != "" {
		query += " AND (node=? OR (action='lock' AND room=?))"
		args = append(args, node, room)
	}
	rows, err := h.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []protocol.ChatModeration{}
	for rows.Next() {
		var raw string
		var m protocol.ChatModeration
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			return nil, err
		}
		if m.Active(time.Now()) {
			out = append(out, m)
		}
	}
	return out, rows.Err()
}

func (h *Hub) handleChatSanctions(w http.ResponseWriter, network string) {
	list, err := h.sanctions(network, "", "")
	if err != nil {
		jsonError(w, "cannot read sanctions", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(list)
}

func (h *Hub) denyChat(w http.ResponseWriter, network, node, handle, room string, joining, staff bool) bool {
	list, err := h.sanctions(network, node, room)
	if err != nil {
		jsonError(w, "cannot read sanctions", 500)
		return true
	}
	if len(list) == 0 {
		return false
	}
	if staff {
		_, staff = h.chatRole(network, node)
	}
	reason := protocol.ChatRefusal(list, node, handle, room, joining, staff, time.Now())
	if room == "" && strings.TrimSpace(handle) == "" && reason == "" {
		// Without an attributed sender, any muted or banned caller on
		// this node could be using the legacy private-message endpoint.
		for _, m := range list {
			if m.Action == "mute" || m.Action == "ban" {
				reason = "sender handle required: " + m.Description()
				break
			}
		}
	}
	if reason == "" {
		return false
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusForbidden)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": reason, "code": "chat_sanction"})
	return true
}

func (h *Hub) storeModeration(network string, m protocol.ChatModeration) error {
	if m.Action == "kick" {
		return nil
	}
	key := m.HandleKey()
	if m.Sanction() != m.Action {
		_, err := h.db.Exec("DELETE FROM chat_sanctions WHERE network=? AND action=? AND node=? AND handle=? AND room=?", network, m.Sanction(), m.Node, key, m.Room)
		return err
	}
	var expiry any
	if m.Until != nil {
		expiry = m.Until.Unix()
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = h.db.Exec("INSERT OR REPLACE INTO chat_sanctions(network,action,node,handle,room,expires,payload) VALUES(?,?,?,?,?,?,?)", network, m.Action, m.Node, key, m.Room, expiry, string(raw))
	return err
}

func (h *Hub) handleChatModerate(w http.ResponseWriter, r *http.Request, network string) {
	actor := r.Header.Get(headerNodeID)
	if ok, _ := h.chatRole(network, actor); !ok {
		jsonError(w, "only the hub operator or network coordinator may moderate chat", 403)
		return
	}
	var m protocol.ChatModeration
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		jsonError(w, "invalid moderation request", 400)
		return
	}
	if err := validateModeration(&m, time.Now()); err != nil {
		jsonError(w, err.Error(), 400)
		return
	}
	m.By, m.BBS, m.Rooms = "network", "", nil
	if m.Node != "" {
		if h.subscribers.Get(m.Node, network) == nil && m.Action == m.Sanction() {
			jsonError(w, "unknown target node", 404)
			return
		}
		m.BBS = h.subscriberBBSName(m.Node, network)
	}
	h.chatPolicyMu.Lock()
	defer h.chatPolicyMu.Unlock()
	var leaves []protocol.ChatLeavePayload
	if m.Room != "" {
		m.Rooms = []string{m.Room}
	}
	if m.Node != "" {
		for _, room := range h.chatRooms.RoomList(network) {
			if m.Room != "" && m.Room != room.Name {
				continue
			}
			matched := false
			for _, member := range h.chatRooms.Members(network, room.Name) {
				if !m.Targets(member.Node, member.Handle) {
					continue
				}
				matched = true
				if m.Action == "kick" || m.Action == "ban" || m.Action == "node-ban" {
					leaves = append(leaves, protocol.ChatLeavePayload{Room: room.Name, Handle: member.Handle, Node: m.Node, BBS: m.BBS, Moderated: true})
				}
			}
			if matched && m.Room == "" {
				m.Rooms = append(m.Rooms, room.Name)
			}
		}
	}
	// A ban removed the caller, so the live membership list alone cannot
	// identify the rooms to notify on replacement or removal.
	if m.Sanction() == "ban" || m.Sanction() == "node-ban" {
		prior, err := h.sanctions(network, m.Node, "")
		if err != nil {
			jsonError(w, "cannot read sanctions", 500)
			return
		}
		for _, old := range prior {
			if old.Action == m.Sanction() && old.Targets(m.Node, m.Handle) {
				m.Rooms = append(m.Rooms, old.Rooms...)
				slices.Sort(m.Rooms)
				m.Rooms = slices.Compact(m.Rooms)
			}
		}
	}
	if m.Action == "kick" && len(leaves) == 0 {
		jsonError(w, "caller is not in that room", 404)
		return
	}
	// Join snapshots and removal events share this order even when
	// the stream queues events while a leaf is restoring memberships.
	h.chatModerationSeq++
	m.ModerationSeq = h.chatModerationSeq
	if err := h.storeModeration(network, m); err != nil {
		jsonError(w, "cannot save sanction", 500)
		return
	}
	slog.Info("network chat moderation", "network", network, "by", actor, "action", m.Action, "node", m.Node, "handle", m.Handle, "room", m.Room, "until", m.Until, "reason", m.Reason)
	broadcastChatEvent(h.broadcaster, network, protocol.EventChatModeration, m)
	for _, leave := range leaves {
		if h.chatRooms.Leave(network, leave.Room, leave.Node, leave.Handle) {
			leave.ModerationSeq = m.ModerationSeq
			broadcastChatEvent(h.broadcaster, network, protocol.EventChatLeave, leave)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
