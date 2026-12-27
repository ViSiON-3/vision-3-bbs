package hub

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/keystore"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func TestChatSanctionsRequireAuthorityAndApplyToLegacyRequests(t *testing.T) {
	h, ts, op, caller := softwareHub(t)
	coord := loadTestKeystore(t, "coord.key")
	manager := loadTestKeystore(t, "manager.key")
	for _, k := range []*keystore.Keystore{caller, coord, manager} {
		registerLeaf(t, ts, k)
	}
	if err := h.nalStore.Put("testnet", &protocol.NAL{Network: "testnet", CoordNodeID: coord.NodeID(), Areas: []protocol.Area{{Tag: "gen.test", ManagerNodeID: manager.NodeID()}}}); err != nil {
		t.Fatal(err)
	}
	base := ts.URL + "/v3net/v1/testnet/chat/"
	for _, path := range []string{"moderate", "sanctions"} {
		method := "POST"
		if path == "sanctions" {
			method = "GET"
		}
		req, err := http.NewRequest(method, base+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Fatalf("unsigned %s: %d", path, resp.StatusCode)
		}
	}
	post := func(ks *keystore.Keystore, path, body string, want int) {
		t.Helper()
		if code := sendSigned(t, ks, "POST", base+path, body, nil); code != want {
			t.Fatalf("%s %s got %d want %d", path, body, code, want)
		}
	}
	lock := `{"action":"lock","room":"Lobby","reason":"pause"}`
	for _, ks := range []*keystore.Keystore{caller, manager} {
		post(ks, "moderate", lock, 403)
	}
	post(coord, "moderate", lock, 204)
	for _, ks := range []*keystore.Keystore{caller, op, coord, manager} {
		post(ks, "rooms/join", `{"room":"lobby","handle":"Bob"}`, 200)
		post(ks, "rooms/topic", `{"room":"lobby","handle":"Bob","topic":"denied"}`, 403)
		want := 204
		if ks == caller {
			want = 403
		}
		post(ks, "rooms/topic", `{"room":"lobby","handle":"Bob","topic":"news","staff":true}`, want)
		post(ks, "rooms/post", `{"room":"lobby","handle":"Bob","text":"news","staff":true}`, want)
	}
	post(op, "moderate", `{"action":"unlock","room":"lobby"}`, 204)
	target := fmt.Sprintf(`"handle":"Bob","node":%q,"reason":"test reason"`, caller.NodeID())
	private := fmt.Sprintf(`{"handle":"Bob","to_handle":"Bob","to_node":%q,"text":"hello"}`, op.NodeID())
	deny := func(path, body string) {
		t.Helper()
		var result struct{ Error string }
		if code := sendSigned(t, caller, "POST", base+"rooms/"+path, body, &result); code != 403 || !strings.Contains(result.Error, "test reason") {
			t.Fatalf("%s: %d %q", path, code, result.Error)
		}
	}
	active := func(want string) {
		t.Helper()
		var list []protocol.ChatModeration
		if code := sendSigned(t, caller, "GET", base+"sanctions", "", &list); code != 200 {
			t.Fatal(code)
		}
		if want == "" && len(list) != 0 || want != "" && (len(list) != 1 || list[0].Action != want || list[0].By != "network") {
			t.Fatalf("active %+v want %q", list, want)
		}
	}
	for _, action := range []string{"mute", "ban", "node-ban"} {
		body := target
		if action == "mute" {
			body += fmt.Sprintf(`,"until":%q`, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
		}
		if action == "node-ban" {
			body = fmt.Sprintf(`"node":%q,"reason":"test reason"`, caller.NodeID())
		}
		post(op, "moderate", fmt.Sprintf(`{"action":%q,%s}`, action, body), 204)
		active(action)
		deny("post", `{"room":"lobby","handle":"Bob","text":"hello"}`)
		deny("topic", `{"room":"lobby","handle":"Bob","topic":"hello"}`)
		deny("private", private)
		if action == "mute" {
			post(caller, "rooms/join", `{"room":"lobby","handle":"Bob"}`, 200)
			deny("private", strings.Replace(private, `"handle":"Bob",`, "", 1))
		} else {
			deny("join", `{"room":"lobby","handle":"bob"}`)
			if h.chatRooms.IsJoined("testnet", "lobby", caller.NodeID(), "Bob") {
				t.Fatal("banned caller still joined")
			}
		}
		if action == "node-ban" {
			deny("join", `{"room":"lobby","handle":"other"}`)
			post(op, "moderate", `{"action":"node-unban",`+body+`}`, 204)
		} else {
			post(op, "moderate", fmt.Sprintf(`{"action":"un%s",%s}`, action, target), 204)
		}
		active("")
		expireJoins(h.chatRooms)
		post(caller, "rooms/join", `{"room":"lobby","handle":"Bob"}`, 200)
	}
	post(caller, "rooms/private", private, 204)
}

