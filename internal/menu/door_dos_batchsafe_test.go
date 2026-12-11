//go:build !windows

package menu

import "testing"

func TestDOSBatchSafeDropsBatchSyntax(t *testing.T) {
	got := dosBatchSafe("Rev & del *.*|x>y<z ^%PATH%\"\r\nexitemu")
	if got != "Rev  del *.*xyz PATHexitemu" {
		t.Fatalf("got %q", got)
	}
	if dosBatchSafe("Some Caller") != "Some Caller" {
		t.Fatal("plain handle changed")
	}
}
