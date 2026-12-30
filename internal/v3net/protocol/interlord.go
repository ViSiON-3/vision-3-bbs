package protocol

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/jam"
)

// InterLORD maps league links to the DOS addresses used by Inter-LORD 3.00.
type InterLORD struct {
	Tag       string         `json:"tag"`
	Addresses map[int]string `json:"addresses"`
	HubBoard  int            `json:"hub_board"`
}

var lordName = regexp.MustCompile(`^IL([0-9]{2})[0-5][0-9][0-9]{2}\.([A-Z]{1,3})$`)
var lordMember = regexp.MustCompile(`^(FROMBBS\.DAT|ILORDMSG\.DAT|BBSDATA\.[1-9][0-9]?|INTERBBS\.CFG|IGMINFO\.DAT|LEAGUE\.ASC)$`)

// Destination returns the DOS next hop, or zero for unrelated files.
func (l InterLORD) Destination(name string) int {
	m := lordName.FindStringSubmatch(name)
	if m == nil || m[2] != l.Tag {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	if l.Addresses[n] == "" {
		return 0
	}
	return n
}

// Route checks the archive before it reaches PKUNZIP. FROMBBS is the
// forwarding hop, not necessarily the warrior's home board.
func (l InterLORD) Route(p BREPacket) (int, int, error) {
	invalid := errors.New("invalid or unsupported Inter-LORD packet")
	to := l.Destination(p.Name)
	if to == 0 || len(p.Data) > 4<<20 {
		return 0, 0, invalid
	}
	z, e := zip.NewReader(bytes.NewReader(p.Data), int64(len(p.Data)))
	if e != nil || len(z.File) > 110 {
		return 0, 0, invalid
	}
	seen := map[string]bool{}
	var sender string
	var total uint64
	for _, f := range z.File {
		n := strings.ToUpper(f.Name)
		if seen[n] || !lordMember.MatchString(n) || !f.Mode().IsRegular() || f.UncompressedSize64 > 4<<20 {
			return 0, 0, fmt.Errorf("unsupported Inter-LORD member %q", f.Name)
		}
		seen[n] = true
		total += f.UncompressedSize64
		if total > 8<<20 {
			return 0, 0, invalid
		}
		r, err := f.Open()
		if err != nil {
			return 0, 0, err
		}
		b, err := io.ReadAll(io.LimitReader(r, int64(f.UncompressedSize64)+1))
		err = errors.Join(err, r.Close())
		if err != nil || uint64(len(b)) != f.UncompressedSize64 {
			return 0, 0, invalid
		}
		if n == "FROMBBS.DAT" {
			sender = strings.TrimSpace(string(b))
		}
	}
	from := 0
	for id, addr := range l.Addresses {
		if addr == sender {
			from = id
		}
	}
	// Coordinator updates can traverse the hub, but ordinary members
	// cannot submit rule or IGM changes.
	if (seen["INTERBBS.CFG"] || seen["IGMINFO.DAT"] || seen["LEAGUE.ASC"]) && from != 1 && from != l.HubBoard {
		return 0, 0, invalid
	}
	if from == 0 || from == to || from != l.HubBoard && to != l.HubBoard {
		return 0, 0, invalid
	}
	return from, to, nil
}

// Validate checks the wagon-wheel topology and canonical FTN addresses.
func (l InterLORD) Validate() error {
	if l.Addresses[1] == "" || len(l.Addresses) < 2 || l.Addresses[l.HubBoard] == "" || l.Destination(fmt.Sprintf("IL%02d0000.%s", l.HubBoard, l.Tag)) == 0 {
		return errors.New("invalid Inter-LORD league")
	}
	seen := map[string]bool{}
	for id, s := range l.Addresses {
		a, err := jam.ParseAddress(s)
		if id < 1 || id > 99 || err != nil || a.String() != s || seen[s] {
			return fmt.Errorf("invalid Inter-LORD link %d", id)
		}
		seen[s] = true
	}
	return nil
}
