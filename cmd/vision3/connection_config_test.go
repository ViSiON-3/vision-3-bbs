package main

import (
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

// newConfigTracker builds a tracker the way newRateTracker does, with limits
// set as NewConnectionTracker would.
func newConfigTracker(maxNodes, maxPerIP int) *ConnectionTracker {
	ct := &ConnectionTracker{
		activeConnections:   make(map[string]int),
		failedLogins:        make(map[string]*IPLockoutTracker),
		connAttempts:        make(map[string][]time.Time),
		connTempBans:        make(map[string]time.Time),
		maxNodes:            maxNodes,
		maxConnectionsPerIP: maxPerIP,
	}
	return ct
}

// TestApplyServerConfigUpdatesLimits is the regression test for issue #322:
// reloading config.json must reach the connection tracker, not just the
// in-memory config struct.
func TestApplyServerConfigUpdatesLimits(t *testing.T) {
	ct := newConfigTracker(1, 1)

	a := addr("203.0.113.10")
	if ok, _ := ct.TryAccept(a); !ok {
		t.Fatal("first connection rejected")
	}
	// maxNodes is 1, so a second connection is refused.
	if ok, _ := ct.CanAccept(addr("203.0.113.11")); ok {
		t.Fatal("second connection accepted with maxNodes=1")
	}

	ct.ApplyServerConfig(config.ServerConfig{
		MaxNodes:            10,
		MaxConnectionsPerIP: 5,
		MaxFailedLogins:     7,
		LockoutMinutes:      15,
	})

	if ok, reason := ct.CanAccept(addr("203.0.113.11")); !ok {
		t.Errorf("connection refused after raising maxNodes: %s", reason)
	}

	ct.mu.Lock()
	defer ct.mu.Unlock()
	if ct.maxNodes != 10 || ct.maxConnectionsPerIP != 5 {
		t.Errorf("limits = (%d, %d), want (10, 5)", ct.maxNodes, ct.maxConnectionsPerIP)
	}
	if ct.maxFailedLogins != 7 || ct.lockoutMinutes != 15 {
		t.Errorf("lockout settings = (%d, %d), want (7, 15)", ct.maxFailedLogins, ct.lockoutMinutes)
	}
}

// TestApplyServerConfigReachesRateLimiter covers the rate-limit fields, which
// had a working setter that reloadServerConfig simply never called.
func TestApplyServerConfigReachesRateLimiter(t *testing.T) {
	ct := newConfigTracker(0, 0)

	ct.ApplyServerConfig(config.ServerConfig{
		EnableConnRateLimit:        true,
		ConnRateLimitHits:          2,
		ConnRateLimitWindowSeconds: 10,
		ConnRateLimitBanMinutes:    5,
	})

	a := addr("203.0.113.20")
	if ok, _ := ct.TryAccept(a); !ok {
		t.Fatal("first attempt rejected")
	}
	if ok, _ := ct.TryAccept(a); ok {
		t.Fatal("second attempt should trip the rate limit")
	}
}

// TestLoweringMaxNodesDoesNotDropCallers documents the shrink policy: the new
// limit gates future accepts, it does not disconnect anyone already online.
func TestLoweringMaxNodesDoesNotDropCallers(t *testing.T) {
	ct := newConfigTracker(10, 10)

	for _, ip := range []string{"203.0.113.30", "203.0.113.31", "203.0.113.32"} {
		if ok, _ := ct.TryAccept(addr(ip)); !ok {
			t.Fatalf("connection from %s rejected", ip)
		}
	}

	ct.SetLimits(2, 10, 3, 10, true) // below the 3 already connected

	total, _ := ct.GetStats()
	if total != 3 {
		t.Errorf("active connections = %d after lowering the limit, want 3 (nobody dropped)", total)
	}
	if ok, _ := ct.CanAccept(addr("203.0.113.33")); ok {
		t.Error("new connection accepted while over the lowered limit")
	}

	// As callers log off and usage falls under the limit, accepts resume.
	ct.RemoveConnection(addr("203.0.113.30"))
	ct.RemoveConnection(addr("203.0.113.31"))
	if ok, reason := ct.CanAccept(addr("203.0.113.33")); !ok {
		t.Errorf("connection refused after draining below the limit: %s", reason)
	}
}

func TestSetIPListPathsSwapsLists(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "block1.txt")
	second := filepath.Join(dir, "block2.txt")
	if err := os.WriteFile(first, []byte("203.0.113.40\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("203.0.113.41\n"), 0644); err != nil {
		t.Fatal(err)
	}

	ct := newConfigTracker(0, 0)
	ct.SetIPListPaths(first, "")
	defer ct.StopWatching()

	if ok, _ := ct.CanAccept(addr("203.0.113.40")); ok {
		t.Error("IP on the first blocklist was accepted")
	}
	if ok, _ := ct.CanAccept(addr("203.0.113.41")); !ok {
		t.Error("IP absent from the first blocklist was refused")
	}

	ct.SetIPListPaths(second, "")

	if ok, _ := ct.CanAccept(addr("203.0.113.41")); ok {
		t.Error("IP on the second blocklist was accepted after the path change")
	}
	if ok, _ := ct.CanAccept(addr("203.0.113.40")); !ok {
		t.Error("IP from the old blocklist still refused after the path change")
	}
}

// TestClearingIPListPathDropsList covers removing a blocklist path in
// config.json: the previously loaded entries must stop filtering.
func TestClearingIPListPathDropsList(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "block.txt")
	if err := os.WriteFile(path, []byte("203.0.113.50\n"), 0644); err != nil {
		t.Fatal(err)
	}

	ct := newConfigTracker(0, 0)
	ct.SetIPListPaths(path, "")
	defer ct.StopWatching()

	if ok, _ := ct.CanAccept(addr("203.0.113.50")); ok {
		t.Fatal("blocked IP accepted while the blocklist was configured")
	}

	ct.SetIPListPaths("", "")

	if ok, reason := ct.CanAccept(addr("203.0.113.50")); !ok {
		t.Errorf("IP still blocked after clearing the blocklist path: %s", reason)
	}
}

