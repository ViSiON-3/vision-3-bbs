package ftn

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

// NodelistNet is one net of a zone as the nodelist lists it: the entry that
// opens it, then its systems. Networks number a zone's coordinator and any
// systems listed before the first Region or Host under a net with the zone's
// own number, which the Zone entry opens.
type NodelistNet struct {
	Head  CompiledNode     // the Zone, Region or Host entry
	Nodes []NodelistMember // the systems after Head, in nodelist order
}

// NodelistMember is a system listed in a net.
type NodelistMember struct {
	CompiledNode
	// Hub is the Hub entry it is listed under, nil when under none. It is the
	// entry itself, as a list can give several hubs one address.
	Hub *CompiledNode
}

// NodelistZone is one zone of a nodelist.
type NodelistZone struct {
	Head CompiledNode  // the Zone entry
	Nets []NodelistNet // its nets in nodelist order, the zone's own first
}

// Systems is how many systems the zone lists, its Zone, Region and Host
// entries included.
func (z NodelistZone) Systems() int {
	n := 0
	for _, net := range z.Nets {
		n += net.Systems()
	}
	return n
}

// Systems is how many systems the net lists, Head included.
func (n NodelistNet) Systems() int { return 1 + len(n.Nodes) }

// Zones groups the list by zone and net. A nodelist gives its structure only
// by order: a system belongs to the last Zone, Region or Host entry before
// it, and to the last Hub entry since that.
func (c *CompiledNodelist) Zones() []NodelistZone {
	var zones []NodelistZone
	var hub *CompiledNode
	for i, n := range c.Nodes {
		if n.Status == "Zone" {
			zones = append(zones, NodelistZone{Head: n, Nets: []NodelistNet{{Head: n}}})
			hub = nil
			continue
		}
		if len(zones) == 0 {
			continue // ParseNodelist keeps nothing from before the first Zone
		}
		zone := &zones[len(zones)-1]
		if n.Status == "Region" || n.Status == "Host" {
			zone.Nets = append(zone.Nets, NodelistNet{Head: n})
			hub = nil
			continue
		}
		net := &zone.Nets[len(zone.Nets)-1]
		if n.Status == "Hub" {
			hub = &c.Nodes[i]
			net.Nodes = append(net.Nodes, NodelistMember{CompiledNode: n})
			continue
		}
		net.Nodes = append(net.Nodes, NodelistMember{CompiledNode: n, Hub: hub})
	}
	return zones
}

// Search returns the systems whose name, location or sysop contains text,
// ignoring case, in nodelist order, each with the hub Zones lists it under.
// Blank text matches nothing.
func (c *CompiledNodelist) Search(text string) []NodelistMember {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		return nil
	}
	var found []NodelistMember
	var hub *CompiledNode
	for i, n := range c.Nodes {
		m := NodelistMember{CompiledNode: n, Hub: hub}
		switch n.Status {
		case "Zone", "Region", "Host":
			hub, m.Hub = nil, nil
		case "Hub":
			hub, m.Hub = &c.Nodes[i], nil
		}
		if strings.Contains(strings.ToLower(n.Name), text) ||
			strings.Contains(strings.ToLower(n.Location), text) ||
			strings.Contains(strings.ToLower(n.Sysop), text) {
			found = append(found, m)
		}
	}
	return found
}

// AddressQuery is an address as a caller types it to find a place in a
// nodelist: a zone ("21:"), a net ("21:4" or "21:4/") or a node ("21:4/158").
type AddressQuery struct {
	Zone int
	Net  int // -1 when only a zone was given
	Node int // -1 when no node was given
}

// ParseAddressQuery reads s as an AddressQuery; ok is false when it is not an
// address, and so is text to search for. A point ("21:4/158.1") is read as
// its node, as points are not listed.
func ParseAddressQuery(s string) (q AddressQuery, ok bool) {
	q = AddressQuery{Net: -1, Node: -1}
	zone, rest, found := strings.Cut(strings.TrimSpace(s), ":")
	if !found {
		return q, false
	}
	if q.Zone, ok = addressNumber(zone); !ok || rest == "" {
		return q, ok
	}
	net, node, _ := strings.Cut(rest, "/")
	if q.Net, ok = addressNumber(net); !ok || node == "" {
		return q, ok
	}
	node, point, hasPoint := strings.Cut(node, ".")
	if hasPoint {
		if _, ok = addressNumber(point); !ok {
			return q, false
		}
	}
	q.Node, ok = addressNumber(node)
	return q, ok
}

func addressNumber(s string) (int, bool) {
	n, err := strconv.ParseUint(s, 10, 16)
	return int(n), err == nil
}

// NodelistFlag is a nodelist flag put into words: "BinkP" "bbs.example.com
// port 24554".
type NodelistFlag struct {
	Label, Value string
}

// flagProtocols are the flags that say how to reach a system over the
// Internet (FTS-1023), each optionally with a host, a port or both.
var flagProtocols = []struct{ flag, label, port string }{
	{"IBN", "BinkP", strconv.Itoa(DefaultBinkpPort)},
	{"IFC", "Ifcico", "60179"},
	{"ITN", "Telnet", "23"},
	{"IVM", "Vmodem", "3141"},
	{"IFT", "FTP", "21"},
}

// DescribeFlags puts the flags that say how and when to reach the system into
// words, leaving out those it doesn't know.
func (n CompiledNode) DescribeFlags() []NodelistFlag {
	var out []NodelistFlag
	for _, f := range n.Flags {
		name, value, _ := strings.Cut(strings.TrimSpace(f), ":")
		switch strings.ToUpper(name) {
		case "INA":
			if value != "" {
				out = append(out, NodelistFlag{"Internet", value})
			}
		case "CM":
			out = append(out, NodelistFlag{"Mail", "accepted around the clock"})
		case "MO":
			out = append(out, NodelistFlag{"Mail only", "takes no callers"})
		}
	}
	for _, p := range flagProtocols {
		for _, f := range n.Flags {
			name, value, _ := strings.Cut(strings.TrimSpace(f), ":")
			if !strings.EqualFold(name, p.flag) {
				continue
			}
			host, port := splitFlagAddress(value)
			if port == "" {
				port = p.port
			}
			out = append(out, NodelistFlag{p.label, strings.TrimSpace(host + " port " + port)})
		}
	}
	return out
}

// splitFlagAddress splits a flag's "host", "port", "host:port" or
// "[ipv6]:port".
func splitFlagAddress(s string) (host, port string) {
	if _, ok := addressNumber(s); ok {
		return "", s
	}
	if i := strings.LastIndexByte(s, ':'); i > strings.LastIndexByte(s, ']') {
		if _, ok := addressNumber(s[i+1:]); ok {
			return s[:i], s[i+1:]
		}
	}
	return s, ""
}

// Networks returns the names of the networks with a compiled nodelist that
// can be read, sorted.
func (x *NodelistIndex) Networks() ([]string, error) {
	files, err := os.ReadDir(x.dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list compiled nodelists: %w", err)
	}
	var names []string
	for _, f := range files {
		name, isList := strings.CutSuffix(f.Name(), ".json")
		if isList && !f.IsDir() && x.List(name) != nil {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names, nil
}
