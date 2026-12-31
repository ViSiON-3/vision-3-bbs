// Package breftn reads and writes BRE 0.988 address books.
package breftn

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/jam"
)

// Config holds only local mailer paths and allowed next hops, never credentials.
type Config struct {
	Board    int          `json:"board"`
	Inbound  string       `json:"secure_inbound"`
	Outbound string       `json:"bso"`
	Links    map[int]bool `json:"links"`
}

// Roster keeps the DOS text (including HOST directives) separate from its address index.
type Roster struct {
	Data          []byte
	Addresses     map[int]string
	Entries       []Entry
	Local         int
	Name, Address string
}

// Entry is one board of a roster. Hosts lists the boards that send all of
// their league traffic through this one.
type Entry struct {
	Board                               int
	Name, Address, City, State, Country string
	Hosts                               []int
}

// Parse finds the caller's board in a seven-line BRNODES.DAT. Two-dimensional
// addresses belong to the local zone. BRE itself interprets HOST routing.
func Parse(raw []byte, own string) (Roster, error) {
	r, err := ParseDraft(raw, own)
	if err == nil && (len(r.Addresses) < 2 || r.Local == 0) {
		err = fmt.Errorf("no league assignment for %s", own)
	}
	return r, err
}

// ParseDraft reads a roster that a coordinator is still editing. It may hold
// a single board and need not list the caller yet.
func ParseDraft(raw []byte, own string) (Roster, error) {
	r := Roster{Addresses: map[int]string{}}
	local, err := jam.ParseAddress(own)
	if err != nil || local.Zone == 0 {
		return r, errors.New("invalid FTN address")
	}
	if len(raw) > 256*1024 {
		return r, errors.New("BRNODES.DAT too large")
	}
	text := strings.ReplaceAll(string(bytes.TrimRight(raw, "\x1a\r\n")), "\r\n", "\n")
	if strings.ContainsAny(text, "\x00\r") {
		return r, errors.New("invalid BRNODES.DAT text")
	}
	lines := strings.Split(text+"\n", "\n")
	seen := map[string]bool{}
	for len(lines) > 0 {
		if len(lines) < 7 || strings.TrimSpace(lines[6]) != "" {
			return r, errors.New("expected six roster fields and a blank line")
		}
		fields := strings.Fields(lines[0])
		if len(fields) == 0 || len(fields) > 1 && (len(fields) < 3 || !strings.EqualFold(fields[1], "HOST")) {
			return r, errors.New("invalid board number or HOST line")
		}
		n, e := strconv.Atoi(fields[0])
		if e != nil || n < 1 || n > 255 || r.Addresses[n] != "" {
			return r, fmt.Errorf("invalid or repeated board %s", fields[0])
		}
		entry := Entry{Board: n, City: strings.TrimSpace(lines[3]), State: strings.TrimSpace(lines[4]), Country: strings.TrimSpace(lines[5])}
		for _, f := range fields[min(2, len(fields)):] {
			h, e := strconv.Atoi(f)
			if e != nil || h < 1 || h > 255 {
				return r, fmt.Errorf("invalid HOST line for board %d", n)
			}
			entry.Hosts = append(entry.Hosts, h)
		}
		name, addr := strings.TrimSpace(lines[1]), strings.TrimSpace(lines[2])
		full := addr
		if !strings.Contains(addr, ":") {
			full = fmt.Sprintf("%d:%s", local.Zone, addr)
		}
		a, e := jam.ParseAddress(full)
		if name == "" || e != nil || a.Zone == 0 || seen[a.String()] {
			return r, fmt.Errorf("check name or address for board %d", n)
		}
		r.Addresses[n] = a.String()
		seen[a.String()] = true
		entry.Name, entry.Address = name, a.String()
		r.Entries = append(r.Entries, entry)
		if *a == *local {
			r.Local = n
			r.Name = name
			r.Address = addr
		}
		lines = lines[7:]
	}
	r.Data = []byte(strings.ReplaceAll(text, "\n", "\r\n") + "\r\n\r\n")
	return r, nil
}

