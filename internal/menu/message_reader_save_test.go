//go:build !windows

package menu

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
)

// W sends the message shown as a text file and comes back to the same message,
// with the keys that follow still read by the reader.
func TestMessageReaderSavesToFile(t *testing.T) {
	tmp := doorcovIsolateTemp(t)
	env := newMsgEnv(t)
	setServerField(env.e, func(c *config.ServerConfig) { c.BoardName = "|12Test|07 Board" })
	env.generalMsgs(2)
	dest := doorcovSendProtocol(t, env, "0")

	s := newDoorcovSession()
	s.whenOutput("Message saved as \x1b[1;37mGENERAL-1.txt", func() { s.send("nW\r") })
	s.whenOutput("Message saved as \x1b[1;37mGENERAL-2.txt", func() { s.send("q") })
	s.send("w\r")
	r := doorcovRun(env, s, env.e.RunRegistry["READMSGS"], env.caller, "")
	if r.err != nil || r.next == "LOGOFF" {
		t.Fatalf("err=%v next=%q\n%s", r.err, r.next, r.text())
	}
	for _, name := range []string{"GENERAL-1.txt", "GENERAL-2.txt"} {
		got, err := os.ReadFile(filepath.Join(dest, name))
		if err != nil {
			t.Fatalf("%s was not sent: %v\n%s", name, err, r.text())
		}
		n := name[len("GENERAL-") : len(name)-len(".txt")]
		for _, want := range []string{"Test Board\r\n", "Area: General Discussion\r\n", " Msg: #" + n + "\r\n", "From: Sysop\r\n",
			"  To: All\r\n", "Subj: subj-" + n + "\r\n", "\r\nsubj-" + n + "-body\r\n"} {
			if !strings.Contains(string(got), want) {
				t.Errorf("%s lacks %q:\n%s", name, want, got)
			}
		}
	}
	if !r.has("GENERAL-1.txt", "Message saved") {
		t.Errorf("the caller was not told:\n%s", r.text())
	}
	if left := doorcovTempLeft(t, tmp); len(left) != 0 {
		t.Errorf("files left in the temp directory: %v", left)
	}
}

// A caller who cancels, or whose transfer fails, is back at the message, and
// one who hangs up is logged off.
func TestMessageReaderSaveNotSent(t *testing.T) {
	for name, tc := range map[string]struct {
		keys, want   string
		none, logoff bool
	}{
		"cancelled":      {keys: "wq\rq", want: "Transfer Protocols:"},
		"transfer fails": {keys: "w\r", want: "FAILED"},
		"no protocols":   {keys: "wq", none: true, want: protocolSelectionErrorText(errNoTransferProtocols)},
		"hangs up":       {keys: "w", want: "Transfer Protocols:", logoff: true},
	} {
		t.Run(name, func(t *testing.T) {
			tmp := doorcovIsolateTemp(t)
			env := newMsgEnv(t)
			env.generalMsgs(1)
			dest := doorcovSendProtocol(t, env, "1")
			if tc.none {
				env.e.SetProtocols(nil)
			}
			s := newDoorcovSession()
			s.whenOutput("was not saved", func() { s.send("q") })
			s.send(tc.keys)
			if tc.logoff {
				s.eof()
			}
			r := doorcovRun(env, s, env.e.RunRegistry["READMSGS"], env.caller, "")
			if r.err != nil || !r.has(tc.want) || r.has("Message saved") {
				t.Errorf("err=%v, want %q and no success in:\n%s", r.err, tc.want, r.text())
			}
			if got := r.next == "LOGOFF"; got != tc.logoff {
				t.Errorf("next = %q", r.next)
			}
			if name == "cancelled" {
				if sent, _ := filepath.Glob(filepath.Join(dest, "*")); len(sent) > 0 {
					t.Errorf("sent %v", sent)
				}
			}
			if left := doorcovTempLeft(t, tmp); len(left) != 0 {
				t.Errorf("files left in the temp directory: %v", left)
			}
		})
	}
}

func TestMessageFileText(t *testing.T) {
	when := time.Date(2026, 10, 2, 15, 4, 0, 0, boardLocation())
	msg := &message.DisplayMessage{
		MsgNum: 7, From: "Zoë", To: "All", Subject: "|12Hi", DateTime: when, OrigAddr: "21:4/158", SenderHandle: "secret",
		Body: "|10Green|07 text\rtwo ║\n\n> quoted\n\x1b[31mred\x1b[0m \x1b]0;title\x07end\n" + strings.Repeat("long ", 40) + "\n",
	}
	utf8Text := string(messageFileText(msg, "Test Board", "Gen", ansi.OutputModeUTF8))
	want := "Test Board\r\n\r\nArea: Gen\r\n Msg: #7\r\nDate: Fri Oct 2, 2026 3:04 pm\r\nFrom: Zoë (21:4/158)\r\n  To: All\r\nSubj: Hi\r\n" +
		strings.Repeat("-", 79) + "\r\n\r\nGreen text\r\ntwo ║\r\n\r\n> quoted\r\nred end\r\n" + strings.TrimSpace(strings.Repeat("long ", 40)) + "\r\n"
	if utf8Text != want {
		t.Errorf("got\n%q\nwant\n%q", utf8Text, want)
	}
	cp437 := string(messageFileText(msg, "Test Board", "Gen", ansi.OutputModeCP437))
	if !strings.Contains(cp437, "From: Zo\x89 (") || !strings.Contains(cp437, "two \xba\r\n") {
		t.Errorf("not CP437: %q", cp437)
	}

	// Art is saved as the rows it draws, not as cursor moves.
	msg.Body = "\x1b[2J\x1b[2;3Hlower\x1b[1;1H\x1b[31mupper"
	if art := string(messageFileText(msg, "B", "Gen", ansi.OutputModeUTF8)); !strings.HasSuffix(art, "\r\nupper\r\n  lower\r\n") {
		t.Errorf("art = %q", art)
	}

	// Colour codes take no columns, so what the cursor lands on is what the
	// reader shows; a code the drawing itself spells out is text.
	msg.Body = "|12ABC\x1b[1;4HD\x1b[2;1H|1\x1b[2;3H2"
	if art := string(messageFileText(msg, "B", "Gen", ansi.OutputModeUTF8)); !strings.HasSuffix(art, "\r\nABCD\r\n|12\r\n") {
		t.Errorf("coloured art = %q", art)
	}
}

func TestMessageFileName(t *testing.T) {
	for tag, want := range map[string]string{
		"GENERAL": "GENERAL-3.txt", "FSX.GEN/../x y": "FSX_GEN_x_y-3.txt", "-rf": "rf-3.txt", "日本": "message-3.txt", "": "message-3.txt",
	} {
		if got := messageFileName(tag, 3); got != want {
			t.Errorf("%q: %q, want %q", tag, got, want)
		}
	}
}
