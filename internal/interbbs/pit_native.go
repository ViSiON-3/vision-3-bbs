package interbbs

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// NativePitFiles validates the host's three native nodes before issuing invitations.
func NativePitFiles(base, address string) (map[string][]byte, error) {
	if err := checkNativePit(base); err != nil {
		return nil, err
	}
	return pitFiles(address, nil, true)
}

func checkNativePit(base string) error {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return errors.New("native PIT hosting requires Linux or macOS")
	}
	dir := filepath.Join(base, "native")
	if _, err := exec.LookPath(filepath.Join(dir, "pit")); err != nil {
		return err
	}
	// PIT 4.21 reads the 4.17 node table, including a reserved local node zero.
	b, err := os.ReadFile(filepath.Join(dir, "PITNODE.LST"))
	if err != nil {
		return err
	}
	const header, entrySize, maxNode = 11, 14, 500
	if len(b) != header+(maxNode+1)*entrySize || string(b[:6]) != "PITNOD" || binary.LittleEndian.Uint16(b[6:]) != 400 {
		return errors.New("invalid PITNODE.LST")
	}
	count := binary.LittleEndian.Uint16(b[9:])
	if b[8] == 0 || count < 3 || count > maxNode {
		return errors.New("enable multiline and at least 3 nodes in CONTROL")
	}
	for n := 1; n <= 3; n++ {
		entry := b[header+n*entrySize : header+(n+1)*entrySize]
		name, _, _ := bytes.Cut(entry[1:], []byte{0})
		if entry[0] == 0 || len(name) == 0 || bytes.ContainsAny(name, "/\\:") || !filepath.IsLocal(string(name)) {
			return fmt.Errorf("assign an active configuration to node %d in CONTROL", n)
		}
		cfg, err := os.ReadFile(filepath.Join(dir, "CONFIG", string(name)))
		if err != nil {
			return err
		}
		if len(cfg) != 341 || string(cfg[:6]) != "PITCFG" || binary.LittleEndian.Uint16(cfg[6:]) != 415 || cfg[0x56] != 0 {
			return fmt.Errorf("set node %d to DOOR.SYS in CONTROL", n)
		}
		// A node template can override /PATH and direct multiple callers to the same file.
		path, _, _ := bytes.Cut(cfg[0x59:0x59+51], []byte{0})
		if bytes.ContainsAny(path, "%") && !bytes.EqualFold(bytes.TrimRight(path, "/\\"), []byte("%P")) {
			return fmt.Errorf("set node %d drop path to %%P in CONTROL", n)
		}
	}
	return nil
}
