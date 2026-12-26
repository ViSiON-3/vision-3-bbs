package menu

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rivo/uniseg"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/chat"
	"github.com/ViSiON-3/vision-3-bbs/internal/session"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// chatcovNet is a fake V3Net chat network. Every session it hands out (the
// picker's probes as well as the one the caller ends up chatting on) is a
// chatcovSvc that records what was done to it, so tests can assert on what
// runChat sent to the network rather than only on what it drew.
type chatcovNet struct {
	name    string
	node    string // this board's node ID on the network; "" is unknown
	rooms   []chat.RoomInfo
	history []chat.ChatMessage // returned by every successful Join
	users   []chat.ChatUser
	events  []chat.ChatEvent // waiting on each session's Events channel from the start

	roomsErr, postErr, topicErr, privErr error
	joinErr                              func(room string) error
	// nilFrom makes NewSession return nil from that call on (1-based); 0 = never.
	nilFrom int
	// roomsErrFrom limits roomsErr to the sessions from that call of
	// NewSession on (1-based), so a probe can succeed and the session chatted
	// on then fail; 0 = every session.
	roomsErrFrom int
	// roomsBlock, when set, holds every Rooms call until it is closed.
	roomsBlock chan struct{}
	// closeDelay, when set, makes every Close take that long before it is
	// recorded, to widen any window in which a session is closed late.
	closeDelay time.Duration

	mu       sync.Mutex
	calls    int
	sessions []*chatcovSvc
}

// leaf is the ChatLeafInfo runChat sees for this network.
func (n *chatcovNet) leaf() ChatLeafInfo {
	return ChatLeafInfo{NetworkName: n.name, NewSession: func(handle string) chat.ChatService {
		n.mu.Lock()
		defer n.mu.Unlock()
		n.calls++
		if n.nilFrom > 0 && n.calls >= n.nilFrom {
			return nil
		}
		svc := &chatcovSvc{net: n, seq: n.calls, handle: handle, events: make(chan chat.ChatEvent, len(n.events))}
		for _, ev := range n.events {
			svc.events <- ev
		}
		n.sessions = append(n.sessions, svc)
		return svc
	}}
}

// chatted returns the sessions that were asked to join a room, in the order
// they were created: the ones a caller chatted on, as opposed to probes.
func (n *chatcovNet) chatted() []*chatcovSvc {
	n.mu.Lock()
	defer n.mu.Unlock()
	var out []*chatcovSvc
	for _, s := range n.sessions {
		if len(s.log("join")) > 0 {
			out = append(out, s)
		}
	}
	return out
}

// allClosed reports whether every session handed out was closed exactly once.
func (n *chatcovNet) allClosed() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, s := range n.sessions {
		if len(s.log("close")) != 1 {
			return false
		}
	}
	return true
}

// chatcovSvc is one session on a chatcovNet.
type chatcovSvc struct {
	net    *chatcovNet
	seq    int // which call of NewSession created it, from 1
	handle string
	events chan chat.ChatEvent

	mu    sync.Mutex
	calls []string // "verb arg", in call order
	ended bool     // endByLeaf closed events; Close must not again
}

// endByLeaf does what leaf.Leaf.CloseChatSessions does to a session: the
// reason goes out as a system message and the events channel closes.
func (s *chatcovSvc) endByLeaf(reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	s.ended = true
	s.events <- chat.ChatEvent{Type: chat.TypeSystem, Text: reason}
	close(s.events)
}

func (s *chatcovSvc) record(verb, arg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, strings.TrimSpace(verb+" "+arg))
}

// log returns the arguments of every recorded call to verb, in order.
func (s *chatcovSvc) log(verb string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []string{}
	for _, c := range s.calls {
		if c == verb {
			out = append(out, "")
		} else if rest, ok := strings.CutPrefix(c, verb+" "); ok {
			out = append(out, rest)
		}
	}
	return out
}

func (s *chatcovSvc) Join(room string) ([]chat.RoomInfo, []chat.ChatMessage, error) {
	s.record("join", room)
	if s.net.joinErr != nil {
		if err := s.net.joinErr(room); err != nil {
			return nil, nil, err
		}
	}
	return s.net.rooms, s.net.history, nil
}

func (s *chatcovSvc) Leave(room string) error { s.record("leave", room); return nil }

func (s *chatcovSvc) Post(room, text string) error {
	s.record("post", room+": "+text)
	return s.net.postErr
}

func (s *chatcovSvc) Private(handle, node, text string) error {
	s.record("private", handle+"@"+node+": "+text)
	return s.net.privErr
}

func (s *chatcovSvc) SetTopic(room, topic string) error {
	s.record("topic", room+": "+topic)
	return s.net.topicErr
}

func (s *chatcovSvc) Rooms() ([]chat.RoomInfo, error) {
	if s.net.roomsBlock != nil {
		<-s.net.roomsBlock
	}
	if s.net.roomsErr != nil && s.seq >= s.net.roomsErrFrom {
		return nil, s.net.roomsErr
	}
	return s.net.rooms, nil
}

func (s *chatcovSvc) History(string, int) ([]chat.ChatMessage, error) { return s.net.history, nil }

func (s *chatcovSvc) Users() []chat.ChatUser { return s.net.users }

// NodeID implements chat.NodeIdentifier with the network's node.
func (s *chatcovSvc) NodeID() string { return s.net.node }

func (s *chatcovSvc) Events() <-chan chat.ChatEvent { return s.events }

// Close closes the events channel, as the ChatService contract requires. A
// second Close panics on the closed channel, exactly as LocalChatService
// does, so a double close in runChat fails the test.
func (s *chatcovSvc) Close() error {
	if s.net.closeDelay > 0 {
		time.Sleep(s.net.closeDelay)
	}
	s.record("close", "")
	s.mu.Lock()
	ended := s.ended
	s.mu.Unlock()
	if !ended {
		close(s.events)
	}
	return nil
}

// chatcovLeaves is a ChatLeafProvider over a fixed list of networks.
type chatcovLeaves []ChatLeafInfo

func (l chatcovLeaves) ActiveChatLeaves() []ChatLeafInfo { return l }

// chatcovFakeNet returns a network with two rooms and one of each kind of
// event queued, and installs it as env's only V3Net chat leaf.
func chatcovFakeNet(env *menuEnv) *chatcovNet {
	n := &chatcovNet{
		name: "FakeNet",
		rooms: []chat.RoomInfo{
			{Name: "lobby", UserCount: 3, Topic: "General"},
			{Name: "den", UserCount: 2},
		},
		users: []chat.ChatUser{{Handle: "Caller"}, {Handle: "Bob"}},
		history: []chat.ChatMessage{
			{Handle: "Bob", Text: "earlier on"},
			{IsSystem: true, Text: "server restarted"},
		},
		events: []chat.ChatEvent{
			{Type: chat.TypeMessage, Message: &chat.ChatMessage{Handle: "Bob", Text: "hi from bob"}},
			{Type: chat.TypePrivate, Message: &chat.ChatMessage{Handle: "Bob", Text: "psst"}},
			{Type: chat.TypeJoin, Join: &chat.ChatJoin{Room: "den", Handle: "Eve"}},
			{Type: chat.TypeLeave, Leave: &chat.ChatLeave{Room: "den", Handle: "Eve"}},
			{Type: chat.TypeTopic, Topic: &chat.ChatTopic{Room: "den", Topic: "Cats"}},
			{Type: chat.TypeSystem, Reconnect: true},
			{Type: chat.TypeSystem, Text: "link lagging"},
			{Type: chat.TypeSystem},  // no text: nothing to show
			{Type: chat.TypeMessage}, // no payload: must be skipped, not dereferenced
			{Type: chat.TypePrivate},
			{Type: chat.TypeJoin},
			{Type: chat.TypeLeave},
			{Type: chat.TypeTopic},
		},
	}
	env.e.ChatLeaves = chatcovLeaves{n.leaf()}
	chatcovAgree(env, env.caller, env.sysop)
	return n
}

