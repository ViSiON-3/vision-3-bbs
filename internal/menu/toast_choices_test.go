package menu

import (
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// A caller who turned a kind off gets no toast of it and still gets the
// others. The choice is read from the stored record, so it reaches a session
// that was already on; a page still arrives.
func TestAnnounceFollowsTheViewersChoice(t *testing.T) {
	f := postToastFixture(t)
	f.e.SetServerConfig(config.ServerConfig{ToastLogons: true, ToastLogoffs: true, ToastPosts: true})
	strs := *f.e.Strings()
	strs.ToastLogon, strs.ToastLogoff = "on %s %d", "off %s %d"
	f.e.SetStrings(strs)
	from, u := f.caller(t, 1, "Comer", 30, user.CentralAlertPrefs{}, true)
	viewer, vu := f.caller(t, 2, "Viewer", 30, user.CentralAlertPrefs{}, true)
	area := areaByTag(t, f, "fel.local")

	sent := []struct {
		kind user.ToastKind
		send func()
		want string
	}{
		{user.ToastLogon, func() { f.e.AnnounceLogon(f.um, from, u) }, "on Comer 1"},
		{user.ToastLogoff, func() { f.e.AnnounceLogoff(f.um, from, u) }, "off Comer 1"},
		{user.ToastPost, func() { f.e.AnnouncePost(f.um, from, u, area, "Comer", false, false) }, "post Comer Not networked"},
	}
	for _, off := range sent {
		stored, _ := f.um.GetUserByID(vu.ID)
		stored.ToastChoices = nil
		stored.SetToastChoice(off.kind, false)
		if err := f.um.UpdateUser(stored); err != nil {
			t.Fatal(err)
		}
		if !viewer.User.WantsToast(off.kind) {
			t.Fatal("the session's own copy changed; this no longer tests the stored record")
		}
		for _, s := range sent {
			s.send()
			got := viewer.DrainPages()
			if s.kind == off.kind && len(got) != 0 {
				t.Errorf("%s off: still got %q", off.kind, got)
			}
			if s.kind != off.kind && (len(got) != 1 || got[0] != s.want) {
				t.Errorf("%s off: %s gave %q, want %q", off.kind, s.kind, got, s.want)
			}
		}
	}
	viewer.AddPage("hello")
	if got := viewer.DrainPages(); len(got) != 1 {
		t.Errorf("a page did not arrive: %q", got)
	}
}
