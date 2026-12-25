package user

import (
	"encoding/json"
	"strings"
	"testing"
)

// A record from before the choices existed sees every announcement and gains
// no field, while "off" and a chosen "on" are both kept.
func TestToastChoices(t *testing.T) {
	var u User
	if err := json.Unmarshal([]byte(`{"id": 2, "handle": "Old"}`), &u); err != nil {
		t.Fatal(err)
	}
	for _, k := range []ToastKind{ToastLogon, ToastLogoff, ToastPost} {
		if !u.WantsToast(k) {
			t.Errorf("an unset %s is off", k)
		}
	}
	if data, _ := json.Marshal(&u); strings.Contains(string(data), "toastChoices") {
		t.Errorf("a caller who never chose has the field: %s", data)
	}

	u.SetToastChoice(ToastLogon, false)
	u.SetToastChoice(ToastPost, true)
	data, err := json.Marshal(&u)
	if err != nil {
		t.Fatal(err)
	}
	var back User
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back.WantsToast(ToastLogon) || !back.WantsToast(ToastLogoff) || !back.WantsToast(ToastPost) {
		t.Errorf("read back %v", back.ToastChoices)
	}
	if on, chosen := back.ToastChoices[ToastPost]; !on || !chosen {
		t.Error("a chosen on is not told from not chosen")
	}
}

// The choices are the caller's: ./ue saving an older copy of the record to
// change something else doesn't reset them.
func TestToastChoicesSurviveExternalEdit(t *testing.T) {
	um, path := mgrWithUser(t, &User{ID: 1, Handle: "Felonius", AccessLevel: 20})
	u, _ := um.GetUserByID(1)
	u.SetToastChoice(ToastLogon, false)
	if err := um.UpdateUser(u); err != nil {
		t.Fatal(err)
	}
	writeUsersFile(t, path, &User{ID: 1, Handle: "Felonius", AccessLevel: 50})
	if err := um.SaveUsers(); err != nil {
		t.Fatal(err)
	}
	got := readUsersFile(t, path)["felonius"]
	if got.AccessLevel != 50 || got.WantsToast(ToastLogon) {
		t.Errorf("level %d, choices %v; want 50 and logons still off", got.AccessLevel, got.ToastChoices)
	}
}