// chatcovAgree records each user's agreement to network chat, on the stored
// account and the test's copy, so runChat goes straight to the network
// picker rather than showing the notice first.
func chatcovAgree(env *menuEnv, users ...*user.User) {
	env.t.Helper()
	for _, u := range users {
		if u == nil {
			continue
		}
		agree := func(x *user.User) { x.CentralChat, x.CentralChatChosen = true, true }
		if env.um != nil {
			if saved, err := env.um.SetCentralConsent(u.ID, agree); err == nil {
				centralConsentFrom(u, saved)
				continue
			}
		}
		agree(u)
	}
}

// chatcovEventLines is what the events queued by chatcovFakeNet render as.
var chatcovEventLines = []string{
	"<Bob> hi from bob",
	"*** Bob -> you: psst",
	"*** Eve has joined den",
	"*** Eve has left den",
	"*** Topic for den: Cats",
	"*** reconnected",
	"*** link lagging",
}

// chatcovChat runs a chat session for u with input as keystrokes.
func chatcovChat(env *menuEnv, u *user.User, input string) runResult {
	env.t.Helper()
	return env.run(runChat, u, "", input)
}

// chatcovInputRow matches one redraw of the chat input area: for each of its
// rows, position, clear and that row's prompt or indent and typed text; then
// the cursor put back after the text.
var chatcovInputRow = regexp.MustCompile(`(?:\x1b\[\d+;1H\x1b\[2K[^\x1b]*)+\x1b\[\d+;\d+H`)

// chatcovText is r.text() without the input row. The input row echoes every
// keystroke, so with it left in, a typed line would satisfy an assertion that
// the line was written to the chat area whether or not it ever was.
func chatcovText(r runResult) string {
	return testAnsiEscape.ReplaceAllString(chatcovInputRow.ReplaceAllString(r.raw, ""), "")
}

// chatcovHas reports whether chatcovText(r) contains every one of want.
func chatcovHas(r runResult, want ...string) bool {
	txt := chatcovText(r)
	for _, w := range want {
		if !strings.Contains(txt, w) {
			return false
		}
	}
	return true
}

// chatcovLocal opens a second local chat session as handle on env's chat
// database, closed when the test ends: "someone else on the board".
func chatcovLocal(env *menuEnv, handle string) *chat.LocalChatService {
	env.t.Helper()
	svc, err := chat.NewLocalChatService(handle, filepath.Join(env.dataDir(), "chat.db"))
	if err != nil {
		env.t.Fatalf("NewLocalChatService: %v", err)
	}
	env.t.Cleanup(func() { _ = svc.Close() })
	return svc
}

// chatcovLocalHistory returns the texts stored for room in env's local chat
// database, oldest first, as "handle: text".
func chatcovLocalHistory(env *menuEnv, room string) []string {
	env.t.Helper()
	msgs, err := chatcovLocal(env, "historyreader").History(room, 50)
	if err != nil {
		env.t.Fatalf("History(%q): %v", room, err)
	}
	out := []string{}
	for _, m := range msgs {
		out = append(out, m.Handle+": "+m.Text)
	}
	return out
}

// chatcovDrain returns the events waiting on svc without blocking.
func chatcovDrain(svc chat.ChatService) []chat.ChatEvent {
	var out []chat.ChatEvent
	for {
		select {
		case ev := <-svc.Events():
			out = append(out, ev)
		default:
			return out
		}
	}
}

