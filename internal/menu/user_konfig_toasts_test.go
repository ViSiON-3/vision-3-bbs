package menu

import (
	"strings"
	"testing"

	"golang.org/x/term"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/editor/testterm"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// runToastKonfig drives USERCONFIG on a board with the given toast settings.
func runToastKonfig(t *testing.T, um *user.UserMgr, u *user.User, cfg config.ServerConfig, keys string) *testterm.Term {
	t.Helper()
	screen := testterm.New(80, 24)
	sess := testterm.NewSession(screen, keys)
	t.Cleanup(func() {
		resetSessionIH(sess)
		sessionTermSizes.Delete(sess)
	})
	e := konfigTestExecutor(t)
	e.SetServerConfig(cfg)
	c := &cmdCtx{e: e, s: sess, terminal: term.NewTerminal(sess, ""), userManager: um, currentUser: u,
		nodeNumber: 1, outputMode: ansi.OutputModeUTF8, termWidth: 80, termHeight: 24}
	if _, _, err := runUserKonfig(c, ""); err != nil {
		t.Fatal(err)
	}
	return screen
}

// Each announcement is its own switch, saved as it is flipped, and the
// form's value names what is left on.
func TestKonfigToastChoices(t *testing.T) {
	um, u := newUserConfigTestUser(t)
	all := config.ServerConfig{ToastLogons: true, ToastLogoffs: true, ToastPosts: true}

	screen := runToastKonfig(t, um, u, all, "wo"+keyEsc+"q")
	got := reloadUser(t, um)
	if got.WantsToast(user.ToastLogoff) || !got.WantsToast(user.ToastLogon) || !got.WantsToast(user.ToastPost) {
		t.Errorf("choices %v, want only logoffs off", got.ToastChoices)
	}
	if snap := screen.Snapshot(); !strings.Contains(snap, "[W] Announcements   Logons, New Posts") {
		t.Errorf("form doesn't name what is on:\n%s", snap)
	}

	runToastKonfig(t, um, got, all, "wolp"+keyEsc+"q")
	got = reloadUser(t, um)
	if !got.WantsToast(user.ToastLogoff) || got.WantsToast(user.ToastLogon) || got.WantsToast(user.ToastPost) {
		t.Errorf("choices %v, want only logoffs on", got.ToastChoices)
	}
}

// A caller never sees a switch that does nothing: the box lists only what
// the board sends, and with nothing for this caller the item is gone.
func TestKonfigToastsOnlyWhatTheBoardSends(t *testing.T) {
	um, u := newUserConfigTestUser(t)
	posts := config.ServerConfig{ToastPosts: true}

	// L and O are not in the box, so they change nothing.
	runToastKonfig(t, um, u, posts, "wlop"+keyEsc+"q")
	if got := reloadUser(t, um); len(got.ToastChoices) != 1 || got.WantsToast(user.ToastPost) {
		t.Errorf("choices %v, want only posts, off", got.ToastChoices)
	}
	posts.ToastAnnounceLevel = u.AccessLevel
	if snap := runToastKonfig(t, um, u, posts, "q").Snapshot(); !strings.Contains(snap, "Announcements") {
		t.Error("hidden from a caller at toastAnnounceLevel")
	}
	posts.ToastAnnounceLevel++
	for name, cfg := range map[string]config.ServerConfig{"below the level": posts, "nothing sent": {}} {
		if snap := runToastKonfig(t, um, u, cfg, "q").Snapshot(); strings.Contains(snap, "Announcements") {
			t.Errorf("%s: Announcements shown", name)
		}
	}
}

// Every row of a switch box ends at the same border, highlighted or not.
func TestKonfigSwitchBoxBordersLineUp(t *testing.T) {
	screen := testterm.New(80, 24)
	sess := testterm.NewSession(screen, keyEsc)
	t.Cleanup(func() { resetSessionIH(sess) })
	e := konfigTestExecutor(t)
	e.SetServerConfig(config.ServerConfig{ToastLogons: true, ToastLogoffs: true, ToastPosts: true})
	st := &konfigState{ih: getSessionIH(sess), c: &cmdCtx{e: e, s: sess, terminal: term.NewTerminal(sess, ""),
		currentUser: &user.User{}, outputMode: ansi.OutputModeUTF8, termWidth: 80, termHeight: 24}}
	if err := editToasts(st); err != nil {
		t.Fatal(err)
	}
	top, left := st.boxAt(switchBoxWidth, len(toastKinds)+4)
	for row := top + 1; row < top+len(toastKinds)+3; row++ {
		r := []rune(screen.Row(row))
		if len(r) < left+switchBoxWidth-1 || r[left-1] != '│' || r[left+switchBoxWidth-2] != '│' {
			t.Errorf("row %d borders are off: %q", row, string(r))
		}
	}
}
