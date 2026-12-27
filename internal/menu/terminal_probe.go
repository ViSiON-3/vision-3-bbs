package menu

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gliderlabs/ssh"

	"github.com/ViSiON-3/vision-3-bbs/internal/session"
)

// The trailing cursor report fences each batch, including queries the terminal
// ignores. Only send APC strings to identified CTerm clients: some terminals
// display the contents of an unknown APC as text.
const (
	identifyTerminal = "\x1b[0c\x1b[!_\r\x1b[6n"
	queryCTerm       = "\x1b[<0c\x1b[=3n\x1b_SyncTERM:Q;JXL\x1b\\\x1b_SyncTERM:Q;libsndfile\x1b\\\x1b[6n"
)

var (
	cursorReply     = regexp.MustCompile("^\x1b\\[[0-9]{1,5};[0-9]{1,5}R$")
	ripReply        = regexp.MustCompile("^RIPSCRIP([0-9]{2})([0-9]{2})[0-9]{2}$")
	ctermReply      = regexp.MustCompile("^\x1b\\[=67;84;101;114;109;([0-9]{1,5});([0-9]{1,5})(;[0-9]{1,5})?c$")
	attributesReply = regexp.MustCompile("^\x1b\\[([?<])([0-9]{1,5}(;[0-9]{1,5})*)c$")
	cellReply       = regexp.MustCompile("^\x1b\\[=3;([0-9]{1,4});([0-9]{1,4})n$")
)

// ProbeTerminalCapabilities queries a PTY once at login. Both rounds share
// one deadline and a byte limit so a silent client or a paste cannot stall login.
func ProbeTerminalCapabilities(s ssh.Session, timeout time.Duration) session.TerminalCapabilities {
	var caps session.TerminalCapabilities
	stop := make(chan struct{})
	timer := time.AfterFunc(timeout, func() { close(stop) })
	defer timer.Stop()
	ih := getSessionIH(s)
	defer handOffSessionIH(s)
	var keys []byte
	defer func() { ih.ReturnInput(keys) }()
	for _, query := range []string{identifyTerminal, queryCTerm} {
		if query == queryCTerm && caps.CTerm == "" {
			break
		}
		if _, err := s.Write([]byte(query)); err != nil {
			break
		}
		start := -1
		for n := 0; n < 4096; n++ {
			b, err := ih.ReadByteUntil(stop)
			if err != nil {
				return caps
			}
			if b == 27 {
				start = len(keys)
			}
			keys = append(keys, b)
			if i := len(keys) - 14; query == identifyTerminal && i >= 0 && keys[i] == 'R' && consumeTerminalReply(&caps, keys[i:], false) {
				keys = keys[:i]
				start = -1
				continue
			}
			if start < 0 {
				continue
			}
			seq := keys[start:]
			if len(seq) > 256 {
				start = -1
				continue
			}
			if b == 'R' && cursorReply.Match(seq) {
				keys = keys[:start]
				break
			}
			if b == 'c' || b == 'n' {
				if consumeTerminalReply(&caps, seq, query == queryCTerm) {
					keys = keys[:start]
					start = -1
				}
			}
		}
	}
	return caps
}

// consumeTerminalReply accepts only the response grammars of the current batch.
// See Synchronet src/conio/cterm.adoc and src/syncterm/ripper.c.
func consumeTerminalReply(c *session.TerminalCapabilities, seq []byte, extended bool) bool {
	if !extended {
		if m := ripReply.FindSubmatch(seq); m != nil {
			major, _ := strconv.Atoi(string(m[1]))
			c.RIP = fmt.Sprintf("%d.%s", major, m[2])
			return true
		}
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
	case "\x1b[=1;1-n", "\x1b[=1;0-n":
		c.JXL = bytes.HasSuffix(seq, []byte("1-n"))
	case "\x1b[=7;100;1n", "\x1b[=7;100;0n":
		c.Sound = seq[len(seq)-2] == '1'
	default:
		return false
	}
	return true
}
