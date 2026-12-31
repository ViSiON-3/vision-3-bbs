package interbbs

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/keystore"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

type warBoard struct {
	config
	id int
	cipher.AEAD
}

// DOSEMU2 maps DOS short names to lowercase on the Linux drive.
// Always keep uppercase names on the wire, including message identities.
func (w warBoard) dosName(n string) string {
	if w.WarEngine == "dosemu2" {
		return strings.ToLower(n)
	}
	return n
}

func (w warBoard) dosemu(ctx context.Context, drive, command string, play bool) error {
	bin, e := os.ReadFile("dosemu.path")
	if e != nil {
		return e
	}
	if runtime.GOOS != "linux" || !filepath.IsAbs(strings.TrimSpace(string(bin))) {
		return errors.New("use an absolute DOSEMU2 binary path on Linux")
	}
	drive, e = filepath.Abs(drive)
	if e != nil {
		return e
	}
	body := "@echo off\r\nC:\r\n"
	if play {
		body += "echo V3OXREADY>COM1\r\n"
	}
	p, e := startDOSPTY(ctx, filepath.Dir(w.Game), drive, strings.TrimSpace(string(bin)), body+command+"\r\n", play, true, os.Stdin, os.Stdout)
	if e != nil {
		return e
	}
	return p.Wait()
}

func gwStatus(base string) ([]string, error) {
	var cfg config
	raw, err := os.ReadFile(filepath.Join(base, "board.json"))
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(raw, &cfg) != nil || !cfg.GlobalWar {
		return nil, errors.New("expected Global War board.json")
	}
	lines := []string{fmt.Sprintf("Global War league %03d season %d", cfg.League, cfg.Season)}
	for _, name := range []string{"globalwar.lock", "pending.json", "before.json", (warBoard{config: cfg}).dosName("game/GWIBBS.$$$")} {
		if _, err = os.Stat(filepath.Join(base, name)); err == nil {
			lines = append(lines, name+" present")
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}
	for _, d := range []string{"in", "out", "done"} {
		a, e := os.ReadDir(filepath.Join(base, "spool", d))
		if e != nil && !os.IsNotExist(e) {
			return nil, e
		}
		lines = append(lines, fmt.Sprintf("%s: %d", d, len(a)))
	}
	// A failed send has already moved the file out of spool/out.
	spool := filepath.Join(base, "spool")
	queues, err := os.ReadDir(spool)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	retries := 0
	for _, q := range queues {
		if !q.IsDir() || q.Name() == "in" || q.Name() == "out" || q.Name() == "done" {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(spool, q.Name()))
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.Type().IsRegular() && strings.HasPrefix(strings.ToUpper(entry.Name()), cfg.PacketPrefix()) {
				retries++
			}
		}
	}
	lines = append(lines, fmt.Sprintf("Awaiting transport: %d", retries))
	b, e := os.ReadFile(filepath.Join(base, "globalwar-cycle.log"))
	if e == nil {
		lines = append(lines, string(b))
	}
	return lines, nil
}

