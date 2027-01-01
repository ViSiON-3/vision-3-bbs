package menu

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gliderlabs/ssh"
	"golang.org/x/term"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// Saving a message to the caller's computer from the reader (W): ViSiON/2's
// &B. The message goes out as a plain text file over the caller's choice of
// transfer protocol.

var notInFileName = regexp.MustCompile(`[^A-Za-z0-9-]+`)

// messageFileName is the name a message is saved under: its area's tag and its
// number.
func messageFileName(areaTag string, msgNum int) string {
	name := strings.Trim(notInFileName.ReplaceAllString(areaTag, "_"), "_-")
	if name == "" {
		name = "message"
	}
	return fmt.Sprintf("%s-%d.txt", name, msgNum)
}

// plainText is s without colour codes.
func plainText(s string) string {
	return ansi.StripAnsi(string(ansi.ReplaceColorPipeCodes([]byte(s))))
}

// messageFileText is msg as a text file: who wrote it to whom, as the reader's
// header shows it, then its text without colours. Long lines are left for the
// caller's own viewer to wrap; ANSI art is drawn first, so its rows are where
// the reader shows them. It is in the character set of the caller's terminal,
// with the CR LF line ends every system reads.
func messageFileText(msg *message.DisplayMessage, board, areaName string, mode ansi.OutputMode) []byte {
	from, to := bodyAsUTF8(msg.From, msg.Charset), bodyAsUTF8(mailTo(msg), msg.Charset)
	if msg.OrigAddr != "" {
		from = buildNameWithAddr(from, msg.OrigAddr)
	}
	if msg.DestAddr != "" {
		to = buildNameWithAddr(to, msg.DestAddr)
	}
	lines := []string{
		board, "",
		"Area: " + areaName,
		fmt.Sprintf(" Msg: #%d", msg.MsgNum),
		"Date: " + boardTime(msg.DateTime).Format("Mon Jan 2, 2006 3:04 pm"),
		"From: " + from,
		"  To: " + to,
		"Subj: " + bodyAsUTF8(msg.Subject, msg.Charset),
		strings.Repeat("-", 79), "",
	}
	for i, line := range lines {
		lines[i] = ansi.DropControls(plainText(line))
	}

	// Colours go before the art is drawn: a code left in would take up columns.
	body := string(ansi.ReplaceColorPipeCodes([]byte(bodyForDisplay(msg.Body, msg.Charset))))
	var rows []string
	if detectAnsiArtInMessage(body) {
		rows = ansi.RenderANSIArtToLines(body, ansi.ArtWidth, 500)
	} else {
		body = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(dropTruncatedEscapes(body))
		rows = strings.Split(body, "\n")
	}
	for _, row := range rows {
		lines = append(lines, strings.TrimRight(ansi.StripAnsi(row), " "))
	}
	text := strings.TrimRight(strings.Join(lines, "\r\n"), "\r\n") + "\r\n"
	if mode == ansi.OutputModeCP437 {
		text = toCP437Safe(text)
	}
	return []byte(text)
}

// saveMessage sends msg, which the reader is showing, to the caller as a text
// file. The session's InputHandler is another one afterwards. It returns an
// error reading the caller's choice of protocol.
func (e *MenuExecutor) saveMessage(s ssh.Session, terminal *term.Terminal, currentUser *user.User, nodeNumber int,
	outputMode ansi.OutputMode, areaTag, areaName string, msg *message.DisplayMessage, termHeight int) error {
	notice := func(text string) { e.showReaderNotice(terminal, outputMode, text, termHeight) }

	proto, ok, err := e.selectTransferProtocol(s, terminal, outputMode)
	if errors.Is(err, errNoTransferProtocols) || errors.Is(err, errWebTransfer) {
		notice("|01" + protocolSelectionErrorText(err) + "|07")
		return nil
	}
	if err != nil || !ok {
		return err
	}

	dir, err := os.MkdirTemp("", "msgsave-*")
	if err != nil {
		slog.Error("save message: no temp directory", "node", nodeNumber, "error", err)
		notice("|01Could not prepare the file.|07")
		return nil
	}
	defer func() { _ = os.RemoveAll(dir) }() // best-effort temp cleanup
	path := filepath.Join(dir, messageFileName(areaTag, msg.MsgNum))
	if err := os.WriteFile(path, messageFileText(msg, e.GetServerConfig().BoardName, areaName, outputMode), 0o600); err != nil {
		slog.Error("save message: write", "node", nodeNumber, "error", err)
		notice("|01Could not prepare the file.|07")
		return nil
	}
	if sent, _ := e.runTransferSend(s, terminal, proto, []string{path}, nil, outputMode, nodeNumber, nil); sent == 0 {
		notice("|01The message was not saved.|07")
		return nil
	}
	slog.Info("message saved to file", "node", nodeNumber, "handle", currentUser.Handle, "area", areaTag, "msg", msg.MsgNum)
	notice(fmt.Sprintf("|07Message saved as |15%s|07.", filepath.Base(path)))
	return nil
}