// TestSetIPListPathsUnchangedIsNoOp guards against tearing down and restarting
// the file watcher on every config.json reload.
func TestSetIPListPathsUnchangedIsNoOp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "block.txt")
	if err := os.WriteFile(path, []byte("203.0.113.60\n"), 0644); err != nil {
		t.Fatal(err)
	}

	ct := newConfigTracker(0, 0)
	ct.SetIPListPaths(path, "")
	defer ct.StopWatching()

	ct.mu.Lock()
	before := ct.watcher
	ct.mu.Unlock()

	ct.SetIPListPaths(path, "") // same paths

	ct.mu.Lock()
	after := ct.watcher
	ct.mu.Unlock()

	if before != after {
		t.Error("watcher was restarted despite the paths being unchanged")
	}
}

// TestStopWatchingIsIdempotent covers a latent panic: StopWatching closed its
// stop channel unconditionally, so the second call (shutdown, after a path
// change restarted the watcher) closed an already-closed channel.
func TestStopWatchingIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "block.txt")
	if err := os.WriteFile(path, []byte("203.0.113.70\n"), 0644); err != nil {
		t.Fatal(err)
	}

	ct := newConfigTracker(0, 0)
	ct.SetIPListPaths(path, "")

	ct.StopWatching()
	ct.StopWatching() // must not panic
}

// TestStopWatchingWithoutWatcher covers a tracker configured with no IP list
// files at all, where startWatching never created a watcher.
func TestStopWatchingWithoutWatcher(t *testing.T) {
	ct := newConfigTracker(0, 0)
	ct.StopWatching() // must not panic
}

