package interbbs

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/breftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

func warFixture(t *testing.T) warBoard {
	t.Helper()
	t.Chdir(t.TempDir())
	for _, d := range []string{"game", "spool/in", "spool/out", "spool/done"} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	block, err := aes.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	a, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		t.Fatal(err)
	}
	return warBoard{id: 1, AEAD: a, config: config{BRELeague: protocol.BRELeague{GlobalWar: true, League: 117, Season: 1, Boards: map[int]string{1: "host", 2: "guest", 3: "other"}}}}
}

func TestWarStandaloneMailSurvivesSnapshotAndRetry(t *testing.T) {
	for _, engine := range []string{"dosemu2", "dosbox-x"} {
		t.Run(engine, func(t *testing.T) { testWarMail(t, engine) })
	}
}
func testWarMail(t *testing.T, engine string) {
	w := warFixture(t)
	if engine == "dosemu2" {
		w.WarEngine = engine
	}
	if err := os.WriteFile(w.dosName("game/WAR01.DAT"), []byte("300001\r\n123\r\nAlice"), 0600); err != nil {
		t.Fatal(err)
	}
	old := make([]byte, 146)
	copy(old[73:], []byte{1, 6, 1, 'a'})
	now := bytes.Clone(old)
	now[74] = 2
	now = append(now, make([]byte, 73)...)
	copy(now[146:], []byte{2, 8, 1, 'b'})
	if err := warSave("before.json", map[string][]byte{"WAR01.MSG": old}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.dosName("game/WAR01.MSG"), now, 0600); err != nil {
		t.Fatal(err)
	}
	w.id = 2
	if err := w.finishMail(); err != nil {
		t.Fatal(err)
	}
	if warMutable("WAR01.MSG") {
		t.Fatal("snapshot must not replace mail")
	}
	if err := os.WriteFile(w.dosName("game/WAR01.MSG"), old, 0600); err != nil {
		t.Fatal(err)
	}
	w.id = 1
	files, err := os.ReadDir("spool/out")
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	n := files[0].Name()
	data, err := os.ReadFile(filepath.Join("spool/out", n))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = os.WriteFile(filepath.Join("spool/in", n), data, 0600); err != nil {
			t.Fatal(err)
		}
		if err = w.accept(t.Context(), n); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(w.dosName("game/WAR01.MSG"))
	if err != nil || !bytes.Equal(got, append(old, now[146:]...)) {
		t.Fatal("lost or duplicated mail", len(got), err)
	}
}

func TestWarInterruptedNewGameCommitCannotAllocateTwice(t *testing.T) {
	w := warFixture(t)
	w.id = 2
	c := warCommit{}
	if err := w.queue(c, 1, []byte("PK test")); err != nil {
		t.Fatal(err)
	}
	w.id = 1
	for p, b := range c {
		n := filepath.Base(p)
		in := filepath.Join("spool/in", n)
		done := fmt.Sprintf("spool/done/1-2-%x", sha256.Sum256([]byte("PK test")))
		if err := warSave("pending.json", warCommit{done: []byte(n), in: nil, "game/WAR01.DAT": []byte("one")}); err != nil {
			t.Fatal(err)
		}
		if err := warRecover(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(in, b, 0600); err != nil {
			t.Fatal(err)
		}
		if err := w.accept(t.Context(), n); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(in); !os.IsNotExist(err) {
			t.Fatal("replayed input remains")
		}
	}
}

func TestWarWrongSeasonAndCorruptPacketRetainedWithoutImport(t *testing.T) {
	w := warFixture(t)
	w.id = 2
	c := warCommit{}
	if err := w.queue(c, 1, []byte("PK example")); err != nil {
		t.Fatal(err)
	}
	w.id = 1
	for p, b := range c {
		n := filepath.Base(p)
		in := filepath.Join("spool/in", n)
		for _, season := range []int{2, 1} {
			w.Season = season
			if season == 1 {
				b[len(b)-1] ^= 1
			}
			if err := os.WriteFile(in, b, 0600); err != nil {
				t.Fatal(err)
			}
			if err := w.accept(t.Context(), n); err == nil {
				t.Fatal("accepted invalid packet")
			}
			if _, err := os.Stat(in); err != nil {
				t.Fatal("input lost", err)
			}
		}
	}
}

func TestWarDosemuAvoidsTurboPascalRuntimeError200(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("requires Unix PTY")
	}
	base := t.TempDir()
	for _, play := range []bool{true, false} {
		p, e := startDOSPTY(t.Context(), base, base, "/usr/bin/true", "@echo off\r\n", play, true, strings.NewReader(""), io.Discard)
		if e != nil {
			t.Fatal(e)
		}
		if e = p.Wait(); e != nil {
			t.Fatal(e)
		}
		settings, e := os.ReadFile(filepath.Join(base, "dosemurc"))
		if e != nil || !bytes.Contains(settings, []byte(`$_cpu_vm = "emulated"`)) || !bytes.Contains(settings, []byte("$_cpuemu = (1)")) || bytes.Contains(settings, []byte("$_com1")) != play {
			t.Fatalf("invalid DOSEMU2 settings %q (%v)", settings, e)
		}
	}
}