// chatcovEqual fails the test unless got and want hold the same strings.
func chatcovEqual(t *testing.T, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

func TestChatcovLocalSession(t *testing.T) {
	env := newMenuEnv(t)

	r := chatcovChat(env, env.caller, "hello world\r\r/topic Cats\r/rooms\r/users\r/q\r")
	if r.err != nil || r.next != "" || r.user != nil {
		t.Fatalf("runChat = (%v, %q, %v), want a plain return to the menu", r.user, r.next, r.err)
	}
	if !chatcovHas(r, "*** Joined #lobby", "<Caller> hello world", "Users: Caller", "/rooms /join /msg /topic /network /q") {
		t.Errorf("chat screen missing join notice, echo or status bar:\n%s", chatcovText(r))
	}
	// The topic change comes back as an event, and /rooms then lists it.
	if !chatcovHas(r, "*** Topic for lobby: Cats", "Active Rooms", "  1 users  Cats") {
		t.Errorf("topic change or room list missing:\n%s", chatcovText(r))
	}
	// The scroll region covers the chat rows of a 24-line screen while the
	// session runs and is reset on the way out.
	if !strings.Contains(r.raw, "\x1b[6;21r") || !strings.HasSuffix(r.raw, "\x1b[r") {
		t.Errorf("scroll region not set to rows 6-21 and reset at exit")
	}

	chatcovEqual(t, "stored lobby history", chatcovLocalHistory(env, "lobby"), []string{"Caller: hello world"})
	// Leaving chat takes the caller out of the room, which empties and drops it.
	if rooms, _ := chatcovLocal(env, "observer").Rooms(); len(rooms) != 0 {
		t.Errorf("rooms still occupied after the caller quit: %+v", rooms)
	}

	// The next session scrolls the stored history back in; /QUIT also leaves.
	r = chatcovChat(env, env.sysop, "/QUIT\r")
	if r.next != "" || !chatcovHas(r, "<Caller> hello world") {
		t.Errorf("scrollback not shown to the next session (next=%q):\n%s", r.next, chatcovText(r))
	}
}

func TestChatcovNotLoggedIn(t *testing.T) {
	env := newMenuEnv(t)
	if r := chatcovChat(env, nil, "hello\r/q\r"); r.raw != "" || r.next != "" || r.err != nil {
		t.Errorf("runChat with no user = (%q, %v, output %q), want nothing", r.next, r.err, r.raw)
	}
}

func TestChatcovDisconnectLeavesRoom(t *testing.T) {
	env := newMenuEnv(t)
	other := chatcovLocal(env, "Sysop")
	if _, _, err := other.Join("lobby"); err != nil {
		t.Fatal(err)
	}

	// Enter at the room prompt takes the default; then the line drops mid-message.
	r := chatcovChat(env, env.caller, "\rhalf a mess")
	if r.next != "LOGOFF" || r.err != nil {
		t.Fatalf("runChat = (%q, %v), want LOGOFF", r.next, r.err)
	}
	if !strings.HasSuffix(r.raw, "\x1b[r") {
		t.Errorf("scroll region not reset after a disconnect")
	}

	// The other member saw the caller arrive and go, and no half-typed post.
	var seen []string
	for _, ev := range chatcovDrain(other) {
		switch ev.Type {
		case chat.TypeJoin:
			seen = append(seen, "join "+ev.Join.Handle)
		case chat.TypeLeave:
			seen = append(seen, "leave "+ev.Leave.Handle)
		default:
			seen = append(seen, fmt.Sprintf("unexpected event type %d", ev.Type))
		}
	}
	// One leave, not two: cleanup calls Leave and then Close, and Close must
	// not announce a second departure from a room already left.
	chatcovEqual(t, "events seen by the other member", seen, []string{"join Caller", "leave Caller"})
}

func TestChatcovRoomPicker(t *testing.T) {
	env := newMenuEnv(t)
	other := chatcovLocal(env, "Sysop")
	if _, _, err := other.Join("lounge"); err != nil {
		t.Fatal(err)
	}
	if err := other.SetTopic("lounge", "Sofas"); err != nil {
		t.Fatal(err)
	}
	chatcovDrain(other) // its own topic event

	r := chatcovChat(env, env.caller, "1\rhey all\r/msg Sysop@2 psst there\r/msg Sysop\r/q\r")
	if r.next != "" || r.err != nil {
		t.Fatalf("runChat = (%q, %v), want a plain return", r.next, r.err)
	}
	if !chatcovHas(r, "Active Rooms", "lounge", "Sofas", "Select room [lobby]:", "*** Joined #lounge", "<Caller> hey all") {
		t.Errorf("room picker or chat screen wrong:\n%s", chatcovText(r))
	}
	if !chatcovHas(r, "Users: Caller, Sysop") && !chatcovHas(r, "Users: Sysop, Caller") {
		t.Errorf("status bar does not list both members:\n%s", chatcovText(r))
	}

	var seen []string
	for _, ev := range chatcovDrain(other) {
		switch ev.Type {
		case chat.TypeJoin:
			seen = append(seen, "join "+ev.Join.Handle+" "+ev.Join.Room)
		case chat.TypeMessage:
			seen = append(seen, "message "+ev.Message.Handle+": "+ev.Message.Text)
		case chat.TypePrivate:
			seen = append(seen, "private "+ev.Message.Handle+": "+ev.Message.Text)
		case chat.TypeLeave:
			seen = append(seen, "leave "+ev.Leave.Handle+" "+ev.Leave.Room)
		}
	}
	// "/msg Sysop" has no message text and sends nothing.
	chatcovEqual(t, "events seen by the other member", seen, []string{
		"join Caller lounge",
		"message Caller: hey all",
		"private Caller: psst there",
		"leave Caller lounge",
	})

	for _, tc := range []struct {
		name, reply, wantRoom string
	}{
		{"Enter takes the lobby", "\r", "lobby"},
		{"a name joins that room", " den \r", "den"},
		{"a number past the list is a room name", "9\r", "9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := chatcovChat(env.sub(t), env.caller, tc.reply+"/q\r")
			// Matched up to the colour reset that ends the notice, so "#9"
			// cannot be satisfied by some longer room name.
			if !strings.Contains(r.raw, "Joined #"+tc.wantRoom+"\x1b") {
				t.Errorf("want room %q joined:\n%s", tc.wantRoom, chatcovText(r))
			}
		})
	}
}

func TestChatcovJoinCommand(t *testing.T) {
	env := newMenuEnv(t)
	// Someone has already been talking in #den.
	other := chatcovLocal(env, "Sysop")
	if _, _, err := other.Join("den"); err != nil {
		t.Fatal(err)
	}
	if err := other.Post("den", "old news"); err != nil {
		t.Fatal(err)
	}
	if err := other.Leave("den"); err != nil {
		t.Fatal(err)
	}

	r := chatcovChat(env, env.caller, "in lobby\r/join den\rin den\r/q\r")
	if !chatcovHas(r, "*** Joined #lobby", "*** Joined #den", "<Sysop> old news", "<Caller> in den") {
		t.Errorf("/join did not move rooms and show the new room's history:\n%s", chatcovText(r))
	}
	chatcovEqual(t, "lobby history", chatcovLocalHistory(env, "lobby"), []string{"Caller: in lobby"})
	chatcovEqual(t, "den history", chatcovLocalHistory(env, "den"), []string{"Sysop: old news", "Caller: in den"})

	// A room name the service rejects is reported.
	r = chatcovChat(env, env.caller, "/join Bad!Room\r/q\r")
	if !chatcovHas(r, "Could not join room: room name may only contain lowercase letters,") {
		t.Errorf("rejected /join not reported:\n%s", chatcovText(r))
	}
	if chatcovHas(r, "*** Joined #Bad!Room") {
		t.Errorf("rejected /join still announced the room:\n%s", chatcovText(r))
	}
}

// A message too long for a chat row wraps at a word onto a continuation
// row with the marker, and is stored whole.
func TestChatcovLongMessageWraps(t *testing.T) {
	env := newMenuEnv(t)
	// 67 characters: fits the 70-column input line, but not a chat row once
	// the timestamp and handle are in front of it.
	msg := strings.Repeat("wordy ", 10) + "wor end"
	if len(msg) != 67 {
		t.Fatalf("test message is %d chars, want 67", len(msg))
	}

	r := chatcovChat(env, env.caller, msg+"\r/q\r")
	row20, row21 := chatcovTwoRows(t, r)
	if !strings.HasSuffix(row20, "<Caller> "+strings.TrimSuffix(msg, " end")) {
		t.Errorf("row 20 = %q, want the message up to its last word", row20)
	}
	if !strings.HasPrefix(row21, "      \u2514 end") {
		t.Errorf("row 21 starts %q, want the continuation marker and the wrapped word", row21[:min(len(row21), 20)])
	}
	chatcovEqual(t, "stored message", chatcovLocalHistory(env, "lobby"), []string{"Caller: " + msg})
}

// A row never reaches the last column (#911): a terminal that wraps as soon
// as a character lands there would scroll the region by a row the BBS does
// not know about, and every row written after it would land one row off.
func TestChatcovRowLeavesLastColumnFree(t *testing.T) {
	env := newMenuEnv(t)
	// With the timestamp and handle in front, exactly 80 cells.
	msg := strings.TrimSpace(strings.Repeat("wordy ", 11))
	if len(msg) != 65 {
		t.Fatalf("test message is %d chars, want 65", len(msg))
	}

	r := chatcovChat(env, env.caller, msg+"\r/q\r")
	row20, row21 := chatcovTwoRows(t, r)
	if !strings.HasSuffix(row20, "<Caller> "+strings.TrimSuffix(msg, " wordy")) || uniseg.StringWidth(row20) > 79 {
		t.Errorf("row 20 = %q (%d cells), want the message up to its last word in 79 cells", row20, uniseg.StringWidth(row20))
	}
	if !strings.HasPrefix(row21, "      \u2514 wordy") {
		t.Errorf("row 21 starts %q, want the continuation marker and the wrapped word", row21[:min(len(row21), 20)])
	}
}

