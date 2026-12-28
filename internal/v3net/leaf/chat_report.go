package leaf

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

// Report files the confirmed report locally before attempting network delivery.
// The local notice survives an unavailable hub or a network rate limit.
func (s *ChatSession) Report(report protocol.ChatReport) error {
	if err := s.chatAllowed(); err != nil {
		return err
	}
	l := s.leaf
	report.ID = 0
	report.Network, report.ReporterNode, report.Reporter = l.cfg.Network, s.NodeID(), s.handle
	report.CreatedAt = time.Now().UTC()
	if err := report.Validate(); err != nil {
		return err
	}
	if l.cfg.OnChatReport == nil || l.cfg.OnChatReport(report) != nil {
		return errors.New("could not file local sysop notice; report not sent")
	}
	if ok, _ := l.HubSupports(protocol.FeatureChatReports); !ok {
		return errors.New("filed locally only: hub reporting unavailable")
	}
	body, err := json.Marshal(report)
	if err != nil {
		return errors.New("filed locally only: cannot encode report")
	}
	resp, err := l.signedPostWithResponse(context.Background(), fmt.Sprintf("/v3net/v1/%s/chat/report", l.cfg.Network), body)
	if err != nil {
		return errors.New("filed locally; hub delivery unconfirmed")
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusNoContent:
		return nil
	case http.StatusTooManyRequests:
		return errors.New("filed locally only: hourly hub report limit reached (429)")
	default:
		return fmt.Errorf("filed locally; hub returned %d", resp.StatusCode)
	}
}

func (l *Leaf) dispatchChatReport(ev protocol.Event) {
	if l.cfg.OnChatReport == nil {
		return
	}
	var report protocol.ChatReport
	if json.Unmarshal(ev.Data, &report) != nil || report.Network != l.cfg.Network ||
		report.Node != l.cfg.Keystore.NodeID() || report.ReporterNode == report.Node ||
		report.ID <= 0 || report.CreatedAt.IsZero() || report.Validate() != nil {
		return
	}
	if err := l.cfg.OnChatReport(report); err != nil {
		slog.Warn("cannot queue incoming chat report", "network", report.Network, "id", report.ID, "error", err)
	}
}

// OpenChatReports reads up to limit (1-100) open reports after the given ID.
// Use zero for the first page. Only the operator
// and coordinator nodes have access. Callers must check local SysOp access.
func (l *Leaf) OpenChatReports(ctx context.Context, after int64, limit int) ([]protocol.ChatReport, error) {
	if after < 0 || limit < 1 || limit > 100 {
		return nil, errors.New("invalid report page")
	}
	resp, err := l.reportRequest(ctx, fmt.Sprintf("?after=%d&limit=%d", after, limit), nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	var list []protocol.ChatReport
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil || list == nil {
		return nil, errors.New("invalid report list from hub")
	}
	var last int64
	for _, r := range list {
		if r.Network != l.Network() || r.ID <= last || r.CreatedAt.IsZero() || r.Validate() != nil {
			return nil, errors.New("invalid report from hub")
		}
		last = r.ID
	}
	// Older hubs ignore the query and send the whole queue.
	for len(list) > 0 && list[0].ID <= after {
		list = list[1:]
	}
	return list[:min(limit, len(list))], nil
}

// CloseChatReport records a moderator note against one open report. Closing
// neither sanctions a caller nor removes notices already queued on boards.
func (l *Leaf) CloseChatReport(ctx context.Context, id int64, note string) error {
	note = strings.TrimSpace(note)
	if id <= 0 || note == "" || utf8.RuneCountInString(note) > 240 || strings.ContainsFunc(note, unicode.IsControl) {
		return errors.New("expected a report ID and a note of 1-240 printable characters")
	}
	body, err := json.Marshal(map[string]string{"note": note})
	if err != nil {
		return err
	}
	resp, err := l.reportRequest(ctx, fmt.Sprintf("/%d/close", id), body)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	return nil
}

func (l *Leaf) reportRequest(ctx context.Context, suffix string, body []byte) (*http.Response, error) {
	if ok, _ := l.HubSupports(protocol.FeatureChatReports); !ok || !l.ChatEnabled() {
		return nil, errors.New("chat reports unavailable on this network")
	}
	method, want := http.MethodGet, http.StatusOK
	if body != nil {
		method, want = http.MethodPost, http.StatusNoContent
	}
	resp, err := l.signedDo(ctx, method, "/v3net/v1/"+l.Network()+"/chat/reports"+suffix, body)
	if err != nil {
		return nil, errors.New("hub request unconfirmed; refresh the queue")
	}
	if resp.StatusCode == want {
		return resp, nil
	}
	_ = resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusForbidden:
		return nil, errors.New("only the hub operator or coordinator board can manage reports")
	case http.StatusNotFound:
		if body != nil {
			return nil, errors.New("report no longer open; refresh the queue")
		}
	}
	return nil, fmt.Errorf("report request failed (HTTP %d)", resp.StatusCode)
}
