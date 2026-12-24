//go:build !windows

package menu

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestDOSKeyFilterDropsBreakKeys(t *testing.T) {
	var out bytes.Buffer
	n, err := dosKeyFilter{&out}.Write([]byte("a\x03b\x1ec\r"))
	if err != nil || n != 6 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if out.String() != "abc\r" {
		t.Fatalf("got %q", out.String())
	}
}

type dosPartialWriter struct {
	n   int
	err error
}

func (w dosPartialWriter) Write(p []byte) (int, error) {
	return min(w.n, len(p)), w.err
}

func TestDOSKeyFilterPreservesUnreadInput(t *testing.T) {
	for _, tc := range []struct {
		name, input       string
		written           int
		writeErr, wantErr error
		unread            string
	}{
		{"partial error", "abc", 1, io.ErrClosedPipe, io.ErrClosedPipe, "bc"},
		{"filtered prefix", "\x03a\x1ebc", 1, io.ErrClosedPipe, io.ErrClosedPipe, "bc"},
		{"short write", "a\x03bc", 1, nil, io.ErrShortWrite, "bc"},
		{"no progress", "\x1eabc", 0, nil, io.ErrShortWrite, "abc"},
		{"full write with error", "ab\x03", 2, io.ErrClosedPipe, io.ErrClosedPipe, ""},
		{"only filtered", "\x03\x1e", 0, io.ErrClosedPipe, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := dosKeyFilter{dosPartialWriter{tc.written, tc.writeErr}}
			left, err := copyDoorInput(w, strings.NewReader(tc.input), make(chan struct{}), false)
			if !errors.Is(err, tc.wantErr) || string(left.unread) != tc.unread {
				t.Fatalf("unread %q, error %v; want %q, %v", left.unread, err, tc.unread, tc.wantErr)
			}
		})
	}
}