// A word wider than a row is cut at the edge rather than written past it
// (#911), where the terminal would wrap it onto the next row by itself.
func TestChatcovUnbrokenWordIsCut(t *testing.T) {
	env := newMenuEnv(t)
	msg := strings.Repeat("x", 120)

	r := chatcovChat(env, env.caller, msg+"\r/q\r")
	rows := 0
	for _, row := range strings.Split(chatcovLastRegion(t, r), "\n") {
		if !strings.Contains(row, "xxx") {
			continue
		}
		rows++
		if w := uniseg.StringWidth(row); w > 79 {
			t.Errorf("row is %d cells wide: %q", w, row)
		}
	}
	if rows != 2 {
		t.Errorf("the word was written on %d rows, want 2", rows)
	}
	if !chatcovHas(r, "<Caller> "+msg[:64], "\u2514 "+msg[64:]) {
		t.Errorf("the word is not cut at the edge of the row:\n%s", chatcovText(r))
	}
}

// chatcovRegionRow matches a row drawn in the chat region on an 80x24
// screen: its position, then text and colour codes up to the next move.
var chatcovRegionRow = regexp.MustCompile(`\x1b\[(6|7|8|9|1\d|2[01]);1H((?:[^\x1b]|\x1b\[[0-9;]*m)+)`)

// chatcovLastRegion returns the text of the chat region as its last redraw
// left it, with colour codes stripped and rows separated by newlines.
func chatcovLastRegion(t *testing.T, r runResult) string {
	t.Helper()
	i := strings.LastIndex(r.raw, "\x1b[6;1H\x1b[2K")
	if i < 0 {
		t.Fatalf("chat region never redrawn:\n%s", chatcovText(r))
	}
	var rows []string
	for _, m := range chatcovRegionRow.FindAllStringSubmatch(r.raw[i:], -1) {
		rows = append(rows, testAnsiEscape.ReplaceAllString(m[2], ""))
	}
	return strings.Join(rows, "\n")
}

// chatcovTwoRows returns the text of the two rows a two-row message was
// drawn on in the last redraw of the region: the message on row 20 and the
// prefixed remainder on 21, above the status bars.
func chatcovTwoRows(t *testing.T, r runResult) (row20, row21 string) {
	t.Helper()
	i := strings.LastIndex(r.raw, "\x1b[6;1H\x1b[2K")
	if i < 0 {
		t.Fatalf("chat region never redrawn:\n%s", chatcovText(r))
	}
	rows := map[string]string{}
	for _, m := range chatcovRegionRow.FindAllStringSubmatch(r.raw[i:], -1) {
		rows[m[1]] = testAnsiEscape.ReplaceAllString(m[2], "")
	}
	if rows["20"] == "" || rows["21"] == "" {
		t.Fatalf("rows 20 and 21 not both drawn in the last redraw:\n%s", chatcovLastRegion(t, r))
	}
	return rows["20"], rows["21"]
}

// Without CHATHEADER.ANS in the menu set the header is drawn as text: the
// room, and the topic once there is one.
func TestChatcovFallbackHeader(t *testing.T) {
	env := newMenuEnv(t)
	env.e.MenuSetPath = filepath.Join(t.TempDir(), "menus", "v3")

	r := chatcovChat(env, env.caller, "/topic Cats\r/q\r")
	if !chatcovHas(r, " #lobby", " #lobby / Cats") {
		t.Errorf("text header missing the room or the topic:\n%s", chatcovText(r))
	}
	// Rows 4 and 5 of the header area are blanked.
	if !strings.Contains(r.raw, "\x1b[4;1H\x1b[2K") || !strings.Contains(r.raw, "\x1b[5;1H\x1b[2K") {
		t.Errorf("unused header rows not cleared")
	}
}

func TestChatcovArtHeader(t *testing.T) {
	env := newMenuEnv(t)
	chatcovFakeNet(env)

	r := chatcovChat(env, env.caller, "\r2\r/q\r")
	// Everything after the scroll region is set belongs to the chat screen;
	// the pickers, which also name the network, come before it.
	_, screen, ok := strings.Cut(r.raw, "\x1b[6;21r")
	if !ok {
		t.Fatalf("scroll region never set:\n%s", chatcovText(r))
	}
	screen = testAnsiEscape.ReplaceAllString(screen, "")
	if !strings.Contains(screen, "Room: den") || !strings.Contains(screen, "Network: FakeNet") || !strings.Contains(screen, "Topic: Cats") {
		t.Errorf("header art not filled in with the room, network and topic:\n%s", screen)
	}
	if strings.Contains(screen, "@ROOM") || strings.Contains(screen, "@NET") || strings.Contains(screen, "@TOPIC") {
		t.Errorf("header art placeholders left unexpanded:\n%s", screen)
	}
}

// A room's history shows each line at the time it was said, with the day in
// place of the time for a line from an earlier day, and the join notice
// after it, where the live room starts.
func TestChatcovHistoryTimes(t *testing.T) {
	env := newMenuEnv(t)
	net := chatcovFakeNet(env)
	// Fixed times: noon today on the board, an hour every zone has, and noon
	// two days back, which is always an earlier day. The room shows times in
	// the board's zone.
	now := boardTime(time.Now())
	noon := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
	earlier := noon.AddDate(0, 0, -2)
	net.history = []chat.ChatMessage{
		{Handle: "Bob", Text: "earlier on", Timestamp: earlier},
		{IsSystem: true, Text: "server restarted", Timestamp: noon},
	}
	net.events = nil

	r := chatcovChat(env, env.caller, "\r2\r/q\r")
	region := chatcovLastRegion(t, r)
	day := earlier.Format("01/02")
	bob, restarted, joined := strings.Index(region, day+" <Bob> earlier on"), strings.Index(region, "12:00  *** server restarted"), strings.Index(region, "*** Joined #den")
	if bob < 0 || restarted < bob || joined < restarted {
		t.Errorf("history not shown at its own times, oldest first, before the join notice:\n%s", region)
	}
}