// The emulator stand-in only runs against the disposable mount. Supplying
// canned PKZIP headers keeps the DOS distribution out of the test suite.
func TestWarFTNImportCommitsGameAndQueuesResponseOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix launcher")
	}
	w := warFixture(t)
	root, e := os.Getwd()
	if e != nil {
		t.Fatal(e)
	}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	for _, d := range []string{"secure", "out"} {
		must(os.Mkdir(d, 0700))
	}
	w.Game = filepath.Join(root, "game")
	w.Spool = filepath.Join(root, "spool")
	w.Network = "lab"
	w.Boards = map[int]string{1: "1:1/1", 2: "1:1/2"}
	w.FTN = &breftn.Config{Board: 1, Inbound: filepath.Join(root, "secure"), Outbound: filepath.Join(root, "out"), Links: map[int]bool{2: true}}
	must(warSave("board.json", w.config))
	secret := bytes.Repeat([]byte("x"), 32)
	must(os.WriteFile("league.secret", secret, 0600))
	key := sha256.Sum256(secret)
	block, e := aes.NewCipher(key[:])
	must(e)
	w.AEAD, e = cipher.NewGCMWithRandomNonce(block)
	must(e)
	var packet bytes.Buffer
	z := zip.NewWriter(&packet)
	for _, name := range []string{"IBBS.KEY", "NEW01.DAT"} {
		f, e := z.CreateRaw(&zip.FileHeader{Name: name, Flags: 1, CompressedSize64: 12})
		must(e)
		_, e = f.Write(make([]byte, 12))
		must(e)
	}
	must(z.Close())
	must(os.WriteFile("fixture.zip", packet.Bytes(), 0600))
	must(os.WriteFile("dosbox.path", []byte(filepath.Join(root, "emulator")), 0600))
	must(os.WriteFile("emulator", []byte(`#!/bin/sh
set -eu
for arg do
 case "$arg" in
 "mount c gw-"*) drive=${arg#mount c };;
 esac
done
cd "$drive"
test -f WAR.CFG
test ! -e WAR01.MSG
if test -e INBOUND/PACK.ZIP; then
 cmp INBOUND/PACK.ZIP ../fixture.zip
 echo imported >>../attempts
 echo " Valid Key. Packet from 1:100/2." >IBBS.LOG
 echo started >WAR01.DAT
else
 test -f 'GWIBBS.$$$'
 rm 'GWIBBS.$$$'
fi
echo completed >>IBBS.LOG
cp ../fixture.zip SPOOL/BOARD2.ZIP
`), 0700))
	must(os.WriteFile("game/WAR.CFG", []byte("local"), 0600))
	must(os.WriteFile("game/WAR01.MSG", make([]byte, 146), 0600))
	w.id = 2
	c := warCommit{}
	must(w.queue(c, 1, packet.Bytes()))
	for path, data := range c {
		for range 2 {
			must(os.WriteFile(filepath.Join("secure", filepath.Base(path)), data, 0600))
			must(dispatch("gw-cycle"))
		}
	}
	for path, want := range map[string]string{"attempts": "imported\n", "game/WAR01.DAT": "started\n", "game/WAR01.MSG": string(make([]byte, 146))} {
		b, e := os.ReadFile(path)
		must(e)
		if string(b) != want {
			t.Fatalf("incorrect %s", path)
		}
	}
	queued, e := os.ReadDir("spool/ftn-117")
	must(e)
	if len(queued) != 1 || !strings.HasPrefix(queued[0].Name(), "117G0102.") {
		t.Fatalf("wrong outbound: %v", queued)
	}
	must(os.WriteFile("game/GWIBBS.$$$", []byte("U"), 0600))
	must(dispatch("gw-sync"))
	if _, err := os.Stat("game/GWIBBS.$$$"); !os.IsNotExist(err) {
		t.Fatal("journal not consumed")
	}
	lines, e := Status(root, "globalwar")
	must(e)
	if !strings.Contains(strings.Join(lines, " "), "done: 1") || !strings.Contains(strings.Join(lines, " "), "Awaiting transport: 2") {
		t.Fatal(lines)
	}
	must(dispatch("gw-status"))
}