// TestAutoBlockSurvivesReload is the regression test for issue #617: the
// line AppendToBlocklist writes carries an inline comment, and reloading the
// list (on restart or when the watcher sees the write) must keep the IP
// blocked rather than skip the line as invalid.
func TestAutoBlockSurvivesReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blocklist.txt")
	if err := os.WriteFile(path, []byte("# sysop notes\n"), 0644); err != nil {
		t.Fatal(err)
	}
	ct := newConfigTracker(0, 0)
	ct.SetIPListPaths(path, "")
	defer ct.StopWatching()

	if err := ct.AppendToBlocklist("203.0.113.50"); err != nil {
		t.Fatal(err)
	}
	ct.reloadIPLists()
	if ok, _ := ct.CanAccept(addr("203.0.113.50")); ok {
		t.Error("auto-blocked IP accepted after the blocklist was reloaded")
	}

	// A restart loads the file from scratch.
	restarted := newConfigTracker(0, 0)
	restarted.SetIPListPaths(path, "")
	defer restarted.StopWatching()
	if ok, _ := restarted.CanAccept(addr("203.0.113.50")); ok {
		t.Error("auto-blocked IP accepted after a restart")
	}
}

// TestLoadIPListInlineComments pins the list format: # starts a comment
// anywhere on a line, for single IPs and CIDR ranges alike.
func TestLoadIPListInlineComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "list.txt")
	body := "# header\n203.0.113.60 # auto-blocked 2026-10-01 20:46:21: too many failed logins\n" +
		"  198.51.100.0/24\t# a range  \n2001:db8::1#v6\n   # indented comment\nnot-an-ip # junk\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	list, err := LoadIPList(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, ip := range []string{"203.0.113.60", "198.51.100.7", "2001:db8::1"} {
		if !list.Contains(ip) {
			t.Errorf("%s not in list", ip)
		}
	}
	if len(list.ips) != 2 || len(list.networks) != 1 {
		t.Errorf("loaded %d IPs and %d ranges, want 2 and 1", len(list.ips), len(list.networks))
	}
}

func TestLoginAutoBlockReloadKeepsTimedLockoutAndExistingBlocks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blocklist.txt")
	const manual = "192.0.2.1\n"
	if err := os.WriteFile(path, []byte(manual), 0600); err != nil {
		t.Fatal(err)
	}
	list, err := LoadIPList(path)
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		ct := newConfigTracker(0, 0)
		ct.blocklistPath, ct.blocklist = path, list
		apply := func(raw string) {
			t.Helper()
			cfg, err := config.ParseServerConfig([]byte(raw))
			if err != nil {
				t.Fatal(err)
			}
			cfg.IPBlocklistPath = path
			cfg.IPAllowlistPath = ""
			cfg.MaxFailedLogins = 1
			cfg.LockoutMinutes = 1
			ct.ApplyServerConfig(cfg)
		}
		apply(`{"autoBlockFailedLogins":false}`)
		const ip = "192.0.2.2"
		if !ct.RecordFailedLoginAttempt(ip) {
			t.Fatal("temporary lockout disabled")
		}
		synctest.Wait()
		if locked, _, _ := ct.IsIPLockedOut(ip); !locked {
			t.Fatal("missing temporary lockout")
		}
		time.Sleep(61 * time.Second)
		if locked, _, _ := ct.IsIPLockedOut(ip); locked {
			t.Fatal("lockout did not expire")
		}
		if ok, reason := ct.CanAccept(addr(ip)); !ok {
			t.Fatalf("still denied: %s", reason)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != manual {
			t.Fatalf("blocklist changed: %q, %v", b, err)
		}
		if ok, _ := ct.CanAccept(addr("192.0.2.1")); ok {
			t.Fatal("manual block ignored")
		}
		apply(`{}`)
		ct.RecordFailedLoginAttempt(ip)
		synctest.Wait()
		reloaded, err := LoadIPList(path)
		if err != nil || !reloaded.Contains(ip) {
			t.Fatalf("legacy setting failed to persist block: %v", err)
		}
		apply(`{"autoBlockFailedLogins":false}`)
		if ok, _ := ct.CanAccept(addr(ip)); ok {
			t.Fatal("existing auto-block removed")
		}
	})
}
