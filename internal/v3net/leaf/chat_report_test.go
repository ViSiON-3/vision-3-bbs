package leaf

import (
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func TestChatReportSurvivesOlderAndOfflineHub(t *testing.T) {
	ts, _, _ := newTestHub(t, true)
	l := subscribedLeaf(t, ts, "Alpha")
	var local []protocol.ChatReport
	l.cfg.OnChatReport = func(r protocol.ChatReport) error { local = append(local, r); return nil }
	s := l.NewChatSession("Alice")
	defer s.Close()
	r := protocol.ChatReport{Node: s.NodeID(), Handle: "Bob", Room: "lobby"}
	l.noteHubFeatures([]string{protocol.FeatureCentralModeration})
	if err := s.Report(r); err == nil || !strings.Contains(err.Error(), "locally only") || len(local) != 1 {
		t.Fatalf("older hub: %v, %v", err, local)
	}
	l.noteHubFeatures([]string{protocol.FeatureCentralModeration, protocol.FeatureChatReports})
	ts.Close()
	if err := s.Report(r); err == nil || !strings.Contains(err.Error(), "unconfirmed") || len(local) != 2 {
		t.Fatalf("offline: %v, %v", err, local)
	}
}

func TestChatReportRejectsMisdirectedEvidence(t *testing.T) {
	ts, _, _ := newTestHub(t, true)
	l := subscribedLeaf(t, ts, "Beta")
	l.cfg.OnChatReport = func(protocol.ChatReport) error { t.Fatal("delivered misdirected report"); return nil }
	r := protocol.ChatReport{ID: 1, Network: "testnet", Node: "0123456789abcdef", Handle: "Bob", Reporter: "Alice", ReporterNode: "fedcba9876543210", Room: "lobby", CreatedAt: time.Now()}
	l.dispatchChatReport(chatEvent(t, protocol.EventChatReport, r))
	r.Node = l.cfg.Keystore.NodeID()
	r.Network = "foreign"
	l.dispatchChatReport(chatEvent(t, protocol.EventChatReport, r))
}
