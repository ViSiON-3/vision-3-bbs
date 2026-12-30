package interbbs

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
	// A new export can reuse a DOS name before the old attachment
	// has had a chance to acquire its own flow.
	put(path("OUTBOUND", name), "next")
	must(os.Remove(flow))
	must(os.Remove(path("IN", "456B0201.001")))
	sync()
	want(path("IN", "456B0201.001"), "new")
	want(path("spool", name), "message")
	want(flow, "^"+path("spool", name)+"\n")
	want(path("OUTBOUND", name), "next")
	must(os.Remove(flow))
	must(os.Remove(path("spool", name)))
	sync()
	want(path("spool", name), "next")
	want(flow, "^"+path("spool", name)+"\n")
	for _, n := range []string{"test.pkt", "456B0203.001", "777B0201.001", "456B0301.001"} {
		want(path("secure", n), "leave")
	}
}

func TestFTNInboundRetriesBinkdSuffixAndRejectsSameDirectory(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	s := syncer{board: 1, cfg: config{FTN: &breftn.Config{Links: map[int]bool{2: true}}, BRELeague: protocol.BRELeague{League: 456, Boards: map[int]string{1: "21:400/101", 2: "21:400/102"}}}}
	const name = "456B0201.001"
	for _, suffix := range []string{"", ".1", ".tmp"} {
		if err := os.WriteFile(filepath.Join(src, name+suffix), []byte("packet"+suffix), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.moveFTN(t.Context(), src, src, true); err == nil {
		t.Error("accepted identical directories")
	}
	for _, suffix := range []string{"", ".1"} {
		if err := s.moveFTN(t.Context(), src, dst, true); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dst, name)
		if b, err := os.ReadFile(path); err != nil || string(b) != "packet"+suffix {
			t.Fatalf("packet %q: %s %v", suffix, b, err)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(src, name+".tmp")); err != nil {
		t.Fatal(err)
	}
}

func TestFTNZoneLessLocalAddressUsesConfiguredZone(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"IN", "OUTBOUND", "secure", "spool"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	roster := "1\nA\n400/101\nCity\nON\nCA\n\n2\nB\n400/102\nCity\nON\nCA\n\n"
	if err := os.WriteFile(filepath.Join(root, "BRNODES.DAT"), []byte(roster), 0600); err != nil {
		t.Fatal(err)
	}
	f := &breftn.Config{Board: 1, Inbound: filepath.Join(root, "secure"), Links: map[int]bool{2: true}}
	s := syncer{cfg: config{Game: root, FTN: f, BRELeague: protocol.BRELeague{League: 456, Boards: map[int]string{1: "21:400/101", 2: "21:400/102"}}}, board: 1, dir: filepath.Join(root, "spool")}
	if err := s.exchangeFTN(t.Context(), "400/101"); err != nil {
		t.Fatal(err)
	}
	if err := s.exchangeFTN(t.Context(), "400/102"); err == nil {
		t.Fatal("accepted a changed local board")
	}
}
