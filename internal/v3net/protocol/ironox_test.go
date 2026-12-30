package protocol

import "testing"

func TestOxRejectsMixedRoutesAndCorruptMembers(t *testing.T) {
	g := BRELeague{IronOx: true, League: 117, Season: 1, Network: "ox", Boards: map[int]string{1: "1111111111111111", 100: "aaaaaaaaaaaaaaaa"}}
	if g.Board(g.Boards[100]) != 100 {
		t.Fatal("colony 100")
	}
	// Stored LHA member with one zero byte, CRC16 zero.
	header := make([]byte, 36)
	header[0], header[7], header[11], header[21] = 34, 1, 1, 12
	copy(header[2:], "-lh0-")
	copy(header[22:], "OXPACKET.DAT")
	for _, v := range header[2:] {
		header[1] += v
	}
	p := BREPacket{Name: "117X0164.001", Data: append(header, 0, 0)}
	if a, b, e := p.Route(g); e != nil || a != 1 || b != 100 {
		t.Fatal(a, b, e)
	}
	for _, name := range []string{"117B0164.001", "117X0101.001", "118X0164.001", "117X0164.001.1", "../117X0164.001"} {
		if _, _, e := BREPacketRoute(name, g); e == nil {
			t.Error(name)
		}
	}
	for _, seq := range []string{"009", "00A", "0FF", "FA0"} {
		p.Name = "117X0164." + seq
		if _, _, err := p.Route(g); err != nil {
			t.Fatal(seq, err)
		}
	}
	g.IronOx = false
	if _, _, err := BREPacketRoute("117B0164.00A", g); err == nil {
		t.Fatal("BRE accepted hexadecimal sequence")
	}
	if _, _, e := p.Route(g); e == nil {
		t.Fatal("cross-game delivery")
	}
	g.IronOx = true
	p.Data[36] = 1
	if _, _, e := p.Route(g); e == nil {
		t.Fatal("bad CRC")
	}
	g.Boards[101] = "bbbbbbbbbbbbbbbb"
	if g.Board(g.Boards[1]) != 0 {
		t.Fatal("oversized roster")
	}
}