func rosterText(s, fallback string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		s = fallback
	}
	for _, c := range s {
		if c < 32 || c > 126 {
			return "", errors.New("use printable ASCII")
		}
	}
	if s == "" || len(s) > 40 {
		return "", errors.New("use 1 to 40 characters")
	}
	return s, nil
}

// Build renders a BRE 0.988 BRNODES.DAT in board order. Every address is
// written in full, so the file reads the same in any zone. A board can be
// hosted by one other board at most and the HOST lines cannot form a loop.
func Build(entries []Entry) ([]byte, error) {
	list := append([]Entry(nil), entries...)
	sort.Slice(list, func(i, j int) bool { return list[i].Board < list[j].Board })
	boards, addresses, parent := map[int]bool{}, map[string]int{}, map[int]int{}
	for _, e := range list {
		if e.Board < 1 || e.Board > 255 || boards[e.Board] {
			return nil, fmt.Errorf("invalid or repeated board %d", e.Board)
		}
		boards[e.Board] = true
	}
	var out strings.Builder
	for _, e := range list {
		a, err := jam.ParseAddress(strings.TrimSpace(e.Address))
		if err != nil || a.Zone == 0 || !strings.Contains(e.Address, ":") {
			return nil, fmt.Errorf("board %d needs a full FTN address such as 21:1/100", e.Board)
		}
		if other := addresses[a.String()]; other != 0 {
			return nil, fmt.Errorf("boards %d and %d share %s", other, e.Board, a)
		}
		addresses[a.String()] = e.Board
		first := strconv.Itoa(e.Board)
		if len(e.Hosts) > 0 {
			first += " HOST"
		}
		for _, h := range e.Hosts {
			if h == e.Board || !boards[h] {
				return nil, fmt.Errorf("board %d cannot host board %d", e.Board, h)
			}
			if parent[h] != 0 {
				return nil, fmt.Errorf("board %d is hosted by both %d and %d", h, parent[h], e.Board)
			}
			parent[h] = e.Board
			first += " " + strconv.Itoa(h)
		}
		fields := []string{first}
		for i, v := range []string{e.Name, e.City, e.State, e.Country} {
			text, err := rosterText(v, []string{"", "--", "--", "---"}[i])
			if err != nil {
				return nil, fmt.Errorf("board %d: %w", e.Board, err)
			}
			if i == 1 {
				fields = append(fields, a.String())
			}
			fields = append(fields, text)
		}
		out.WriteString(strings.Join(fields, "\r\n") + "\r\n\r\n")
	}
	for b := range boards {
		for hops, at := 0, b; parent[at] != 0; at = parent[at] {
			if hops++; hops > len(boards) {
				return nil, fmt.Errorf("HOST lines loop through board %d", b)
			}
		}
	}
	return []byte(out.String()), nil
}

// NextHops lists the boards the local board exchanges files with directly.
// This is the routing BRE 0.988 derives from HOST lines: traffic for a board
// below this one goes to the hosted board on that branch, a hosted board
// sends everything else to its host, and an unhosted board sends direct.
// A ROUTE.CFG beside the game can still override it.
func (r Roster) NextHops() []int {
	parent := map[int]int{}
	for _, e := range r.Entries {
		for _, h := range e.Hosts {
			parent[h] = e.Board
		}
	}
	hops := map[int]bool{}
	for _, e := range r.Entries {
		if e.Board == r.Local {
			continue
		}
		hop, at := 0, e.Board
		for n := 0; n <= len(r.Entries) && parent[at] != 0; n++ {
			if parent[at] == r.Local {
				hop = at
				break
			}
			at = parent[at]
		}
		if hop == 0 {
			hop = parent[r.Local]
		}
		if hop == 0 {
			hop = e.Board
		}
		hops[hop] = true
	}
	var out []int
	for h := range hops {
		out = append(out, h)
	}
	sort.Ints(out)
	return out
}
