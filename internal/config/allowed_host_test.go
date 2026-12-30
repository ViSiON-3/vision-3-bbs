package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Two spellings of one server must compare equal, and two servers must not,
// or an allowed host is refused or a different one let through.
func TestNormalizeOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"https://API.Example.com":   "https://api.example.com:443",
		"HTTPS://api.example.com/":  "https://api.example.com:443",
		" http://10.0.0.1:7878 ":    "http://10.0.0.1:7878",
		"http://example.com":        "http://example.com:80",
		"http://example.com:080":    "http://example.com:80",
		"http://[::1]:8080":         "http://[::1]:8080",
		"http://example.com:65535/": "http://example.com:65535",
		"http://XN--I-9BB.example":  "http://xn--i-9bb.example:80",
		"http://[FE80::1%25ETH0]":   "http://[fe80::1%ETH0]:80",
	} {
		if got, err := NormalizeOrigin(in); err != nil || got != want {
			t.Errorf("NormalizeOrigin(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{
		"", "example.com", "ftp://example.com", "http://", "http://example.com:0",
		"http://example.com:70000", "http://example.com/api", "http://example.com?x=1",
		"http://example.com?", "http://example.com#x", "http://us er@", "http://%zz",
		"http://İ.example", "http://%C4%B0.example", // lowercases to i.example, but is another server
	} {
		if got, err := NormalizeOrigin(in); err == nil {
			t.Errorf("NormalizeOrigin(%q) = %q, want an error", in, got)
		}
	}
	_, err := NormalizeOrigin("http://bob:hunter2@example.com")
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("credentials: err = %v, want an error without the password", err)
	}
}

// One bad allowed host must not take every door down, and it must survive a
// load and save with its headers so the sysop can correct it.
func TestLoadDoorsAllowedHosts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doors.json")
	const src = `[
		{"code":"API","name":"API","type":"v3_script","allowed_hosts":[
			{"url":"https://api.example.com","headers":{"X-Key":"k1"}},
			{"url":"api.example.com","headers":{"X-Key":"k2"}}]},
		{"code":"LORD","name":"LORD"}]`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	doors, err := LoadDoors(path)
	if err != nil || len(doors) != 2 {
		t.Fatalf("LoadDoors = %d doors, %v; want 2", len(doors), err)
	}
	hosts := doors["API"].AllowedHosts
	if len(hosts) != 2 || hosts[0].Headers["X-Key"] != "k1" || hosts[1].Headers["X-Key"] != "k2" {
		t.Errorf("AllowedHosts = %+v", hosts)
	}
	out, err := json.Marshal(doors["LORD"])
	if err != nil || strings.Contains(string(out), "allowed_hosts") {
		t.Errorf("a door without hosts saves as %s, %v", out, err)
	}
}
