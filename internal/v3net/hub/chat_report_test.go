package hub

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/keystore"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func TestChatReportAccessRoutingAndRetention(t *testing.T) {
	h, ts, op, from := softwareHub(t)
	coord := loadTestKeystore(t, "coord.key")
	target := loadTestKeystore(t, "target.key")
	for _, k := range []*keystore.Keystore{coord, from, target} {
		registerLeaf(t, ts, k)
	}
	if err := h.nalStore.Put("testnet", &protocol.NAL{Network: "testnet", CoordNodeID: coord.NodeID(), Areas: []protocol.Area{{Tag: "gen.test", ManagerNodeID: from.NodeID()}}}); err != nil {
		t.Fatal(err)
	}
	base := ts.URL + "/v3net/v1/testnet/chat/report"
	stream, cancel := h.broadcaster.subscribe("testnet", target.NodeID())
	defer cancel()
	other, stop := h.broadcaster.subscribe("testnet", from.NodeID())
	defer stop()
	unrelated, cancelOther := h.broadcaster.subscribe("testnet", coord.NodeID())
	defer cancelOther()
	report := protocol.ChatReport{Reporter: "Alice", ReporterNode: op.NodeID(), Network: "foreign", Handle: "Bob", Node: target.NodeID(), Room: "lobby", Reason: "spam", Lines: []protocol.ChatReportLine{{Text: "private", At: time.Now().UTC()}}}
	post := func(want int) {
		t.Helper()
		raw, _ := json.Marshal(report)
		if got := sendSigned(t, from, "POST", base, string(raw), nil); got != want {
			t.Fatalf("post %d, want %d", got, want)
		}
	}
	req, err := http.Post(base, "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Body.Close()
	if req.StatusCode/100 == 2 {
		t.Fatal("accepted unsigned report")
	}
	report.Reason = strings.Repeat("a", 241)
	post(400)
	report.Reason = "spam"
	report.Lines[0].Text = strings.Repeat("é", 1024)
	post(400)
	report.Lines[0].Text = "private"
	post(204)
	ev := waitEvent(t, stream, protocol.EventChatReport)
	var got protocol.ChatReport
	if json.Unmarshal(ev.Data, &got) != nil || got.Network != "testnet" || got.ReporterNode != from.NodeID() || got.ID <= 0 || got.Lines[0].Text != "private" {
		t.Fatalf("event %s", ev.Data)
	}
	select {
	case <-unrelated:
		t.Fatal("sent private evidence to unrelated stream")
	case <-other:
		t.Fatal("report sent back to source stream")
	default:
	}
	closeURL := fmt.Sprintf("%ss/%d/close", base, got.ID)
	note := `{"note":"reviewed"}`
	for _, k := range []*keystore.Keystore{from, target} {
		if sendSigned(t, k, "GET", base+"s", "", nil) != 403 || sendSigned(t, k, "POST", closeURL, note, nil) != 403 {
			t.Fatal("subscriber or area manager gained report access")
		}
	}
	var list []protocol.ChatReport
	if sendSigned(t, op, "GET", base+"s", "", &list) != 200 || len(list) != 1 || list[0].ID != got.ID {
		t.Fatalf("operator list %+v", list)
	}
	if sendSigned(t, coord, "POST", closeURL, "{}", nil) != 400 || sendSigned(t, coord, "POST", closeURL, note, nil) != 204 || sendSigned(t, coord, "POST", closeURL, note, nil) != 404 {
		t.Fatal("closure statuses")
	}
	if sendSigned(t, coord, "GET", base+"s", "", &list) != 200 || len(list) != 0 {
		t.Fatal("closed report listed")
	}
	report.Reporter = "ALICE"
	report.Handle = "bob"
	post(429)
	if _, err := h.db.Exec("UPDATE chat_reports SET created=created-3601"); err != nil {
		t.Fatal(err)
	}
	post(204)
	if _, err := h.db.Exec("UPDATE chat_reports SET created=created-? WHERE closed IS NOT NULL", int(reportRetention.Seconds())); err != nil {
		t.Fatal(err)
	}
	if err := h.chatStore.prune(); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := h.db.QueryRow("SELECT count(*) FROM chat_reports").Scan(&count); err != nil || count != 1 {
		t.Fatalf("retained %d: %v", count, err)
	}
}

func TestChatReportHourlyQuotas(t *testing.T) {
	_, ts, op, from := softwareHub(t)
	registerLeaf(t, ts, from)
	for i := 0; i < 5; i++ {
		for j := 0; j < 6; j++ {
			body := fmt.Sprintf(`{"reporter":"caller%d","handle":"target%d","node":%q,"room":"lobby"}`, i, j, op.NodeID())
			want := 204
			if i == 4 || j == 5 {
				want = 429
			}
			if got := sendSigned(t, from, "POST", ts.URL+"/v3net/v1/testnet/chat/report", body, nil); got != want {
				t.Fatalf("caller %d target %d: %d, want %d", i, j, got, want)
			}
		}
	}
}

func TestChatReportsPageBeyondSignedResponseLimit(t *testing.T) {
	h, ts, op, _ := softwareHub(t)
	base := ts.URL + "/v3net/v1/testnet/chat/reports"
	now := time.Now().UTC()
	raw, err := json.Marshal(protocol.ChatReport{Network: "testnet", ReporterNode: op.NodeID(), Reporter: "Sam", Handle: "Lee", Node: "0123456789abcdef", Room: "lobby", CreatedAt: now, Lines: []protocol.ChatReportLine{{At: now, Text: strings.Repeat("a", 1900)}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(`WITH RECURSIVE seq(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM seq WHERE i<4500)
 INSERT INTO chat_reports(network,source,reporter,target,handle,created,payload)
 SELECT 'testnet',?,'Sam','0123456789abcdef','Lee',?,? FROM seq`, op.NodeID(), now.Unix(), raw); err != nil {
		t.Fatal(err)
	}
	var list []protocol.ChatReport
	if code := sendSigned(t, op, "GET", base+"?after=4498&limit=1", "", &list); code != 200 || len(list) != 1 || list[0].ID != 4499 {
		t.Fatalf("tail page returned %d reports (status %d)", len(list), code)
	}
	if code := sendSigned(t, op, "POST", base+"/4499/close", `{"note":"checked"}`, nil); code != 204 {
		t.Fatal(code)
	}
	if code := sendSigned(t, op, "GET", base+"?after=4498&limit=1", "", &list); code != 200 || len(list) != 1 || list[0].ID != 4500 {
		t.Fatal("closed report remained on page")
	}
	for _, q := range []string{"?after=-1&limit=2", "?limit=0", "?limit=101", "?after=1"} {
		if code := sendSigned(t, op, "GET", base+q, "", nil); code != 400 {
			t.Errorf("%s: %d", q, code)
		}
	}
}
