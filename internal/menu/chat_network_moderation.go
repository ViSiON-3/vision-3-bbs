package menu

import (
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/chat"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

type networkModerator interface {
	SetChatStaff(bool)
	Moderate(protocol.ChatModeration) error
}

func setChatStaff(svc chat.ChatService, staff bool) {
	if mod, ok := svc.(networkModerator); ok {
		mod.SetChatStaff(staff)
	}
}

const moderationHelp = "/moderate mute|unmute|ban|unban|kick handle@node, lock|unlock, node-ban|node-unban node. Mute needs a duration (30m). Add a reason. Short form: /mute @network Bob 30m reason."

func moderationCommand(cmd, arg string) (action, rest string, ok bool) {
	first, rest, _ := strings.Cut(arg, " ")
	if cmd == "/MODERATE" {
		return strings.ToLower(first), strings.TrimSpace(rest), true
	}
	switch cmd {
	case "/MUTE", "/UNMUTE", "/BAN", "/UNBAN", "/KICK", "/LOCK", "/UNLOCK", "/NODE-BAN", "/NODE-UNBAN":
		if strings.EqualFold(first, "@network") {
			return strings.ToLower(cmd[1:]), strings.TrimSpace(rest), true
		}
	}
	return "", "", false
}

func chatModerate(svc chat.ChatService, staff bool, action, arg, room string) string {
	mod, ok := svc.(networkModerator)
	if !staff || !ok {
		return "Network moderation requires a SysOp in network chat."
	}
	m := protocol.ChatModeration{Action: action}
	switch action {
	case "lock", "unlock":
		m.Room = room
	case "node-ban", "node-unban":
		m.Node, arg, _ = strings.Cut(arg, " ")
		if m.Node == "" {
			return "A node ID is required."
		}
	case "mute", "unmute", "ban", "unban", "kick":
		if action == "kick" {
			m.Room = room
		}
		// A displayed board name can itself look like a node ID. Quoting
		// the complete target explicitly selects the node-ID form.
		if !strings.HasPrefix(arg, `"`) {
			found, left := chatFindWho(arg, svc.Users(), chatNodeOf(svc))
			if len(found) > 1 {
				return "Name one caller as handle@node-id."
			}
			if len(found) == 1 {
				m.Handle, m.Node, arg = found[0].Handle, found[0].Node, left
				break
			}
		}
		first, rest, _ := strings.Cut(arg, " ")
		if strings.HasPrefix(arg, `"`) {
			quoted, tail, ok := strings.Cut(arg[1:], `"`)
			if !ok {
				return "Quote a complete handle@node-id."
			}
			first, rest = quoted, strings.TrimSpace(tail)
		}
		handle, node, explicit := protocol.ParseChatTarget(first)
		if _, err := hex.DecodeString(node); !explicit || len(node) != 16 || err != nil {
			return "Name one caller as handle@node-id."
		}
		m.Handle, m.Node, arg = handle, strings.ToLower(node), rest
	default:
		return moderationHelp
	}
	if (action == "lock" || action == "unlock" || action == "kick") && room == "" {
		return chatNoRoomMsg
	}
	arg = strings.TrimSpace(arg)
	if action == "mute" || ((action == "ban" || action == "node-ban" || action == "lock") && strings.HasPrefix(arg, "for ")) {
		duration, rest, _ := strings.Cut(strings.TrimPrefix(arg, "for "), " ")
		d, err := time.ParseDuration(duration)
		if err != nil || d <= 0 {
			return "Give a duration such as 30m or 24h."
		}
		until := time.Now().UTC().Add(d)
		m.Until = &until
		arg = rest
	}
	m.Reason = strings.TrimSpace(arg)
	if err := mod.Moderate(m); err != nil {
		return fmt.Sprintf("Network moderation failed: %s", err)
	}
	return "Network moderation accepted: " + action
}