// With no terminal size on the command context the chat layout uses the
// height recorded for the node's session, or 24 rows if there is none.
func TestChatcovScreenHeight(t *testing.T) {
	sizeless := func(c *cmdCtx, args string) (*user.User, string, error) {
		c.termWidth, c.termHeight = 0, 0
		return runChat(c, args)
	}
	for _, tc := range []struct {
		name       string
		height     int // registered session height; -1 = no session
		wantRegion string
		wantInput  string // where the prompt is drawn
	}{
		{"no session", -1, "\x1b[6;21r", "\x1b[24;1H\x1b[2K<Caller> "},
		{"session without a height", 0, "\x1b[6;21r", "\x1b[24;1H\x1b[2K<Caller> "},
		{"tall terminal", 40, "\x1b[6;37r", "\x1b[40;1H\x1b[2K<Caller> "},
		{"too short for a chat area", 6, "\x1b[6;6r", "\x1b[6;1H\x1b[2K<Caller> "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newMenuEnv(t)
			if tc.height >= 0 {
				env.e.SessionRegistry.Register(&session.BbsSession{NodeID: 1, Height: tc.height})
			}
			r := env.run(sizeless, env.caller, "", "/q\r")
			if !strings.Contains(r.raw, tc.wantRegion) {
				t.Errorf("scroll region %q not set", tc.wantRegion)
			}
			if !strings.Contains(r.raw, tc.wantInput) {
				t.Errorf("input prompt not drawn with %q", tc.wantInput)
			}
		})
	}
}

func TestChatcovSetupFailure(t *testing.T) {
	env := newMenuEnv(t)
	cfg := env.e.GetServerConfig()
	cfg.DataDir = filepath.Join(env.root, "no-such-dir")
	env.e.SetServerConfig(cfg)

	// The chat database cannot be opened: back to the menu, screen untouched.
	r := chatcovChat(env, env.caller, "hello\r/q\r")
	if r.next != "" || r.err != nil || r.raw != "" {
		t.Errorf("runChat = (%q, %v, output %q), want a silent return", r.next, r.err, r.raw)
	}

	// The same when a network join fails and the local fallback cannot open.
	net := chatcovFakeNet(env)
	net.rooms = nil
	net.joinErr = func(string) error { return errors.New("hub down") }
	r = chatcovChat(env, env.caller, "\rhello\r/q\r")
	if r.next != "" || r.err != nil || chatcovHas(r, "Joined #") {
		t.Errorf("runChat = (%q, %v), want a return without joining:\n%s", r.next, r.err, chatcovText(r))
	}
	if !net.allClosed() {
		t.Errorf("network session left open after the failed join")
	}
}

// TestChatcovProbesClosedBeforePickerReturns checks that every probe session
// that answered is closed by the time probeChatNetworks returns, even when
// Close is slow: closing only after handing back the room list let the
// picker, and runChat, return with a probe still open (#939).
func TestChatcovProbesClosedBeforePickerReturns(t *testing.T) {
	env := newMenuEnv(t)
	net := chatcovFakeNet(env)
	net.closeDelay = 50 * time.Millisecond
	nets := probeChatNetworks([]ChatLeafInfo{net.leaf(), net.leaf()}, "Caller")
	if !nets[0].avail || !nets[1].avail {
		t.Fatalf("probes = %+v, want both networks available", nets)
	}
	if len(net.sessions) != 2 || !net.allClosed() {
		t.Errorf("after probeChatNetworks: %d sessions, allClosed=%v; want 2, closed", len(net.sessions), net.allClosed())
	}
}

func TestChatcovNetworkPicker(t *testing.T) {
	env := newMenuEnv(t)
	net := chatcovFakeNet(env)

	// Enter takes network 1; "2" at the room prompt picks the second room.
	r := chatcovChat(env, env.caller, "\r2\rhi net\r/topic Dogs\r/msg Bob@7 yo there\r/msg Al hey\r/rooms\r/users\r/q\r")
	if r.next != "" || r.err != nil {
		t.Fatalf("runChat = (%q, %v), want a plain return", r.next, r.err)
	}
	if !chatcovHas(r, "Chat Networks", " 1. FakeNet", "(5 users online)", " 2. Local", "(this BBS only)", "Select network [1]:") {
		t.Errorf("network picker wrong:\n%s", chatcovText(r))
	}
	if !chatcovHas(r, "Active Rooms", "  3 users  General", "  2 users  no topic", "Select room [lobby]:") {
		t.Errorf("room picker wrong:\n%s", chatcovText(r))
	}
	if !chatcovHas(r, "*** Joined #den", "<Bob> earlier on", "*** server restarted", "<Caller> hi net", "Users: Caller, Bob") {
		t.Errorf("chat screen missing join, history, echo or users:\n%s", chatcovText(r))
	}
	if !chatcovHas(r, chatcovEventLines...) {
		t.Errorf("not every network event was rendered:\n%s", chatcovText(r))
	}

	chatted := net.chatted()
	if len(chatted) != 1 {
		t.Fatalf("%d network sessions joined a room, want 1", len(chatted))
	}
	svc := chatted[0]
	chatcovEqual(t, "joins", svc.log("join"), []string{"den"})
	chatcovEqual(t, "posts", svc.log("post"), []string{"den: hi net"})
	chatcovEqual(t, "topics", svc.log("topic"), []string{"den: Dogs"})
	// handle@node is split for the network; a bare handle has no node.
	chatcovEqual(t, "private messages", svc.log("private"), []string{"Bob@7: yo there", "Al@: hey"})
	chatcovEqual(t, "leaves", svc.log("leave"), []string{"den"})
	// The probe used to count users is closed too, not just the chat session.
	if len(net.sessions) != 2 || !net.allClosed() {
		t.Errorf("want 2 sessions (probe + chat), each closed once; have %d, allClosed=%v", len(net.sessions), net.allClosed())
	}
}

func TestChatcovNetworkPickerChoices(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		wantNet     bool // chat ends up on the fake network
	}{
		{"local by number", "2\r", false},
		{"out of range falls back to the first", "7\r\r", true},
		{"not a number falls back to the first", "x\r\r", true},
		{"zero falls back to the first", "0\r\r", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newMenuEnv(t)
			net := chatcovFakeNet(env)

			r := chatcovChat(env, env.caller, tc.reply+"picked\r/q\r")
			if !chatcovHas(r, "<Caller> picked") {
				t.Fatalf("chat never started:\n%s", chatcovText(r))
			}
			onNet := len(net.chatted()) == 1
			if onNet != tc.wantNet {
				t.Errorf("chatting on the network = %v, want %v", onNet, tc.wantNet)
			}
			local := chatcovLocalHistory(env, "lobby")
			if tc.wantNet {
				chatcovEqual(t, "network posts", net.chatted()[0].log("post"), []string{"lobby: picked"})
				chatcovEqual(t, "local history", local, []string{})
			} else {
				chatcovEqual(t, "local history", local, []string{"Caller: picked"})
			}
		})
	}

	// Hanging up at the network prompt ends chat before it starts.
	env := newMenuEnv(t)
	net := chatcovFakeNet(env)
	r := chatcovChat(env, env.caller, "")
	if r.next != "" || r.err != nil || chatcovHas(r, "Joined #") || len(net.chatted()) != 0 {
		t.Errorf("runChat = (%q, %v), want a return without joining:\n%s", r.next, r.err, chatcovText(r))
	}
}

