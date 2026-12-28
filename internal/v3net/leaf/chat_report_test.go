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

func TestChatReportInboxRejectsSubscriberAndStaleClosure(t *testing.T) {
	ts, _, ks := newTestHub(t, true)
	op, _ := setupLeaf(t, ts.URL, &mockJAMWriter{})
	op.cfg.Keystore = ks
	offerChat(op)
	ctx := t.Context()
	if err := op.checkHubKey(ctx); err != nil {
		t.Fatal(err)
	}
	if err := op.subscribe(ctx); err != nil {
		t.Fatal(err)
	}
	defer op.Close()
	board := subscribedLeaf(t, ts, "Other")
	board.cfg.OnChatReport = func(protocol.ChatReport) error { return nil }
	s := board.NewChatSession("Sam")
	defer s.Close()
	report := protocol.ChatReport{Node: ks.NodeID(), Handle: "Pat", Room: "lobby", Lines: []protocol.ChatReportLine{{At: time.Now(), Text: "private test"}}}
	if err := s.Report(report); err != nil {
		t.Fatal(err)
	}
	if _, err := board.OpenChatReports(ctx, 0, 10); err == nil || !strings.Contains(err.Error(), "coordinator") {
		t.Fatalf("subscriber read: %v", err)
	}
	list, err := op.OpenChatReports(ctx, 0, 10)
	if err != nil || len(list) != 1 || list[0].Lines[0].Text != "private test" {
		t.Fatalf("list: %+v %v", list, err)
	}
	id := list[0].ID
	if err := board.CloseChatReport(ctx, id, "no"); err == nil {
		t.Fatal("subscriber closed report")
	}
	for _, bad := range []string{" ", strings.Repeat("é", 241), "line\nbreak"} {
		if err := op.CloseChatReport(ctx, id, bad); err == nil {
			t.Fatal("accepted invalid note")
		}
	}
	if err := op.CloseChatReport(ctx, id, "reviewed"); err != nil {
		t.Fatal(err)
	}
	if err := op.CloseChatReport(ctx, id, "again"); err == nil || !strings.Contains(err.Error(), "no longer open") {
		t.Fatalf("stale: %v", err)
	}
	if list, err := op.OpenChatReports(ctx, 0, 10); err != nil || len(list) != 0 {
		t.Fatalf("closed: %v %v", list, err)
	}
	op.noteHubFeatures(nil)
	if _, err := op.OpenChatReports(ctx, 0, 10); err == nil {
		t.Fatal("offered reports on legacy hub")
	}
}

func TestPostAlertSetupDistinguishesMissingNALAndNoSubscription(t *testing.T) {
	ts, h, k := newTestHub(t, true)
	l := subscribedLeaf(t, ts, "Alpha")
	if l.AlertStatus().PostSetup != "" {
		t.Fatal("warned with alerts off")
	}
	l.cfg.CentralAlerts = allAlerts()
	if !strings.Contains(l.AlertStatus().PostSetup, "NAL") {
		t.Fatal("no NAL warning")
	}
	seedHubNAL(t, h, k, "a.general")
	if err := l.refreshNAL(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(l.AlertStatus().PostSetup, "subscribe") {
		t.Fatalf("missing subscription: %s", l.AlertStatus().PostSetup)
	}
	l.cfg.AreaTags = []string{"a.general"}
	if l.AlertStatus().PostSetup != "" {
		t.Fatal("warned with shared area")
	}
}
