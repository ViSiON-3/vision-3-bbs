//go:build !windows

package menu

import (
	"bytes"
	"testing"
)

func TestDOSKeyFilterDropsBreakKeys(t *testing.T) {
	var out bytes.Buffer
	n, err := dosKeyFilter{&out}.Write([]byte("abc"))
	if err != nil || n != 6 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if out.String() != "abc" {
		t.Fatalf("got %q", out.String())
	}
}
