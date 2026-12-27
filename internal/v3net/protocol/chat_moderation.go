package protocol

import (
	"fmt"
	"strings"
	"time"
)

// FeatureCentralModeration advertises signed network chat moderation.
const FeatureCentralModeration = "central.moderation"

// EventChatModeration is a hub-issued change to chat access.
const EventChatModeration = "chat_moderation"

// ChatModeration is a moderation request or active sanction. Only the hub
// supplies By, BBS and the rooms whose members should receive an announcement.
type ChatModeration struct {
	ModerationSeq uint64     `json:"moderation_seq,omitempty"`
	Action        string     `json:"action"`
	Handle        string     `json:"handle,omitempty"`
	Node          string     `json:"node,omitempty"`
	Room          string     `json:"room,omitempty"`
	Until         *time.Time `json:"until,omitempty"`
	Reason        string     `json:"reason,omitempty"`
	By            string     `json:"by,omitempty"`
	BBS           string     `json:"bbs,omitempty"`
	Rooms         []string   `json:"rooms,omitempty"`
}

// Sanction returns the persistent action a change sets or clears.
func (m ChatModeration) Sanction() string {
	switch m.Action {
	case "node-unban":
		return "node-ban"
	case "kick":
		return ""
	default:
		return strings.TrimPrefix(m.Action, "un")
	}
}

// Active reports whether the sanction has not yet expired.
func (m ChatModeration) Active(now time.Time) bool { return m.Until == nil || now.Before(*m.Until) }

// HandleKey is the case-insensitive key used for storage and matching.
func (m ChatModeration) HandleKey() string { return strings.ToLower(m.Handle) }

// Targets matches a board or one caller on that board.
func (m ChatModeration) Targets(node, handle string) bool {
	return m.Node == node && (m.Sanction() == "node-ban" || m.HandleKey() == strings.ToLower(handle))
}

// Description is the reason shown to the affected caller.
func (m ChatModeration) Description() string {
	verb := map[string]string{
		"mute": "muted", "unmute": "unmuted",
		"ban": "banned", "unban": "unbanned", "kick": "kicked",
		"lock": "locked", "unlock": "unlocked",
		"node-ban": "banned from chat", "node-unban": "unbanned from chat",
	}[m.Action]
	text := verb + " by the network"
	if m.Until != nil {
		text += fmt.Sprintf(" until %s", m.Until.UTC().Format(time.RFC3339))
	}
	if m.Reason != "" {
		text += ": " + m.Reason
	}
	return text
}

// ChatRefusal applies active sanctions, giving bans priority over read-only limits.
// A private message has no room. A join is allowed in read-only rooms.
func ChatRefusal(active []ChatModeration, node, handle, room string, joining, staff bool, now time.Time) string {
	var refusal string
	for _, m := range active {
		if !m.Active(now) {
			continue
		}
		switch m.Action {
		case "ban", "node-ban":
			if m.Targets(node, handle) {
				return m.Description()
			}
		case "mute":
			if !joining && m.Targets(node, handle) {
				refusal = m.Description()
			}
		case "lock":
			if !joining && !staff && room != "" && room == m.Room && refusal == "" {
				refusal = "#" + room + " " + m.Description()
			}
		}
	}
	return refusal
}