func TestWarArchiveRejectsUnsafeFilesAndCorruptHeaders(t *testing.T) {
	for _, name := range []string{"../WAR.CFG", "WAR.EXE", "WAR01.MSG", "IBBS.KEY"} {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		if _, e := z.Create(name); e != nil {
			t.Fatal(e)
		}
		if e := z.Close(); e != nil {
			t.Fatal(e)
		}
		if warArchive(b.Bytes()) == nil {
			t.Fatal("accepted unsafe or unencrypted archive", name)
		}
	}
}

func TestWarRecoveryKeepsJournalUntilGameAndReceiptDirectoriesAreDurable(t *testing.T) {
	warFixture(t)
	c := warCommit{"game/WAR01.DAT": []byte("game"), "spool/done/receipt": []byte("ok"), "spool/in/packet": nil}
	if err := warSave("pending.json", c); err != nil {
		t.Fatal(err)
	}
	fail := os.ErrPermission
	if err := recoverWarCommit(func(string) error { return fail }); err != fail {
		t.Fatal(err)
	}
	if _, err := os.Stat("game/WAR01.DAT"); !os.IsNotExist(err) {
		t.Fatal("game changed before journal sync")
	}
	if err := recoverWarCommit(func(dir string) error {
		if dir == "game" {
			return fail
		}
		return nil
	}); err != fail {
		t.Fatal(err)
	}
	if _, err := os.Stat("pending.json"); err != nil {
		t.Fatal("lost journal after failed game sync")
	}
	seen := map[string]bool{}
	removed := false
	if err := recoverWarCommit(func(dir string) error {
		if _, e := os.Stat("pending.json"); os.IsNotExist(e) {
			removed = true
			if dir != "." || !seen["game"] || !seen["spool/in"] || !seen["spool/done"] {
				t.Fatalf("journal removed too early: %v", seen)
			}
		}
		seen[filepath.ToSlash(dir)] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !removed {
		t.Fatal("did not sync journal removal")
	}
}

func TestWarExchangeStopsAtUnfinishedJournal(t *testing.T) {
	warFixture(t)
	for _, n := range []string{"a", "b"} {
		if e := os.WriteFile("spool/in/"+n, nil, 0600); e != nil {
			t.Fatal(e)
		}
	}
	calls, imports := 0, 0
	err := warExchange(t.Context(), func() error { calls++; return nil }, func(_ context.Context, n string) error {
		imports++
		if e := warSave("pending.json", warCommit{"game/WAR01.DAT": []byte(n)}); e != nil {
			t.Fatal(e)
		}
		return os.ErrPermission
	})
	if !errors.Is(err, os.ErrPermission) || calls != 1 || imports != 1 {
		t.Fatalf("exchange continued after partial commit: calls=%d imports=%d err=%v", calls, imports, err)
	}
}

func TestWarExchangeImportsStagedPacketsOnlyOnTransientFailure(t *testing.T) {
	warFixture(t)
	if e := os.WriteFile("spool/in/packet", nil, 0600); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		err  error
		want int
	}{{&url.Error{Op: "send", Err: io.EOF}, 1}, {os.ErrPermission, 0}} {
		calls, imports := 0, 0
		err := warExchange(t.Context(), func() error { calls++; return tc.err }, func(context.Context, string) error { imports++; return nil })
		if !errors.Is(err, tc.err) || calls != 1 || imports != tc.want {
			t.Fatalf("calls=%d imports=%d err=%v", calls, imports, err)
		}
	}
}

func TestWarExchangeStopsBacklogOnCancellation(t *testing.T) {
	warFixture(t)
	for _, n := range []string{"a", "b"} {
		if e := os.WriteFile("spool/in/"+n, nil, 0600); e != nil {
			t.Fatal(e)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls, imports := 0, 0
	err := warExchange(ctx, func() error { calls++; return nil }, func(context.Context, string) error { imports++; cancel(); return nil })
	if !errors.Is(err, context.Canceled) || calls != 1 || imports != 1 {
		t.Fatalf("calls=%d imports=%d err=%v", calls, imports, err)
	}
}
