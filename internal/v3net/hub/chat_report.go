package hub

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

const reportRetention = 30 * 24 * time.Hour

func (h *Hub) handleChatReport(w http.ResponseWriter, r *http.Request, network string) {
	var report protocol.ChatReport
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&report); err != nil {
		jsonError(w, "invalid report", 400)
		return
	}
	report.Network, report.ReporterNode = network, r.Header.Get(headerNodeID)
	report.ID, report.CreatedAt = 0, time.Now().UTC()
	if err := report.Validate(); err != nil {
		jsonError(w, err.Error(), 400)
		return
	}
	if h.subscribers.Get(report.Node, network) == nil && report.Node != h.cfg.Keystore.NodeID() {
		jsonError(w, "unknown target board", 404)
		return
	}
	raw, err := json.Marshal(report)
	if err != nil {
		jsonError(w, "invalid report", 400)
		return
	}
	// Count and insert in one SQLite statement. Closing a report does not
	// restore its quota, and a restart does not reset the rolling hour.
	result, err := h.db.Exec(`INSERT INTO chat_reports(network,source,reporter,target,handle,created,payload)
 SELECT ?1,?2,?3,?4,?5,?6,?7 WHERE (
   SELECT count(*)<20 AND count(*) FILTER(WHERE reporter=?3)<5
   AND count(*) FILTER(WHERE reporter=?3 AND target=?4 AND handle=?5)=0
   FROM chat_reports WHERE network=?1 AND source=?2 AND created>?8
 )`,
		network, report.ReporterNode, strings.ToLower(strings.TrimSpace(report.Reporter)),
		report.Node, strings.ToLower(strings.TrimSpace(report.Handle)), report.CreatedAt.Unix(),
		string(raw), report.CreatedAt.Add(-time.Hour).Unix())
	if err != nil {
		jsonError(w, "cannot store report", 500)
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		jsonError(w, "hourly chat report limit reached", 429)
		return
	}
	report.ID, _ = result.LastInsertId()
	slog.Info("network chat report", "network", network, "id", report.ID, "source", report.ReporterNode, "target", report.Node)
	if report.Node != report.ReporterNode {
		ev, _ := protocol.NewEvent(protocol.EventChatReport, report)
		h.broadcaster.publishToNode(network, report.Node, ev)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Hub) handleChatReports(w http.ResponseWriter, r *http.Request, network, path string) {
	node := r.Header.Get(headerNodeID)
	if allowed, _ := h.chatRole(network, node); !allowed {
		jsonError(w, "operator or coordinator required", 403)
		return
	}
	cutoff := time.Now().Add(-reportRetention).Unix()
	if r.Method == http.MethodGet {
		// Requests without pagination retain the original API for older clients.
		var after int64
		limit := -1
		q := r.URL.Query()
		if q.Has("limit") || q.Has("after") {
			var err error
			limit, err = strconv.Atoi(q.Get("limit"))
			if err != nil || limit < 1 || limit > 100 {
				jsonError(w, "limit must be 1-100", 400)
				return
			}
			if q.Has("after") {
				after, err = strconv.ParseInt(q.Get("after"), 10, 64)
				if err != nil || after < 0 {
					jsonError(w, "invalid report cursor", 400)
					return
				}
			}
		}
		rows, err := h.db.Query("SELECT id,payload FROM chat_reports WHERE network=? AND closed IS NULL AND created>? AND id>? ORDER BY id LIMIT ?", network, cutoff, after, limit)
		if err != nil {
			jsonError(w, "cannot read reports", 500)
			return
		}
		defer func() { _ = rows.Close() }()
		reports := []protocol.ChatReport{}
		for rows.Next() {
			var raw []byte
			var id int64
			var report protocol.ChatReport
			if rows.Scan(&id, &raw) != nil || json.Unmarshal(raw, &report) != nil {
				jsonError(w, "invalid stored report", 500)
				return
			}
			report.ID = id
			reports = append(reports, report)
		}
		if rows.Err() != nil {
			jsonError(w, "cannot read reports", 500)
			return
		}
		writeJSON(w, 200, reports)
		return
	}
	id, err := strconv.ParseInt(strings.TrimSuffix(path, "/close"), 10, 64)
	var body struct {
		Note string `json:"note"`
	}
	if err != nil || id <= 0 || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil ||
		strings.TrimSpace(body.Note) == "" || utf8.RuneCountInString(body.Note) > 240 ||
		strings.ContainsFunc(body.Note, unicode.IsControl) {
		jsonError(w, "valid report ID and closure note required (up to 240 characters)", 400)
		return
	}
	res, err := h.db.Exec(`UPDATE chat_reports SET closed=?,closed_by=?,note=?
 WHERE network=? AND id=? AND created>? AND closed IS NULL`,
		time.Now().Unix(), node, body.Note, network, id, cutoff)
	if err != nil {
		jsonError(w, "cannot close report", 500)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		jsonError(w, "open report not found", 404)
		return
	}
	slog.Info("network chat report closed", "network", network, "id", id, "by", node)
	w.WriteHeader(http.StatusNoContent)
}
