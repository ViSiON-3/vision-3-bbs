package leaf

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

// SetChatStaff records the caller's local SysOp status before the first join.
// The hub independently checks the signing board's role.
func (s *ChatSession) SetChatStaff(staff bool) { s.staff.Store(staff) }

// Moderate applies a change to the network this session is on.
func (s *ChatSession) Moderate(change protocol.ChatModeration) error {
	if !s.staff.Load() {
		return errors.New("only a SysOp may request network moderation")
	}
	if err := s.chatAllowed(); err != nil {
		return err
	}
	body, err := json.Marshal(change)
	if err != nil {
		return err
	}
	resp, err := s.leaf.signedPostWithResponse(context.Background(), fmt.Sprintf("/v3net/v1/%s/chat/moderate", s.leaf.cfg.Network), body)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return chatResponseError(resp, "moderation unavailable or target not found")
	}
	if resp.StatusCode/100 != 2 {
		return chatResponseError(resp, "moderation")
	}
	return nil
}

// Read after opening the stream so changes during the snapshot are queued.
// Failure leaves enforcement to the hub and must not stop unrelated events.
func (l *Leaf) refreshChatSanctions(ctx context.Context) {
	if !l.ChatEnabled() {
		return
	}
	reg := l.chatSessions
	reg.mu.RLock()
	version := reg.sanctionsVersion
	reg.mu.RUnlock()
	var list []protocol.ChatModeration
	if supported, _ := l.HubSupports(protocol.FeatureCentralModeration); supported {
		resp, err := l.signedDo(ctx, http.MethodGet, fmt.Sprintf("/v3net/v1/%s/chat/sanctions", l.cfg.Network), nil)
		if err == nil {
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode == http.StatusOK && json.NewDecoder(resp.Body).Decode(&list) != nil {
				list = nil
			}
		}
	}
	reg.mu.Lock()
	if version == reg.sanctionsVersion {
		reg.sanctions = list
		reg.sanctionsChecked = time.Now()
		reg.sanctionsVersion++
	}
	reg.mu.Unlock()
}

func (s *ChatSession) sanctionError(room string, joining bool) error {
	if !s.leaf.SSEConnected() {
		return nil
	}
	r := s.leaf.chatSessions
	check := func() (string, bool) {
		r.mu.RLock()
		defer r.mu.RUnlock()
		return protocol.ChatRefusal(r.sanctions, r.nodeID, s.handle, room, joining, s.staff.Load(), time.Now()), time.Since(r.sanctionsChecked) > time.Minute
	}
	reason, stale := check()
	// A slow stream can miss an unban. Recheck before using an old refusal.
	if reason != "" && stale {
		s.leaf.refreshChatSanctions(context.Background())
		reason, _ = check()
	}
	if reason != "" {
		return errors.New(reason)
	}
	return nil
}

func (r *chatSessionRegistry) moderated(ev protocol.Event) {
	var m protocol.ChatModeration
	if json.Unmarshal(ev.Data, &m) != nil || m.By != "network" {
		return
	}
	r.membership.Lock()
	defer r.membership.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sanctionsVersion++
	now := time.Now()
	if action := m.Sanction(); action != "" {
		r.sanctions = slices.DeleteFunc(r.sanctions, func(old protocol.ChatModeration) bool {
			return !old.Active(now) || (old.Action == action && old.Room == m.Room && old.Node == m.Node && old.HandleKey() == m.HandleKey())
		})
		if m.Action == action && m.Active(now) {
			r.sanctions = append(r.sanctions, m)
		}
	}
	subject := m.BBS
	if subject == "" {
		subject = m.Node
	}
	if m.Handle != "" {
		subject = m.Handle + "@" + subject
	}
	if m.Node == "" {
		subject = "#" + m.Room
	}
	announcement := m
	announcement.Reason = ""
	for s := range r.sessions {
		s.mu.Lock()
		target := m.Node != "" && m.Targets(r.nodeID, s.handle) && (m.Room == "" || m.Room == s.currentRoom)
		if !s.closed && (target || (s.currentRoom != "" && slices.Contains(m.Rooms, s.currentRoom))) {
			if target {
				if m.Action == "ban" || m.Action == "node-ban" || m.Action == "kick" {
					s.currentRoom, s.currentTopic = "", ""
					s.currentUsers = nil
					s.recovering = false
				}
				s.noticeLocked("You were " + m.Description())
			} else {
				s.noticeLocked(subject + " was " + announcement.Description())
			}
		}
		s.mu.Unlock()
	}
}