func TestChatcovNetworkErrorsAreReported(t *testing.T) {
	env := newMenuEnv(t)
	net := chatcovFakeNet(env)
	net.events = nil
	net.postErr = errors.New("post boom")
	net.topicErr = errors.New("topic boom")
	net.privErr = errors.New("private boom")
	net.joinErr = func(room string) error {
		if room == "vault" {
			return errors.New("join boom")
		}
		return nil
	}

	r := chatcovChat(env, env.caller, "\r\rhi\r/topic x\r/msg Bob yo\r/join vault\r/q\r")
	if !chatcovHas(r, "Could not post: post boom", "Could not set topic: topic boom",
		"Could not send private message: private boom", "Could not join room: join boom") {
		t.Errorf("service errors not all reported:\n%s", chatcovText(r))
	}
	// A post that failed is not echoed as if it had been sent.
	if chatcovHas(r, "<Caller> hi") {
		t.Errorf("failed post echoed to the chat area:\n%s", chatcovText(r))
	}

	// A room list that fails once the network has been picked is reported by
	// /rooms, and at the room picker just means "no rooms": straight into the
	// lobby without a prompt. (A probe that fails marks the network
	// unavailable instead; see TestChatProbeFailureMarksNetworkUnavailable.)
	net = chatcovFakeNet(env)
	net.roomsErr = errors.New("rooms boom")
	net.roomsErrFrom = 2 // session 1 is the probe
	r = chatcovChat(env, env.caller, "\r/rooms\r/q\r")
	if !chatcovHas(r, "(5 users online)", "*** Joined #lobby", "Could not list rooms: rooms boom") {
		t.Errorf("room list failure not handled:\n%s", chatcovText(r))
	}
	if chatcovHas(r, "Select room") {
		t.Errorf("room prompt shown although the room list failed:\n%s", chatcovText(r))
	}
	if len(net.chatted()) != 1 {
		t.Errorf("not chatting on the network whose room list failed")
	}
}

// A network that cannot be joined does not cost the caller their chat: the
// session falls back to the local service in the same room.
func TestChatcovJoinFailureFallsBackToLocal(t *testing.T) {
	env := newMenuEnv(t)
	net := chatcovFakeNet(env)
	net.rooms = nil
	net.joinErr = func(string) error { return errors.New("hub down") }

	r := chatcovChat(env, env.caller, "\rstill here\r/q\r")
	if r.next != "" || !chatcovHas(r, "*** Joined #lobby", "Network join failed: hub down", "<Caller> still here") {
		t.Fatalf("fallback chat did not run (next=%q):\n%s", r.next, chatcovText(r))
	}
	chatcovEqual(t, "local history", chatcovLocalHistory(env, "lobby"), []string{"Caller: still here"})
	if chatted := net.chatted(); len(chatted) != 1 || len(chatted[0].log("post")) != 0 {
		t.Errorf("message went to the network that refused the join")
	}
	if !net.allClosed() {
		t.Errorf("refusing network session was not closed")
	}
}

func TestChatcovNetworkCommand(t *testing.T) {
	env := newMenuEnv(t)
	net := chatcovFakeNet(env)

	// Start on Local, then hop to the network and its second room.
	r := chatcovChat(env, env.caller, "2\rbefore\r/network\r1\r2\rafter\r/q\r")
	if r.next != "" || r.err != nil {
		t.Fatalf("runChat = (%q, %v), want a plain return", r.next, r.err)
	}
	if !chatcovHas(r, "*** Chat Networks:", " 1. FakeNet         (5 users online)", " 2. Local           (this BBS only)",
		"*** Available Rooms:", " 1. lobby        (3) General", " 2. den          (2) no topic") {
		t.Errorf("/network pickers wrong:\n%s", chatcovText(r))
	}
	// Both questions are asked on the input row, in place of the chat prompt.
	for _, prompt := range []string{"Select network [1]: ", "Select room [lobby]: "} {
		if !strings.Contains(r.raw, "\x1b[24;1H\x1b[2K"+prompt) {
			t.Errorf("prompt %q not shown on the input row", prompt)
		}
	}
	if !chatcovHas(r, "*** Joined #lobby", "*** Joined #den", "<Bob> earlier on", "<Caller> after") {
		t.Errorf("chat did not carry on in the new room:\n%s", chatcovText(r))
	}
	// The event pump is restarted on the new service.
	if !chatcovHas(r, chatcovEventLines...) {
		t.Errorf("events from the new network were not rendered:\n%s", chatcovText(r))
	}
	// The chat rows are wiped for the new room.
	for _, row := range []int{6, 13, 21} {
		if !strings.Contains(r.raw, fmt.Sprintf("\x1b[%d;1H\x1b[2K", row)) {
			t.Errorf("chat row %d not cleared after switching network", row)
		}
	}

	chatcovEqual(t, "local history", chatcovLocalHistory(env, "lobby"), []string{"Caller: before"})
	chatted := net.chatted()
	if len(chatted) != 1 {
		t.Fatalf("%d network sessions joined a room, want 1", len(chatted))
	}
	chatcovEqual(t, "network joins", chatted[0].log("join"), []string{"den"})
	chatcovEqual(t, "network posts", chatted[0].log("post"), []string{"den: after"})
	if !net.allClosed() {
		t.Errorf("a network session was left open")
	}
	if rooms, _ := chatcovLocal(env, "observer").Rooms(); len(rooms) != 0 {
		t.Errorf("caller still in a local room after moving network: %+v", rooms)
	}
}

func TestChatcovNetworkCommandChoices(t *testing.T) {
	for _, tc := range []struct {
		name           string
		network, room  string // replies to the two /network prompts
		wantNet        bool
		wantRoom       string
		wantRoomPrompt bool
	}{
		{"Enter twice: first network, lobby", "\r", "\r", true, "lobby", true},
		{"room by name", "1\r", " zed \r", true, "zed", true},
		{"room number past the list is a name", "1\r", "9\r", true, "9", true},
		{"out-of-range network is the first", "9\r", "1\r", true, "lobby", true},
		{"non-numeric network is the first", "x\r", "1\r", true, "lobby", true},
		{"local has no rooms to pick from", "2\r", "", false, "lobby", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newMenuEnv(t)
			net := chatcovFakeNet(env)
			net.events = nil

			r := chatcovChat(env, env.caller, "2\r/network\r"+tc.network+tc.room+"moved\r/q\r")
			if !chatcovHas(r, "<Caller> moved") {
				t.Fatalf("chat did not resume after /network:\n%s", chatcovText(r))
			}
			if got := strings.Contains(r.raw, "\x1b[2KSelect room [lobby]: "); got != tc.wantRoomPrompt {
				t.Errorf("room prompt shown = %v, want %v", got, tc.wantRoomPrompt)
			}
			if tc.wantNet {
				if len(net.chatted()) != 1 {
					t.Fatalf("not chatting on the network")
				}
				chatcovEqual(t, "network posts", net.chatted()[0].log("post"), []string{tc.wantRoom + ": moved"})
			} else {
				if len(net.chatted()) != 0 {
					t.Errorf("joined the network although Local was chosen")
				}
				chatcovEqual(t, "local history", chatcovLocalHistory(env, tc.wantRoom), []string{"Caller: moved"})
			}
		})
	}
}

