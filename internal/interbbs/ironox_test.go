package interbbs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func TestOxIdleDailyReconAndMemberWait(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix DOSBox-X launcher")
	}
	t.Chdir(t.TempDir())
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	game := filepath.Join(root, "drive", "OX")
	for _, dir := range []string{"drive/OX/INBOUND", "drive/OX/OUTBOUND", "secure", "out"} {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
	}
	write := func(path, data string) {
		t.Helper()
		if e := os.WriteFile(path, []byte(data), 0700); e != nil {
			t.Fatal(e)
		}
	}
	cfg := config{Game: game, Spool: filepath.Join(root, "spool"), BRELeague: protocol.BRELeague{IronOx: true, League: 117, Network: "test", Boards: map[int]string{1: "21:400/101", 2: "21:400/102"}}, FTN: &breftn.Config{Board: 2, Inbound: filepath.Join(root, "secure"), Outbound: filepath.Join(root, "out"), Links: map[int]bool{1: true}}}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	write("ironox.json", string(raw))
	write("dosbox.path", filepath.Join(root, "emulator"))
	write("emulator", `#!/bin/sh
echo "$*" >> calls
echo "Exiting door with errorlevel 10" >> drive/OX/OX0.LOG
`)
	cycle := func() {
		t.Helper()
		if e := dispatch("ox-cycle"); e != nil {
			t.Fatal(e)
		}
	}
	cycle()
	if _, e := os.Stat("calls"); !os.IsNotExist(e) {
		t.Fatal("uninitialized member ran maintenance")
	}
	write("drive/OX/NVDATA.DAT", "state")
	cycle()
	cycle()
	calls, e := os.ReadFile("calls")
	if e != nil || strings.Count(string(calls), "ironox maint") != 1 || strings.Count(string(calls), "ironox planetary") != 1 {
		t.Fatal(string(calls), e)
	}
	if _, e = Status(".", "ironox"); e != nil {
		t.Fatal(e)
	}
	write("drive/OX/ONLINE.L1", "active")
	if dispatch("ox-cycle") == nil {
		t.Fatal("ignored player lock")
	}
}
