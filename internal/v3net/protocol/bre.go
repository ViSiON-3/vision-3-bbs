package protocol

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/lha"
)

// BRELeague maps door links to subscribers or FTN addresses. InterLORD selects the ZIP-based routing rules.
type BRELeague struct {
	GlobalWar  bool           `json:"globalwar,omitempty"`
	FalconsEye bool           `json:"falconseye,omitempty"`
	IronOx     bool           `json:"ironox,omitempty"`
	InterLORD  *InterLORD     `json:"interlord,omitempty"`
	Network    string         `json:"network"`
	League     int            `json:"league"`
	Season     int            `json:"season"`
	Boards     map[int]string `json:"boards"`
}

var breNetwork = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
var breNode = regexp.MustCompile(`^[0-9a-f]{16}$`)
var decimalSequence = regexp.MustCompile(`^[0-9]{3}$`)
var gwFile = regexp.MustCompile(`^[0-9]{3}G[0-9A-F]{4}\.[0-9A-F]{32}$`)
var breFile = regexp.MustCompile(`^[0-9]{3}[BFX][0-9A-F]{4}\.[0-9A-F]{3}$`)

// Board returns zero for an unknown subscriber or invalid roster.
func (g BRELeague) Board(node string) int {
	if g.GlobalWar && (g.FalconsEye || g.IronOx || g.InterLORD != nil || g.Boards[1] == "") {
		return 0
	}
	if g.FalconsEye && (g.InterLORD != nil || g.IronOx || g.Boards[1] == "") {
		return 0
	}
	if g.IronOx && (g.InterLORD != nil || g.Boards[1] == "") {
		return 0
	}
	if !breNetwork.MatchString(g.Network) || g.League < 1 || g.League > 999 || g.Season < 1 {
		return 0
	}
	seen := map[string]int{}
	for b, id := range g.Boards {
		if b < 1 || b > 255 || g.IronOx && b > 100 || !breNode.MatchString(id) || seen[id] != 0 {
			return 0
		}
		seen[id] = b
	}
	return seen[node]
}

// BREPacket carries an unchanged DOS file. The destination is the next hop.
type BREPacket struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

// Route validates a canonical filename and both board numbers.
// Base64 and the JSON envelope must fit the 64 KiB V3Net request limit.
func (p BREPacket) Route(g BRELeague) (int, int, error) {
	if len(p.Data) == 0 || len(p.Data) > 47*1024 {
		return 0, 0, fmt.Errorf("invalid BRE packet name, league or size: %q", p.Name)
	}
	if g.IronOx {
		if err := CheckOx(p.Data); err != nil {
			return 0, 0, err
		}
	}
	if g.InterLORD != nil {
		return g.InterLORD.Route(p)
	}
	return BREPacketRoute(p.Name, g)
}

// BREPacketRoute validates the DOS filename independently of transport size limits.
func BREPacketRoute(name string, g BRELeague) (int, int, error) {
	valid := breFile.MatchString(name) && (g.IronOx || decimalSequence.MatchString(name[9:]))
	if g.GlobalWar {
		valid = gwFile.MatchString(name)
	}
	if !valid || name[:4] != g.PacketPrefix() {
		return 0, 0, fmt.Errorf("invalid BRE filename: %q", name)
	}
	src, _ := strconv.ParseUint(name[4:6], 16, 8)
	dst, _ := strconv.ParseUint(name[6:8], 16, 8)
	if g.GlobalWar && src != 1 && dst != 1 || src == dst || g.Boards[int(src)] == "" || g.Boards[int(dst)] == "" {
		return 0, 0, fmt.Errorf("invalid BRE route: %s", name)
	}
	return int(src), int(dst), nil
}

// ID distinguishes retransmission from reuse of a DOS filename.
func (p BREPacket) ID() string {
	return fmt.Sprintf("%x", sha256.Sum256(append([]byte(p.Name), p.Data...)))
}

// BRERequest selects exactly one operation on the authenticated node's queue.
type BRERequest struct {
	League  int        `json:"league"`
	Season  int        `json:"season"`
	Action  string     `json:"action"`
	Packet  *BREPacket `json:"packet,omitempty"`
	Receipt string     `json:"receipt,omitempty"`
}

// BREResponse returns an accepted ID or the oldest unacknowledged packet.
type BREResponse struct {
	Roster *BRELeague `json:"roster,omitempty"`
	ID     string     `json:"id"`
	Packet *BREPacket `json:"packet,omitempty"`
}

// BREConfig holds the local paths and transport settings for a BRE board.
type BREConfig struct {
	WarEngine string         `json:"war_engine,omitempty"`
	OxEngine  string         `json:"ox_engine,omitempty"`
	FTN       *breftn.Config `json:"ftn,omitempty"`
	BRELeague
	Hub   string `json:"hub"`
	Pin   string `json:"pin"`
	Key   string `json:"key"`
	Game  string `json:"game"`
	Spool string `json:"spool"`
}

// ValidateBREHub restricts game traffic to HTTPS or a hub on this machine.
// The hosting wizard subscribes a hub to itself at http://localhost.
func ValidateBREHub(origin string) error {
	u, err := url.Parse(origin)
	host := ""
	if err == nil {
		host = u.Hostname()
	}
	loopback := host == "127.0.0.1" || host == "::1" || strings.EqualFold(host, "localhost")
	if err != nil || host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" ||
		(u.Scheme != "https" && (u.Scheme != "http" || !loopback)) {
		return errors.New("use an HTTPS hub origin or HTTP loopback")
	}
	return nil
}

// PacketPrefix selects files belonging to the configured DOS league.
func (g BRELeague) PacketPrefix() string {
	if g.GlobalWar {
		return fmt.Sprintf("%03dG", g.League)
	}
	if g.FalconsEye {
		return fmt.Sprintf("%03dF", g.League)
	}
	if g.IronOx {
		return fmt.Sprintf("%03dX", g.League)
	}
	return fmt.Sprintf("%03dB", g.League)
}

// CheckOx verifies the single LHA member and CRC before delivery to DOS.
func CheckOx(data []byte) error {
	files, err := lha.Read(data)
	if err != nil || len(files) != 1 || files[0].Name != "OXPACKET.DAT" || files[0].Size == 0 {
		return errors.New("invalid Iron Ox archive")
	}
	_, err = files[0].Extract(4 << 20)
	return err
}

// DOSName selects the executable stem for BRE-compatible installations.
func (g BRELeague) DOSName() string {
	if g.FalconsEye {
		return "FE"
	}
	return "BRE"
}

// RosterName selects the DOS roster for BRE-compatible installations.
func (g BRELeague) RosterName() string {
	if g.FalconsEye {
		return "FENODES.DAT"
	}
	return "BRNODES.DAT"
}
