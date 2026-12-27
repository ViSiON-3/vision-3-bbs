package menu

import (
	"fmt"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/session"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

func runTerminalInfo(c *cmdCtx, _ string) (*user.User, string, error) {
	fields := c.e.terminalFields(c.nodeNumber)
	keys := session.TerminalKeys()
	width := max(32, c.termWidth-1)
	perPage := max(1, c.termHeight-5)
	for len(keys) > 0 {
		var out strings.Builder
		out.WriteString("\x1b[2J\x1b[H|11Terminal capabilities|07\r\n1 = yes   0 = no   - = unknown\r\n")
		n := min(len(keys), perPage)
		for _, key := range keys[:n] {
			value := fields[key]
			if value == "" {
				value = "-"
			}
			fmt.Fprintf(&out, "|07%-20s |15%.*s|07\r\n", key, width-21, value)
		}
		if err := c.e.writeString(c.terminal, c.outputMode, out.String()); err != nil {
			return c.currentUser, "", err
		}
		c.e.holdScreen(c.s, c.terminal, c.outputMode, c.termWidth, c.termHeight)
		keys = keys[n:]
	}
	return c.currentUser, "", nil
}
