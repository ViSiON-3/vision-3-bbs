package interbbs

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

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
	w := warFixture(t)
	if err := os.WriteFile("game/WAR01.DAT", []byte("300001\r\n123\r\nAlice"), 0600); err != nil {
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
	if err := os.WriteFile("game/WAR01.MSG", now, 0600); err != nil {
		t.Fatal(err)
	}
	w.id = 2
	if err := w.finishMail(); err != nil {
		t.Fatal(err)
	}
	if warMutable("WAR01.MSG") {
		t.Fatal("snapshot must not replace mail")
	}
	if err := os.WriteFile("game/WAR01.MSG", old, 0600); err != nil {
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
	got, err := os.ReadFile("game/WAR01.MSG")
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