func TestChatModerationRejectsInvalidScopeAndExpiry(t *testing.T) {
	now := time.Now().UTC()
	future := now.Add(7 * 24 * time.Hour)
	later := future.Add(time.Second)
	node := "0123456789abcdef"
	for _, m := range []protocol.ChatModeration{
		{Action: "unknown"}, {Action: "mute", Node: node, Handle: "Bob"}, {Action: "mute", Node: node, Handle: "Bob", Until: &later},
		{Action: "ban", Handle: "Bob", Node: node, Until: &now}, {Action: "kick", Node: node, Handle: "Bob"},
		{Action: "kick", Node: node, Handle: "Bob", Room: "lobby", Until: &future}, {Action: "ban", Node: node, Handle: "A@B"},
		{Action: "lock", Room: "lobby", Node: node}, {Action: "node-ban", Node: node, Handle: "Bob"},
		{Action: "unban", Node: node, Handle: "Bob", Room: "lobby"}, {Action: "ban", Node: "bad", Handle: "Bob"},
		{Action: "unlock", Room: "lobby", Reason: "x\r"}, {Action: "lock", Room: "lobby", Reason: strings.Repeat("界", 241)},
	} {
		if validateModeration(&m, now) == nil {
			t.Errorf("accepted %+v", m)
		}
	}
	good := protocol.ChatModeration{Action: "mute", Handle: "Bob", Node: node, Until: &future, Reason: strings.Repeat("界", 240)}
	if err := validateModeration(&good, now); err != nil {
		t.Fatal(err)
	}
	h, ts, op, k := softwareHub(t)
	registerLeaf(t, ts, k)
	good.Node = k.NodeID()
	if err := h.storeModeration("elsewhere", good); err != nil {
		t.Fatal(err)
	}
	good.Until = &now
	if err := h.storeModeration("testnet", good); err != nil {
		t.Fatal(err)
	}
	var list []protocol.ChatModeration
	if code := sendSigned(t, k, "GET", ts.URL+"/v3net/v1/testnet/chat/sanctions", "", &list); code != 200 || len(list) > 0 {
		t.Fatalf("expired or foreign sanction: %d %+v", code, list)
	}
	if err := h.chatStore.prune(); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(good)
	if code := sendSigned(t, op, "POST", ts.URL+"/v3net/v1/testnet/chat/moderate", string(data), nil); code != 400 {
		t.Fatalf("expired mute: %d", code)
	}
}

func TestChatLegacyWritesCannotBorrowAnotherIdentity(t *testing.T) {
	for _, action := range []string{"mute", "ban"} {
		t.Run(action, func(t *testing.T) {
			h, ts, op, k := softwareHub(t)
			registerLeaf(t, ts, k)
			base := ts.URL + "/v3net/v1/testnet/chat/"
			until := time.Now().Add(time.Hour)
			data, _ := json.Marshal(protocol.ChatModeration{Action: action, Node: k.NodeID(), Handle: "Bob", Until: &until, Reason: "quiet"})
			if code := sendSigned(t, op, "POST", base+"moderate", string(data), nil); code != 204 {
				t.Fatal(code)
			}
			body := fmt.Sprintf(`{"to_node":%q,"to_handle":"admin","text":"hi"}`, op.NodeID())
			for _, handle := range []string{"", "Alice"} {
				if handle != "" {
					h.chatRooms.Join("testnet", "lobby", k.NodeID(), handle)
				}
				resetChatLimits(h)
				if code := sendSigned(t, k, "POST", base+"rooms/private", body, nil); code != 403 {
					t.Errorf("legacy send with %q joined: %d", handle, code)
				}
			}
			for path, payload := range map[string]string{
				"private": body,
				"post":    `{"room":"lobby","text":"hi"}`,
				"topic":   `{"room":"lobby","topic":"news"}`,
			} {
				resetChatLimits(h)
				if code := sendSigned(t, k, "POST", base+"rooms/"+path, payload, nil); code != 403 {
					t.Errorf("unattributed %s with Alice joined: %d", path, code)
				}
				resetChatLimits(h)
				if code := sendSigned(t, k, "POST", base+"rooms/"+path, strings.Replace(payload, "{", `{"handle":"Alice",`, 1), nil); code != 204 {
					t.Errorf("named unaffected caller %s: %d", path, code)
				}
			}
		})
	}
}

func TestChatWhitespaceHandleCannotJoin(t *testing.T) {
	_, ts, k := setupChatTest(t)
	if code := sendSigned(t, k, "POST", ts.URL+"/v3net/v1/testnet/chat/rooms/join", `{"room":"lobby","handle":" \u2003 "}`, nil); code != 400 {
		t.Errorf("blank handle: %d", code)
	}
}
