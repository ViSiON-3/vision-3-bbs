package protocol

import "testing"

func TestBRERefusesAmbiguousRosterAndUnsafeDOSNames(t *testing.T) {
	const id = "1234567890abcdef"
	g := BRELeague{Network: "pilot", League: 7, Season: 1, Boards: map[int]string{1: id, 10: "9876543210abcdef"}}
	if g.Board(id) != 1 {
		t.Fatal("valid member refused")
	}
	p := BREPacket{Name: "007B010A.001", Data: []byte{1}}
	if a, b, err := p.Route(g); err != nil || a != 1 || b != 10 {
		t.Fatalf("hex routing: %d %d %v", a, b, err)
	}
	p.Data = make([]byte, 47*1024+1)
	if _, _, err := p.Route(g); err == nil {
		t.Fatal("oversized payload")
	}
	for _, name := range []string{"../007B010A.001", "008B010A.001", "007B0101.001", "007B010B.001", "007B010A.EXE", "BRNODES.007", "007B010A.001\n"} {
		p = BREPacket{Name: name, Data: []byte{1}}
		if _, _, err := p.Route(g); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	g.Boards[2] = id
	if g.Board(id) != 0 {
		t.Fatal("ambiguous membership")
	}
}

// Catches league setup refusing the self-subscription the hosting wizard
// writes as http://localhost:<port>.
func TestValidateBREHubAcceptsGeneratedLocalhostSubscription(t *testing.T) {
	for _, origin := range []string{"http://localhost:8765", "http://LOCALHOST:8765", "http://127.0.0.1:8765", "http://[::1]:8765", "https://hub.example.org"} {
		if err := ValidateBREHub(origin); err != nil {
			t.Errorf("ValidateBREHub(%q) = %v, want accepted", origin, err)
		}
	}
	for _, origin := range []string{"http://hub.example.org:8765", "http://localhost.example.org:8765", "http://192.168.1.10:8765", "http://localhost:8765/path", "ftp://localhost"} {
		if err := ValidateBREHub(origin); err == nil {
			t.Errorf("ValidateBREHub(%q) accepted, want refused", origin)
		}
	}
}