func globalWar(ctx context.Context, action string) error {
	// Leave ten seconds for emulator shutdown and lock release before
	// the scheduler terminates a 55-second event.
	if action != "play" {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
	}
	var w warBoard
	data, e := os.ReadFile("board.json")
	if e != nil {
		return e
	}
	if e = json.Unmarshal(data, &w.config); e != nil {
		return e
	}
	if w.WarEngine != "" && w.WarEngine != "dosemu2" {
		return errors.New("unknown Global War engine")
	}
	game, e := filepath.EvalSymlinks(w.Game)
	if e != nil {
		return e
	}
	base, e := os.Getwd()
	if e != nil {
		return e
	}
	base, e = filepath.EvalSymlinks(base)
	if e != nil {
		return e
	}
	if !w.GlobalWar || game != filepath.Join(base, "game") || w.Spool != filepath.Join(filepath.Dir(w.Game), "spool") {
		return errors.New("invalid Global War paths or game")
	}
	if w.FTN != nil {
		w.id = w.FTN.Board
	} else {
		if _, e = os.Stat(w.Key); e != nil {
			return e
		}
		ks, _, e := keystore.Load(w.Key)
		if e != nil {
			return e
		}
		w.id = w.Board(ks.NodeID())
	}
	if w.id == 0 || w.Boards[w.id] == "" {
		return errors.New("missing Global War board")
	}
	key, e := os.ReadFile("league.secret")
	if e != nil {
		return e
	}
	if len(bytes.TrimSpace(key)) < 32 {
		return errors.New("missing league secret")
	}
	hash := sha256.Sum256(bytes.TrimSpace(key))
	block, e := aes.NewCipher(hash[:])
	if e != nil {
		return e
	}
	w.AEAD, e = cipher.NewGCMWithRandomNonce(block)
	if e != nil {
		return e
	}
	for _, d := range []string{"in", "out", "done"} {
		if e = os.MkdirAll(filepath.Join("spool", d), 0700); e != nil {
			return e
		}
	}
	if e = warRecover(); e != nil {
		return e
	}
	if e = w.finishMail(); e != nil {
		return e
	}
	if action == "play" {
		name := strings.TrimSpace(os.Getenv("BBS_USERHANDLE"))
		if !regexp.MustCompile(`^[A-Za-z0-9_ -]{1,30}$`).MatchString(name) {
			return errors.New("unsupported Global War handle")
		}
		before, e := w.warMessages()
		if e != nil {
			return e
		}
		if e = warSave("before.json", before); e != nil {
			return e
		}
		minutes := int(pitMinutes(os.Getenv("BBS_TIMELEFT")))
		play, cancel := context.WithTimeout(ctx, time.Duration(minutes)*time.Minute)
		defer cancel()
		command := fmt.Sprintf("war /c 38400 1 %d %s", minutes, name)
		if w.WarEngine == "dosemu2" {
			e = w.dosemu(play, "game", command, true)
		} else {
			e = serialSession(play, command, func(c context.Context, s, cmd string) (*exec.Cmd, error) { return dosBoxAt(c, s, cmd, "game") }, os.Getenv("BBS_CHARSET"))
		}
		return errors.Join(e, w.finishMail())
	}
	if _, e = os.Stat(w.dosName("game/GWIBBS.$$$")); e == nil {
		if e = w.run(ctx, 0, nil, warCommit{}); e != nil {
			return e
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	return warExchange(ctx, func() error { return exchangeBoard(ctx, w.config) }, w.accept)
}

func warExchange(ctx context.Context, exchange func() error, accept func(context.Context, string) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	transport := exchange()
	if transport != nil && !transientExchange(transport) {
		return transport
	}
	entries, err := os.ReadDir("spool/in")
	if err != nil {
		return errors.Join(transport, err)
	}
	problems := []error{transport}
	for _, f := range entries {
		if ctx.Err() != nil {
			break
		}
		if err := accept(ctx, f.Name()); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", f.Name(), err))
			// A failed transaction owns the journal until startup recovery.
			// Never replace it or send a partially committed response.
			if _, statErr := os.Lstat("pending.json"); !os.IsNotExist(statErr) {
				return errors.Join(append(problems, statErr)...)
			}
		}
	}
	if ctx.Err() != nil || transport != nil {
		return errors.Join(append(problems, ctx.Err())...)
	}
	return errors.Join(append(problems, exchange())...)
}

// A DOS import can allocate a new game number. Publish its results and
// receipt together so recovery never has to run a committed import again.
type warCommit map[string][]byte

func warSave(path string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return atomicfile.WriteFileDurable(path, b, 0600)
}

func (c warCommit) apply() error {
	if e := warSave("pending.json", c); e != nil {
		return e
	}
	return warRecover()
}

func warRecover() error { return recoverWarCommit(atomicfile.SyncDir) }

func recoverWarCommit(syncDir func(string) error) error {
	b, e := os.ReadFile("pending.json")
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	var c warCommit
	if e = json.Unmarshal(b, &c); e != nil {
		return e
	}
	// Even after a previous failed directory sync the journal can be
	// visible. Make it durable before changing any game or receipt entry.
	if e = syncDir("."); e != nil {
		return e
	}
	dirs := map[string]bool{}
	for p, data := range c {
		dirs[filepath.Dir(p)] = true
		if data == nil {
			if e = os.Remove(p); e != nil && !os.IsNotExist(e) {
				return e
			}
		} else if e = atomicfile.WriteFile(p, data, 0600); e != nil {
			return e
		}
	}
	for dir := range dirs {
		if e = syncDir(dir); e != nil {
			return e
		}
	}
	if e = os.Remove("pending.json"); e != nil {
		return e
	}
	return syncDir(".")
}

func (w warBoard) aad(route string) []byte {
	return fmt.Appendf(nil, "%s/%d/%s", w.Network, w.Season, route)
}

func (w warBoard) queue(c warCommit, to int, data []byte) error {
	route := fmt.Sprintf("%s%02X%02X", w.PacketPrefix(), w.id, to)
	blob := w.Seal(nil, nil, data, w.aad(route))
	h := sha256.Sum256(blob)
	name := fmt.Sprintf("%s.%X", route, h[:16])
	if _, _, e := (protocol.BREPacket{Name: name, Data: blob}).Route(w.BRELeague); e != nil {
		return e
	}
	c[filepath.Join("spool/out", name)] = blob
	return nil
}

func (w warBoard) accept(ctx context.Context, name string) error {
	from, to, e := protocol.BREPacketRoute(name, w.BRELeague)
	if e != nil || to != w.id {
		return errors.New("bad Global War route")
	}
	path := filepath.Join("spool/in", name)
	info, e := os.Stat(path)
	if e != nil {
		return e
	}
	if info.Size() > 47*1024 {
		return errors.New("oversize packet")
	}
	blob, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	data, e := w.Open(nil, nil, blob, w.aad(name[:8]))
	if e != nil {
		return e
	}
	digest := sha256.Sum256(data)
	done := fmt.Sprintf("spool/done/%d-%d-%x", w.Season, from, digest)
	if _, e = os.Stat(done); e == nil {
		return os.Remove(path)
	} else if !os.IsNotExist(e) {
		return e
	}
	c := warCommit{path: nil, done: []byte(name)}
	if bytes.HasPrefix(data, []byte("PK")) {
		return w.run(ctx, from, data, c)
	}
	if e = w.receiveMail(c, from, data); e != nil {
		return e
	}
	return c.apply()
}

var warMember = regexp.MustCompile(`^(IBBS\.KEY|(WAR|NEW)[0-9]{2,3}\.(DAT|LOG)|SCORE[0-9]{1,3}\.WAR|WINNERS\.WAR|BULLETIN\.ANS)$`)

func warArchive(data []byte) error {
	z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		return e
	}
	seen := map[string]bool{}
	var size uint64
	for _, f := range z.File {
		if !warMember.MatchString(f.Name) || seen[f.Name] || f.UncompressedSize64 > 1<<20 {
			return errors.New("unexpected GWIBBS member")
		}
		seen[f.Name] = true
		size += f.UncompressedSize64
		if size > 4<<20 {
			return errors.New("oversize GWIBBS archive")
		}
		// GWIBBS uses password-protected PKZIP. Only PKUNZIP in the
		// isolated DOS mount reads member contents.
		off, err := f.DataOffset()
		if err != nil || off < int64(30+len(f.Name)) || off > int64(len(data)) || string(data[off-int64(len(f.Name)):off]) != f.Name || f.Flags&1 == 0 || f.Method != zip.Store && f.Method != zip.Deflate {
			return errors.New("invalid GWIBBS member header")
		}
		header := data[off-int64(len(f.Name))-30 : off]
		if string(header[:4]) != "PK\x03\x04" || int(binary.LittleEndian.Uint16(header[26:])) != len(f.Name) || binary.LittleEndian.Uint16(header[28:]) != 0 || f.CompressedSize64 > uint64(len(data))-uint64(off) {
			return errors.New("inconsistent GWIBBS local header")
		}
	}
	if !seen["IBBS.KEY"] {
		return errors.New("missing IBBS.KEY")
	}
	return nil
}

