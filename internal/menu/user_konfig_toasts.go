package menu

import (
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// toastsKonfigKey is the Announcements item's hotkey.
const toastsKonfigKey = 'W'

// toastKinds are the announcements a caller can turn off, in the order the
// Announcements box lists them.
var toastKinds = []struct {
	kind  user.ToastKind
	key   byte
	label func(*config.StringsConfig) string
}{
	{user.ToastLogon, 'L', func(s *config.StringsConfig) string { return s.KonfigToastsLogons }},
	{user.ToastLogoff, 'O', func(s *config.StringsConfig) string { return s.KonfigToastsLogoffs }},
	{user.ToastPost, 'P', func(s *config.StringsConfig) string { return s.KonfigToastsPosts }},
}

// toastSwitches are the Announcements box's switches for u: one for each
// kind the board sends them, so none for a caller below toastAnnounceLevel.
func toastSwitches(e *MenuExecutor, u *user.User) []konfigSwitch {
	if u.AccessLevel < e.GetServerConfig().ToastAnnounceLevel {
		return nil
	}
	var out []konfigSwitch
	for _, k := range toastKinds {
		if !e.toastKindSent(k.kind) {
			continue
		}
		out = append(out, konfigSwitch{
			key: k.key, label: k.label(e.Strings()),
			on:   func(st *konfigState) bool { return st.user().WantsToast(k.kind) },
			flip: func(st *konfigState) { flipToastChoice(st, k.kind, k.label(st.c.e.Strings())) },
		})
	}
	return out
}

// flipToastChoice turns announcements of kind on or off for the caller.
func flipToastChoice(st *konfigState, kind user.ToastKind, label string) {
	old := st.user().ToastChoices
	on := !st.user().WantsToast(kind)
	if st.commit(st.c.e.Strings().KonfigToastsLabel,
		func(u *user.User) {
			u.ToastChoices = u.Clone().ToastChoices // old stays as it was, for undo
			u.SetToastChoice(kind, on)
		},
		func(u *user.User) { u.ToastChoices = old }) {
		st.saved(label, st.onOffValue(on).text)
	}
}

// toastsValue is On or Off when every kind the board sends is, and
// otherwise names the ones that are on.
func toastsValue(st *konfigState) konfigValue {
	switches := toastSwitches(st.c.e, st.user())
	var on []string
	for _, sw := range switches {
		if sw.on(st) {
			on = append(on, sw.label)
		}
	}
	if len(on) == 0 || len(on) == len(switches) {
		return st.onOffValue(len(on) > 0)
	}
	return konfigValue{strings.Join(on, ", "), toneOn}
}

// editToasts opens the Announcements box.
func editToasts(st *konfigState) error {
	str := st.c.e.Strings()
	return st.switchBox(str.KonfigToastsTitle, str.KonfigToastsHint, toastSwitches(st.c.e, st.user()))
}