// /network on a board with no V3Net leaves offers Local alone, and picking it
// clears the room and joins it again with its history.
func TestChatcovNetworkCommandWithoutNetworks(t *testing.T) {
	env := newMenuEnv(t)

	// No V3Net leaves: Local is the only entry, and picking it rejoins.
	r := chatcovChat(env, env.caller, "one\r/network\r\rtwo\r/q\r")
	if !chatcovHas(r, "*** Chat Networks:", " 1. Local           (this BBS only)", "<Caller> two") {
		t.Errorf("/network on a local-only board wrong:\n%s", chatcovText(r))
	}
	// /network clears the room, so the final region holds one join and the
	// caller's first line once, back from the room's history.
	region := chatcovLastRegion(t, r)
	if n := strings.Count(region, "*** Joined #lobby"); n != 1 {
		t.Errorf("lobby joined %d times in the final region, want 1:\n%s", n, region)
	}
	if n := strings.Count(region, "<Caller> one"); n != 1 {
		t.Errorf("first message shown %d times in the final region, want 1 (from history):\n%s", n, region)
	}
	if i := strings.Index(region, "*** Joined #lobby"); i < 0 || strings.Index(region, "<Caller> one") > i {
		t.Errorf("the history is not shown before the join notice:\n%s", region)
	}
	// The picker was shown before the room was cleared, so its lines are
	// gone from the final region along with the earlier join and echo.
	if strings.Contains(region, "*** Chat Networks:") {
		t.Errorf("the room was not cleared by /network:\n%s", region)
	}
	chatcovEqual(t, "local history", chatcovLocalHistory(env, "lobby"), []string{"Caller: one", "Caller: two"})

	// Hanging up at the network prompt still leaves cleanly.
	r = chatcovChat(env, env.caller, "/network\r")
	if r.next != "LOGOFF" || !strings.HasSuffix(r.raw, "\x1b[r") {
		t.Errorf("disconnect at the /network prompt: next=%q, want LOGOFF with the scroll region reset", r.next)
	}
	if rooms, _ := chatcovLocal(env, "observer").Rooms(); len(rooms) != 0 {
		t.Errorf("rooms still occupied after the disconnect: %+v", rooms)
	}
}

func TestChatcovNetworkCommandJoinFailure(t *testing.T) {
	env := newMenuEnv(t)
	net := chatcovFakeNet(env)
	net.events = nil
	net.joinErr = func(string) error { return errors.New("hub down") }

	// The network refuses the join: the room is joined locally instead.
	r := chatcovChat(env, env.caller, "2\r/network\r1\rden\rmade it\r/q\r")
	if !chatcovHas(r, "Could not join room: hub down", "*** Joined #den", "<Caller> made it") {
		t.Errorf("local fallback after a refused /network join wrong:\n%s", chatcovText(r))
	}
	chatcovEqual(t, "local den history", chatcovLocalHistory(env, "den"), []string{"Caller: made it"})
	if !net.allClosed() {
		t.Errorf("refusing network session was not closed")
	}

	// A name that cannot be a room is replaced by lobby before any join
	// (#538), so the local fallback still has a room to join.
	r = chatcovChat(env, env.caller, "2\r/network\r1\rNo!Room\rstill here\r/q\r")
	if r.next != "" || r.err != nil {
		t.Errorf("runChat = (%q, %v), want a plain return", r.next, r.err)
	}
	if !chatcovHas(r, "joining lobby.", "Could not join room: hub down", "<Caller> still here") || !strings.HasSuffix(r.raw, "\x1b[r") {
		t.Errorf("bad room name not replaced by lobby, or scroll region left set:\n%s", chatcovText(r))
	}
	if rooms, _ := chatcovLocal(env, "observer").Rooms(); len(rooms) != 0 {
		t.Errorf("rooms still occupied after leaving chat: %+v", rooms)
	}
}

func TestChatcovNetworkCommandNoSession(t *testing.T) {
	env := newMenuEnv(t)
	net := chatcovFakeNet(env)
	// Calls 1 and 2 are the two pickers' probes; the third would be the
	// session to chat on, and the network fails to provide one.
	net.nilFrom = 3

	r := chatcovChat(env, env.caller, "2\r/network\r1\rnever sent\r/q\r")
	if r.next != "" || r.err != nil {
		t.Errorf("runChat = (%q, %v), want a plain return", r.next, r.err)
	}
	if chatcovHas(r, "<Caller> never sent") || !strings.HasSuffix(r.raw, "\x1b[r") {
		t.Errorf("chat carried on, or left the scroll region set, without a session:\n%s", chatcovText(r))
	}
}

// chatcovReadLine feeds input to chatReadLine on row 24 and returns the line,
// the error and everything it drew.
func chatcovReadLine(t *testing.T, input string, width int, prompt string) (string, string, error) {
	t.Helper()
	ts := newTestSession(input)
	t.Cleanup(func() { resetSessionIH(ts) })
	var mu sync.Mutex
	var out strings.Builder
	scr := &chatScreen{height: 24, width: width, chatTop: 6, inputRows: 1, write: func(b []byte) { out.Write(b) }}
	line, err := chatReadLine(ts, &mu, scr, prompt)
	return line, out.String(), err
}

func TestChatcovReadLine(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		width       int
		want        string
	}{
		{"plain line", "hello\r", 80, "hello"},
		{"surrounding spaces trimmed", "  hi  \r", 80, "hi"},
		{"backspace and DEL erase", "abx\x08y\x7fc\r", 80, "abc"},
		{"backspace on an empty line", "\x08\x08ok\r", 80, "ok"},
		{"arrow keys are not text", "a\x1b[A\x1b[Db\r", 80, "ab"},
		{"text past the width wraps instead of stopping", "abcdefgh\r", 6, "abcdefgh"},
		{"a screen too narrow for the prompt still takes text", "xyz\r", 1, "xyz"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := chatcovReadLine(t, tc.input, tc.width, "> ")
			if err != nil || got != tc.want {
				t.Errorf("chatReadLine(%q) = (%q, %v), want %q", tc.input, got, err, tc.want)
			}
		})
	}

	// Each keystroke redraws the input row with the cursor after the text;
	// Enter leaves the row showing just the prompt.
	_, out, _ := chatcovReadLine(t, "ab\r", 80, "> ")
	for _, want := range []string{
		"\x1b[24;1H\x1b[2K> \x1b[24;3H",
		"\x1b[24;1H\x1b[2K> a\x1b[24;4H",
		"\x1b[24;1H\x1b[2K> ab\x1b[24;5H",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("redraw %q missing from %q", want, out)
		}
	}
	if !strings.HasSuffix(out, "\x1b[24;1H\x1b[2K> \x1b[24;3H") {
		t.Errorf("input row not cleared back to the prompt after Enter: %q", out)
	}

	// Anything that abandons the line reads as a disconnect.
	for name, input := range map[string]string{
		"Ctrl-C": "abc\x03", "Ctrl-A": "abc\x01", "ESC": "abc\x1b", "end of input": "abc",
	} {
		if got, _, err := chatcovReadLine(t, input, 80, "> "); !errors.Is(err, io.EOF) || got != "" {
			t.Errorf("%s: chatReadLine = (%q, %v), want io.EOF", name, got, err)
		}
	}
}

