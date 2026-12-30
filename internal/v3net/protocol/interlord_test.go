package protocol

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestInterLORDForwarderAndDestination(t *testing.T) {
	l := InterLORD{Tag: "LAB", Addresses: map[int]string{1: "21:400/101", 2: "21:400/102", 3: "21:400/103"}, HubBoard: 1}
	if err := l.Validate(); err != nil {
		t.Fatal(err)
	}
	packet := func(sender, name, member string) BREPacket {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for _, v := range [][2]string{{"FROMBBS.DAT", sender + "\r\n"}, {member, "abc"}} {
			w, e := z.Create(v[0])
			if e != nil {
				t.Fatal(e)
			}
			if _, e = w.Write([]byte(v[1])); e != nil {
				t.Fatal(e)
			}
		}
		if e := z.Close(); e != nil {
			t.Fatal(e)
		}
		return BREPacket{Name: name, Data: b.Bytes()}
	}
	const n = "IL024599.LAB"
	p := packet(l.Addresses[1], n, "BBSDATA.3")
	if from, to, e := l.Route(p); e != nil || from != 1 || to != 2 {
		t.Fatalf("%d -> %d: %v", from, to, e)
	}
	for _, bad := range []BREPacket{
		packet(l.Addresses[3], n, "ILORDMSG.DAT"), packet("21:400/104", n, "ILORDMSG.DAT"),
		packet(l.Addresses[1], n, "UPDATE.EXE"), packet(l.Addresses[1], n, "RESET.DAT"), packet(l.Addresses[1], n, "../ILORDMSG.DAT"),
		packet(l.Addresses[1], "IL024599.XXX", "ILORDMSG.DAT"), packet(l.Addresses[1], n, "frombbs.dat"),
		{Name: n, Data: []byte("not a zip")},
	} {
		if _, _, err := l.Route(bad); err == nil {
			t.Fatalf("accepted invalid %s", bad.Name)
		}
	}
}
