package protocol

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/chat"
)

// FeatureChatReports distinguishes report handling from hubs that only enforce sanctions.
const FeatureChatReports = "central.chat_reports"

// EventChatReport delivers a report to the reported caller's board.
const EventChatReport = "chat_report"

// ChatReportLine is a line shown to the reporter. An empty room denotes a private message.
type ChatReportLine struct {
	At   time.Time `json:"at"`
	Room string    `json:"room"`
	Text string    `json:"text"`
}

// ChatReport carries caller-supplied evidence, not verified attribution.
// The hub assigns ID, CreatedAt, Network and ReporterNode on receipt.
type ChatReport struct {
	ID           int64            `json:"id,omitempty"`
	CreatedAt    time.Time        `json:"created_at"`
	Network      string           `json:"network"`
	ReporterNode string           `json:"reporter_node"`
	Reporter     string           `json:"reporter"`
	Node         string           `json:"node"`
	Handle       string           `json:"handle"`
	Room         string           `json:"room"`
	Reason       string           `json:"reason,omitempty"`
	Lines        []ChatReportLine `json:"lines"`
}

// ChatEvidenceFits bounds the entire encoded attachment, including metadata.
func ChatEvidenceFits(lines []ChatReportLine) bool {
	if len(lines) > 10 {
		return false
	}
	raw, err := json.Marshal(lines)
	return err == nil && len(raw) <= 2048
}

// Validate checks report contents before local storage and at the hub.
func (r ChatReport) Validate() error {
	for _, id := range []string{r.Node, r.ReporterNode} {
		if _, err := hex.DecodeString(id); err != nil || len(id) != 16 || id != strings.ToLower(id) {
			return errors.New("invalid board ID")
		}
	}
	for _, name := range []string{r.Handle, r.Reporter} {
		if strings.TrimSpace(name) == "" || strings.Contains(name, "@") || strings.ContainsFunc(name, unicode.IsControl) || utf8.RuneCountInString(name) > 40 {
			return errors.New("invalid caller name")
		}
	}
	if r.Node == r.ReporterNode && strings.EqualFold(r.Handle, r.Reporter) {
		return errors.New("you cannot report yourself")
	}
	if room, err := chat.NormalizeRoom(r.Room); err != nil || room != r.Room {
		return errors.New("invalid report room")
	}
	if utf8.RuneCountInString(r.Reason) > 240 || strings.ContainsFunc(r.Reason, unicode.IsControl) {
		return errors.New("reason must be at most 240 characters without controls")
	}
	if !ChatEvidenceFits(r.Lines) {
		return errors.New("report exceeds 10 lines or 2 KB")
	}
	for _, line := range r.Lines {
		if line.At.IsZero() || strings.ContainsFunc(line.Text, unicode.IsControl) {
			return errors.New("invalid report line")
		}
		if room, err := chat.NormalizeRoom(line.Room); line.Room != "" && (err != nil || room != line.Room) {
			return errors.New("invalid evidence room")
		}
	}
	return nil
}
