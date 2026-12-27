package menu

import (
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/chat"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

type chatEvidence struct {
	firstRow int
	from     chat.ChatUser
	line     protocol.ChatReportLine
}

// remember records live messages after the caller's block and mute filters.
// A line disappears from consideration when its first display row rolls off.
func (b *chatScrollback) remember(msg chat.ChatMessage, private bool) {
	if msg.IsSystem || msg.Node == "" {
		return
	}
	if private {
		msg.Room = ""
	}
	if msg.Timestamp.IsZero() {
		msg.Timestamp = time.Now().UTC()
	}
	b.evidence = append(b.evidence, chatEvidence{
		firstRow: b.rows,
		from:     chat.ChatUser{Node: msg.Node, Handle: msg.Handle, BBS: msg.BBS},
		line:     protocol.ChatReportLine{Room: msg.Room, At: msg.Timestamp, Text: ansi.OneLine(msg.Text)},
	})
}

func (b *chatScrollback) report(arg string, users []chat.ChatUser, home, reporter, room string) (protocol.ChatReport, error) {
	var report protocol.ChatReport
	if arg == "" {
		return report, errors.New("usage: /report <who> [reason]")
	}
	if room == "" {
		return report, errors.New("join a room before filing a report")
	}
	target, reason, err := b.reportTarget(arg, users, home)
	if err != nil {
		return report, err
	}
	report.Handle, report.Node = target.Handle, target.Node
	report.Reason, report.Room, report.Reporter, report.ReporterNode = reason, room, reporter, home
	for i := len(b.evidence) - 1; i >= 0; i-- {
		item := b.evidence[i]
		if item.from.Node != report.Node || !strings.EqualFold(item.from.Handle, report.Handle) {
			continue
		}
		candidate := append(report.Lines, item.line)
		if !protocol.ChatEvidenceFits(candidate) {
			break
		}
		report.Lines = candidate
	}
	slices.Reverse(report.Lines)
	return report, report.Validate()
}

// reportTarget recognizes the complete handle before a node ID so a
// shorter local handle cannot take the first word of a remote name.
func (b *chatScrollback) reportTarget(arg string, users []chat.ChatUser, home string) (chat.ChatUser, string, error) {
	found, reason := chatFindWho(arg, users, home)
	if len(found) == 0 {
		// A private sender may be in a different room or have left already.
		var recent []chat.ChatUser
		for _, item := range b.evidence {
			if !slices.Contains(recent, item.from) {
				recent = append(recent, item.from)
			}
		}
		found, reason = chatFindWho(arg, recent, home)
	}
	// Preserve a displayed name even if the BBS name looks like a node
	// ID. A node reference in the reason only extends a bare match
	// when the longer handle belongs to a known sender on that node.
	handle, tail, hasAt := strings.Cut(arg, "@")
	if hasAt && !strings.Contains(strings.TrimSuffix(arg, reason), "@") {
		node, rest, _ := strings.Cut(tail, " ")
		if _, err := hex.DecodeString(node); len(node) == 16 && err == nil {
			target := chat.ChatUser{Handle: strings.TrimSpace(handle), Node: strings.ToLower(node)}
			if len(found) == 0 || b.knownReportTarget(target, users) {
				return target, strings.TrimSpace(rest), nil
			}
		}
	}
	switch len(found) {
	case 0:
		return chat.ChatUser{}, "", errors.New("name a caller from the user list (refresh with /users) or use handle@node-id")
	case 1:
		return found[0], reason, nil
	default:
		return chat.ChatUser{}, "", chatAmbiguous(found, home)
	}
}

func (b *chatScrollback) knownReportTarget(target chat.ChatUser, users []chat.ChatUser) bool {
	matches := func(u chat.ChatUser) bool { return u.Node == target.Node && strings.EqualFold(u.Handle, target.Handle) }
	return slices.ContainsFunc(users, matches) || slices.ContainsFunc(b.evidence, func(item chatEvidence) bool { return matches(item.from) })
}

func reportText(s string) string { return ansi.EscapePipes(ansi.OneLine(s)) }

func reportLines(r protocol.ChatReport) []string {
	out := []string{reportText(fmt.Sprintf("Report from %s@%s about %s@%s in #%s", r.Reporter, r.ReporterNode, r.Handle, r.Node, r.Room))}
	if r.Reason != "" {
		out = append(out, "Reason: "+reportText(r.Reason))
	}
	if len(r.Lines) == 0 {
		out = append(out, "No lines attached.")
	}
	for _, line := range r.Lines {
		where := "#" + line.Room
		if line.Room == "" {
			where = "PRIVATE"
		}
		out = append(out, reportText(fmt.Sprintf("[%s %s] %s", line.At.UTC().Format(time.RFC3339), where, line.Text)))
	}
	return out
}

// DeliverChatReport queues the evidence for every current staff account.
// Pages carry no evidence because they may appear outside the login screen.
func (e *MenuExecutor) DeliverChatReport(r protocol.ChatReport, um *user.UserMgr) error {
	if um == nil {
		return errors.New("user manager unavailable")
	}
	path := sysopNoticesPath(e.GetServerConfig().DataDir)
	title := "Chat report on " + reportText(r.Network)
	notice := sysopNotice{Text: title + "\r\n" + strings.Join(reportLines(r), "\r\n"), CreatedAt: time.Now()}
	staff := make(map[int]bool)
	for _, u := range um.GetAllUsers() {
		if !e.isCoSysOpOrAbove(u) || u.DeletedUser {
			continue
		}
		staff[u.ID] = true
	}
	if len(staff) == 0 {
		return errors.New("no sysop notice recipients")
	}
	if err := enqueueStaffNotices(path, staff, notice); err != nil {
		slog.Warn("cannot queue chat report", "network", r.Network, "error", err)
		return err
	}
	if e.SessionRegistry != nil {
		for _, session := range e.SessionRegistry.ListActive() {
			if session == nil {
				continue
			}
			session.Mutex.RLock()
			u := session.User
			page := e.isCoSysOpOrAbove(u) && staff[u.ID]
			session.Mutex.RUnlock()
			if page {
				session.AddPage(title + ". Check sysop notices.")
			}
		}
	}

	return nil
}
