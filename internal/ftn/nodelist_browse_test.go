package ftn

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const browseNodelist = `;A testnet Nodelist for Friday, October 2, 2026 -- Day number 275 : 59569
Zone,21,Zone_BBS,Dunedin_NZL,Paul,-Unpublished-,300,CM,INA:zone.example.org,IBN
,5,Zone_Office,Dunedin_NZL,Paul,-Unpublished-,300
Region,10,North_Region,Oslo,Ann,-Unpublished-,300
,1,Lonely,Bergen,Bo,-Unpublished-,300
Host,4,Net_Four,Springfield_USA,Cy,-Unpublished-,300,INA:host.example.org,IBN:24555
,2,Early_Bird,Shelbyville,Di,-Unpublished-,300
Hub,100,Hub_One,Springfield_USA,Ed,-Unpublished-,300
,158,Example_BBS,Springfield_USA,Jane_Sysop,-Unpublished-,300,CM,ITN
Pvt,159,Quiet_BBS,Ogdenville,Flo,-Unpublished-,300
Hub,200,Hub_Two,Capital_City,Gus,-Unpublished-,300
Down,201,Gone_BBS,Capital_City,Hal,-Unpublished-,300
Host,7,Net_Seven,Paris,Ida,-Unpublished-,300
,1,Seine,Paris,Joe,-Unpublished-,300
Zone,22,Second_Zone,Tokyo,Kim,-Unpublished-,300
`

func browseList(t *testing.T) *CompiledNodelist {
	t.Helper()
	nl, err := ParseNodelist(strings.NewReader(browseNodelist))
	if err != nil {
		t.Fatal(err)
	}
	return CompileNodelist(nl, "testnet", "TEST.275")
}

func TestNodelistZones(t *testing.T) {
	var got []string
	for _, z := range browseList(t).Zones() {
		got = append(got, fmt.Sprintf("%s: %d", z.Head.Name, z.Systems()))
		for _, n := range z.Nets {
			got = append(got, fmt.Sprintf(" %s %s: %d", n.Head.Status, n.Head.Address, n.Systems()))
			for _, m := range n.Nodes {
				hub := ""
				if m.Hub != nil {
					hub = m.Hub.Address
				}
				got = append(got, fmt.Sprintf("  %s hub=%s", m.Address, hub))
			}
		}
	}
	want := []string{
		"Zone BBS: 13",
		" Zone 21:21/0: 2",
		"  21:21/5 hub=",
		" Region 21:10/0: 2",
		"  21:10/1 hub=",
		" Host 21:4/0: 7",
		"  21:4/2 hub=", // before any hub
		"  21:4/100 hub=",
		"  21:4/158 hub=21:4/100",
		"  21:4/159 hub=21:4/100",
		"  21:4/200 hub=",
		"  21:4/201 hub=21:4/200",
		" Host 21:7/0: 2",
		"  21:7/1 hub=", // hubs end with their net
		"Second Zone: 1",
		" Zone 22:22/0: 1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestNodelistSearch(t *testing.T) {
	list := browseList(t)
	for text, want := range map[string]string{
		"example":      "21:4/158",                 // name
		" OGDENVILLE ": "21:4/159",                 // location
		"jane s":       "21:4/158",                 // sysop
		"springfield":  "21:4/0 21:4/100 21:4/158", // in list order
		"example.org":  "",                         // flags are not searched
		"":             "",
		"  ":           "",
	} {
		var got []string
		for _, n := range list.Search(text) {
			got = append(got, n.Address)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("Search(%q) = %v, want %s", text, got, want)
		}
	}
}

func TestParseAddressQuery(t *testing.T) {
	for in, want := range map[string]AddressQuery{
		"21:":          {21, -1, -1},
		"21:4":         {21, 4, -1},
		"21:4/":        {21, 4, -1},
		" 21:4/158 ":   {21, 4, 158},
		"21:4/158.1":   {21, 4, 158},
		"21:4/0":       {21, 4, 0},
		"2:5020/65535": {2, 5020, 65535},
	} {
		if got, ok := ParseAddressQuery(in); !ok || got != want {
			t.Errorf("ParseAddressQuery(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "21", "4/158", ":4", "a:4", "21:x", "21:4/x", "21:4/1.x", "-1:4", "21:99999", "Bay: The BBS"} {
		if q, ok := ParseAddressQuery(in); ok {
			t.Errorf("ParseAddressQuery(%q) = %v, want text", in, q)
		}
	}
}

func TestDescribeFlags(t *testing.T) {
	for flags, want := range map[string]string{
		"CM,INA:bbs.example.com,IBN":      "Mail=accepted around the clock; Internet=bbs.example.com; BinkP=port 24554",
		"IBN:24555,ITN:2323":              "BinkP=port 24555; Telnet=port 2323",
		"IBN:bbs.example.com:24555":       "BinkP=bbs.example.com port 24555",
		"ibn:bbs.example.com":             "BinkP=bbs.example.com port 24554",
		"IBN:[2001:db8::1]:24555":         "BinkP=[2001:db8::1] port 24555",
		"IBN:[2001:db8::1]":               "BinkP=[2001:db8::1] port 24554",
		"INA:,XX,U,TCK":                   "",
		"INA:one.example,INA:two.example": "Internet=one.example; Internet=two.example",
	} {
		var got []string
		for _, f := range (CompiledNode{Flags: strings.Split(flags, ",")}).DescribeFlags() {
			got = append(got, f.Label+"="+f.Value)
		}
		if strings.Join(got, "; ") != want {
			t.Errorf("%s: got %q, want %q", flags, strings.Join(got, "; "), want)
		}
	}
}

func TestNodelistIndexNetworks(t *testing.T) {
	dir := t.TempDir()
	if got, err := NewNodelistIndex(filepath.Join(dir, "none")).Networks(); got != nil || err != nil {
		t.Errorf("no directory: %v, %v", got, err)
	}
	for _, network := range []string{"tqwNet", "fsxNet"} {
		if _, _, err := SaveCompiledNodelist(dir, network, browseList(t), false); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{"broken.json": "{", "notes.txt": "hi"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := NewNodelistIndex(dir).Networks()
	if want := []string{"fsxnet", "tqwnet"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Networks() = %v, %v; want %v", got, err, want)
	}
}
