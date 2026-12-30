package interbbs

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/hub"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/keystore"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/leaf"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func TestLordNodeRejectsClosedPortAndMissingFossil(t *testing.T) {
	node := "OPEN\r\nFOSSIL\r\nCOMPORT 1\r\nLOCKBAUD 38400\r\nBBSTYPE DOORSYS\r\nBBSDROP C:\\LORD\\\r\n"
	if err := validateLordNode([]byte(node)); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"OPEN", "FOSSIL"} {
		if validateLordNode([]byte(strings.Replace(node, key, "NO"+key, 1))) == nil {
			t.Fatal(key)
		}
	}
	drop, err := lordDrop("Alice", 30)
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Split(string(drop), "\r\n")
	if fields[9] != "Alice" || fields[17] != "1800" || fields[18] != "30" || fields[35] != "Alice" {
		t.Fatal(fields)
	}
	if _, err = lordDrop("ABC\r\nSYSOP", 10); err == nil {
		t.Fatal("drop file injection")
	}
}

func lordTestPacket(t *testing.T, from string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, pair := range [][2]string{{"ILORDMSG.DAT", "body"}, {"FROMBBS.DAT", from + "\r\n"}} {
		w, err := z.Create(pair[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte(pair[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestLordBinkdCollisionAndNetmailRoute(t *testing.T) {
	root := t.TempDir()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	path := func(n string) string { return filepath.Join(root, n) }
	for _, d := range []string{"secure", "FD/INBOUND", "FD/NETMAIL", "LORD/IL/OUTBOUND", "spool", "bso"} {
		check(os.MkdirAll(path(d), 0700))
	}
	l := &protocol.InterLORD{Tag: "LAB", HubBoard: 1, Addresses: map[int]string{1: "21:400/101", 2: "21:500/102", 3: "21:400/103"}}
	s := syncer{board: 1, dir: path("spool"), cfg: config{Game: root, FTN: &breftn.Config{Board: 1, Links: map[int]bool{2: true, 3: true}, Inbound: path("secure"), Outbound: path("bso")}, BRELeague: protocol.BRELeague{InterLORD: l}}}
	one, two := lordTestPacket(t, l.Addresses[2]), lordTestPacket(t, l.Addresses[3])
	check(os.WriteFile(path("secure/IL010101.LAB"), one, 0600))
	check(os.WriteFile(path("secure/IL010101.LAB.1"), two, 0600))
	for _, want := range [][]byte{one, two} {
		check(s.lordInbound())
		file := path("FD/INBOUND/IL010101.LAB")
		got, e := os.ReadFile(file)
		check(e)
		if !bytes.Equal(got, want) {
			t.Fatal("lost same-name packet")
		}
		check(os.Remove(file))
	}
	raw := make([]byte, 190)
	copy(raw[72:], `C:\LORD\IL\OUTBOUND\IL020101.LAB`)
	for off, v := range map[int]uint16{166: 103, 168: 101, 172: 400, 174: 500, 176: 21, 178: 21, 186: 0x191} {
		binary.LittleEndian.PutUint16(raw[off:], v)
	}
	if _, _, e := s.lordAttach(raw); e == nil {
		t.Fatal("accepted mismatched attach")
	}
	raw[166] = 102
	packet := path("LORD/IL/OUTBOUND/IL020101.LAB")
	msg := path("FD/NETMAIL/1.MSG")
	check(os.WriteFile(msg, raw, 0600))
	check(os.WriteFile(packet, lordTestPacket(t, l.Addresses[1]), 0600))
	check(os.WriteFile(path("bso/01f40066.bsy"), nil, 0600))
	check(s.lordSend(t.Context()))
	check(os.Remove(path("bso/01f40066.bsy")))
	check(os.WriteFile(msg, raw, 0600))
	check(os.WriteFile(packet, lordTestPacket(t, l.Addresses[1]), 0600))
	if err := s.lordSend(t.Context()); !errors.Is(err, errLordQueued) {
		t.Fatal("expected a deferred reused name")
	}
	for _, f := range []string{msg, packet} {
		_, err := os.Stat(f)
		check(err)
	}
	check(os.WriteFile(path("FD/INBOUND/IL010101.LAB"), one, 0600))
	for _, pending := range []error{leaf.ErrBREQueueFull, errLordQueued, os.ErrPermission} {
		var ops []string
		err := s.lordDrain(t.Context(), pending, func(_ context.Context, mode string) error { ops = append(ops, mode); return nil })
		want := "inbound"
		if pending == os.ErrPermission {
			want = ""
		}
		if !errors.Is(err, pending) || strings.Join(ops, ",") != want {
			t.Fatalf("pending %v got %v, operations %v", pending, err, ops)
		}
	}
	data, e := os.ReadFile(path("bso/01f40066.dlo"))
	check(e)
	if string(data) != "^"+path("spool/IL020101.LAB")+"\n" {
		t.Fatal(string(data))
	}
}

func TestLordSignedQueueRejectsSpoofAndIsolatesBRE(t *testing.T) {
	dir := t.TempDir()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	key := func(n string) *keystore.Keystore { k, _, e := keystore.Load(filepath.Join(dir, n)); check(e); return k }
	hk := key("hub")
	h, e := hub.New(hub.Config{DataDir: dir, Keystore: hk, Networks: []hub.NetworkConfig{{Name: "test"}}})
	check(e)
	defer func() { check(h.Close()) }()
	srv := httptest.NewServer(h.Mux())
	defer srv.Close()
	g := protocol.BRELeague{Network: "test", League: 118, Season: 1, Boards: map[int]string{}}
	clients := map[int]*leaf.Leaf{}
	for i, n := range []string{"one", "two", "three"} {
		k := key(n)
		g.Boards[i+1] = k.NodeID()
		_, e = h.Subscribers().Add(hub.Subscriber{NodeID: k.NodeID(), Network: g.Network, PubKeyB64: k.PubKeyBase64(), Status: "active"})
		check(e)
		clients[i+1] = leaf.New(leaf.Config{Network: g.Network, Keystore: k, HubURL: srv.URL, HubPubKeyB64: hk.PubKeyBase64()})
	}
	save := func(file string) {
		b, e := json.Marshal(g)
		check(e)
		check(os.WriteFile(filepath.Join(dir, file), b, 0600))
	}
	save("bre.json")
	g.InterLORD = &protocol.InterLORD{Tag: "LAB", HubBoard: 1, Addresses: map[int]string{1: "21:400/101", 2: "21:400/102", 3: "21:400/103"}}
	save("interlord.json")
	p := protocol.BREPacket{Name: "IL010101.LAB", Data: lordTestPacket(t, "21:400/102")}
	req := protocol.BRERequest{Action: "send", League: 118, Season: 1, Packet: &p}
	if _, e = clients[3].ExchangeInterLORD(t.Context(), req); e == nil {
		t.Fatal("accepted spoofed sender")
	}
	// Simulate a stop after moving the file to the spool but before
	// retiring the DOS netmail. A retry must retire it before sending.
	mail := filepath.Join(dir, "FD", "NETMAIL")
	check(os.MkdirAll(mail, 0700))
	raw := make([]byte, 190)
	copy(raw[72:], `C:\LORD\IL\OUTBOUND\`+p.Name)
	for off, v := range map[int]uint16{166: 101, 168: 102, 172: 400, 174: 400, 176: 21, 178: 21, 186: 0x191} {
		binary.LittleEndian.PutUint16(raw[off:], v)
	}
	msg := filepath.Join(mail, "1.MSG")
	check(os.WriteFile(msg, raw, 0600))
	check(os.WriteFile(filepath.Join(dir, p.Name), p.Data, 0600))
	sender := syncer{cfg: config{Game: dir, BRELeague: g}, board: 2, client: clients[2], dir: dir}
	check(sender.lordSend(t.Context()))
	if _, err := os.Stat(msg); !os.IsNotExist(err) {
		t.Fatal("stale attachment after retry", err)
	}
	res, e := clients[2].ExchangeInterLORD(t.Context(), req)
	check(e)
	if res.ID != p.ID() {
		t.Fatal("wrong receipt")
	}
	poll := protocol.BRERequest{Action: "poll", League: 118, Season: 1}
	res, e = clients[1].ExchangeBRE(t.Context(), poll)
	check(e)
	if res.Packet != nil {
		t.Fatal("BRE exposed LORD queue")
	}
	check(os.MkdirAll(filepath.Join(dir, "FD", "INBOUND"), 0700))
	s := syncer{cfg: config{Game: dir, BRELeague: g}, board: 1, client: clients[1], dir: dir}
	check(s.receive(t.Context()))
	b, e := os.ReadFile(filepath.Join(dir, "FD", "INBOUND", p.Name))
	check(e)
	if !bytes.Equal(p.Data, b) {
		t.Fatal("payload changed")
	}
	_, e = clients[2].ExchangeInterLORD(t.Context(), req)
	check(e)
	res, e = clients[1].ExchangeInterLORD(t.Context(), poll)
	check(e)
	if res.Packet != nil {
		t.Fatal("replayed acknowledged packet")
	}
}

func TestLordRosterRequiresFirstLinkToBeHub(t *testing.T) {
	l := &protocol.InterLORD{Tag: "LAB", HubBoard: 2, Addresses: map[int]string{1: "21:400/101", 2: "21:400/102"}}
	a := "LinkWith 21:400/101\r\nLinkNumber 1\r\n"
	b := "LinkWith 21:400/102\r\nLinkNumber 2\r\n"
	if got, err := parseRoster([]byte(b+a), l.Tag); err != nil || got.HubBoard != 2 {
		t.Fatal(err)
	}
	for _, bad := range []string{a + b, b, b + b, "Use_Wagon_Wheel FALSE\n" + b + a} {
		if got, err := parseRoster([]byte(bad), l.Tag); err == nil && got.HubBoard == 2 {
			t.Fatal("accepted mismatched league", bad)
		}
	}
}