func warMutable(n string) bool {
	return n == "GWIBBS.$$$" || n == "UPDSCORE.WAR" || n == "HOF.DAT" || warMember.MatchString(n) && n != "IBBS.KEY" && !strings.HasPrefix(n, "NEW")
}

func (w warBoard) run(ctx context.Context, from int, data []byte, c warCommit) error {
	dir, e := os.MkdirTemp(".", "gw-")
	if e != nil {
		return e
	}
	defer func() { _ = os.RemoveAll(dir) }()
	for _, d := range []string{"INBOUND", "SPOOL"} {
		if e = os.Mkdir(filepath.Join(dir, w.dosName(d)), 0700); e != nil {
			return e
		}
	}
	files, e := os.ReadDir("game")
	if e != nil {
		return e
	}
	old := map[string][]byte{}
	for _, f := range files {
		n := strings.ToUpper(f.Name())
		switch n {
		case "IBBS.CFG", "ROUTE.CFG", "WAR.CFG", "GWIBBS.EXE", "PKZIP.EXE", "PKUNZIP.EXE", "IBBSMOVE.BAT", "OK.COM":
		default:
			if !warMutable(n) {
				continue
			}
		}
		b, e := os.ReadFile(filepath.Join("game", w.dosName(n)))
		if e != nil {
			return e
		}
		if warMutable(n) {
			old[n] = b
		}
		if e = os.WriteFile(filepath.Join(dir, w.dosName(n)), b, 0600); e != nil {
			return e
		}
	}
	op := "out"
	if data != nil {
		op = "in"
	}
	if w.id == 1 {
		op += "hub"
	}
	if data != nil {
		if e = warArchive(data); e != nil {
			return e
		}
		if e = os.WriteFile(filepath.Join(dir, w.dosName("INBOUND/PACK.ZIP")), data, 0600); e != nil {
			return e
		}
		op += ` C:\INBOUND\PACK.ZIP`
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	if w.WarEngine == "dosemu2" {
		if e = w.dosemu(ctx, dir, "gwibbs "+op, false); e != nil {
			return e
		}
	} else {
		cmd, e := dosBoxAt(ctx, "disabled", "gwibbs "+op, filepath.Base(dir))
		if e != nil {
			return e
		}
		if e = cmd.Wait(); e != nil {
			return e
		}
	}
	log, e := os.ReadFile(filepath.Join(dir, w.dosName("IBBS.LOG")))
	if e != nil {
		return e
	}
	if !bytes.Contains(log, []byte("completed")) || bytes.Contains(bytes.ToLower(log), []byte("error")) {
		return errors.New("GWIBBS rejected exchange")
	}
	if data != nil {
		marker := " Valid Key."
		if w.id == 1 {
			marker = fmt.Sprintf(" Valid Key. Packet from 1:100/%d.", from)
		}
		if !bytes.Contains(log, []byte(marker)) {
			return errors.New("GWIBBS did not confirm packet origin")
		}
		if bytes.Contains(log, []byte("not imported.")) && !bytes.Contains(log, []byte("Making Key")) {
			return c.apply()
		}
	}
	files, e = os.ReadDir(dir)
	if e != nil {
		return e
	}
	for _, f := range files {
		n := strings.ToUpper(f.Name())
		if !warMutable(n) {
			continue
		}
		b, e := os.ReadFile(filepath.Join(dir, f.Name()))
		if e != nil {
			return e
		}
		if !bytes.Equal(old[n], b) {
			c[filepath.Join("game", w.dosName(n))] = b
		}
		delete(old, n)
	}
	for n := range old {
		c[filepath.Join("game", w.dosName(n))] = nil
	}
	if data != nil && w.id != 1 {
		return c.apply()
	}
	for id := range w.Boards {
		if id == w.id || w.id != 1 && id != 1 {
			continue
		}
		n := fmt.Sprintf("BOARD%d.ZIP", id)
		if id == 1 {
			n = "TOHUB.ZIP"
		}
		// FreeDOS COPY preserves the uppercase archive name even on
		// DOSEMU2 drives where WAR writes lowercase game files.
		spool := filepath.Join(dir, w.dosName("SPOOL"))
		b, e := os.ReadFile(filepath.Join(spool, n))
		if os.IsNotExist(e) && w.WarEngine == "dosemu2" {
			b, e = os.ReadFile(filepath.Join(spool, strings.ToLower(n)))
		}
		if e != nil {
			return e
		}
		if e = warArchive(b); e != nil {
			return e
		}
		if e = w.queue(c, id, b); e != nil {
			return e
		}
	}
	return c.apply()
}

// WAR.MSG has a blank header followed by 73-byte records. Reading mail
// clears recipient bits locally. Only new records cross the network.
type warMail struct {
	ID      [16]byte
	Game    string
	Started string
	Records []byte
}

var warMsg = regexp.MustCompile(`^WAR[0-9]{2,3}\.MSG$`)

func (w warBoard) warMessages() (map[string][]byte, error) {
	m := map[string][]byte{}
	entries, e := os.ReadDir("game")
	if e != nil {
		return nil, e
	}
	for _, f := range entries {
		if warMsg.MatchString(strings.ToUpper(f.Name())) {
			b, e := os.ReadFile(filepath.Join("game", f.Name()))
			if e != nil {
				return nil, e
			}
			if len(b)%73 != 0 {
				return nil, errors.New("partial WAR message")
			}
			m[strings.ToUpper(f.Name())] = b
		}
	}
	return m, nil
}

func (w warBoard) warStarted(n string) (string, error) {
	b, e := os.ReadFile(filepath.Join("game", w.dosName(strings.TrimSuffix(n, ".MSG")+".DAT")))
	if e != nil {
		return "", e
	}
	lines := bytes.SplitN(b, []byte("\n"), 3)
	if len(lines) < 3 {
		return "", errors.New("invalid WAR game")
	}
	return strings.TrimSpace(string(lines[1])), nil
}

func warAdded(old, now []byte) ([]byte, error) {
	counts := map[string]int{}
	var out []byte
	for i, b := range [][]byte{old, now} {
		if len(b)%73 != 0 {
			return nil, errors.New("partial WAR record")
		}
		for len(b) > 73 {
			b = b[73:]
			if b[0] == 0 || b[1] == 0 {
				continue
			}
			if b[0] > 6 || b[2] > 70 {
				return nil, errors.New("invalid WAR record")
			}
			end := 3 + int(b[2])
			key := string(b[0]) + string(b[2:end])
			if i == 0 {
				counts[key]++
				continue
			}
			if counts[key] > 0 {
				counts[key]--
				continue
			}
			out = append(out, b[:end]...)
			out = append(out, make([]byte, 73-end)...)
		}
	}
	return out, nil
}

func (w warBoard) fanout(c warCommit, skip int, data []byte) error {
	for id := range w.Boards {
		if id != skip && id != w.id && (w.id == 1 || id == 1) {
			if e := w.queue(c, id, data); e != nil {
				return e
			}
		}
	}
	return nil
}

func (w warBoard) finishMail() error {
	b, e := os.ReadFile("before.json")
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	var before map[string][]byte
	if e = json.Unmarshal(b, &before); e != nil {
		return e
	}
	now, e := w.warMessages()
	if e != nil {
		return e
	}
	c := warCommit{"before.json": nil}
	for n, raw := range now {
		added, e := warAdded(before[n], raw)
		if e != nil {
			return e
		}
		if len(added) == 0 {
			continue
		}
		started, e := w.warStarted(n)
		if e != nil {
			return e
		}
		for len(added) > 0 {
			size := min(len(added), 73*400)
			m := warMail{Game: n, Started: started, Records: added[:size]}
			rand.Read(m.ID[:])
			data, e := json.Marshal(m)
			if e != nil {
				return e
			}
			if e = w.fanout(c, 0, data); e != nil {
				return e
			}
			added = added[size:]
		}
	}
	return c.apply()
}

func (w warBoard) receiveMail(c warCommit, from int, data []byte) error {
	var m warMail
	if e := json.Unmarshal(data, &m); e != nil {
		return e
	}
	if !warMsg.MatchString(m.Game) || len(m.Records) == 0 || len(m.Records)%73 != 0 {
		return errors.New("invalid mail")
	}
	started, e := w.warStarted(m.Game)
	if e != nil {
		return e
	}
	if m.Started != started {
		return errors.New("mail awaiting matching game")
	}
	path := filepath.Join("game", w.dosName(m.Game))
	b, e := os.ReadFile(path)
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	if len(b) == 0 {
		b = make([]byte, 73)
	}
	if len(b)%73 != 0 {
		return errors.New("partial local mail")
	}
	for i := 0; i < len(m.Records); i += 73 {
		r := m.Records[i:]
		if r[0] < 1 || r[0] > 6 || r[2] > 70 {
			return errors.New("invalid mail record")
		}
	}
	c[path] = append(b, m.Records...)
	if w.id == 1 {
		return w.fanout(c, from, data)
	}
	return nil
}
