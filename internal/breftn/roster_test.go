package breftn

import (
	"fmt"
	"strings"
	"testing"
)

func fmtInts(v []int) string { return fmt.Sprint(v) }

func TestRosterFindsSparseBoardAndPreservesHostRouting(t *testing.T) {
	raw := "1 HOST 10\nNorth\n400/101\nTown\nON\nCAN\n\n10\nSouth\n21:400/102.2\nTown\nON\nCAN\n\n"
	r, e := Parse([]byte(raw), "21:400/102.2")
	if e != nil || r.Local != 10 || r.Name != "South" || r.Addresses[1] != "21:400/101" || string(r.Data) != strings.ReplaceAll(raw, "\n", "\r\n") {
		t.Fatalf("%+v %v", r, e)
	}
	for _, bad := range []string{raw + raw, strings.Replace(raw, "10\nSouth", "1\nSouth", 1), strings.Replace(raw, "400/101", "400/102.2", 1), raw[:len(raw)-8]} {
		if _, e = Parse([]byte(bad), "21:400/102.2"); e == nil {
			t.Fatal("accepted invalid roster")
		}
	}
	if _, e = Parse([]byte(raw), "21:400/999"); e == nil {
		t.Fatal("joined without an assignment")
	}
}

func manualTree() []Entry {
	hosts := map[int][]int{1: {2, 4}, 2: {3, 5, 7, 8}, 4: {6, 9, 11}, 11: {10}}
	var entries []Entry
	for i := 11; i >= 1; i-- {
		entries = append(entries, Entry{Board: i, Name: "Board", Address: fmt.Sprintf("21:1/%d", 100+i), Hosts: hosts[i]})
	}
	return entries
}

// Catches a generated roster that the join wizard, and so BRE, cannot read.
func TestBuildRoundTripsThroughParseInBoardOrder(t *testing.T) {
	data, err := Build(manualTree())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "1 HOST 2 4\r\nBoard\r\n21:1/101\r\n--\r\n--\r\n---\r\n\r\n2 HOST 3 5 7 8\r\n") {
		t.Fatalf("unexpected roster:\n%s", data)
	}
	r, err := Parse(data, "21:1/103")
	if err != nil || r.Local != 3 || len(r.Entries) != 11 || string(r.Data) != string(data) {
		t.Fatalf("%+v %v", r, err)
	}
	again, err := Build(r.Entries)
	if err != nil || string(again) != string(data) {
		t.Fatalf("re-export changed the roster: %v\n%s", err, again)
	}
}

// Catches invalid assignments leaving the wizard as a roster BRE would
// misroute: shared numbers or addresses, unknown or doubly hosted boards,
// loops and text that breaks the seven-line layout.
func TestBuildRefusesInvalidAssignments(t *testing.T) {
	ok := []Entry{{Board: 1, Name: "North", Address: "21:1/1"}, {Board: 2, Name: "South", Address: "21:1/2"}, {Board: 3, Name: "East", Address: "21:1/3"}}
	if _, err := Build(ok); err != nil {
		t.Fatal(err)
	}
	change := func(f func(e []Entry)) []Entry {
		e := append([]Entry(nil), ok...)
		f(e)
		return e
	}
	bad := map[string][]Entry{
		"repeated board":   change(func(e []Entry) { e[1].Board = 1 }),
		"board zero":       change(func(e []Entry) { e[1].Board = 0 }),
		"board 256":        change(func(e []Entry) { e[1].Board = 256 }),
		"shared address":   change(func(e []Entry) { e[1].Address = "21:1/1.0" }),
		"zoneless address": change(func(e []Entry) { e[1].Address = "1/2" }),
		"bad address":      change(func(e []Entry) { e[1].Address = "nowhere" }),
		"empty name":       change(func(e []Entry) { e[1].Name = " " }),
		"line break":       change(func(e []Entry) { e[1].City = "A\r\nB" }),
		"non-ASCII":        change(func(e []Entry) { e[1].Name = "Caf\u00e9" }),
		"hosts itself":     change(func(e []Entry) { e[0].Hosts = []int{1} }),
		"hosts unknown":    change(func(e []Entry) { e[0].Hosts = []int{9} }),
		"two hosts":        change(func(e []Entry) { e[0].Hosts, e[1].Hosts = []int{3}, []int{3} }),
		"loop":             change(func(e []Entry) { e[0].Hosts, e[1].Hosts = []int{2}, []int{1} }),
	}
	for name, entries := range bad {
		if data, err := Build(entries); err == nil {
			t.Errorf("%s accepted:\n%s", name, data)
		}
	}
}

// Catches link checks that disagree with BRE. The expected hops are what
// BRE 0.988 reports under Routing Setup in BRE TEST for the same rosters.
func TestNextHopsFollowBREHostRouting(t *testing.T) {
	hops := func(entries []Entry, local int) string {
		return strings.Trim(fmtInts(Roster{Entries: entries, Local: local}.NextHops()), "[]")
	}
	tree := manualTree()
	for local, want := range map[int]string{1: "2 4", 3: "2", 2: "1 3 5 7 8", 11: "4 10", 10: "11"} {
		if got := hops(tree, local); got != want {
			t.Errorf("tree board %d: next hops %q, want %q", local, got, want)
		}
	}
	mixed := []Entry{{Board: 1}, {Board: 2, Hosts: []int{3, 5}}, {Board: 3}, {Board: 4}, {Board: 5}, {Board: 6}}
	for local, want := range map[int]string{1: "2 3 4 5 6", 2: "1 3 4 5 6", 3: "2"} {
		if got := hops(mixed, local); got != want {
			t.Errorf("mixed board %d: next hops %q, want %q", local, got, want)
		}
	}
}
