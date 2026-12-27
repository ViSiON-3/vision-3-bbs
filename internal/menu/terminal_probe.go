package menu

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gliderlabs/ssh"

	"github.com/ViSiON-3/vision-3-bbs/internal/session"
)

// Home fits even a one-row PTY. Modified F3 sequences look like reports
// for row 1 but have a modifier parameter of at least 2, never column 1.
const (
	cursorFence      = "\x1b[s\x1b[H\x1b[6n\x1b[u"
	identifyTerminal = "\x1b[0c\x1b[!_\r" + cursorFence
	queryCTerm       = "\x1b[<0c\x1b[=3n\x1b_SyncTERM:Q;JXL\x1b\\\x1b_SyncTERM:Q;libsndfile\x1b\\" + cursorFence
)

var (
	ripReply        = regexp.MustCompile("^RIPSCRIP([0-9]{2})([0-9]{2})[0-9]{2}$")
	ctermReply      = regexp.MustCompile("^\x1b\\[=67;84;101;114;109;([0-9]{1,5});([0-9]{1,5})(;[0-9]{1,5})?c$")
	attributesReply = regexp.MustCompile("^\x1b\\[([?<])([0-9]{1,5}(;[0-9]{1,5})*)c$")
	cellReply       = regexp.MustCompile("^\x1b\\[=3;([0-9]{1,4});([0-9]{1,4})n$")
)

// ProbeTerminalCapabilities queries a PTY once at login. Both rounds share
// one deadline and a byte limit so a silent client or a paste cannot stall login.
func ProbeTerminalCapabilities(s ssh.Session, timeout time.Duration) session.TerminalCapabilities {
	var caps session.TerminalCapabilities
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	send := func(query string) bool {
		if ctx.Err() != nil {
			return false
		}
		_, err := s.Write([]byte(query))
		return err == nil
	}
	if !send(identifyTerminal) {
		return caps
	}
	ih := getSessionIH(s)
	defer handOffSessionIH(s)
	var keys []byte
	defer func() { ih.ReturnInput(keys) }()
	stop := ctx.Done()
	extended, settling := false, false
	start, contiguous := -1, 0
	for n := 0; n < 4096; n++ {
		b, err := ih.ReadByteUntil(stop)
		if err != nil {
			break
		}
		if b == 27 {
			start = len(keys)
		}
		keys = append(keys, b)
		// A RIP reply has no escape prefix. Never join caller input across a
		// removed report, even if the resulting bytes spell a valid version.
		if i := len(keys) - len("RIPSCRIP000000"); i >= contiguous && keys[i] == 'R' {
			if m := ripReply.FindSubmatch(keys[i:]); m != nil {
				major, _ := strconv.Atoi(string(m[1]))
				caps.RIP = fmt.Sprintf("%d.%s", major, m[2])
				keys = keys[:i]
				start, contiguous = -1, i
				if settling {
					break
				}
				continue
			}
		}
		if start < 0 || len(keys)-start > 256 {
			continue
		}
		seq := keys[start:]
		if string(seq) == "\x1b[1;1R" && !settling {
			keys = keys[:start]
			start, contiguous = -1, len(keys)
			// Other terminals can display the contents of an unknown APC.
			if !extended && caps.CTerm != "" {
				if !send(queryCTerm) {
					break
				}
				extended = true
				continue
			}
			if caps.RIP != "" {
				break
			}
			// RIPtel can reply after the cursor report. Allow a short grace
			// period without extending the overall login deadline.
			grace, finish := context.WithTimeout(ctx, 150*time.Millisecond)
			defer finish()
			stop = grace.Done()
			settling = true
			continue
		}
		if (b == 'c' || b == 'n') && consumeTerminalReply(&caps, seq, extended) {
			keys = keys[:start]
			start, contiguous = -1, len(keys)
		}
	}
	return caps
}

// consumeTerminalReply accepts only the response grammars of the current batch.
// See Synchronet src/conio/cterm.adoc and src/syncterm/ripper.c.
func consumeTerminalReply(c *session.TerminalCapabilities, seq []byte, extended bool) bool {
	if !extended {
		if m := ctermReply.FindSubmatch(seq); m != nil {
			c.CTerm = string(m[1]) + "." + string(m[2]) + strings.ReplaceAll(string(m[3]), ";", ".")
			return true
		}
	}
	if m := attributesReply.FindSubmatch(seq); m != nil {
		parts := strings.Split(string(m[2]), ";")
		if !extended && m[1][0] == '?' {
			// The first DA1 parameter identifies the terminal class.
			for _, p := range parts[1:] {
				if p == "4" {
					c.Sixel = true
				}
			}
			return true
		}
		if !extended || c.CTerm == "" || m[1][0] != '<' || parts[0] != "0" {
			return false
		}
		version := strings.Split(c.CTerm, ".")
		major, _ := strconv.Atoi(version[0])
		minor, _ := strconv.Atoi(version[1])
		for _, p := range parts[1:] {
			switch p {
			case "1":
				c.Fonts = true
			case "2":
				c.BrightBG = true
			case "3":
				c.Palette = true
			case "4":
				c.Sixel = true
				c.PPM = major > 1 || major == 1 && minor >= 316
			case "5":
				c.FontSelect = true
			case "6":
				c.PaletteExt = true
			case "7":
				c.Mouse = 1
				if major > 1 || major == 1 && minor >= 330 {
					c.Mouse = 2
				}
			case "8":
				c.Evdev = true
			}
		}
		return true
	}
	if !extended {
		return false
	}
	if m := cellReply.FindSubmatch(seq); m != nil {
		c.CellHeight, _ = strconv.Atoi(string(m[1]))
		c.CellWidth, _ = strconv.Atoi(string(m[2]))
		return true
	}
	switch string(seq) {
	case "\x1b[=1;1-n":
		c.JXL = session.ProbeYes
	case "\x1b[=1;0-n":
		c.JXL = session.ProbeNo
	case "\x1b[=7;100;1n":
		c.Sound = session.ProbeYes
	case "\x1b[=7;100;0n":
		c.Sound = session.ProbeNo
	default:
		return false
	}
	return true
}
