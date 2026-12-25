package user

// ToastKind is a kind of announcement toast a caller can turn off for
// themselves (User.ToastChoices). The values are stored in users.json.
type ToastKind string

const (
	// ToastLogon announces another caller's logon.
	ToastLogon ToastKind = "logon"
	// ToastLogoff announces another caller's logoff.
	ToastLogoff ToastKind = "logoff"
	// ToastPost announces a new post in an area the caller may read.
	ToastPost ToastKind = "post"
)

// WantsToast reports whether u sees announcements of kind: yes unless they
// have turned it off.
func (u *User) WantsToast(kind ToastKind) bool {
	on, chosen := u.ToastChoices[kind]
	return on || !chosen
}

// SetToastChoice records that u turned announcements of kind on or off.
func (u *User) SetToastChoice(kind ToastKind, on bool) {
	if u.ToastChoices == nil {
		u.ToastChoices = make(map[ToastKind]bool)
	}
	u.ToastChoices[kind] = on
}
