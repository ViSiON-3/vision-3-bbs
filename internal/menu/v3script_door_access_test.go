package menu

import (
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// A script may download from an area only if the caller passes both its
// list ACS (a script can name an area the caller cannot see) and its
// download ACS.
func TestV3ScriptCanDownload(t *testing.T) {
	ctx := &DoorCtx{CurrentUser: &user.User{ID: 7, Handle: "Neo", AccessLevel: 50}, SessionStartTime: time.Now()}
	can := v3ScriptCanDownload(ctx)
	for _, tc := range []struct {
		name string
		area file.FileArea
		want bool
	}{
		{"open area", file.FileArea{}, true},
		{"list ACS passed", file.FileArea{ACSList: "s50"}, true},
		{"hidden by list ACS, no download ACS", file.FileArea{ACSList: "s100"}, false},
		{"hidden by list ACS, download ACS passed", file.FileArea{ACSList: "s100", ACSDownload: "s10"}, false},
		{"download ACS failed", file.FileArea{ACSDownload: "s100"}, false},
		{"both passed", file.FileArea{ACSList: "s10", ACSDownload: "s50"}, true},
	} {
		if got := can(&tc.area); got != tc.want {
			t.Errorf("%s: CanDownload = %v, want %v", tc.name, got, tc.want)
		}
	}
	if v3ScriptCanDownload(&DoorCtx{})(&file.FileArea{}) {
		t.Error("CanDownload with no caller = true, want false")
	}
}

// A script sees an area only if the caller passes its list ACS; the
// download ACS doesn't hide it.
func TestV3ScriptCanList(t *testing.T) {
	ctx := &DoorCtx{CurrentUser: &user.User{ID: 7, Handle: "Neo", AccessLevel: 50}, SessionStartTime: time.Now()}
	can := v3ScriptCanList(ctx)
	for _, tc := range []struct {
		name string
		area file.FileArea
		want bool
	}{
		{"open area", file.FileArea{}, true},
		{"list ACS passed", file.FileArea{ACSList: "s50"}, true},
		{"hidden by list ACS", file.FileArea{ACSList: "s100"}, false},
		{"download ACS failed", file.FileArea{ACSDownload: "s100"}, true},
	} {
		if got := can(&tc.area); got != tc.want {
			t.Errorf("%s: CanList = %v, want %v", tc.name, got, tc.want)
		}
	}
	if v3ScriptCanList(&DoorCtx{})(&file.FileArea{}) {
		t.Error("CanList with no caller = true, want false")
	}
}

// A script reads and posts where its caller may in the message menus. Private
// mail needs no ACS, and a door can be given every area.
func TestV3ScriptMessageAccess(t *testing.T) {
	caller := &user.User{ID: 7, Handle: "Neo", AccessLevel: 50}
	for _, tc := range []struct {
		name                string
		area                message.MessageArea
		read, post, private bool
	}{
		{"open area", message.MessageArea{Tag: "GEN"}, true, true, true},
		{"ACS passed", message.MessageArea{Tag: "GEN", ACSRead: "s50", ACSWrite: "s50"}, true, true, true},
		{"announcements", message.MessageArea{Tag: "NEWS", ACSRead: "s10", ACSWrite: "s200"}, true, false, false},
		{"hidden", message.MessageArea{Tag: "STAFF", ACSRead: "s200", ACSWrite: "s200"}, false, false, false},
		{"write only", message.MessageArea{Tag: "TIPS", ACSRead: "s200", ACSWrite: "s10"}, false, true, true},
		{"private mail", message.MessageArea{Tag: "privmail", ACSRead: "s200", ACSWrite: "s200"}, true, false, true},
	} {
		for _, all := range []bool{false, true} {
			ctx := &DoorCtx{CurrentUser: caller, SessionStartTime: time.Now(), Config: config.DoorConfig{AllMessageAreas: all}}
			can := [3]bool{v3ScriptCanRead(ctx)(&tc.area), v3ScriptCanPost(ctx)(&tc.area, false), v3ScriptCanPost(ctx)(&tc.area, true)}
			if want := [3]bool{tc.read || all, tc.post || all, tc.private || all}; can != want {
				t.Errorf("%s, every area %v: read, post, private = %v, want %v", tc.name, all, can, want)
			}
		}
	}
	if v3ScriptCanRead(&DoorCtx{})(&message.MessageArea{}) || v3ScriptCanPost(&DoorCtx{})(&message.MessageArea{}, false) {
		t.Error("a door with no caller has access")
	}
}