// pipeDisplayLen measures what the terminal shows: no room for colour codes,
// one cell for an escaped pipe, and cells rather than bytes for the rest,
// by grapheme cluster on UTF-8 and by rune on CP437.
func TestChatcovPipeDisplayLen(t *testing.T) {
	for in, want := range map[string]int{
		"":                 0,
		"plain":            5,
		"|15hi|07":         2,
		"|07":              0,
		"a|b":              3, // a pipe that is not a colour code is text
		"|1":               2,
		"|x5ab":            5,
		"|08[|15C|08] |14": 4,
		"café":             4, // cells, not bytes (#911)
		"日本":               4, // a wide character takes two
		"e\u0301":          1, // a combining accent takes none
		"👨\u200d👩\u200d👧":  2, // a joined emoji is one cluster
		"\xC0 ":            2, // a CP437 byte is one character
	} {
		if got := pipeDisplayLen(in, ansi.OutputModeUTF8); got != want {
			t.Errorf("pipeDisplayLen(%q) = %d, want %d", in, got, want)
		}
	}
	// A CP437 terminal is sent one byte per rune, a "?" where the code page
	// has nothing, so every rune is one cell there.
	for in, want := range map[string]int{
		"café":             4,
		"日本":               2,
		"e\u0301":          2,
		"👨\u200d👩\u200d👧":  5,
		"\xC0 ":            2,
		"|08[|15C|08] |14": 4,
	} {
		if got := pipeDisplayLen(in, ansi.OutputModeCP437); got != want {
			t.Errorf("pipeDisplayLen(%q, CP437) = %d, want %d", in, got, want)
		}
	}
}

// wrapPipeText keeps every row within the width, moves or cuts words as
// documented, keeps the spaces between words, drops those at a wrap and
// carries the colour onto the continuation row.
func TestChatcovWrapPipeText(t *testing.T) {
	const white, red, redBG = "\x1b[1;37m", "\x1b[0;31m", "\x1b[41m"
	for _, tc := range []struct {
		name, text string
		width      int
		want       []string
	}{
		{"fits", "aaa bbb", 7, []string{"aaa bbb"}},
		{"fits once colour codes are discounted", "|15aaa|07 |12bbb|07", 7, []string{"|15aaa|07 |12bbb|07"}},
		{"wraps at a word boundary", "aaa bbb ccc", 7, []string{"aaa bbb", ">> ccc"}},
		{"continuation prefix counts against the width", "aaa bbb ccc dd", 7, []string{"aaa bbb", ">> ccc", ">> dd"}},
		{"colour codes do not count when wrapping", "|15aaa|07 |12bbb|07 ccc", 7, []string{"|15aaa|07 |12bbb|07", ">> \x1b[0;37mccc"}},
		{"the row's colour carries on after the prefix", "|15aaa bbb ccc", 7, []string{"|15aaa bbb", ">> " + white + "ccc"}},
		{"a background carries on with a bright foreground", "|B1|15aaa bbb ccc", 7, []string{"|B1|15aaa bbb", ">> " + white + redBG + "ccc"}},
		{"a normal foreground resets the background", "|B1|15aaa bbb|04 ccc", 7, []string{"|B1|15aaa bbb|04", ">> " + red + "ccc"}},
		{"a reset carries on as nothing", "|15aaa|23 bbb ccc", 7, []string{"|15aaa|23 bbb", ">> ccc"}},
		{"a restored background is not read into a digit after it", "|07|B1aaa bbb 000", 7, []string{"|07|B1aaa bbb", ">> \x1b[0;37m" + redBG + "000"}},
		{"a word wider than a row is cut at the edge", "abcdefghij", 7, []string{"abcdefg", ">> hij"}},
		{"a word wider than a row fills the row it starts on", "ab cdefghijklm", 7, []string{"ab cdef", ">> ghij", ">> klm"}},
		{"a cut lands after a colour code, not inside it", "abcdef|15ghij", 7, []string{"abcdef|15g", ">> " + white + "hij"}},
		{"a cut lands after an escaped pipe, not inside it", "abcdef||ghij", 7, []string{"abcdef||", ">> ghij"}},
		{"a wide character is two cells and is not cut", "abcdef日本", 7, []string{"abcdef", ">> 日本"}},
		{"a joined emoji is one cluster", "abcde 👨‍👩‍👧 fgh", 7, []string{"abcde", ">> 👨‍👩‍👧", ">> fgh"}},
		{"accented letters are one cell each", "café au lait", 8, []string{"café au", ">> lait"}},
		{"spaces inside a row are kept", "a  b c   d", 6, []string{"a  b c", ">> d"}},
		{"spaces at a wrap are dropped from both rows", "aaa bbb   ccc", 7, []string{"aaa bbb", ">> ccc"}},
		{"spaces at the end are dropped", "aaa bbb ccc   ", 7, []string{"aaa bbb", ">> ccc"}},
		{"colour codes among dropped spaces still act", "aaaaaa  |12bbbbbb", 7, []string{"aaaaaa|12b", ">> \x1b[1;31mbbbb", ">> \x1b[1;31mb"}},
		{"a space with a combining mark on it is a space", "aaa \u0301bbb ccc", 7, []string{"aaa \u0301bbb", ">> ccc"}},
		{"a combining mark on nothing starts a word", "\u0301aaaaaaaa", 7, []string{"\u0301aaaaaaa", ">> a"}},
		{"nothing but spaces", "          ", 4, []string{""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chatcovEqual(t, "wrapPipeText", wrapPipeText(tc.text, tc.width, ">> ", 3, ansi.OutputModeUTF8), tc.want)
		})
	}
	// On a CP437 terminal each rune is a cell, so a combining accent and a
	// joiner take room of their own and a wide character only one.
	for _, tc := range []struct {
		name, text string
		width      int
		want       []string
	}{
		{"a combining accent is a cell", "cafe\u0301 au lait", 7, []string{"cafe\u0301", ">> au", ">> lait"}},
		{"a wide character is one cell", "abcdef日本", 8, []string{"abcdef日本"}},
	} {
		t.Run("CP437 "+tc.name, func(t *testing.T) {
			chatcovEqual(t, "wrapPipeText", wrapPipeText(tc.text, tc.width, ">> ", 3, ansi.OutputModeCP437), tc.want)
		})
	}
}

func TestChatcovFormatChatMessage(t *testing.T) {
	const sysFmt, userFmt = "*** %s", "<%s> %s"
	if got := formatChatMessage(chat.ChatMessage{Handle: "Bob", Text: "hi"}, "", sysFmt, userFmt); got != "<Bob> hi" {
		t.Errorf("user message = %q, want %q", got, "<Bob> hi")
	}
	// A system message has no author to show, whatever Handle holds.
	if got := formatChatMessage(chat.ChatMessage{Handle: "Bob", Text: "hub restarted", IsSystem: true}, "", sysFmt, userFmt); got != "*** hub restarted" {
		t.Errorf("system message = %q, want %q", got, "*** hub restarted")
	}
}
