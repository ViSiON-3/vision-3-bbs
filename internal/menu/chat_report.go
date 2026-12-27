package menu

import (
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
		line:     protocol.ChatReportLine{Room: msg.Room, At: msg.Timestamp, Text: msg.Text},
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
	if len(found) > 1 {
		return report, chatAmbiguous(found, home)
	}
	if len(found) == 1 {
		report.Handle, report.Node = found[0].Handle, found[0].Node
	} else {
		target, rest, _ := strings.Cut(arg, " ")
		var ok bool
		report.Handle, report.Node, ok = protocol.ParseChatTarget(target)
		if !ok {
			return report, errors.New("name a caller as shown in /who or use handle@node-id")
		}
		reason = strings.TrimSpace(rest)
	}
	report.Reason, report.Room, report.Reporter, report.ReporterNode = reason, room, reporter, home
	for i := len(b.evidence) - 1; i >= 0; i-- {
		item := b.evidence[i]
		if item.from.Node != report.Node || item.from.Handle != report.Handle {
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
	queued := false
	for _, u := range um.GetAllUsers() {
		if !e.isCoSysOpOrAbove(u) || u.DeletedUser {
			continue
		}
		staff[u.ID] = true
		if err := enqueueSysopNotice(path, u.ID, notice); err != nil {
			slog.Warn("cannot queue chat report", "recipient", u.ID, "error", err)
			continue
		}
		queued = true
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
	if !queued {
		return errors.New("no sysop notice saved")
	}
	return nil
}
