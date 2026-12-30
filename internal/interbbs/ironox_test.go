package interbbs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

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
	if err := os.Rename("secure", "offline"); err != nil {
		t.Fatal(err)
	}
	write("drive/OX/INBOUND/117X0102.001", "pending")
	if dispatch("ox-cycle") == nil {
		t.Fatal("missing secure inbound accepted")
	}
	if _, err := os.Stat("calls"); !os.IsNotExist(err) {
		t.Fatal("ran maintenance after failed exchange")
	}
	if err := os.Rename("offline", "secure"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove("drive/OX/INBOUND/117X0102.001"); err != nil {
		t.Fatal(err)
	}

	write("secure/117X0102.001", "invalid")
	write("secure/117X0102.002", strings.Repeat("x", 4<<20+1))
	cycle()
	for _, name := range []string{"117X0102.001", "117X0102.002"} {
		if _, err := os.Stat(filepath.Join("secure", name)); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(game, "INBOUND", name)); !os.IsNotExist(err) {
			t.Fatal("invalid packet staged")
		}
	}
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

func TestOxBinkdCollisionKeepsHexSequence(t *testing.T) {
	c := config{BRELeague: protocol.BRELeague{League: 117, IronOx: true, Boards: map[int]string{1: "21:400/101", 2: "21:400/102"}}, FTN: &breftn.Config{Board: 2, Links: map[int]bool{1: true}}}
	if !matchesInbound(c, "117x0102.00a.1") || matchesInbound(c, "117X0102.00G.1") {
		t.Fatal("binkd postfix handling")
	}
}

func TestOxNativeDropAndDailyRecon(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix fixture")
	}
	t.Chdir(t.TempDir())
	root, e := os.Getwd()
	if e != nil {
		t.Fatal(e)
	}
	c := config{OxEngine: "rust", Game: filepath.Join(root, "colony")}
	if e = os.Mkdir(c.Game, 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("BBSDEV_DRP", "inherited")
	t.Setenv("DOORDROP_INI", "inherited")
	t.Setenv("BBS_USERHANDLE", "Bob")
	t.Setenv("BBS_TIMELEFT", "45")
	script := `#!/bin/sh
set -eu
test -z "${BBSDEV_DRP+x}"
test -z "${DOORDROP_INI+x}"
case "$1" in
 /SILENT)
 test "$2" -ef "../DOOR.SYS"
 tr -d '\r' < "$2" > session
 exit 10;;
 /RECON) test "$2" = /PLANETARY;;
 /MAINT) test "$#" = 1;;
 *) exit 3;;
esac
echo "Exiting door with errorlevel 10" >>OX0.LOG
`
	if e = os.WriteFile("ironox", []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	if e = oxPlay(t.Context(), c); e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile("colony/session")
	if e != nil {
		t.Fatal(e)
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) != 53 || lines[9] != "Bob" || lines[18] != "45" {
		t.Fatal(lines)
	}
	if _, e = os.Stat("DOOR.SYS"); !os.IsNotExist(e) {
		t.Fatal("left caller details")
	}
	if e = oxMaintenance(t.Context(), c, "maint", false); e != nil {
		t.Fatal(e)
	}
	if e = oxMaintenance(t.Context(), c, "planetary", true); e != nil {
		t.Fatal(e)
	}
	if e = oxMaintenance(t.Context(), c, "planetary", false); e == nil {
		t.Fatal("ignored failure")
	}
	if err := os.WriteFile("DOOR.SYS", []byte("owner"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := oxPlay(t.Context(), c); err == nil {
		t.Fatal("overwrote an existing drop file")
	}
	if data, err := os.ReadFile("DOOR.SYS"); err != nil || string(data) != "owner" {
		t.Fatal(err)
	}
	if err := os.Remove("DOOR.SYS"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BBS_USERHANDLE", "bad\rname")
	if e = oxPlay(t.Context(), c); e == nil {
		t.Fatal("accepted injected line")
	}
}

func TestOxDosemuFiltersBreakAndFindsLowercaseFiles(t *testing.T) {
	var out strings.Builder
	n, e := (oxTTY{&out}).Write([]byte("a\x03b\x1e"))
	if e != nil || n != 4 || out.String() != "ab" {
		t.Fatal(out.String(), n, e)
	}
	c := config{OxEngine: "dosemu2", Game: "test"}
	if oxFile(c, "OUTD8A.*") != filepath.Join("test", "outd8a.*") {
		t.Fatal("lost Linux export")
	}
	if _, e := StartOxDosemu(t.Context(), t.TempDir(), "relative", "play"); e == nil {
		t.Fatal("accepted relative emulator")
	}
}

type slowOxTerminal chan string

func (w slowOxTerminal) Write(data []byte) (int, error) {
	time.Sleep(100 * time.Millisecond)
	w <- string(data)
	return len(data), nil
}

func TestOxWaitDrainsFinalTerminalOutput(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("Unix PTY")
	}
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "drive"), 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(base, "emulator")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nsleep 0.1\necho V3OXREADY\nprintf goodbye\n"), 0700); err != nil {
		t.Fatal(err)
	}
	output := make(slowOxTerminal, 10)
	p, err := startOxPTY(t.Context(), base, bin, "play", strings.NewReader(""), output)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Wait(); err != nil {
		t.Fatal(err)
	}
	var got string
	for len(output) > 0 {
		got += <-output
	}
	if got != "goodbye" {
		t.Fatalf("output at exit %q", got)
	}
}
