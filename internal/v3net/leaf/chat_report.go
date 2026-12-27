package leaf

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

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
