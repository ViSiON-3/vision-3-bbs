// Package breftn reads coordinator-supplied BRE 0.988 address books.
package breftn

import (
	"bytes"
	"errors"
	"fmt"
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
	Local         int
	Name, Address string
}

// Parse finds the caller's board in a seven-line BRNODES.DAT. Two-dimensional
// addresses belong to the local zone. BRE itself interprets HOST routing.
func Parse(raw []byte, own string) (Roster, error) {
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
		if *a == *local {
			r.Local = n
			r.Name = name
			r.Address = addr
		}
		lines = lines[7:]
	}
	if len(r.Addresses) < 2 || r.Local == 0 {
		return r, fmt.Errorf("no league assignment for %s", own)
	}
	r.Data = []byte(strings.ReplaceAll(text, "\n", "\r\n") + "\r\n\r\n")
	return r, nil
}
