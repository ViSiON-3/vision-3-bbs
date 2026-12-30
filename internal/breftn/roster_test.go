package breftn

import (
	"strings"
	"testing"
)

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
