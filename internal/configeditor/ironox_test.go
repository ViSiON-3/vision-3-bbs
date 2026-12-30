package configeditor

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func TestOxRosterRejectsAmbiguousAssignments(t *testing.T) {
	a := "1\r\nEarth\r\n21:400/1\r\nNONE\r\nTown\r\nCA\r\nUSA\r\n"
	b := "2\nMars\n21:400/2\nNONE\nTown\nCA\nUSA\n"
	local := "21:400/2"
	r, e := oxRoster([]byte("// league\n"+a+"\r\n"+b), local)
	if e != nil || r.Local != 2 || len(r.Addresses) != 2 {
		t.Fatal(r, e)
	}
	for _, raw := range []string{b, a, a + a + b, a + b + "3", a + "3" + a[1:] + b, a + "101" + b[1:], a + "x" + b[1:]} {
		if _, e = oxRoster([]byte(raw), local); e == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestOxOnlyCoordinatorInitializesInStaging(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix installer")
	}
	root := t.TempDir()
	game := filepath.Join(root, "drive", "OX")
	if err := os.MkdirAll(game, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"IRONOX.SAM", "IRONOX.EXE", "TEXT.OVR"} {
		write(filepath.Join(game, f), "MaxNodes       10")
	}
	c := protocol.BRELeague{IronOx: true, Network: "pilot", League: 777, Season: 1, Boards: map[int]string{1: "aaaaaaaaaaaaaaaa", 2: "bbbbbbbbbbbbbbbb"}}
	w := breSetup{ox: true, root: root, node: c.Boards[2], config: protocol.BREConfig{BRELeague: c}}
	w.field("directory", root)
	if e := w.previewOx(); e != nil {
		t.Fatal(e)
	}
	if !bytes.Contains(w.files[0].data, []byte("LeagueID 2\r\n")) || !bytes.Contains(w.files[1].data, []byte("1:999/2")) {
		t.Fatal("member setup")
	}
	if files, e := w.stageOx(game, "missing"); e != nil || len(files) != 3 {
		t.Fatal(e)
	}
	w.node = c.Boards[1]
	if e := w.previewOx(); e != nil {
		t.Fatal(e)
	}
	bin := filepath.Join(root, "emulator")
	write(bin, `#!/bin/sh
set -e
test -s drive/INIT.COM
cd drive/OX
grep -q "LeagueID 1" IRONOX.CFG
for f in LC.KEY MAP.DAT DRONE.DAT NEWS001.DAT NLDATA.DAT PSTAT.DAT USERS.IDX VDATA.DAT OUTD8A.02 ONLINE.L0 NVDATA.DAT
do echo state > "$f"; done
`)
	files, e := w.stageOx(game, bin)
	if e != nil {
		t.Fatal(e)
	}
	if len(files) != 13 {
		t.Fatal(len(files))
	}
	if _, err := os.Stat(filepath.Join(game, "NVDATA.DAT")); !os.IsNotExist(err) {
		t.Fatal("stage touched live game")
	}
	if e = saveBRE(files); e != nil {
		t.Fatal(e)
	}
	if _, e = w.stageOx(game, bin); e == nil {
		t.Fatal("reset existing game")
	}
	if _, err := os.Stat(filepath.Join(game, "ONLINE.L0")); !os.IsNotExist(err) {
		t.Fatal("published transient lock")
	}
}
