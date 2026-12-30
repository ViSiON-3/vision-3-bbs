package configeditor

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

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

func TestNativeOxInstallsFreshAssetsAndOnlyHostResets(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix installer")
	}
	for _, board := range []int{1, 2} {
		root := t.TempDir()
		write := func(name, data string) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Mkdir(filepath.Join(root, "data"), 0700); err != nil {
			t.Fatal(err)
		}
		write("data/IRONOX.CFG", "upstream defaults")
		write("data/IRONOX.ANS", "art")
		write("data/USERS.IDX", "private state")
		write("ironox", `#!/bin/sh
set -e
test "$1" = /RESET
test -s IRONOX.ANS
test ! -e USERS.IDX
grep -q "LeagueID 1" IRONOX.CFG
for f in LC.KEY MAP.DAT DRONE.DAT NEWS001.DAT NLDATA.DAT PSTAT.DAT VDATA.DAT OUTD8A.02 NVDATA.DAT
do echo state > "$f"; done
`)
		g := protocol.BRELeague{IronOx: true, Network: "pilot", League: 777, Season: 1, Boards: map[int]string{1: "aaaaaaaaaaaaaaaa", 2: "bbbbbbbbbbbbbbbb"}}
		w := breSetup{ox: true, engine: "rust", root: root, node: g.Boards[board], config: protocol.BREConfig{BRELeague: g}}
		w.field("directory", root)
		if err := w.previewOx(); err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(w.files[2].data, []byte(`"ox_engine": "rust"`)) {
			t.Fatal("missing local engine")
		}
		game := filepath.Join(root, "colony")
		files, err := w.stageOx(game, filepath.Join(root, "ironox"))
		if err != nil {
			t.Fatal(err)
		}
		if err = saveBRE(files); err != nil {
			t.Fatal(err)
		}
		if _, err = os.Stat(filepath.Join(game, "USERS.IDX")); !os.IsNotExist(err) {
			t.Fatal("copied player data")
		}
		if _, err = os.Stat(filepath.Join(game, "LC.KEY")); (err == nil) != (board == 1) {
			t.Fatal(board, err)
		}
	}
}

// TestOxLinuxReset accepts a private copy of the stock DOS release for
// an opt-in installation check. Neither the release nor its data is embedded.
func TestOxLinuxReset(t *testing.T) {
	src := os.Getenv("V3_TEST_OX310")
	if runtime.GOOS != "linux" || src == "" {
		t.Skip("requires V3_TEST_OX310 and DOSEMU2")
	}
	root := t.TempDir()
	game := filepath.Join(root, "drive", "OX")
	if err := os.CopyFS(game, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	g := protocol.BRELeague{IronOx: true, Network: "pilot", League: 117, Season: 1, Boards: map[int]string{1: "aaaaaaaaaaaaaaaa", 2: "bbbbbbbbbbbbbbbb", 3: "cccccccccccccccc"}}
	w := breSetup{ox: true, engine: "dosemu2", root: root, node: g.Boards[1], config: protocol.BREConfig{BRELeague: g}}
	w.field("directory", root)
	if err := w.previewOx(); err != nil {
		t.Fatal(err)
	}
	files, err := w.stageOx(game, "/usr/libexec/dosemu2/dosemu2.bin")
	if err != nil {
		t.Fatal(err)
	}
	if err = saveBRE(files); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"lc.key", "outd8a.02", "outd8a.03", "nvdata.dat"} {
		if f, e := os.Stat(filepath.Join(game, name)); e != nil || f.Size() == 0 {
			t.Fatal(name, e)
		}
	}
}

func TestOxResetReportsEarlyExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell emulator")
	}
	root := t.TempDir()
	game := filepath.Join(root, "drive", "OX")
	if err := os.MkdirAll(game, 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "emulator")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 17\n"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := resetOxDOS(ctx, root, game, bin, "dosbox"); err == nil || !strings.Contains(err.Error(), "exit status 17") {
		t.Fatalf("expected emulator status, got %v", err)
	}
}
