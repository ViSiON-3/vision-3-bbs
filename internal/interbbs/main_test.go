package interbbs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/hub"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/keystore"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/leaf"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func TestBREOfflineDeliveryAndIsolation(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	reject := func(err error) {
		t.Helper()
		if err == nil {
			t.Fatal("unexpected success")
		}
	}
	dir := t.TempDir()
	key := func(n string) *keystore.Keystore {
		k, _, e := keystore.Load(filepath.Join(dir, n+".key"))
		check(e)
		return k
	}
	hk := key("hub")
	g := protocol.BRELeague{Network: "test", Season: 1, League: 777, Boards: map[int]string{}}
	var h *hub.Hub
	var server *httptest.Server
	start := func() {
		var err error
		h, err = hub.New(hub.Config{DataDir: dir, Keystore: hk, Networks: []hub.NetworkConfig{{Name: g.Network}}})
		check(err)
		server = httptest.NewServer(h.Mux())
	}
	stop := func() { server.Close(); check(h.Close()) }
	start()
	defer stop()
	games := []string{"one", "two", "three"}
	for i, n := range games {
		k := key(n)
		g.Boards[i+1] = k.NodeID()
		_, err := h.Subscribers().Add(hub.Subscriber{NodeID: k.NodeID(), Network: g.Network, PubKeyB64: k.PubKeyBase64(), Status: "active"})
		check(err)
		for _, d := range []string{"IN", "OUTBOUND"} {
			check(os.MkdirAll(filepath.Join(dir, n, d), 0700))
		}
		check(os.WriteFile(filepath.Join(dir, n, "BBS.CFG"), []byte("a\r\nb\r\nc\r\nd\r\ne\r\n777\r\nNONE\r\n"), 0600))
	}
	write := func(name string, v any) {
		raw, e := json.Marshal(v)
		check(e)
		check(os.WriteFile(filepath.Join(dir, name), raw, 0600))
	}
	syncBoard := func(n string) error {
		write(n+".json", config{BRELeague: g, Hub: server.URL, Pin: hk.PubKeyBase64(), Key: filepath.Join(dir, n+".key"), Game: filepath.Join(dir, n), Spool: filepath.Join(dir, "spool")})
		return run(filepath.Join(dir, n+".json"))
	}
	reject(syncBoard("one"))
	write("bre.json", g)
	{
		fe := g
		fe.FalconsEye = true
		write("falconseye.json", fe)
		name := "777F0102.001"
		data := []byte("opaque FE data")
		check(os.WriteFile(filepath.Join(dir, "one", "OUTBOUND", name), data, 0600))
		syncFE := func(n string) error {
			return exchangeBoard(t.Context(), config{BRELeague: fe, Hub: server.URL, Pin: hk.PubKeyBase64(), Key: filepath.Join(dir, n+".key"), Game: filepath.Join(dir, n), Spool: filepath.Join(dir, "fe-spool")})
		}
		check(syncFE("one"))
		check(syncBoard("two"))
		path := filepath.Join(dir, "two", "IN", name)
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("BRE received FE packet")
		}
		check(syncFE("two"))
		got, err := os.ReadFile(path)
		check(err)
		if !bytes.Equal(got, data) {
			t.Fatal("FE payload changed")
		}
		check(os.Remove(path))
		check(syncFE("two"))
		if _, err = os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("acknowledged FE file replayed")
		}
	}
	name := "777B0102.001"
	out := filepath.Join(dir, "one", "OUTBOUND", name)
	in := filepath.Join(dir, "two", "IN", name)
	data := []byte{0, 255, 26, 13, 10}
	put := func() { check(os.WriteFile(out, data, 0600)); check(syncBoard("one")) }
	flag := filepath.Join(dir, "one", "INUSE.FLG")
	check(os.WriteFile(flag, nil, 0600))
	reject(syncBoard("one"))
	check(os.Remove(flag))
	put()
	put()
	stop()
	start()
	check(syncBoard("three"))
	if entries, e := os.ReadDir(filepath.Join(dir, "three", "IN")); e != nil || len(entries) != 0 {
		t.Fatal("wrong recipient")
	}
	call := func(n string, q protocol.BRERequest) error {
		l := leaf.New(leaf.Config{Network: g.Network, HubURL: server.URL, HubPubKeyB64: hk.PubKeyBase64(), Keystore: key(n)})
		q.League = 777
		_, e := l.ExchangeBRE(t.Context(), q)
		return e
	}
	p := protocol.BREPacket{Name: name, Data: data}
	reject(call("three", protocol.BRERequest{Action: "ack", Season: 1, Receipt: p.ID()}))
	reject(call("three", protocol.BRERequest{Action: "send", Season: 1, Packet: &p}))
	reject(call("one", protocol.BRERequest{Action: "send", Season: 2, Packet: &p}))
	check(os.WriteFile(in, []byte("old"), 0600))
	check(syncBoard("two"))
	got, e := os.ReadFile(in)
	check(e)
	if string(got) != "old" {
		t.Fatal("overwrote pending game file")
	}
	check(os.Remove(in))
	check(syncBoard("two"))
	got, e = os.ReadFile(in)
	check(e)
	if !bytes.Equal(got, data) {
		t.Fatal("changed game packet")
	}
	check(os.Remove(in))
	put()
	check(syncBoard("two"))
	if _, e = os.Stat(in); !os.IsNotExist(e) {
		t.Fatal("replayed acknowledged packet")
	}
	data = []byte("new")
	put()
	check(syncBoard("two"))
	got, e = os.ReadFile(in)
	check(e)
	if !bytes.Equal(got, data) {
		t.Fatal("lost reused filename")
	}
	// A reused name must wait for import without blocking maintenance.
	check(os.Remove(in))
	data = []byte("first")
	put()
	data = []byte("second")
	put()
	for _, want := range []string{"first", "second"} {
		if err := syncBoard("two"); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(in)
		if err != nil || string(b) != want {
			t.Fatalf("want %s got %q, %v", want, b, err)
		}
		if err = os.Remove(in); err != nil {
			t.Fatal(err)
		}
	}

	// Cancellation during a poll must release the game reservation.
	t.Chdir(dir)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		cancel()
		<-release
	}))
	defer slow.Close()
	defer close(release)
	write("board.json", config{BRELeague: g, Hub: slow.URL, Pin: hk.PubKeyBase64(), Key: filepath.Join(dir, "one.key"), Game: filepath.Join(dir, "one"), Spool: filepath.Join(dir, "spool")})
	if err := syncGame(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if _, err := os.Stat(flag); !os.IsNotExist(err) {
		t.Fatalf("stale game reservation: %v", err)
	}
}

// If the hub misses the receipt, BRE may already have consumed the file.
func TestBRELostReceiptDoesNotRepublishConsumedAttack(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "IN")
	if err := os.Mkdir(in, 0700); err != nil {
		t.Fatal(err)
	}
	s := syncer{cfg: config{Game: dir, BRELeague: protocol.BRELeague{League: 777, Boards: map[int]string{1: "1111111111111111", 2: "2222222222222222"}}}, board: 2, dir: dir}
	p := protocol.BREPacket{Name: "777B0102.001", Data: []byte("attack")}
	r := protocol.BREResponse{ID: p.ID(), Packet: &p}
	path := filepath.Join(in, p.Name)
	if err := s.deliver(r); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := s.deliver(r); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("replayed a consumed attack")
	}
	p.Data = []byte("different")
	if err := s.deliver(r); err == nil {
		t.Fatal("accepted a mismatched receipt")
	}
	r.ID = p.ID()
	if err := os.WriteFile(filepath.Join(dir, "pending-"+r.ID), p.Data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.deliver(r); err == nil {
		t.Fatal("retried an ambiguous import")
	}
}
