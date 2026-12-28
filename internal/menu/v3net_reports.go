package menu

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

// ReportInbox binds review and closure to the same subscribed hub.
// The hub authorizes the board on every request. The menu authorizes the user.
type ReportInbox interface {
	Network() string
	OpenChatReports(context.Context) ([]protocol.ChatReport, error)
	CloseChatReport(context.Context, int64, string) error
}

type centralStaff interface {
	ReportInboxes() []ReportInbox
	ReloadPending() bool
}

func centralStaffFor(c *cmdCtx) centralStaff {
	if c.e.GetServerConfig().SysOpLevel <= 0 || !c.e.isSysOpOrAbove(c.currentUser) {
		return nil
	}
	staff, _ := c.e.V3NetCentral.(centralStaff)
	return staff
}

func reportScreen(c *cmdCtx, title, body, prompt string) (string, error) {
	screen := centralHeader(title, c.termWidth) + string(ansi.ReplacePipeCodes([]byte(body+"|07\r\n")))
	if err := terminalio.WriteProcessedBytes(c.terminal, []byte(screen), c.outputMode); err != nil {
		return "", err
	}
	line, _, err := v3netPromptLine(c.s, c.terminal, c.outputMode, prompt)
	return line, err
}

func reviewReports(c *cmdCtx) (string, error) {
	staff := centralStaffFor(c)
	if staff == nil {
		return "", nil
	}
	boxes := staff.ReportInboxes()
	if len(boxes) == 0 {
		return "No chat report inbox available.", nil
	}
	box := boxes[0]
	if len(boxes) > 1 {
		var b strings.Builder
		for i, x := range boxes {
			fmt.Fprintf(&b, "  |11%d |07%s\r\n", i+1, v3netText(x.Network()))
		}
		line, err := reportScreen(c, "Chat reports", b.String(), "Network number (Enter cancels): ")
		if err != nil || line == "" {
			return "", err
		}
		n, err := strconv.Atoi(line)
		if err != nil || n < 1 || n > len(boxes) {
			return "Invalid network number.", nil
		}
		box = boxes[n-1]
	}
	return browseReports(c, box)
}

func browseReports(c *cmdCtx, box ReportInbox) (string, error) {
	title := "Reports / " + v3netText(box.Network())
	page := max(1, c.termHeight-9)
	start := 0
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		list, err := box.OpenChatReports(ctx)
		cancel()
		if err != nil {
			return "|04" + v3netText(err.Error()) + "|07", nil
		}
		if len(list) == 0 {
			return "No open reports on " + v3netText(box.Network()) + ".", nil
		}
		start = min(start, (len(list)-1)/page*page)
		end := min(start+page, len(list))
		var b strings.Builder
		fmt.Fprintf(&b, "  |07Open %d-%d of %d   |08UTC                Reported caller|07\r\n", start+1, end, len(list))
		for _, r := range list[start:end] {
			fmt.Fprintf(&b, "  |11#%-7d |07%s  %s\r\n", r.ID, r.CreatedAt.UTC().Format("2006-01-02 15:04"), v3netClip(r.Handle+"@"+r.Node, max(1, c.termWidth-31)))
		}
		line, err := reportScreen(c, title, b.String(), "Report ID, [N]ext, [P]rev, [R]efresh, [Q]uit: ")
		if err != nil {
			return "", err
		}
		switch strings.ToUpper(line) {
		case "Q", "":
			return "", nil
		case "N":
			if end < len(list) {
				start = end
			}
		case "P":
			start = max(0, start-page)
		case "R":
			continue
		default:
			id, _ := strconv.ParseInt(line, 10, 64)
			for _, r := range list[start:end] {
				if id == r.ID {
					result, err := reviewReport(c, box, r)
					if result != "" || err != nil {
						return result, err
					}
					break
				}
			}
		}
	}
}

func reviewReport(c *cmdCtx, box ReportInbox, r protocol.ChatReport) (string, error) {
	title := fmt.Sprintf("Report #%d / %s", r.ID, v3netText(box.Network()))
	rows := []string{"|14Caller-supplied evidence. May include private messages.|07", r.CreatedAt.UTC().Format(time.RFC3339)}
	for _, line := range reportLines(r) {
		rows = append(rows, wrapPipeText(line, max(1, c.termWidth-2), "", 0, c.outputMode)...)
	}
	page := max(1, c.termHeight-7)
	for len(rows) > page {
		line, err := reportScreen(c, title, strings.Join(rows[:page], "\r\n"), "Enter for more, Q to go back: ")
		if err != nil || line != "" {
			return "", err
		}
		rows = rows[page:]
	}
	line, err := reportScreen(c, title, strings.Join(rows, "\r\n"), "[C]lose report or Enter to go back: ")
	if err != nil || !strings.EqualFold(line, "c") {
		return "", err
	}
	note, _, err := v3netPromptLine(c.s, c.terminal, c.outputMode, "Closure note (1-240 characters, Enter cancels): ")
	if err != nil || note == "" {
		return "", err
	}
	if utf8.RuneCountInString(note) > 240 || strings.ContainsFunc(note, unicode.IsControl) {
		return "Invalid note. Report left open.", nil
	}
	yes, err := reportScreen(c, title, "About "+v3netText(r.Handle+"@"+r.Node)+"\r\nNote: "+v3netText(note)+"\r\nNo sanction will be applied.", "Close this report? [y/N] ")
	if err != nil || !strings.EqualFold(yes, "y") {
		return "", err
	}
	if centralStaffFor(c) == nil {
		return "SysOp access required.", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := box.CloseChatReport(ctx, r.ID, note); err != nil {
		return "|04" + v3netText(err.Error()) + "|07", nil
	}
	return fmt.Sprintf("Closed report #%d on %s.", r.ID, v3netText(box.Network())), nil
}
