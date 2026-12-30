package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/jam"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func TestFTNFlowUsesZoneAndPoint(t *testing.T) {
	if got := filepath.ToSlash(flowPath("out", &jam.FidoAddress{Zone: 21}, &jam.FidoAddress{Zone: 2, Net: 400, Node: 102, Point: 3})); got != "out.002/01900066.pnt/00000003.dlo" {
		t.Fatal(got)
	}
}
func TestFTNOnlyMovesOwnLeagueAndPreservesBusyFlows(t *testing.T) {
	root := t.TempDir()
	path := func(names ...string) string { return filepath.Join(root, filepath.Join(names...)) }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"IN", "OUTBOUND", "secure", "out", "spool"} {
		must(os.Mkdir(path(d), 0700))
	}
	put := func(file, data string) { must(os.WriteFile(file, []byte(data), 0600)) }
	want := func(file, data string) {
		t.Helper()
		b, e := os.ReadFile(file)
		must(e)
		if string(b) != data {
			t.Fatalf("%s: %q", file, b)
		}
	}
	put(path("BRNODES.DAT"), "1\nA\n21:400/101\nCity\nON\nCA\n\n2\nB\n21:400/102\nCity\nON\nCA\n\n")
	f := &breftn.Config{Board: 1, Links: map[int]bool{2: true}, Inbound: path("secure"), Outbound: path("out")}
	s := syncer{cfg: config{Game: root, FTN: f, BRELeague: protocol.BRELeague{League: 456, Boards: map[int]string{1: "21:400/101", 2: "21:400/102"}}}, board: 1, dir: path("spool")}
	sync := func() { must(s.exchangeFTN(t.Context(), "21:400/101")) }
	for _, n := range []string{"test.pkt", "456B0203.001", "777B0201.001", "456B0301.001"} {
		put(path("secure", n), "leave")
	}
	put(path("secure", "456b0201.001"), "new")
	put(path("IN", "456B0201.001"), "old")
	name := "456B0102.001"
	put(path("OUTBOUND", name), "message")
	flow := path("out", "01900066.dlo")
	put(flow, "other")
	sync()
	want(flow, "other")
	want(path("IN", "456B0201.001"), "old")
	want(path("secure", "456b0201.001"), "new")
	must(os.Remove(flow))
	must(os.Remove(path("IN", "456B0201.001")))
	sync()
	want(path("IN", "456B0201.001"), "new")
	want(path("spool", name), "message")
	want(flow, "^"+path("spool", name)+"\n")
	for _, n := range []string{"test.pkt", "456B0203.001", "777B0201.001", "456B0301.001"} {
		want(path("secure", n), "leave")
	}
}
