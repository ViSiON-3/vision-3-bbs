package menu

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

type reviewFake struct {
	centralFake
	boxes []ReportInbox
}

func (f *reviewFake) ReportInboxes() []ReportInbox { return f.boxes }
func (f *reviewFake) ReloadPending() bool          { return true }

type inboxFake struct {
	name   string
	reads  int
	closed int64
	note   string
}

func (f *inboxFake) Network() string { return f.name }
func (f *inboxFake) OpenChatReports(context.Context, int64, int) ([]protocol.ChatReport, error) {
	f.reads++
	return []protocol.ChatReport{{ID: 53, Handle: "Target", Reporter: "Source", Room: "lobby", CreatedAt: time.Now(), Lines: []protocol.ChatReportLine{{At: time.Now(), Text: "hidden |12text"}}}}, nil
}
func (f *inboxFake) CloseChatReport(_ context.Context, id int64, note string) error {
	f.closed = id
	f.note = note
	return nil
}

func reportSession(t *testing.T, level int, input string, boxes ...ReportInbox) string {
	t.Helper()
	fake := &reviewFake{boxes: boxes}
	fake.nets = []CentralNetworkInfo{{Network: "pilot", Enabled: true, Supported: true, Alerts: CentralAlertInfo{PostSetup: "Check NAL"}}}
	e := &MenuExecutor{V3NetCentral: fake, RootConfigPath: t.TempDir()}
	e.serverCfg.Store(&config.ServerConfig{SysOpLevel: 240})
	ts := newTestSession(input)
	c := &cmdCtx{e: e, s: ts, terminal: newTestTerminal(ts), currentUser: &user.User{Handle: "Jane", AccessLevel: level}, outputMode: ansi.OutputModeUTF8, termWidth: 80, termHeight: 24}
	if _, _, err := runV3NetCentral(c, ""); err != nil {
		t.Fatal(err)
	}
	return ts.output()
}
func TestReportScreenDeniesBelowSysOpEvenWithDirectKey(t *testing.T) {
	f := &inboxFake{name: "pilot"}
	out := reportSession(t, 239, "r\rs\r\rq\r", f)
	if f.reads != 0 || strings.Contains(out, "review and close") || strings.Contains(out, "queued until") || strings.Contains(out, "Check NAL") {
		t.Fatal("staff functions exposed")
	}
	out = reportSession(t, 240, "s\r\rq\r", f)
	if !strings.Contains(out, "queued until") || !strings.Contains(out, "Check NAL") {
		t.Fatalf("missing setup guidance: %q", out)
	}
}
func TestReportScreenRequiresReviewAndPositiveConfirmationOnSelectedNetwork(t *testing.T) {
	a, b := &inboxFake{name: "first"}, &inboxFake{name: "second"}
	for _, cancel := range []string{"\r", "note\rn\r", "note\r\r"} {
		reportSession(t, 240, "r\r2\r53\rc\r"+cancel+"q\rq\r", a, b)
		if b.closed != 0 {
			t.Fatal("cancelled report closed")
		}
	}
	out := reportSession(t, 240, "r\r2\r53\rc\rchecked\ry\rq\r", a, b)
	if a.reads != 0 || b.closed != 53 || b.note != "checked" || !strings.Contains(out, "PRIVATE") || !strings.Contains(out, "hidden |12text") || !strings.Contains(out, "Closed report #53 on second") {
		t.Fatalf("wrong closure: %+v %+v %q", a, b, out)
	}
}

type pagedInbox struct {
	inboxFake
	cursors []int64
}

func (f *pagedInbox) OpenChatReports(_ context.Context, after int64, limit int) ([]protocol.ChatReport, error) {
	f.cursors = append(f.cursors, after)
	var list []protocol.ChatReport
	for i := after + 1; i <= 16 && len(list) < limit; i++ {
		list = append(list, protocol.ChatReport{ID: i, Handle: "Caller", Room: "lobby"})
	}
	return list, nil
}

func TestReportsNextPageDoesNotSkipLookaheadOrCloseWrongID(t *testing.T) {
	f := &pagedInbox{inboxFake: inboxFake{name: "pilot"}}
	out := reportSession(t, 240, "r\rn\rp\rn\r16\rc\rchecked\ry\rq\r", f)
	if !slices.Equal(f.cursors, []int64{0, 15, 0, 15}) || f.closed != 16 || !strings.Contains(out, "Page 2") {
		t.Fatalf("cursors %v closed %d", f.cursors, f.closed)
	}
}

func TestPendingReloadVisibleBeforeFirstCentralSubscriptionIsEnabled(t *testing.T) {
	fake := &reviewFake{}
	fake.nets = []CentralNetworkInfo{{Network: "pilot"}}
	out := runCentralScreen(t, fake, "s\r\rq\r", func(c *cmdCtx, args string) (*user.User, string, error) {
		c.e.serverCfg.Store(&config.ServerConfig{SysOpLevel: 240})
		c.currentUser.AccessLevel = 240
		return runV3NetCentral(c, args)
	}, "")
	if !strings.Contains(out, "queued until all callers disconnect") {
		t.Fatalf("pending reload hidden: %q", out)
	}
}
