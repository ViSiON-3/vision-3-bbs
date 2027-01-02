package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/menu"
	"github.com/ViSiON-3/vision-3-bbs/internal/session"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"github.com/ViSiON-3/vision-3-bbs/internal/webterm"
)

// The web terminal's page decodes only UTF-8. A caller who pinned CP437 for
// SyncTERM, or a board started with --output-mode=cp437, must not get CP437
// bytes in the browser at any point of the call, and calling from a browser
// must not change what the caller saved.
func TestWebCallStaysUTF8(t *testing.T) {
	for _, flagMode := range []string{"auto", "cp437"} {
		t.Run(flagMode, func(t *testing.T) {
			startTestBoard(t, flagMode)
			if _, err := userMgr.AddUserWith("secret99", "Retro", "Retro Caller", "Nowhere", func(u *user.User) {
				u.PreferredEncoding = "cp437"
				u.ScreenWidth, u.ScreenHeight = 80, 25
				u.Validated = true
				u.AccessLevel = 100
			}); err != nil {
				t.Fatal(err)
			}

			c := callWebTerminal(t)
			c.expect("Password: ")
			c.send("Retro\r")
			c.expect("Retro") // echoed
			c.send("secret99\r")
			c.expect("FAST LOGIN ART") // drawn after the saved preference is read

			if !utf8.ValidString(c.out) {
				t.Errorf("the browser was sent bytes that are not UTF-8: %q", c.out)
			}
			if !strings.Contains(c.out, "\u2554\u2550\u2557 FAST LOGIN ART") {
				t.Errorf("box drawing in the art after login is not UTF-8: %q", c.out)
			}
			if u, ok := userMgr.GetUser("Retro"); !ok || u.PreferredEncoding != "cp437" {
				t.Errorf("the saved preference changed: %+v", u)
			}
		})
	}
}

// startTestBoard sets the globals sessionHandler runs on to a board with the
// stock strings and a menu set that has only a login prompt and Fast Login.
func startTestBoard(t *testing.T, flagMode string) {
	t.Helper()
	menus := filepath.Join(t.TempDir(), "menus", "v3")
	const box = "\xc9\xcd\xbb " // a double-line box corner in CP437
	for name, content := range map[string]string{
		"mnu/LOGIN.MNU":     `{"CLR": true, "FALLBACK": "LOGIN"}`,
		"cfg/LOGIN.CFG":     `[{"KEYS": "", "CMD": "GOTO:FASTLOGN", "ACS": "*", "HIDDEN": true}]`,
		"ansi/LOGIN.ANS":    box + "LOGIN ART\r\nHandle: |P\r\nPassword: |O\r\n",
		"mnu/FASTLOGN.MNU":  `{"CLR": true}`,
		"cfg/FASTLOGN.CFG":  `[{"KEYS": "1", "CMD": "GOTO:MAIN", "ACS": "*"}]`,
		"ansi/FASTLOGN.ANS": box + "FAST LOGIN ART\r\n",
	} {
		path := filepath.Join(menus, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	oldFlag, oldStrings, oldUsers := outputModeFlag, loadedStrings, userMgr
	oldTracker, oldRegistry, oldExecutor := connectionTracker, sessionRegistry, menuExecutor
	t.Cleanup(func() {
		outputModeFlag, loadedStrings, userMgr = oldFlag, oldStrings, oldUsers
		connectionTracker, sessionRegistry, menuExecutor = oldTracker, oldRegistry, oldExecutor
	})

	templates := filepath.Join("..", "..", "templates", "configs")
	var err error
	if loadedStrings, err = config.LoadStrings(templates); err != nil {
		t.Fatal(err)
	}
	if userMgr, err = user.NewUserManager(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	outputModeFlag = flagMode
	connectionTracker = newRateTracker()
	sessionRegistry = session.NewSessionRegistry()
	menuExecutor = menu.NewExecutor(menus, templates, t.TempDir(), nil, nil, loadedStrings, config.ThemeConfig{},
		config.ServerConfig{DataDir: t.TempDir(), SysOpLevel: 255, CoSysOpLevel: 250}, nil, nil, nil, connectionTracker,
		[]config.LoginItem{{Command: "FASTLOGIN"}}, sessionRegistry, nil)
}

// webCall is a browser on the web terminal.
type webCall struct {
	t   *testing.T
	ctx context.Context
	ws  *websocket.Conn
	out string // everything the board sent
	pos int    // where expect looks from
}

// callWebTerminal opens the web terminal and calls it. The call is over, and
// the session handler back, before the test ends.
func callWebTerminal(t *testing.T) *webCall {
	t.Helper()
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()

	done := make(chan struct{})
	srv, err := webterm.NewServer(webTerminalConfig(config.WebTerminalConfig{Host: "127.0.0.1", Port: port},
		connectionTracker, func(s *webterm.Session) { defer close(done); sessionHandler(s) }))
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.ListenAndServe() }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	c := &webCall{t: t, ctx: ctx}
	for c.ws == nil {
		c.ws, _, err = websocket.Dial(ctx, fmt.Sprintf("ws://127.0.0.1:%d/ws", port), nil)
		if ctx.Err() != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond) // until it listens
	}
	t.Cleanup(func() {
		_ = c.ws.CloseNow()
		_ = srv.Close()
		select {
		case <-done:
		case <-ctx.Done():
			t.Error("the session did not end with the call")
		}
		cancel()
	})
	return c
}

// expect reads until the board has sent text after what was expected before.
func (c *webCall) expect(text string) {
	c.t.Helper()
	for {
		if i := strings.Index(c.out[c.pos:], text); i >= 0 {
			c.pos += i + len(text)
			return
		}
		_, p, err := c.ws.Read(c.ctx)
		if err != nil {
			c.t.Fatalf("waiting for %q: %v; the board sent %q", text, err, c.out)
		}
		c.out += string(p)
	}
}

func (c *webCall) send(keys string) {
	c.t.Helper()
	if err := c.ws.Write(c.ctx, websocket.MessageBinary, []byte(keys)); err != nil {
		c.t.Fatal(err)
	}
}
