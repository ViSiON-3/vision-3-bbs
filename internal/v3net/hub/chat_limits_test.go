package hub

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestChatHubRejectsInvalidTextBeforeDelivery(t *testing.T) {
	_, ts, ks := setupChatTest(t)
	base := ts.URL + "/v3net/v1/testnet/chat/rooms/"
	handle := strings.Repeat("界", 40)
	line := strings.Repeat("界", 500)
	topic := strings.Repeat("界", 120)
	for _, tc := range []struct {
		op, field, value string
		status           int
	}{
		{"join", "handle", handle + "a", 400},
		{"join", "handle", "a@b", 400},
		{"join", "handle", "a\u0085", 400},
		{"join", "handle", handle, 200},
		{"post", "text", line + "a", 413},
		{"post", "text", "a\x1b", 413},
		{"post", "text", line, 204},
		{"topic", "topic", topic + "a", 413},
		{"topic", "topic", topic, 204},
		{"private", "text", line + "a", 413},
		{"private", "text", line, 204},
	} {
		m := map[string]string{"room": "lobby", "handle": handle, "to_node": ks.NodeID(), "to_handle": handle}
		m[tc.field] = tc.value
		b, _ := json.Marshal(m)
		if got := sendSigned(t, ks, "POST", base+tc.op, string(b), nil); got != tc.status {
			t.Errorf("%s %.10q: got %d want %d", tc.op, tc.value, got, tc.status)
		}
	}
}

// expireJoins simulates a quiet interval without slowing down fixture setup.
func expireJoins(cr *chatRooms) {
	cr.joinLimiter.mu.Lock()
	clear(cr.joinLimiter.tat)
	cr.joinLimiter.mu.Unlock()
}

func TestChatJoinCapacityAndCooldown(t *testing.T) {
	h, ts, ks := setupChatTest(t)
	cr := h.chatRooms
	join := func(room, handle string, status int, reason string) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"room": room, "handle": handle})
		var response struct{ Error string }
		got := sendSigned(t, ks, "POST", ts.URL+"/v3net/v1/testnet/chat/rooms/join", string(body), &response)
		if got != status || !strings.Contains(response.Error, reason) {
			t.Fatalf("%s/%s: got %d %q want %d %q", room, handle, got, response.Error, status, reason)
		}
	}
	join("r0", "alice", 200, "")
	join("r0", "alice", 200, "")
	join("r1", "alice", 429, "2 seconds")
	if len(cr.RoomList("testnet")) != 1 {
		t.Fatal("rejected join created room")
	}
	for i := 1; i < 10; i++ {
		expireJoins(cr)
		join(fmt.Sprintf("r%d", i), "alice", 200, "")
	}
	expireJoins(cr)
	join("r10", "alice", 429, "10 rooms")
	cr.Leave("testnet", "r9", ks.NodeID(), "alice")
	join("r9", "alice", 200, "")
	for i := 1; i < 200; i++ {
		if _, added, why := cr.Join("testnet", "r0", "other", fmt.Sprintf("user%d", i)); !added {
			t.Fatal(why)
		}
	}
	join("r0", "alice", 200, "")
	join("r0", "bob", 429, "200 members")
	cr.Leave("testnet", "r0", "other", "user1")
	join("r0", "bob", 200, "")
	for i := 10; i < 200; i++ {
		if _, added, why := cr.Join("testnet", fmt.Sprintf("r%d", i), "other", fmt.Sprintf("owner%d", i)); !added {
			t.Fatal(why)
		}
	}
	join("overflow", "carol", 429, "200 live rooms")
	join("r1", "carol", 200, "")
	cr.Leave("testnet", "r199", "other", "owner199")
	join("new", "dan", 200, "")
}
