package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/gliderlabs/ssh" // Keep for type compatibility
	"golang.org/x/term"

	// Local packages (Update paths)
	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/chat"
	"github.com/ViSiON-3/vision-3-bbs/internal/conference"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/ftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/logging"
	"github.com/ViSiON-3/vision-3-bbs/internal/mailer"
	"github.com/ViSiON-3/vision-3-bbs/internal/menu"
	"github.com/ViSiON-3/vision-3-bbs/internal/menuset"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/qwkapi"
	"github.com/ViSiON-3/vision-3-bbs/internal/qwkservice"
	"github.com/ViSiON-3/vision-3-bbs/internal/scheduler"
	"github.com/ViSiON-3/vision-3-bbs/internal/session"
	"github.com/ViSiON-3/vision-3-bbs/internal/snoop"
	"github.com/ViSiON-3/vision-3-bbs/internal/telnetserver"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/ViSiON-3/vision-3-bbs/internal/tosser"
	"github.com/ViSiON-3/vision-3-bbs/internal/transfer"
	"github.com/ViSiON-3/vision-3-bbs/internal/types"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	v3net "github.com/ViSiON-3/vision-3-bbs/internal/v3net"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/leaf"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
	"github.com/ViSiON-3/vision-3-bbs/internal/version"
	"github.com/ViSiON-3/vision-3-bbs/internal/winch"
)

var (
	userMgr         *user.UserMgr
	messageMgr      *message.MessageManager
	fileMgr         *file.FileManager
	confMgr         *conference.ConferenceManager
	menuExecutor    *menu.MenuExecutor
	sessionRegistry *session.SessionRegistry
	// globalConfig *config.GlobalConfig // Still commented out
	nodeCounter         int32
	activeSessions      = make(map[ssh.Session]int32)
	activeSessionsMutex sync.Mutex
	loadedStrings       config.StringsConfig
	loadedTheme         config.ThemeConfig
	// colorTestMode       bool   // Flag variable REMOVED
	outputModeFlag    string             // Output mode flag (auto, utf8, cp437)
	connectionTracker *ConnectionTracker // Global connection tracker
	v3netService      *v3net.Service     // V3Net networking service (nil if disabled)
)

// allocateNodeIDForSession assigns the lowest available node slot (1..maxNodes)
// and records it in activeSessions. Falls back to a monotonic counter if maxNodes
// is unavailable or all slots appear occupied.
func allocateNodeIDForSession(s ssh.Session) int32 {
	activeSessionsMutex.Lock()
	defer activeSessionsMutex.Unlock()

	maxNodes := 0
	if connectionTracker != nil {
		maxNodes = connectionTracker.maxNodes
	}

	if maxNodes > 0 {
		used := make(map[int32]bool, len(activeSessions))
		for _, id := range activeSessions {
			if id > 0 && int(id) <= maxNodes {
				used[id] = true
			}
		}

		for slot := int32(1); slot <= int32(maxNodes); slot++ {
			if !used[slot] {
				activeSessions[s] = slot
				return slot
			}
		}
	}

	fallback := atomic.AddInt32(&nodeCounter, 1)
	activeSessions[s] = fallback
	return fallback
}

// IPList holds a list of IP addresses and CIDR ranges
type IPList struct {
	ips      map[string]bool // Individual IP addresses
	networks []*net.IPNet    // CIDR ranges
}

// IPLockoutTracker tracks failed login attempts per IP
type IPLockoutTracker struct {
	Attempts    int
	LastAttempt time.Time
	LockedUntil time.Time
}

// ConnectionTracker manages active connections and enforces limits
type ConnectionTracker struct {
	mu                  sync.Mutex
	activeConnections   map[string]int               // IP address -> connection count
	failedLogins        map[string]*IPLockoutTracker // IP address -> lockout tracker
	maxNodes            int
	maxConnectionsPerIP int
	totalConnections    int
	blocklist           *IPList
	allowlist           *IPList
	blocklistPath       string // Path to blocklist file for watching
	allowlistPath       string // Path to allowlist file for watching
	maxFailedLogins     int
	lockoutMinutes      int
	watcher             *fsnotify.Watcher // File system watcher for auto-reload
	watcherDone         chan bool         // Signal to stop watcher

	// Connection-rate limiter (in-memory, auto-expiring).
	connRateEnabled bool
	connRateHits    int
	connRateWindow  time.Duration
	connRateBan     time.Duration
	connAttempts    map[string][]time.Time // IP -> recent accept timestamps
	connTempBans    map[string]time.Time   // IP -> ban expiry

	// One password check at a time per IP, across SSH and the LOGIN menu
	// (LoginAttempt).
	loginLocks ipLocks
}

// NewConnectionTracker creates a new connection tracker
func NewConnectionTracker(maxNodes, maxConnectionsPerIP, maxFailedLogins, lockoutMinutes int, blocklistPath, allowlistPath string) *ConnectionTracker {
	ct := &ConnectionTracker{
		activeConnections:   make(map[string]int),
		failedLogins:        make(map[string]*IPLockoutTracker),
		maxNodes:            maxNodes,
		maxConnectionsPerIP: maxConnectionsPerIP,
		blocklist:           nil,
		allowlist:           nil,
		blocklistPath:       blocklistPath,
		allowlistPath:       allowlistPath,
		maxFailedLogins:     maxFailedLogins,
		lockoutMinutes:      lockoutMinutes,
		connAttempts:        make(map[string][]time.Time),
		connTempBans:        make(map[string]time.Time),
	}

	// Load initial IP lists
	if blocklistPath != "" {
		blocklist, err := LoadIPList(blocklistPath)
		if err != nil {
			slog.Error("failed to load initial blocklist", "error", err)
		} else {
			ct.blocklist = blocklist
		}
	}

	if allowlistPath != "" {
		allowlist, err := LoadIPList(allowlistPath)
		if err != nil {
			slog.Error("failed to load initial allowlist", "error", err)
		} else {
			ct.allowlist = allowlist
		}
	}

	// Start watching files for changes
	if err := ct.startWatching(); err != nil {
		slog.Error("failed to start file watcher", "error", err)
	}

	return ct
}

// LoadIPList loads an IP list from a file
// File format: one IP or CIDR range per line; # starts a comment, either on
// its own line or after the entry (as AppendToBlocklist writes it).
func LoadIPList(filePath string) (*IPList, error) {
	if filePath == "" {
		return nil, nil
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // File doesn't exist, not an error
		}
		return nil, fmt.Errorf("failed to read IP list %s: %w", filePath, err)
	}

	list := &IPList{
		ips:      make(map[string]bool),
		networks: make([]*net.IPNet, 0),
	}

	lines := strings.Split(string(data), "\n")
	for lineNum, line := range lines {
		// Drop any comment, then surrounding whitespace.
		line, _, _ = strings.Cut(line, "#")
		line = strings.TrimSpace(line)

		// Skip empty and comment-only lines
		if line == "" {
			continue
		}

		// Check if it's a CIDR range
		if strings.Contains(line, "/") {
			_, network, err := net.ParseCIDR(line)
			if err != nil {
				slog.Warn("invalid CIDR in IP list", "file", filePath, "line", lineNum+1, "value", line)
				continue
			}
			list.networks = append(list.networks, network)
		} else {
			// Individual IP address
			ip := net.ParseIP(line)
			if ip == nil {
				slog.Warn("invalid IP in IP list", "file", filePath, "line", lineNum+1, "value", line)
				continue
			}
			list.ips[ip.String()] = true
		}
	}

	slog.Info("loaded IP list", "file", filePath, "ips", len(list.ips), "cidrs", len(list.networks))
	return list, nil
}

// Contains checks if an IP address is in the list
func (list *IPList) Contains(ipStr string) bool {
	if list == nil {
		return false
	}

	// Check individual IPs
	if list.ips[ipStr] {
		return true
	}

	// Check CIDR ranges
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false
	}

	for _, network := range list.networks {
		if network.Contains(ip) {
			return true
		}
	}

	return false
}

// CanAccept checks if a new connection from the given IP can be accepted
func (ct *ConnectionTracker) CanAccept(remoteAddr net.Addr) (bool, string) {
	ct.mu.Lock()
	defer ct.mu.Unlock()

	return ct.canAcceptLocked(remoteAddr)
}

// isAllowlistedLocked reports whether ip is on the allowlist. Caller must hold ct.mu.
func (ct *ConnectionTracker) isAllowlistedLocked(ip string) bool {
	return ct.allowlist != nil && ct.allowlist.Contains(ip)
}

// canAcceptLocked performs the accept check without acquiring the lock.
func (ct *ConnectionTracker) canAcceptLocked(remoteAddr net.Addr) (bool, string) {
	// Extract IP from address (strip port)
	ip := extractIP(remoteAddr)

	// Check allowlist first - if IP is on allowlist, skip all other checks
	if ct.isAllowlistedLocked(ip) {
		slog.Debug("IP on allowlist, bypassing checks", "ip", ip)
		return true, ""
	}

	// Check blocklist
	if ct.blocklist != nil && ct.blocklist.Contains(ip) {
		return false, "IP address is blocked"
	}

	// Check connection-rate temp-ban
	if ct.isConnTempBannedLocked(ip) {
		return false, "connection rate limit exceeded"
	}

	// Check max nodes limit
	if ct.maxNodes > 0 && ct.totalConnections >= ct.maxNodes {
		return false, "maximum nodes reached"
	}

	// Check per-IP limit
	if ct.maxConnectionsPerIP > 0 {
		if count, exists := ct.activeConnections[ip]; exists && count >= ct.maxConnectionsPerIP {
			return false, "maximum connections per IP reached"
		}
	}

	return true, ""
}

// TryAccept atomically checks limits and registers the connection.
// Returns (true, "") on success, (false, reason) on rejection.
func (ct *ConnectionTracker) TryAccept(remoteAddr net.Addr) (bool, string) {
	ct.mu.Lock()
	defer ct.mu.Unlock()

	ok, reason := ct.canAcceptLocked(remoteAddr)
	if !ok {
		return false, reason
	}

	ip := extractIP(remoteAddr)
	if !ct.isAllowlistedLocked(ip) && ct.recordConnAttemptLocked(ip) {
		return false, "connection rate limit exceeded"
	}
	ct.activeConnections[ip]++
	ct.totalConnections++

	slog.Info("connection added", "ip", ip, "ip_count", ct.activeConnections[ip], "total", ct.totalConnections, "max", ct.maxNodes)
	return true, ""
}

// AddConnection registers a new connection from the given IP
func (ct *ConnectionTracker) AddConnection(remoteAddr net.Addr) {
	ct.mu.Lock()
	defer ct.mu.Unlock()

	ip := extractIP(remoteAddr)
	ct.activeConnections[ip]++
	ct.totalConnections++

	slog.Info("connection added", "ip", ip, "ip_count", ct.activeConnections[ip], "total", ct.totalConnections, "max", ct.maxNodes)
}

// RemoveConnection unregisters a connection from the given IP
func (ct *ConnectionTracker) RemoveConnection(remoteAddr net.Addr) {
	ct.mu.Lock()
	defer ct.mu.Unlock()

	ip := extractIP(remoteAddr)
	if count, exists := ct.activeConnections[ip]; exists {
		if count <= 1 {
			delete(ct.activeConnections, ip)
		} else {
			ct.activeConnections[ip]--
		}
	}
	if ct.totalConnections > 0 {
		ct.totalConnections--
	}

	slog.Info("connection removed", "ip", ip, "ip_count", ct.activeConnections[ip], "total", ct.totalConnections, "max", ct.maxNodes)
}

// GetStats returns current connection statistics
func (ct *ConnectionTracker) GetStats() (totalConns, uniqueIPs int) {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	return ct.totalConnections, len(ct.activeConnections)
}

// SetConnRateLimit configures the connection-rate limiter. hits <= 0 disables it.
func (ct *ConnectionTracker) SetConnRateLimit(enabled bool, hits, windowSeconds, banMinutes int) {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	ct.connRateEnabled = enabled && hits > 0
	ct.connRateHits = hits
	ct.connRateWindow = time.Duration(windowSeconds) * time.Second
	ct.connRateBan = time.Duration(banMinutes) * time.Minute
}

// ApplyServerConfig pushes the connection-security settings from a reloaded
// config.json into the tracker. Called by the config watcher, so that editing
// these values takes effect without a restart.
func (ct *ConnectionTracker) ApplyServerConfig(cfg config.ServerConfig) {
	ct.SetLimits(cfg.MaxNodes, cfg.MaxConnectionsPerIP, cfg.MaxFailedLogins, cfg.LockoutMinutes)
	ct.SetConnRateLimit(
		cfg.EnableConnRateLimit,
		cfg.ConnRateLimitHits,
		cfg.ConnRateLimitWindowSeconds,
		cfg.ConnRateLimitBanMinutes,
	)
	ct.SetIPListPaths(cfg.IPBlocklistPath, cfg.IPAllowlistPath)
}

// SetLimits updates the node, per-IP, and failed-login limits.
//
// Lowering a limit below current usage never disconnects anyone: the new value
// applies to subsequent accept checks, so the board drains down to the new
// limit as callers log off rather than dropping live sessions.
func (ct *ConnectionTracker) SetLimits(maxNodes, maxConnectionsPerIP, maxFailedLogins, lockoutMinutes int) {
	ct.mu.Lock()
	defer ct.mu.Unlock()

	if maxNodes > 0 && ct.totalConnections > maxNodes {
		slog.Warn("max nodes lowered below the number of active connections; "+
			"no callers are disconnected, but new connections are refused until usage drops",
			"max_nodes", maxNodes, "active", ct.totalConnections)
	}

	ct.maxNodes = maxNodes
	ct.maxConnectionsPerIP = maxConnectionsPerIP
	ct.maxFailedLogins = maxFailedLogins
	ct.lockoutMinutes = lockoutMinutes
}

// SetIPListPaths points the tracker at (possibly different) blocklist and
// allowlist files. When either path changes the lists are re-read and the file
// watcher is restarted against the new files. A no-op when both are unchanged,
// so the watcher is not torn down on every config.json reload.
func (ct *ConnectionTracker) SetIPListPaths(blocklistPath, allowlistPath string) {
	ct.mu.Lock()
	unchanged := blocklistPath == ct.blocklistPath && allowlistPath == ct.allowlistPath
	if unchanged {
		ct.mu.Unlock()
		return
	}
	ct.blocklistPath = blocklistPath
	ct.allowlistPath = allowlistPath
	// Drop a list whose path was cleared; reloadIPLists only overwrites lists
	// that still have a path, so without this a removed file would keep
	// filtering from the copy loaded at startup.
	if blocklistPath == "" {
		ct.blocklist = nil
	}
	if allowlistPath == "" {
		ct.allowlist = nil
	}
	ct.mu.Unlock()

	slog.Info("IP filter paths changed, reloading",
		"blocklist", blocklistPath, "allowlist", allowlistPath)

	ct.reloadIPLists()

	// Re-point the watcher at the new files.
	ct.StopWatching()
	if err := ct.startWatching(); err != nil {
		slog.Error("failed to restart IP list file watcher", "error", err)
	}
}

// connRateSweepThreshold gates the opportunistic global prune in
// recordConnAttemptLocked: the sweep only runs once connAttempts grows past
// this size, keeping the common-case record path O(1) while still bounding
// unbounded growth from one-shot IPs.
const connRateSweepThreshold = 256

// isConnTempBannedLocked reports whether ip has an unexpired temp-ban, pruning
// it if expired. Caller must hold ct.mu.
func (ct *ConnectionTracker) isConnTempBannedLocked(ip string) bool {
	exp, ok := ct.connTempBans[ip]
	if !ok {
		return false
	}
	if time.Now().Before(exp) {
		return true
	}
	delete(ct.connTempBans, ip)
	return false
}

// recordConnAttemptLocked appends a timestamp for ip, prunes the window, and
// temp-bans ip if it exceeded the threshold. Returns true if it was just
// banned. Caller must hold ct.mu.
func (ct *ConnectionTracker) recordConnAttemptLocked(ip string) bool {
	if !ct.connRateEnabled {
		return false
	}
	now := time.Now()
	cutoff := now.Add(-ct.connRateWindow)
	times := ct.connAttempts[ip]
	kept := times[:0]
	for _, t := range times {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	kept = append(kept, now)
	ct.connAttempts[ip] = kept
	if len(ct.connAttempts) > connRateSweepThreshold {
		ct.pruneConnStateLocked()
	}
	if len(kept) >= ct.connRateHits {
		ct.connTempBans[ip] = now.Add(ct.connRateBan)
		delete(ct.connAttempts, ip)
		logging.Security("IP temp-banned for connection-rate abuse",
			"ip", ip, "hits", len(kept), "window_s", int(ct.connRateWindow.Seconds()),
			"ban_until", ct.connTempBans[ip].Format(time.RFC3339))
		return true
	}
	return false
}

// pruneConnStateLocked removes stale connAttempts and expired connTempBans
// entries. It is an opportunistic, bounded global sweep (no goroutine) run
// from recordConnAttemptLocked once the map grows large enough to be worth
// it. Caller must hold ct.mu.
func (ct *ConnectionTracker) pruneConnStateLocked() {
	now := time.Now()
	cutoff := now.Add(-ct.connRateWindow)
	for ip, times := range ct.connAttempts {
		if len(times) == 0 || times[len(times)-1].Before(cutoff) {
			delete(ct.connAttempts, ip)
		}
	}
	for ip, exp := range ct.connTempBans {
		if !now.Before(exp) {
			delete(ct.connTempBans, ip)
		}
	}
}

// extractIP extracts the IP address from a net.Addr, stripping the port
func extractIP(addr net.Addr) string {
	if tcpAddr, ok := addr.(*net.TCPAddr); ok {
		return tcpAddr.IP.String()
	}
	// Fallback: parse string representation
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return addr.String() // Return as-is if parsing fails
	}
	return host
}

// IsIPLockedOut checks if an IP address is currently locked out due to failed login attempts.
// Returns (isLocked, lockedUntil, remainingAttempts)
func (ct *ConnectionTracker) IsIPLockedOut(ip string) (bool, time.Time, int) {
	ct.mu.Lock()
	defer ct.mu.Unlock()

	tracker, exists := ct.failedLogins[ip]
	if !exists {
		return false, time.Time{}, ct.maxFailedLogins
	}

	// Check if lockout has expired
	if !tracker.LockedUntil.IsZero() && time.Now().Before(tracker.LockedUntil) {
		return true, tracker.LockedUntil, 0
	}

	// Lockout expired, clear it
	if !tracker.LockedUntil.IsZero() && time.Now().After(tracker.LockedUntil) {
		delete(ct.failedLogins, ip)
		return false, time.Time{}, ct.maxFailedLogins
	}

	remainingAttempts := ct.maxFailedLogins - tracker.Attempts
	if remainingAttempts < 0 {
		remainingAttempts = 0
	}
	return false, time.Time{}, remainingAttempts
}

// IsAllowlisted reports whether the IP is on the allowlist (and thus exempt
// from the challenge gate, matching how it bypasses the accept-time checks).
func (ct *ConnectionTracker) IsAllowlisted(ip string) bool {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	return ct.allowlist != nil && ct.allowlist.Contains(ip)
}

// IsBlocked reports whether ip is on the blocklist and not allowlisted — the
// same verdict the accept-time check gives, for listeners (the QWK API) that
// don't go through TryAccept.
func (ct *ConnectionTracker) IsBlocked(ip string) bool {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	if ct.isAllowlistedLocked(ip) {
		return false
	}
	return ct.blocklist != nil && ct.blocklist.Contains(ip)
}

// RecordFailedLoginAttempt records a failed login attempt from an IP address.
// Returns true if the IP was just locked out.
func (ct *ConnectionTracker) RecordFailedLoginAttempt(ip string) bool {
	ct.mu.Lock()
	defer ct.mu.Unlock()

	// Don't track if feature is disabled
	if ct.maxFailedLogins == 0 {
		return false
	}

	tracker, exists := ct.failedLogins[ip]
	if !exists {
		tracker = &IPLockoutTracker{}
		ct.failedLogins[ip] = tracker
	}

	tracker.Attempts++
	tracker.LastAttempt = time.Now()

	// Check if lockout threshold reached
	if tracker.Attempts >= ct.maxFailedLogins {
		tracker.LockedUntil = time.Now().Add(time.Duration(ct.lockoutMinutes) * time.Minute)
		logging.Security("IP locked out after failed login attempts",
			"ip", ip,
			"attempts", tracker.Attempts,
			"locked_until", tracker.LockedUntil.Format(time.RFC3339))
		// Persist to blocklist file outside the lock to avoid deadlock
		go func() {
			if err := ct.AppendToBlocklist(ip); err != nil {
				slog.Error("failed to persist blocked IP to blocklist", "ip", ip, "error", err)
			}
		}()
		return true
	}

	logging.Security("failed login attempt", "ip", ip, "attempts", tracker.Attempts, "max", ct.maxFailedLogins)
	return false
}

// AppendToBlocklist appends an IP to the blocklist file and updates the in-memory list immediately.
// If blocklistPath is not configured, this is a no-op.
func (ct *ConnectionTracker) AppendToBlocklist(ip string) error {
	// Snapshot the path under the lock: SetIPListPaths can change it on a
	// config reload, so it is no longer fixed after construction.
	ct.mu.Lock()
	blocklistPath := ct.blocklistPath
	ct.mu.Unlock()
	if blocklistPath == "" {
		return nil
	}

	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return fmt.Errorf("invalid IP address: %s", ip)
	}
	normalizedIP := parsedIP.String()

	// Check if already in blocklist
	ct.mu.Lock()
	alreadyBlocked := ct.blocklist != nil && ct.blocklist.Contains(normalizedIP)
	ct.mu.Unlock()

	if alreadyBlocked {
		return nil
	}

	// Append to file
	f, err := os.OpenFile(blocklistPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("failed to open blocklist file: %w", err)
	}
	timestamp := time.Now().Format("2006-01-02 15:04:05")
	line := fmt.Sprintf("%s # auto-blocked %s: too many failed logins\n", normalizedIP, timestamp)
	if _, err := f.WriteString(line); err != nil {
		_ = f.Close() // best-effort; the write error takes precedence
		return fmt.Errorf("failed to write to blocklist file: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("failed to close blocklist file: %w", err)
	}

	// Update in-memory list immediately — don't wait for fsnotify debounce
	ct.mu.Lock()
	if ct.blocklist == nil {
		ct.blocklist = &IPList{
			ips:      make(map[string]bool),
			networks: make([]*net.IPNet, 0),
		}
	}
	ct.blocklist.ips[normalizedIP] = true
	ct.mu.Unlock()

	logging.Security("IP permanently added to blocklist", "ip", normalizedIP, "file", blocklistPath)
	return nil
}

// AdmitLogin is the last step of a login from ip whose password checked out:
// it reports whether ip is free of a lockout and, if so, clears its failed
// attempts, in one step under the tracker's lock. Checking for a lockout and
// clearing separately would lose one that another login from ip started
// while this password was being checked (bcrypt takes a while): the clear
// would delete it and let this login in. Here that lockout stays and this
// login is refused.
func (ct *ConnectionTracker) AdmitLogin(ip string) bool {
	ct.mu.Lock()
	defer ct.mu.Unlock()

	tracker, exists := ct.failedLogins[ip]
	if !exists {
		return true
	}
	if !tracker.LockedUntil.IsZero() && time.Now().Before(tracker.LockedUntil) {
		return false
	}
	if tracker.Attempts > 0 {
		slog.Info("cleared failed login attempts", "ip", ip, "attempts", tracker.Attempts)
	}
	delete(ct.failedLogins, ip)
	return true
}

// LoginAttempt waits for ip's turn to check a password and returns done,
// which ends it. A login holds its turn from the lockout check to recording
// the outcome (RecordFailedLoginAttempt for a wrong password), so attempts
// from one IP, by SSH or at the LOGIN menu, are checked one at a time.
// Otherwise logins opened together would all pass the lockout check before
// any of their failures is recorded, and get more guesses than
// maxFailedLogins allows. Other addresses aren't held up.
func (ct *ConnectionTracker) LoginAttempt(ip string) (done func()) {
	return ct.loginLocks.lock(ip)
}

// ipLocks hands out one lock per IP address. A lock is created when first
// wanted and dropped when nobody holds or waits for it, so the map only
// holds addresses with a login in progress.
type ipLocks struct {
	mu    sync.Mutex
	locks map[string]*ipLock
}

type ipLock struct {
	mu   sync.Mutex
	refs int // holders and waiters
}

// lock takes ip's lock, waiting for it if needed, and returns its unlock.
func (l *ipLocks) lock(ip string) (unlock func()) {
	l.mu.Lock()
	if l.locks == nil {
		l.locks = make(map[string]*ipLock)
	}
	k := l.locks[ip]
	if k == nil {
		k = &ipLock{}
		l.locks[ip] = k
	}
	k.refs++
	l.mu.Unlock()

	k.mu.Lock()
	return func() {
		k.mu.Unlock()
		l.mu.Lock()
		k.refs--
		if k.refs == 0 {
			delete(l.locks, ip)
		}
		l.mu.Unlock()
	}
}

// reloadIPLists reloads the blocklist and allowlist from disk.
// Both lists are loaded outside the lock and swapped atomically under a single lock.
func (ct *ConnectionTracker) reloadIPLists() {
	slog.Info("reloading IP filter lists")

	// Snapshot the paths under the lock: SetIPListPaths can change them when
	// config.json is reloaded, so they are no longer fixed after construction.
	ct.mu.Lock()
	blocklistPath := ct.blocklistPath
	allowlistPath := ct.allowlistPath
	ct.mu.Unlock()

	// Load both lists outside the lock (I/O can be slow)
	var newBlocklist, newAllowlist *IPList

	if blocklistPath != "" {
		bl, err := LoadIPList(blocklistPath)
		if err != nil {
			slog.Error("failed to reload blocklist", "file", blocklistPath, "error", err)
		} else {
			newBlocklist = bl
		}
	}

	if allowlistPath != "" {
		al, err := LoadIPList(allowlistPath)
		if err != nil {
			slog.Error("failed to reload allowlist", "file", allowlistPath, "error", err)
		} else {
			newAllowlist = al
		}
	}

	// Swap both lists atomically under a single lock
	ct.mu.Lock()
	if blocklistPath != "" {
		ct.blocklist = newBlocklist
	}
	if allowlistPath != "" {
		ct.allowlist = newAllowlist
	}
	ct.mu.Unlock()

	slog.Info("IP filter lists reloaded")
}

// startWatching starts watching the IP list files for changes
func (ct *ConnectionTracker) startWatching() error {
	// Snapshot the paths under the lock: SetIPListPaths can change them on a
	// config reload, and this function runs both at construction and on such
	// a path change.
	ct.mu.Lock()
	blocklistPath := ct.blocklistPath
	allowlistPath := ct.allowlistPath
	ct.mu.Unlock()

	// Don't start watcher if no files to watch
	if blocklistPath == "" && allowlistPath == "" {
		slog.Debug("no IP list files to watch, file watching disabled")
		return nil
	}

	w, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("failed to create file watcher: %w", err)
	}

	done := make(chan bool)
	ct.mu.Lock()
	ct.watcher = w
	ct.watcherDone = done
	ct.mu.Unlock()

	// Add files to watch
	filesToWatch := []string{}
	if blocklistPath != "" {
		if _, err := os.Stat(blocklistPath); err == nil {
			filesToWatch = append(filesToWatch, blocklistPath)
		} else {
			slog.Warn("blocklist file does not exist, not watching", "file", blocklistPath)
		}
	}
	if allowlistPath != "" {
		if _, err := os.Stat(allowlistPath); err == nil {
			filesToWatch = append(filesToWatch, allowlistPath)
		} else {
			slog.Warn("allowlist file does not exist, not watching", "file", allowlistPath)
		}
	}

	for _, file := range filesToWatch {
		if err := w.Add(file); err != nil {
			slog.Error("failed to watch file", "file", file, "error", err)
		} else {
			slog.Info("watching file for changes", "file", file)
		}
	}

	// Start watching in a goroutine. The watcher and its stop channel are
	// passed in rather than read from ct: StopWatching clears both fields so
	// that it can be called more than once, and the loop must keep using the
	// instance it was started with.
	go ct.watchLoop(w, done)

	return nil
}

// watchLoop handles file system events
func (ct *ConnectionTracker) watchLoop(w *fsnotify.Watcher, done chan bool) {
	// Debounce timer to avoid reloading on rapid successive writes
	var debounceTimer *time.Timer
	debounceDuration := 500 * time.Millisecond

	for {
		select {
		case event, ok := <-w.Events:
			if !ok {
				return
			}

			// Only care about Write and Create events
			if event.Op&fsnotify.Write == fsnotify.Write || event.Op&fsnotify.Create == fsnotify.Create {
				slog.Debug("file change detected", "file", event.Name, "op", event.Op)

				// Reset debounce timer
				if debounceTimer != nil {
					debounceTimer.Stop()
				}
				debounceTimer = time.AfterFunc(debounceDuration, func() {
					ct.reloadIPLists()
				})
			}

		case err, ok := <-w.Errors:
			if !ok {
				return
			}
			slog.Error("file watcher error", "error", err)

		case <-done:
			slog.Info("stopping IP list file watcher")
			return
		}
	}
}

// StopWatching stops the file watcher. It is safe to call more than once, and
// safe to call when no watcher was ever started — SetIPListPaths restarts the
// watcher on a path change, so shutdown is no longer the only caller.
func (ct *ConnectionTracker) StopWatching() {
	ct.mu.Lock()
	w := ct.watcher
	done := ct.watcherDone
	ct.watcher = nil
	ct.watcherDone = nil
	ct.mu.Unlock()

	if done != nil {
		close(done)
	}
	if w != nil {
		_ = w.Close() // best-effort watcher shutdown
	}
}

// --- BBS sessionHandler (Original logic) ---
func sessionHandler(s ssh.Session) {
	nodeID := allocateNodeIDForSession(s)
	tap := snoop.NewTap()
	defer tap.Close()
	if ts, ok := s.(interface{ SetTap(*snoop.Tap) }); ok {
		ts.SetTap(tap)
	}
	remoteAddr := s.RemoteAddr().String()

	// Extract session ID if available (type-specific)
	sessionID := fmt.Sprintf("node-%d", nodeID)
	if ctx, ok := s.Context().(interface{ SessionID() string }); ok {
		sessionID = ctx.SessionID()
	}

	slog.Info("connection from", "node", nodeID, "addr", remoteAddr, "user", s.User(), "session", sessionID)
	slog.Debug("session environment", "node", nodeID, "env", s.Environ())
	slog.Debug("session command", "node", nodeID, "command", s.Command())

	// Capture start time and declare authenticatedUser *before* the defer
	capturedStartTime := time.Now()          // Capture start time close to session start
	var authenticatedUser *user.User = nil   // Declare here so the closure can capture it
	var bbsSession *session.BbsSession = nil // Declare here so the deferred disconnect can read Invisible flag
	logonAnnounced := false                  // A logoff is only announced after its logon

	// Defer removal from active sessions map and logging disconnection
	// The deferred function now uses a closure to access authenticatedUser
	defer func(startTime time.Time) {
		slog.Info("disconnected", "node", nodeID, "addr", remoteAddr, "user", s.User())
		activeSessionsMutex.Lock()
		delete(activeSessions, s) // Remove using session as key
		activeSessionsMutex.Unlock()
		menu.ClearSessionOutputMode(s)
		menu.ClearSessionIdleTimeout(s)
		if sessionRegistry != nil {
			sessionRegistry.Unregister(int(nodeID))
		}
		if adminServer != nil && authenticatedUser != nil {
			adminServer.ClearPage(int(nodeID), authenticatedUser.Handle, "logoff")
		}

		if logonAnnounced {
			menuExecutor.AnnounceLogoff(bbsSession, authenticatedUser)
		}
		// V3Net Central: the caller's session has ended. Only a session
		// whose logon completed is announced (the same test as the local
		// logoff toast), and only to a caller who shares logoffs; a board
		// losing its hub never announces any.
		if logonAnnounced && bbsSession != nil && authenticatedUser != nil {
			menuExecutor.SendCentralLogoffAlert(userMgr, bbsSession, authenticatedUser)
		}

		// --- Record Call History ---
		if authenticatedUser != nil {
			slog.Debug("adding call record", "node", nodeID, "user", authenticatedUser.Handle, "id", authenticatedUser.ID)

			// Mark user as offline
			userMgr.MarkUserOffline(authenticatedUser.ID)

			disconnectTime := time.Now()
			duration := disconnectTime.Sub(startTime) // Use the captured startTime
			callRec := user.CallRecord{
				UserID:         authenticatedUser.ID,
				Handle:         authenticatedUser.Handle,
				GroupLocation:  authenticatedUser.GroupLocation,
				NodeID:         int(nodeID),
				ConnectTime:    startTime,
				DisconnectTime: disconnectTime,
				Duration:       duration,
				UploadedMB:     0.0,
				DownloadedMB:   0.0,
				Actions:        "",
				BaudRate:       "38400",
			}
			if bbsSession != nil {
				bbsSession.Mutex.RLock()
				callRec.Invisible = bbsSession.Invisible
				bbsSession.Mutex.RUnlock()
			}
			userMgr.AddCallRecord(callRec)
		} else {
			slog.Debug("no authenticated user, skipping call record", "node", nodeID)
		}
		// The session is gone from the registry and its call recorded:
		// let V3Net Central republish who is online and the last callers.
		// Only callers who opted in are ever published.
		if v3netService != nil && authenticatedUser != nil {
			v3netService.NotifyCentralActivity()
		}
		// ------------------------
		_ = s.Close() // ensure the session is closed; best-effort
	}(capturedStartTime) // Pass only the startTime value

	// Create the session state object *early* - COMMENTED OUT (not used, type mismatch)
	// sessionState := &session.BbsSession{
	// 	// Conn:    s.Conn,     // Need the underlying gossh.Conn if possible, might need context
	// 	Channel:    nil,         // Channel might not be directly available here, depends on gliderlabs/ssh context
	// 	User:       nil,         // Set after authentication
	// 	ID:         int(nodeID), // Use correct field name 'ID'
	// 	StartTime:  time.Now(),  // Record session start time
	// 	Pty:        nil,         // Will be set if/when PTY is granted
	// 	AutoRunLog: make(types.AutoRunTracker),
	// }

	// --- PTY Request Handling ---
	ptyReq, winCh, isPty := s.Pty() // Get PTY info from SessionAdapter
	var termWidth, termHeight atomic.Int32
	termWidth.Store(80)  // Default terminal width
	termHeight.Store(25) // Default terminal height
	if isPty {
		slog.Info("PTY request accepted", "node", nodeID, "term", ptyReq.Term)
		if ptyReq.Window.Width > 0 {
			termWidth.Store(int32(ptyReq.Window.Width))
		}
		if ptyReq.Window.Height > 0 {
			termHeight.Store(int32(ptyReq.Window.Height))
		}
		slog.Info("terminal size from PTY", "node", nodeID, "width", termWidth.Load(), "height", termHeight.Load())
	} else {
		slog.Info("no PTY request", "node", nodeID)
	}

	// --- Determine Output Mode ---
	effectiveMode := ansi.OutputModeAuto // Start with Auto as the base
	switch outputModeFlag {              // Check the global flag first
	case "utf8":
		effectiveMode = ansi.OutputModeUTF8
		slog.Info("output mode forced to UTF-8 by flag", "node", nodeID)
	case "cp437":
		effectiveMode = ansi.OutputModeCP437
		slog.Info("output mode forced to CP437 by flag", "node", nodeID)
	case "auto":
		// Auto mode: Use PTY info if available
		if isPty {
			termType := strings.ToLower(ptyReq.Term)
			termCols := int(termWidth.Load())
			slog.Info("auto mode detecting output based on TERM", "node", nodeID, "term", termType, "cols", termCols)

			// Detect retro BBS terminal clients using terminal capabilities
			isRetroTerminal := false

			// NetRunner: reports "ansi-256color-rgb" directly, or "xterm" with >80 cols
			// (the xterm heuristic is an SSH-path fallback for older NetRunner builds
			// that self-identify as xterm; telnet clients now use TERM_TYPE negotiation
			// and will report their actual type, so this heuristic is SSH-specific)
			_, isTelnet := s.(*telnetserver.TelnetSessionAdapter)
			if termType == "ansi-256color-rgb" || (!isTelnet && termType == "xterm" && termCols > 80) {
				slog.Info("detected NetRunner", "node", nodeID, "term", termType, "cols", termCols)
				isRetroTerminal = true
			}

			// SyncTerm: Reports syncterm or sync
			if termType == "syncterm" || termType == "sync" {
				slog.Info("detected SyncTerm", "node", nodeID, "term", termType)
				isRetroTerminal = true
			}

			// Magiterm: Reports magiterm
			if termType == "magiterm" {
				slog.Info("detected Magiterm", "node", nodeID, "term", termType)
				isRetroTerminal = true
			}

			// Other known CP437 terminal types
			if termType == "ansi" || termType == "scoansi" || termType == "ansi-bbs" ||
				termType == "netrunner" || strings.HasPrefix(termType, "vt100") {
				slog.Info("detected CP437 terminal type", "node", nodeID, "term", termType)
				isRetroTerminal = true
			}

			if isRetroTerminal {
				slog.Info("auto mode selecting CP437 for retro BBS terminal", "node", nodeID)
				effectiveMode = ansi.OutputModeCP437
			} else {
				slog.Info("auto mode selecting UTF-8 for modern terminal", "node", nodeID, "term", termType)
				effectiveMode = ansi.OutputModeUTF8
			}

			// The terminal type is a guess at the encoding; ask the terminal.
			probed := menu.ProbeSessionEncoding(s, encodingProbeTimeout)
			if probed == ansi.OutputModeAuto {
				slog.Info("encoding probe got no answer, keeping terminal type guess", "node", nodeID)
			} else if probed != effectiveMode {
				slog.Info("encoding probe overrides terminal type guess", "node", nodeID, "term", termType, "utf8", probed == ansi.OutputModeUTF8)
			}
			effectiveMode = connectEncoding(effectiveMode, probed)
		} else {
			// No PTY, safer to default to UTF-8? Or CP437?
			// Let's default to UTF-8 for non-PTY as it's more common for raw streams.
			slog.Info("auto mode selecting UTF-8, no PTY requested", "node", nodeID)
			effectiveMode = ansi.OutputModeUTF8
		}
	}

	// Record the output mode for this session so extended (byte >= 128)
	// keystrokes are decoded the same way output is encoded: CP437 bytes
	// decode via a single-byte table, UTF-8 bytes accumulate across reads.
	// See menu.SetSessionOutputMode / readLineFromSessionIH. Re-applied below
	// if the post-auth encoding prompt or a saved user preference changes
	// effectiveMode.
	menu.SetSessionOutputMode(s, effectiveMode)

	// --- Create Terminal ---
	slog.Info("creating terminal for session", "node", nodeID)
	// Terminal output passes through compat, which applyPalette below
	// configures for the session's output mode (see terminalio.CompatWriter).
	compat := terminalio.NewCompatWriter(s)
	terminal := term.NewTerminal(compat, "")
	menu.SetSessionOutput(s, compat)
	defer menu.ClearSessionOutput(s) // Use session 's' as the R/W source for the terminal

	// Remember the client's real width for art wrapping. termWidth is later
	// replaced by the user's saved preference, which can be narrower than the
	// window; the physical width is only ever updated from the client.
	var physicalWidth atomic.Int32
	physicalWidth.Store(termWidth.Load())
	menu.RegisterTerminalPhysicalWidth(terminal, &physicalWidth)
	defer menu.ClearTerminalPhysicalWidth(terminal)

	// Load the VGA palette into UTF-8 terminals so art renders the way it
	// does on a retro terminal rather than in the caller's colour theme (see
	// ansi.SetVGAPalette). CP437 sessions are on retro terminals already.
	// applyPalette is re-run when the output mode changes after login, and
	// the terminal's own palette is restored on the way out.
	//
	// The palette makes colours exact, which exposes terminals that render
	// bold as a heavier font rather than the bright colour: BBS dark grey
	// (bold black) would come out black. compat's bold-as-bright translation
	// is switched with it so bold colours are sent as explicit bright codes.
	// Its ESC[s/ESC[u to DEC cursor save translation is independent of the
	// palette setting: UTF-8 sessions are modern terminals, many of which
	// ignore the ANSI.SYS forms art relies on.
	paletteSet := false
	applyPalette := func() {
		want := effectiveMode == ansi.OutputModeUTF8 && !menuExecutor.GetServerConfig().DisableVGAPalette
		switch {
		case want && !paletteSet:
			_, _ = terminal.Write([]byte(ansi.SetVGAPalette())) // best-effort display
		case !want && paletteSet:
			_, _ = terminal.Write([]byte(ansi.ResetPalette())) // best-effort display
		}
		paletteSet = want
		compat.SetBoldBright(want)
		compat.SetDECCursor(effectiveMode == ansi.OutputModeUTF8)
	}
	applyPalette()
	defer func() {
		if paletteSet {
			_, _ = terminal.Write([]byte("\x1b[0m" + ansi.ResetPalette())) // best-effort display
		}
	}()

	// Set initial terminal size from PTY request (term.NewTerminal defaults to 80 columns)
	if isPty {
		tw, th := int(termWidth.Load()), int(termHeight.Load())
		if tw > 0 && th > 0 {
			_ = terminal.SetSize(tw, th)
			slog.Info("set terminal size", "node", nodeID, "width", tw, "height", th)
		}
	}

	// --- Handle Window Size Changes ---
	// Forward resize events to both our atomic values and the term.Terminal.
	// Guard against nil winCh (ranging a nil channel blocks forever).
	// This loop owns the transport's one channel through a winch.Hub; the
	// editor, doors and transfers subscribe to the Hub for their own copies.
	if isPty && winCh != nil {
		hub, resizes := winch.Own(s, winCh)
		defer hub.Close()
		go func() {
			type transferChecker interface{ IsTransferActive() bool }
			var pendingResize atomic.Bool
			var pendingW, pendingH atomic.Int32
			// When a resize is suppressed during a transfer, spin up a
			// short-lived goroutine that polls for transfer completion and
			// replays the suppressed resize so the terminal doesn't stay at
			// the wrong dimensions for the rest of the session.
			var replayOnce sync.Once
			var replayDone atomic.Bool
			spawnReplayWaiter := func() {
				tc, ok := s.(transferChecker)
				if !ok {
					return
				}
				replayOnce.Do(func() {
					go func() {
						ticker := time.NewTicker(250 * time.Millisecond)
						defer ticker.Stop()
						for range ticker.C {
							if !tc.IsTransferActive() {
								if pendingResize.Load() {
									w := int(pendingW.Load())
									h := int(pendingH.Load())
									slog.Debug("replaying pending resize after transfer ended", "node", nodeID, "width", w, "height", h)
									_ = terminal.SetSize(w, h)
									pendingResize.Store(false)
								}
								replayDone.Store(true)
								return
							}
						}
					}()
				})
			}
			for win := range resizes {
				slog.Debug("window resize event", "node", nodeID, "width", win.Width, "height", win.Height)
				if win.Width > 0 {
					termWidth.Store(int32(win.Width))
					physicalWidth.Store(int32(win.Width))
				}
				if win.Height > 0 {
					termHeight.Store(int32(win.Height))
				}
				if win.Width > 0 && win.Height > 0 {
					// Skip terminal repaint during binary transfers — SetSize
					// writes ANSI sequences via session.Write() which does CRLF
					// conversion, corrupting the RawWrite binary data stream.
					if tc, ok := s.(transferChecker); ok && tc.IsTransferActive() {
						slog.Debug("suppressed terminal.SetSize during active transfer", "node", nodeID)
						pendingResize.Store(true)
						pendingW.Store(int32(win.Width))
						pendingH.Store(int32(win.Height))
						spawnReplayWaiter()
					} else {
						// Replay any suppressed resize now that the transfer is done.
						if pendingResize.Load() {
							w := int(pendingW.Load())
							h := int(pendingH.Load())
							slog.Debug("replaying pending resize after transfer ended", "node", nodeID, "width", w, "height", h)
							pendingResize.Store(false)
							_ = terminal.SetSize(w, h)
						}
						// Reset the one-shot replay waiter for the next transfer.
						if replayDone.Load() {
							replayOnce = sync.Once{}
							replayDone.Store(false)
						}
						_ = terminal.SetSize(win.Width, win.Height)
					}
				}
			}
			slog.Debug("window change channel closed", "node", nodeID)
		}()
	}

	// Attempt to set raw mode (might fail, proceed anyway)
	if isPty {
		// Original terminal state
		// Note: term.MakeRaw requires an Fd(). This might not work directly with
		// the ssh.Session object on all platforms, especially Windows without
		// a proper underlying file descriptor for the PTY.
		// originalState, err := term.MakeRaw(int(s.Pty().Fd)) // This line is problematic
		// if err == nil {
		// 	 defer term.Restore(int(s.Pty().Fd), originalState)
		// 	 slog.Info("raw mode enabled", "node", nodeID)
		// } else {
		// 	 slog.Info("failed to enable raw mode, proceeding without", "node", nodeID, "error", err)
		// 	 // Continue without raw mode? Some BBS functions might rely on it.
		// }
		slog.Debug("skipping raw mode", "node", nodeID, "reason", "known issue with gliderlabs/ssh")
	} else {
		slog.Debug("skipping raw mode, no PTY requested", "node", nodeID)
	}

	// Encoding and terminal size prompts moved to after authentication
	// so we can check user's saved preferences and offer to save new settings

	// --- Authentication and Main Loop ---
	slog.Info("starting BBS logic", "node", nodeID)
	sessionStartTime := time.Now()
	// The ACS session terms (NODE, WIDTH) read the call from here on,
	// before the first menu runs.
	menu.SetACSCall(s, int(nodeID), int(termWidth.Load()))

	bbsSession = &session.BbsSession{
		Tap:          tap,
		ChatCredit:   func() time.Duration { return menu.ChatCredit(s) },
		NodeID:       int(nodeID),
		StartTime:    sessionStartTime,
		LastActivity: sessionStartTime,
		CurrentMenu:  "LOGIN",
		RemoteAddr:   s.RemoteAddr(),
		// The channel lets the WFC console drop this caller (kick): closing
		// it makes the session's next read return EOF and unwind normally.
		Channel: s,
		// Live size for the WFC snoop header and teleconference.
		Size: liveTermSize(&physicalWidth, &termHeight),
	}
	sessionRegistry.Register(bbsSession)
	menuExecutor.AttachToasts(s, bbsSession)
	defer menu.DetachToasts(s)
	// Strings that run a script find the session from the terminal (#605).
	menu.RegisterStringHookSession(terminal, s, userMgr, bbsSession)
	defer menu.ClearStringHookSession(terminal)

	currentMenuName := "LOGIN"               // Start with LOGIN
	autoRunLog := make(types.AutoRunTracker) // Initialize tracker for this session

	// Check if user was pre-authenticated at the SSH layer (password verified).
	// The PasswordHandler in ssh_server.go stashes the authenticated user in the
	// context when the SSH username matches a known BBS handle and the password
	// is correct. Unknown usernames are accepted without verification so the BBS
	// login menu can handle them.
	//
	// Skipping the LOGIN prompt must not skip what it enforces, so the caller
	// goes through the same intro gate and logon-level check first. A caller
	// who fails either is disconnected rather than sent to the LOGIN prompt,
	// which would authenticate the account a second time.
	if authedUser, ok := s.Context().Value(sshAuthUserKey{}).(*user.User); ok && authedUser != nil {
		slog.Info("SSH pre-authenticated user detected", "node", nodeID, "user", authedUser.Handle)
		admitted, admitErr := menuExecutor.AdmitPreAuthenticatedUser(s, terminal, userMgr, authedUser, int(nodeID), effectiveMode, int(termWidth.Load()), int(termHeight.Load()))
		if admitErr != nil || !admitted {
			slog.Info("SSH pre-authenticated caller not admitted", "node", nodeID, "user", authedUser.Handle, "error", admitErr)
			return
		}
		authenticatedUser = authedUser
		bbsSession.Mutex.Lock()
		bbsSession.User = authenticatedUser
		bbsSession.Mutex.Unlock()

		// Mark user as online
		userMgr.MarkUserOnline(authenticatedUser.ID)

		currentMenuName = "MAIN"
	}

	// Pre-login matrix screen for unauthenticated users (telnet or SSH without account)
	if authenticatedUser == nil {
		gateCfg := menuExecutor.GetServerConfig()
		if gateCfg.EnableChallengeGate && !connectionTracker.IsAllowlisted(extractIP(s.RemoteAddr())) {
			passed, gateErr := menuExecutor.RunChallengeGate(s, terminal, int(nodeID), effectiveMode, int(termWidth.Load()), int(termHeight.Load()))
			if gateErr != nil {
				slog.Info("challenge gate ended session", "node", nodeID, "error", gateErr)
				return
			}
			if !passed {
				slog.Info("challenge gate not passed, disconnecting", "node", nodeID)
				return
			}
		}

		matrixAction, matrixUser, matrixErr := menuExecutor.RunMatrixScreen(s, terminal, userMgr, int(nodeID), effectiveMode, int(termWidth.Load()), int(termHeight.Load()))
		if matrixErr != nil {
			// A caller (usually a port scanner) hanging up on the matrix is
			// a disconnect, not a board error.
			if errors.Is(matrixErr, io.EOF) {
				slog.Info("caller disconnected at matrix screen", "node", nodeID)
				return
			}
			slog.Error("matrix screen error", "node", nodeID, "error", matrixErr)
			return
		}
		if matrixAction == "DISCONNECT" {
			slog.Info("user selected disconnect from matrix", "node", nodeID)
			return
		}
		// A completed signup hands back the account to continue as, so the
		// caller is not asked for credentials they set moments ago. The login
		// loop below is skipped, but everything after it — including the login
		// sequence — runs exactly as for any other caller.
		if matrixUser != nil {
			authenticatedUser = matrixUser
			bbsSession.Mutex.Lock()
			bbsSession.User = authenticatedUser
			bbsSession.Mutex.Unlock()
			userMgr.MarkUserOnline(authenticatedUser.ID)
			slog.Info("continuing as newly created user", "node", nodeID, "user", authenticatedUser.Handle)
		}
		// matrixAction == "LOGIN" — proceed to normal login loop
	}

	// Login Loop
	for authenticatedUser == nil {
		if currentMenuName == "" || currentMenuName == "LOGOFF" {
			slog.Info("login failed or aborted", "node", nodeID)
			msg := loadedStrings.ExecLoginCancelled
			if msg == "" {
				msg = "\r\n|01Login cancelled.|07\r\n"
			}
			_ = menuExecutor.WriteString(terminal, effectiveMode, msg)
			return
		}

		// Execute the current menu (e.g., LOGIN)
		// Run returns the next menu name, the authenticated user (if successful), or an error.
		// Pass nodeID directly as int, use sessionStartTime from context
		// Pass the session's autoRunLog
		// Pass "" for currentAreaName during login
		nextMenuName, authUser, execErr := menuExecutor.Run(s, terminal, userMgr, nil, currentMenuName, int(nodeID), sessionStartTime, autoRunLog, effectiveMode, "", int(termWidth.Load()), int(termHeight.Load()))
		if execErr != nil {
			// Log the error and decide how to proceed
			slog.Error("error executing menu", "node", nodeID, "menu", currentMenuName, "error", execErr)
			// Optionally display an error message to the user
			_, _ = fmt.Fprintf(terminal, "\r\nSystem error during menu execution: %v\r\n", execErr) // best-effort display
			// Maybe force logoff or retry?
			currentMenuName = "LOGOFF" // Force logoff on error for now
			continue
		}

		// Check if authentication was successful during this menu execution
		if authUser != nil {
			authenticatedUser = authUser
			bbsSession.Mutex.Lock()
			bbsSession.User = authenticatedUser
			bbsSession.Mutex.Unlock()
			slog.Info("user authenticated", "node", nodeID, "user", authenticatedUser.Handle)

			// Mark user as online
			userMgr.MarkUserOnline(authenticatedUser.ID)

			// Login successful! Break out of login loop.

			// --- START MOVED Login Event Recording --- Removed call to AddLoginEvent
			/* // Removed LoginEvent tracking
			event := user.LoginEvent{
				Handle:    authenticatedUser.Handle,
				Timestamp: time.Now(), // Record time NOW
			}
			userMgr.AddLoginEvent(event)
			*/
			// --- END MOVED Login Event Recording ---

			break // Force exit from the login loop
		} else {
			// Authentication did not occur, proceed to the next menu in the login sequence
			currentMenuName = nextMenuName
		}
	} // End Login Loop

	slog.Debug("login loop completed")

	// --- Post-Authentication Main Loop ---
	// Safety check still useful here in case break logic fails somehow
	if authenticatedUser == nil {
		slog.Error("reached post-auth loop with nil user", "node", nodeID)
		return
	}
	// The login screens ran under the pre-login idle timeout; from here on,
	// starting with the invisible-logon and terminal prompts below, the
	// caller's own applies (SysOps may be exempt), whichever way they got in.
	menuExecutor.ApplyUserIdleTimeout(s, authenticatedUser)
	// Their time limit runs from connect, so the login screens count too.
	menuExecutor.ApplyUserTimeLimit(s, authenticatedUser, sessionStartTime)
	// From here the caller's own theme, if they chose one in Konfig
	// (#1099); everything before login was the board's.
	sessExec := menuExecutor.ForUser(authenticatedUser)

	// Set default message area if not already set (handles both SSH pre-auth and normal login)
	defaultsChanged := false
	if authenticatedUser.CurrentMessageAreaID == 0 && messageMgr != nil {
		for _, area := range messageMgr.ListAreas() {
			if menu.CheckUserACS(area.ACSRead, authenticatedUser, s, sessionStartTime) {
				authenticatedUser.CurrentMessageAreaID = area.ID
				authenticatedUser.CurrentMessageAreaTag = area.Tag
				authenticatedUser.CurrentMsgConferenceID = area.ConferenceID
				if confMgr != nil {
					if conf, ok := confMgr.GetByID(area.ConferenceID); ok {
						authenticatedUser.CurrentMsgConferenceTag = conf.Tag
					}
				}
				defaultsChanged = true
				break
			}
		}
	}
	// Set default file area if not already set
	if authenticatedUser.CurrentFileAreaID == 0 && fileMgr != nil {
		for _, area := range fileMgr.ListAreas() {
			if menu.CheckUserACS(area.ACSList, authenticatedUser, s, sessionStartTime) {
				authenticatedUser.CurrentFileAreaID = area.ID
				authenticatedUser.CurrentFileAreaTag = area.Tag
				authenticatedUser.CurrentFileConferenceID = area.ConferenceID
				if confMgr != nil {
					if conf, ok := confMgr.GetByID(area.ConferenceID); ok {
						authenticatedUser.CurrentFileConferenceTag = conf.Tag
					}
				}
				defaultsChanged = true
				break
			}
		}
	}
	// Persist defaults only if we actually assigned new values
	if defaultsChanged {
		if saveErr := userMgr.UpdateUser(authenticatedUser); saveErr != nil {
			slog.Error("failed to save user default area selections", "node", nodeID, "error", saveErr)
		}
	}

	slog.Info("entering main loop", "node", nodeID, "user", authenticatedUser.Handle)

	// --- Invisible Login Prompt (users at or above invisibleLevel) ---
	cfg := menuExecutor.GetServerConfig()
	invLevel := cfg.InvisibleLevel
	if invLevel == 0 {
		invLevel = cfg.CoSysOpLevel // backward compat: missing config uses coSysOpLevel
	}
	if authenticatedUser.AccessLevel >= invLevel {
		_, _ = terminal.Write([]byte("\x1b[2J\x1b[H")) // best-effort display
		invisPrompt := loadedStrings.InvisibleLogonPrompt
		if invisPrompt == "" {
			invisPrompt = " |03Invisible Logon?|07"
		}
		invisChoice, invisErr := sessExec.PromptYesNoString(s, terminal,
			invisPrompt, effectiveMode, int(nodeID),
			int(termWidth.Load()), int(termHeight.Load()), false)
		if invisErr != nil {
			if errors.Is(invisErr, io.EOF) {
				slog.Info("user disconnected during invisible logon prompt", "node", nodeID)
				return
			}
			slog.Warn("error during invisible logon prompt", "node", nodeID, "error", invisErr)
		}
		// Prompt is "Add this login to Last Caller List?" — Yeah = add (visible), Nah = don't add (invisible).
		if !invisChoice {
			bbsSession.Mutex.Lock()
			bbsSession.Invisible = true
			bbsSession.Mutex.Unlock()
			slog.Info("user logged in as invisible", "node", nodeID, "user", authenticatedUser.Handle)
		}
	}

	// Determine effective terminal size based on user preferences and manual
	// adjustments. Screens are laid out for 80 columns, so a narrower terminal
	// still gets 80: comparing or saving its real width would only offer a
	// width the board does not lay out for.
	effectiveWidth := int(termWidth.Load())
	if w := user.ClampScreenWidth(effectiveWidth); w != effectiveWidth {
		effectiveWidth = w
		termWidth.Store(int32(w))
	}
	effectiveHeight := int(termHeight.Load())

	// Capture whether user needs first-time setup BEFORE auto-saving dimensions
	needsSetup := needsFirstLoginSetup(authenticatedUser)

	if authenticatedUser.ScreenWidth > 0 && authenticatedUser.ScreenHeight > 0 {
		detectedW := effectiveWidth
		detectedH := effectiveHeight

		if isPty && (detectedW != authenticatedUser.ScreenWidth || detectedH != authenticatedUser.ScreenHeight) {
			// Mismatch between detected and stored terminal size — prompt user
			slog.Info("terminal size mismatch",
				"node", nodeID,
				"detected_w", detectedW,
				"detected_h", detectedH,
				"stored_w", authenticatedUser.ScreenWidth,
				"stored_h", authenticatedUser.ScreenHeight)
			_, _ = terminal.Write([]byte("\r\n")) // best-effort display

			useNew, promptErr := sessExec.PromptYesNof(s, terminal,
				effectiveMode, int(nodeID), detectedW, detectedH, false,
				loadedStrings.TermSizeNewDetectedPrompt,
				detectedW, detectedH, authenticatedUser.ScreenWidth, authenticatedUser.ScreenHeight)
			if promptErr != nil {
				if errors.Is(promptErr, io.EOF) {
					slog.Info("user disconnected during terminal size prompt", "node", nodeID)
					return
				}
				slog.Warn("error during terminal size prompt", "node", nodeID, "error", promptErr)
			}

			if useNew {
				effectiveWidth = detectedW
				effectiveHeight = detectedH
				termWidth.Store(int32(detectedW))
				termHeight.Store(int32(detectedH))

				saveDefault, saveErr := sessExec.PromptYesNoString(s, terminal,
					loadedStrings.TermSizeUpdateDefaultsPrompt,
					effectiveMode, int(nodeID), detectedW, detectedH, true)
				if saveErr != nil && errors.Is(saveErr, io.EOF) {
					slog.Info("user disconnected during save-defaults prompt", "node", nodeID)
					return
				}
				if saveDefault {
					authenticatedUser.ScreenWidth = detectedW
					authenticatedUser.ScreenHeight = detectedH
					if err := userMgr.UpdateUser(authenticatedUser); err != nil {
						slog.Warn("failed to update terminal size", "node", nodeID, "error", err)
					} else {
						slog.Info("updated default terminal size", "node", nodeID, "width", detectedW, "height", detectedH)
					}
				}
			} else {
				// Keep saved preferences for this session
				effectiveWidth = authenticatedUser.ScreenWidth
				effectiveHeight = authenticatedUser.ScreenHeight
				termWidth.Store(int32(effectiveWidth))
				termHeight.Store(int32(effectiveHeight))
			}
		} else {
			// Sizes match (or no PTY) — use saved preferences
			slog.Info("using stored terminal size",
				"node", nodeID,
				"stored_w", authenticatedUser.ScreenWidth,
				"stored_h", authenticatedUser.ScreenHeight,
				"pty_w", detectedW,
				"pty_h", detectedH)
			effectiveWidth = authenticatedUser.ScreenWidth
			effectiveHeight = authenticatedUser.ScreenHeight
			termWidth.Store(int32(effectiveWidth))
			termHeight.Store(int32(effectiveHeight))
		}
	} else {
		// No saved preferences and no manual adjustment - use PTY detected and save for next time
		slog.Info("no stored terminal size, using PTY detected", "node", nodeID, "width", effectiveWidth, "height", effectiveHeight)
		authenticatedUser.ScreenWidth = effectiveWidth
		authenticatedUser.ScreenHeight = effectiveHeight
		if err := userMgr.UpdateUser(authenticatedUser); err != nil {
			slog.Warn("failed to save terminal size", "node", nodeID, "error", err)
		}
	}

	_ = terminal.SetSize(effectiveWidth, effectiveHeight)
	slog.Info("effective terminal size", "node", nodeID, "user", authenticatedUser.Handle, "width", effectiveWidth, "height", effectiveHeight)
	menu.SetACSCall(s, int(nodeID), effectiveWidth)

	// --- Post-Auth Terminal Setup Prompts ---
	// If the user has no saved screen size, prompt for the terminal height.
	// needsSetup was captured above BEFORE auto-saving PTY dimensions, so it reflects the original state

	if needsSetup && isPty && outputModeFlag == "auto" {
		setupChanged := false

		// Terminal Height Adjustment Prompt
		detectedHeight := int(termHeight.Load())
		if detectedHeight > 25 && (authenticatedUser.ScreenWidth == 0 || authenticatedUser.ScreenHeight == 0) {
			_, _ = terminal.Write([]byte("\r\n"))                                                                                                     // best-effort display
			_, _ = terminal.Write([]byte("Your terminal reports \x1b[1m" + fmt.Sprintf("%d", detectedHeight) + " rows\x1b[0m.\r\n"))                  // best-effort display
			_, _ = terminal.Write([]byte("If you have a status bar enabled (NetRunner, SyncTerm, etc.),\r\n"))                                        // best-effort display
			_, _ = terminal.Write([]byte("some rows may not be available for display.\r\n"))                                                          // best-effort display
			_, _ = terminal.Write([]byte("\r\n"))                                                                                                     // best-effort display
			_, _ = terminal.Write([]byte("How many rows are available for BBS display? [\x1b[1m" + fmt.Sprintf("%d", detectedHeight) + "\x1b[0m]: ")) // best-effort display

			heightChoice, heightErr := terminal.ReadLine()
			if heightErr != nil {
				if errors.Is(heightErr, io.EOF) {
					slog.Info("user disconnected during height adjustment prompt", "node", nodeID)
					return
				}
				slog.Warn("error during height adjustment prompt", "node", nodeID, "error", heightErr)
			} else {
				heightChoice = strings.TrimSpace(heightChoice)
				if heightChoice != "" {
					if adjustedHeight, parseErr := strconv.Atoi(heightChoice); parseErr == nil && adjustedHeight >= 20 && adjustedHeight <= detectedHeight {
						slog.Info("user adjusted terminal height", "node", nodeID, "from", detectedHeight, "to", adjustedHeight)
						effectiveHeight = adjustedHeight
						termHeight.Store(int32(adjustedHeight))
						authenticatedUser.ScreenHeight = adjustedHeight
						setupChanged = true
						_ = terminal.SetSize(int(termWidth.Load()), adjustedHeight)
						_, _ = terminal.Write([]byte("\r\n\x1b[1;32m[OK]\x1b[0m Display height set to " + fmt.Sprintf("%d", adjustedHeight) + " rows.\r\n")) // best-effort display
					}
				}
			}
		}

		// Ask to save as default if anything changed
		if setupChanged {
			_, _ = terminal.Write([]byte("\r\n"))                                                                     // best-effort display
			_, _ = terminal.Write([]byte("Save these settings as your default preference? \x1b[1;33m[Y/n]\x1b[0m: ")) // best-effort display
			saveChoice, saveErr := terminal.ReadLine()
			if saveErr == nil {
				saveChoice = strings.TrimSpace(strings.ToUpper(saveChoice))
				if saveChoice == "" || saveChoice == "Y" || saveChoice == "YES" {
					if err := userMgr.UpdateUser(authenticatedUser); err != nil {
						slog.Warn("failed to save user preferences", "node", nodeID, "error", err)
						_, _ = terminal.Write([]byte("\r\n\x1b[1;33m[WARN]\x1b[0m Failed to save preferences.\r\n")) // best-effort display
					} else {
						slog.Info("saved user preferences",
							"node", nodeID,
							"encoding", authenticatedUser.PreferredEncoding,
							"width", authenticatedUser.ScreenWidth,
							"height", authenticatedUser.ScreenHeight)
						_, _ = terminal.Write([]byte("\r\n\x1b[1;32m[SAVED]\x1b[0m Your preferences have been saved.\r\n")) // best-effort display
					}
				} else {
					slog.Info("user declined to save preferences", "node", nodeID)
					_, _ = terminal.Write([]byte("\r\n\x1b[1;36m[INFO]\x1b[0m Settings will be used for this session only.\r\n")) // best-effort display
				}
			}
			_, _ = terminal.Write([]byte("\r\n")) // best-effort display
		}
	}

	// An unset encoding (Auto) keeps what was detected at connect.
	if authenticatedUser.PreferredEncoding != "" {
		effectiveMode = loginEncoding(effectiveMode, authenticatedUser.PreferredEncoding)
		slog.Info("using saved encoding preference", "node", nodeID, "encoding", authenticatedUser.PreferredEncoding)
	}

	// effectiveMode may have just changed (a saved user preference) — re-record
	// it so post-auth input decodes extended characters with the mode actually
	// in effect for the rest of the session.
	menu.SetSessionOutputMode(s, effectiveMode)
	applyPalette()

	// Run the configurable login sequence (login.json) directly after authentication.
	// This replaces the old FASTLOGN menu routing — FASTLOGIN is now an optional login.json item.
	loginNextMenu, loginErr := sessExec.RunLoginSequence(s, terminal, userMgr, authenticatedUser, int(nodeID), sessionStartTime, effectiveMode, int(termWidth.Load()), int(termHeight.Load()))
	if loginErr != nil {
		if errors.Is(loginErr, io.EOF) {
			slog.Info("user disconnected during login sequence", "node", nodeID)
			return
		}
		slog.Error("login sequence error", "node", nodeID, "error", loginErr)
		if loginNextMenu == "" {
			currentMenuName = "LOGOFF"
		} else {
			currentMenuName = loginNextMenu
		}
	} else {
		currentMenuName = loginNextMenu
	}

	// Queued toasts wait for the end of the login sequence, so none lands on
	// login art. It is not a login.json step, so no install can miss it.
	if currentMenuName != "LOGOFF" {
		sessExec.DeliverLoginToasts(s, terminal, authenticatedUser, int(nodeID), effectiveMode, int(termWidth.Load()), int(termHeight.Load()))
	}
	bbsSession.SetToastsReady(true)
	if currentMenuName != "LOGOFF" {
		menuExecutor.AnnounceLogon(bbsSession, authenticatedUser)
		logonAnnounced = true
	}

	// V3Net Central: a caller who opted in to network Who's Online shows
	// there from now. No handle is sent for anyone else; the old
	// unconditional logon/logoff notice is no longer sent at all. The
	// session is only eligible from here, once the caller has chosen
	// whether this login is visible.
	bbsSession.SetCentralReady(true)
	if v3netService != nil && authenticatedUser != nil {
		v3netService.NotifyCentralActivity()
		// Activity alerts: other boards hear of the logon only from a
		// caller who shares logons, never of an invisible one, and not
		// when the login sequence ended the call.
		if logonAnnounced {
			menuExecutor.SendCentralLogonAlert(userMgr, bbsSession, authenticatedUser)
		}
	}

	for {
		if currentMenuName == "" || currentMenuName == "LOGOFF" {
			slog.Info("user selected logoff", "node", nodeID, "user", authenticatedUser.Handle)
			_, _ = fmt.Fprintln(terminal, "\r\nLogging off...") // best-effort display
			// Add any cleanup tasks before closing the session
			break // Exit the loop
		}

		// *** ADD LOGGING HERE ***
		slog.Debug("entering main loop iteration", "node", nodeID, "menu", currentMenuName, "output_mode", effectiveMode)

		// Update session state for who's online tracking
		bbsSession.Mutex.Lock()
		bbsSession.CurrentMenu = currentMenuName
		bbsSession.LastActivity = time.Now()
		bbsSession.Mutex.Unlock()

		// Execute the current menu (e.g., MAIN, READ_MSG, etc.)
		// Pass nodeID directly as int, use sessionStartTime from context
		// Pass the session's autoRunLog
		// Pass "" for currentAreaName for now (TODO: Pass actual session area name)
		// A theme the caller chose in Konfig applies from the next screen,
		// as does the sysop turning the choice off. Run has returned to
		// show this menu again on the right executor. The record is read
		// afresh, as Run reads it, for a choice saved since.
		if fresh, ok := userMgr.RefreshSessionUser(authenticatedUser); ok {
			if next, menuName, switched := sessExec.SwitchTheme(fresh, currentMenuName); switched {
				slog.Info("caller's theme changed", "node", nodeID, "user", fresh.Handle, "theme", next.Menus().Base)
				sessExec, currentMenuName = next, menuName
			}
		}

		nextMenuName, runUser, execErr := sessExec.Run(s, terminal, userMgr, authenticatedUser, currentMenuName, int(nodeID), sessionStartTime, autoRunLog, effectiveMode, "", int(termWidth.Load()), int(termHeight.Load()))
		// The session's record as Run left it: areas chosen, scan pointers
		// and the rest. Run returns mid-call for a theme switch, and the
		// next Run must carry on from it, not from the copy taken at login.
		// nil is a deleted account, which Run sends to LOGOFF.
		if runUser != nil {
			authenticatedUser = runUser
		}
		if execErr != nil {
			slog.Error("error executing menu", "node", nodeID, "menu", currentMenuName, "error", execErr)
			_, _ = fmt.Fprintf(terminal, "\r\nSystem error during menu execution: %v\r\n", execErr) // best-effort display
			// Logoff on error?
			currentMenuName = "LOGOFF"
			continue
		}

		// Move to the next menu determined by the user's action in the previous menu
		currentMenuName = nextMenuName
	}

	slog.Info("session handler finished", "node", nodeID, "user", authenticatedUser.Handle)
}

// telnetSessionHandler adapts telnet sessions to the existing BBS session handler
func telnetSessionHandler(adapter *telnetserver.TelnetSessionAdapter) {
	// Atomically check limits and register connection
	canAccept, reason := connectionTracker.TryAccept(adapter.RemoteAddr())
	if !canAccept {
		slog.Info("rejecting telnet connection", "addr", adapter.RemoteAddr(), "reason", reason)
		_, _ = fmt.Fprintf(adapter, "\r\nConnection rejected: %s\r\n", reason) // best-effort display
		_, _ = fmt.Fprintf(adapter, "Please try again later.\r\n")             // best-effort display
		time.Sleep(2 * time.Second)                                            // Brief delay before closing
		return
	}

	// Connection is registered; ensure it's removed when done
	defer connectionTracker.RemoveConnection(adapter.RemoteAddr())

	sessionHandler(adapter)
}

// --- Test Functions REMOVED ---

// --- Main Function --- //
func main() {
	// Define and parse the --colortest flag REMOVED
	// flag.BoolVar(&colorTestMode, "colortest", false, "Run ANSI color test mode instead of BBS")
	// Define output mode flag
	doctorMode := false
	doctorJSON := false
	doctorFix := false
	doctorDryRun := false
	if len(os.Args) > 1 && os.Args[1] == "doctor" {
		// Accept both `vision3 doctor --json` and the flag form below.
		os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
		doctorMode = true
	}
	flag.StringVar(&outputModeFlag, "output-mode", "auto", "Terminal output mode: auto (default), utf8, cp437")
	flag.BoolVar(&doctorMode, "doctor", doctorMode, "Check the current board configuration and exit")
	flag.BoolVar(&doctorJSON, "json", false, "Write doctor output as JSON")
	flag.BoolVar(&doctorFix, "fix", false, "Apply safe doctor repairs (requires --doctor)")
	flag.BoolVar(&doctorDryRun, "dry-run", false, "Preview safe doctor repairs without applying them (requires --fix)")
	var convertChatNfo string
	flag.StringVar(&convertChatNfo, "convert-chatnfo", "", "Convert a Vision/2 CHATNFO.n chat layout to chat screen JSON on stdout and exit")
	flag.Parse()
	if convertChatNfo != "" {
		os.Exit(runConvertChatNfo(convertChatNfo, os.Stdout, os.Stderr))
	}
	if (doctorFix || doctorDryRun) && !doctorMode {
		fmt.Fprintln(os.Stderr, "vision3: --fix and --dry-run require --doctor")
		os.Exit(2)
	}
	if doctorDryRun && !doctorFix {
		fmt.Fprintln(os.Stderr, "vision3: --dry-run requires --fix")
		os.Exit(2)
	}
	if doctorMode {
		basePath, err := os.Getwd()
		if err != nil {
			fmt.Fprintf(os.Stderr, "vision3 doctor: cannot determine board directory: %v\n", err)
			os.Exit(2)
		}
		os.Exit(runDoctor(basePath, doctorJSON, doctorFix, doctorDryRun, os.Stdout, os.Stderr))
	}

	// Validate output mode flag
	outputModeFlag = strings.ToLower(outputModeFlag)
	if outputModeFlag != "auto" && outputModeFlag != "utf8" && outputModeFlag != "cp437" {
		logging.Fatal("invalid --output-mode value", "value", outputModeFlag, "valid", "auto, utf8, cp437")
	}
	slog.Info("output mode set", "mode", outputModeFlag)

	// --- Run Normal BBS Server --- //
	var err error
	fmt.Println("Starting ViSiON/3 BBS...") // Changed startup message

	// Determine base paths
	basePath, err := os.Getwd() // Or use a more robust method if needed
	if err != nil {
		logging.Fatal("failed to get working directory", "error", err)
	}
	rootConfigPath := filepath.Join(basePath, "configs")
	rootAssetsPath := filepath.Join(basePath, "assets") // Keep this path definition for now
	dataPath := filepath.Join(basePath, "data")         // For user data, logs, etc.
	userDataPath := filepath.Join(dataPath, "users")

	// Pre-flight: ensure setup has been run and all required files/dirs exist
	if !runPreflight(basePath) {
		os.Exit(1)
	}

	// Load server configuration (needed before logging init, which reads the
	// shared logging settings from it).
	serverConfig, err := config.LoadServerConfig(rootConfigPath)
	if err != nil {
		logging.Fatal("failed to load server configuration", "error", err)
	}

	// Initialize logging: a configurable rolling file plus console echo. This
	// also bridges stdlib log.Printf to the same destinations until Phase B
	// migrates those call sites to slog.
	_, closeLog, err := logging.Init(serverConfig.Logging, "vision3.log", true)
	if err != nil {
		logging.Fatal("failed to initialize logging", "error", err)
	}
	defer func() { _ = closeLog() }() // best-effort log flush at exit
	slog.Info("starting ViSiON/3 BBS server")

	// The theme (config.json theme.name) is chosen once, here. A selection
	// that can't be used stops the server: running another theme's menus
	// and art in its place would hide the mistake.
	menuSetPath, err := menuset.CheckTheme(basePath, serverConfig.ThemeName())
	if err != nil {
		logging.Fatal("cannot use the theme selected in config.json (theme.name); fix it, or remove it to run the default theme",
			"error", err, "default", menuset.DefaultTheme)
	}
	menuset.SetRunning(menuSetPath)
	slog.Info("theme selected", "name", serverConfig.ThemeName(), "path", menuSetPath)

	// Initialize connection tracker with configured limits and IP filter file paths
	// This will load the initial lists and start watching for file changes
	connectionTracker = NewConnectionTracker(
		serverConfig.MaxNodes,
		serverConfig.MaxConnectionsPerIP,
		serverConfig.MaxFailedLogins,
		serverConfig.LockoutMinutes,
		serverConfig.IPBlocklistPath,
		serverConfig.IPAllowlistPath,
	)
	connectionTracker.SetConnRateLimit(
		serverConfig.EnableConnRateLimit,
		serverConfig.ConnRateLimitHits,
		serverConfig.ConnRateLimitWindowSeconds,
		serverConfig.ConnRateLimitBanMinutes,
	)
	defer connectionTracker.StopWatching() // Ensure file watcher is stopped on shutdown

	slog.Info("connection security configured",
		"max_nodes", serverConfig.MaxNodes,
		"max_connections_per_ip", serverConfig.MaxConnectionsPerIP,
		"max_failed_logins", serverConfig.MaxFailedLogins,
		"lockout_min", serverConfig.LockoutMinutes)

	// Log IP filter status
	if serverConfig.IPBlocklistPath != "" {
		slog.Info("IP blocklist enabled", "file", serverConfig.IPBlocklistPath)
	}
	if serverConfig.IPAllowlistPath != "" {
		slog.Info("IP allowlist enabled", "file", serverConfig.IPAllowlistPath)
	}

	// Load global strings configuration from the new location
	loadedStrings, err = config.LoadStrings(rootConfigPath)
	if err != nil {
		logging.Fatal("failed to load strings configuration", "error", err)
	}

	logMenuOverlay(menuSetPath)

	// Load theme configuration from the menu set path
	loadedTheme, err = config.LoadThemeConfig(menuSetPath)
	if err != nil {
		slog.Warn("proceeding with default theme", "file", filepath.Join(menuSetPath, "theme.json"), "error", err)
	}

	// Load door configurations from the new location
	loadedDoors, err := config.LoadDoors(filepath.Join(rootConfigPath, "doors.json")) // Expects full path
	if err != nil {
		logging.Fatal("failed to load door configuration", "error", err)
	}

	// Admin roles (#610): who holds which admin permission below sysop level.
	loadRoles(rootConfigPath)

	// Networks sharing one BSO outbound are split at load. Write the split to
	// ftn.json, and repoint binkd.conf's domain lines, so it holds from now
	// on rather than being worked out again at every start.
	if moved, err := config.SaveOutboundSplit(rootConfigPath); err != nil {
		slog.Error("could not save the per-network binkd outbounds to ftn.json", "error", err)
	} else if len(moved) > 0 {
		for _, a := range moved {
			slog.Warn("gave an FTN network its own binkd outbound and saved it to ftn.json",
				"network", a.Network, "outbound", a.Path, "shared_outbound", a.SharedPath, "kept_by", a.KeptBy)
		}
		if saved, err := config.LoadFTNConfig(rootConfigPath); err == nil {
			confPath := filepath.Join(basePath, "data", "ftn", "binkd.conf")
			if err := ftn.SyncBinkdSettings(confPath, 0, 0, ftn.BinkdOutboundFor(basePath, saved)); err != nil {
				slog.Error("could not repoint binkd.conf domains at the new outbounds", "path", confPath, "error", err)
			}
		}
		slog.Warn("if you run binkd outside the BBS with its own config, point each moved network's domain line at its new outbound and restart binkd")
	}

	// Load FTN configuration early so message manager can use per-network origins.
	ftnConfig, ftnErr := config.LoadFTNConfig(rootConfigPath)
	if ftnErr != nil {
		slog.Error("failed to load FTN config, echomail disabled", "error", ftnErr)
	}
	networkOrigins := ftnConfig.NetworkOrigins()

	// Oneliners are loaded by the runnable; start with an empty list here.
	oneliners := []string{}

	// Initialize UserManager (using dataPath)
	userMgr, err = user.NewUserManager(userDataPath) // Pass the directory for users.json
	if err != nil {
		logging.Fatal("failed to initialize user manager", "error", err)
	}
	// Set the new user level from config
	userMgr.SetNewUserLevel(serverConfig.NewUserLevel)
	// LoadServerConfig has already resolved the NUV conflict if both were set.
	userMgr.SetAutoValidateNewUsers(serverConfig.AutoValidateNewUsers)

	// Initialize MessageManager (areas config from configs/, message data from data/)
	messageMgr, err = message.NewMessageManager(dataPath, rootConfigPath, serverConfig.BoardName, networkOrigins)
	if err != nil {
		logging.Fatal("failed to initialize message manager", "error", err)
	}
	// Posts in QWK network areas get a Message-ID keyed on the system's QWK
	// ID, so replies from the hub can thread back to them.
	messageMgr.SetQWKID(menu.ResolveQWKID(serverConfig))
	if ftnErr == nil {
		tosser.WarnOrphanFTNAreas(ftnConfig, messageMgr.ListAreas())
	}
	defer func() {
		if cerr := messageMgr.Close(); cerr != nil {
			slog.Error("closing JAM message bases on shutdown", "error", cerr)
		}
	}()

	// Initialize FileManager (using dataPath)
	fileMgr, err = file.NewFileManager(dataPath, rootConfigPath)
	if err != nil {
		logging.Fatal("failed to initialize file manager", "error", err)
	}

	// Sponsors and uploads are owned by account ID; bind any still named
	// only by handle (#1020).
	_ = bindSponsors(userMgr, messageMgr) // logged; unbound areas have no sponsor
	_ = bindUploaders(userMgr, fileMgr)   // logged; unbound uploads are nobody's until a later run

	// Initialize ConferenceManager (non-fatal if conferences.json is missing)
	confMgr, err = conference.NewConferenceManager(rootConfigPath)
	if err != nil {
		slog.Warn("failed to initialize conference manager, conferences disabled", "error", err)
		confMgr = nil
	}

	// Load login sequence configuration
	loginSequence, err := config.LoadLoginSequence(rootConfigPath)
	if err != nil {
		logging.Fatal("failed to load login sequence configuration", "error", err)
	}
	menu.WarnIfNewsUnwired(dataPath, loginSequence)

	// Initialize session registry for who's online tracking
	sessionRegistry = session.NewSessionRegistry()

	// Load transfer protocol configuration
	var loadedProtocols []transfer.ProtocolConfig
	protocolsPath := filepath.Join(rootConfigPath, "protocols.json")
	if protocols, err := transfer.LoadProtocols(protocolsPath); err != nil {
		slog.Warn("failed to load protocols, file transfers unavailable", "error", err)
	} else {
		loadedProtocols = protocols
		slog.Info("loaded transfer protocols", "count", len(loadedProtocols), "file", protocolsPath)
	}

	// Initialize MenuExecutor with new paths, loaded theme, server config, message manager, and connection tracker
	serverConfig.DataDir = dataPath
	menuExecutor = menu.NewExecutor(menuSetPath, rootConfigPath, rootAssetsPath, oneliners, loadedDoors, loadedStrings, loadedTheme, serverConfig, messageMgr, fileMgr, confMgr, connectionTracker, loginSequence, sessionRegistry, loadedProtocols)
	// Compiled by v3mail toss as each network's nodelist arrives; reloaded
	// as the files change.
	menuExecutor.Nodelists = ftn.NewNodelistIndex(ftn.NodelistDir(dataPath))

	// Initialize configuration file watcher for hot reload
	var serverConfigMu sync.RWMutex
	configWatcher, err := NewConfigWatcher(rootConfigPath, menuSetPath, menuExecutor, userMgr, &serverConfig, &serverConfigMu, connectionTracker)
	if err != nil {
		slog.Warn("failed to start config file watcher, hot reload disabled", "error", err)
	} else {
		defer configWatcher.Stop()
		slog.Info("configuration hot reload enabled")
	}

	// Initialize and start the WFC admin server. Created after the menu
	// executor and config watcher so its getters bind to objects that
	// already exist — the closures are live so config hot-reloads take
	// effect immediately, and the pending-reload queue reaches the console.
	adminMinLevel = func() int { return menuExecutor.GetServerConfig().CoSysOpLevel }
	wfcEnabled = func() bool { return menuExecutor.GetServerConfig().WFCEnabled }
	// The event scheduler is created further down; the console reads it
	// through this pointer so the getter is safe before it exists and is
	// not a data race with the admin server's tick goroutine.
	var schedulerRef atomic.Pointer[scheduler.Scheduler]
	adminServer = admin.NewServer(admin.ServerConfig{
		Reg:        sessionRegistry,
		SystemName: serverConfig.BoardName,
		StartedAt:  time.Now(),
		Refresh:    time.Second,
		MaxEvents:  200,
		// Counters that scan state are cached so the once-a-second tick
		// does not turn into a once-a-second message-base scan.
		CallsToday: admin.CachedInt(5*time.Second, func() int {
			return countCallsToday(userMgr.GetLastCallers(), sessionRegistry.ListActive(), time.Now())
		}),
		TotalUsers: admin.CachedInt(15*time.Second, func() int {
			return countTotalUsers(userMgr.GetAllUsers())
		}),
		NewUsers: admin.CachedInt(15*time.Second, func() int {
			return countNewUsers(userMgr.GetAllUsers())
		}),
		MailWaiting: admin.CachedInt(30*time.Second, func() int {
			return countSysopMailWaiting(messageMgr, userMgr)
		}),
		MaxNodes: func() int { return menuExecutor.GetServerConfig().MaxNodes },
		PendingReloads: func() []string {
			if configWatcher == nil {
				return nil
			}
			return configWatcher.PendingReloads()
		},
		ScheduledEvents: func() []admin.ScheduledEvent {
			return schedulerEvents(schedulerRef.Load(), time.Now())
		},
		Kick: func(nodeID int, connectedAt time.Time) error {
			return kickNode(sessionRegistry, nodeID, connectedAt)
		},
		TimeLimit:  menuExecutor.TimeLimit,
		ChatCredit: chatCreditHook(sessionRegistry),
		TypeIn:     typeInHook(sessionRegistry),
		Chat:       chatHook(sessionRegistry),
		ChatScreen: chatScreenHook(sessionRegistry),
		Snoop:      snoopTarget(sessionRegistry, boardChatScreens),
	})
	menuExecutor.Pager = adminServer
	go adminServer.Run(context.Background())

	if ftnErr == nil && len(ftnConfig.Networks) > 0 && !ftnConfig.Binkd.Enabled {
		slog.Info("internal FTN tosser disabled, use v3mail for toss/scan or enable the binkd mailer")
	}

	// Load event scheduler configuration
	eventsConfig, eventsErr := config.LoadEventsConfig(rootConfigPath)
	if eventsErr != nil {
		slog.Warn("failed to load events config, scheduler not started", "error", eventsErr)
	} else {
		warnUnenforcedPurgeLimits(eventsConfig, messageMgr.ListAreas())
	}

	// The scheduler always runs; individual events are enabled/disabled per
	// entry. The legacy global "enabled" flag is ignored (it silently kept
	// TUI-enabled events from ever firing).
	var eventScheduler *scheduler.Scheduler
	var schedulerCtx context.Context
	var schedulerCancel context.CancelFunc
	if eventsErr == nil {
		if !eventsConfig.Enabled {
			slog.Info("events.json global 'enabled' flag is deprecated and ignored; disable individual events instead")
		}
		historyPath := filepath.Join(dataPath, "logs", "event_history.json")
		eventScheduler = scheduler.NewScheduler(eventsConfig, historyPath)
		schedulerRef.Store(eventScheduler) // expose to the WFC console's Events tab
		schedulerCtx, schedulerCancel = context.WithCancel(context.Background())
		// Start saves the event history on its way out, so wait for it to
		// return: exiting as soon as the context is cancelled killed the save
		// midway, leaving event_history.json stale and its temp file behind.
		// Bounded, so an event that ignores cancellation cannot hold up exit.
		schedulerDone := make(chan struct{})
		defer func() {
			if schedulerCancel != nil {
				slog.Info("shutting down event scheduler")
				schedulerCancel()
				select {
				case <-schedulerDone:
				case <-time.After(30 * time.Second):
					slog.Warn("event scheduler did not stop in time; event history may not be saved")
				}
			}
		}()

		go func() {
			defer close(schedulerDone)
			eventScheduler.Start(schedulerCtx)
		}()
		slog.Info("event scheduler started", "count", len(eventsConfig.Events))

		// Let the config watcher hot-reload events.json into the scheduler.
		if configWatcher != nil {
			configWatcher.SetScheduler(eventScheduler)
		}
	}

	// Load V3Net configuration from v3net.json (separate from main config, like ftn.json).
	v3netConfig, v3netCfgErr := config.LoadV3NetConfig(rootConfigPath)
	if v3netCfgErr != nil {
		slog.Error("failed to load V3Net config", "error", v3netCfgErr)
	}
	if v3netCfgErr == nil {
		v3netConfig.ConfigPath = rootConfigPath
		// Areas bound by tag are V3Net areas even while V3Net is disabled,
		// so posts there wait for the outbound sweep instead of being
		// stored as processed. A running service replaces this below with
		// its live bindings.
		messageMgr.IsV3NetArea = message.V3NetBoundAreas(messageMgr, v3netConfig.Leaves)
	}

	// Start V3Net networking service if enabled
	if v3netCfgErr == nil && v3netConfig.Enabled {
		svc, v3err := v3net.New(v3netConfig)
		if v3err != nil {
			slog.Error("V3Net initialization failed", "error", v3err)
		} else {
			svc.BBSName = serverConfig.BoardName
			svc.BBSHost = serverConfig.SSHHost
			svc.CentralAddresses = v3net.CentralAddressesFor(serverConfig.SSHHost,
				serverConfig.SSHEnabled, serverConfig.SSHPort,
				serverConfig.TelnetEnabled, serverConfig.TelnetPort)
			svc.Software = protocol.SoftwareReport{
				Name:    protocol.SoftwareNameVision3,
				Version: strings.TrimPrefix(strings.TrimSpace(version.Number), "v"),
				Build:   version.Build(),
			}
			// Network Who's Online and Last Callers publish only callers
			// who opted in; the source applies that.
			svc.SetCentralActivitySource(newCentralActivitySource(sessionRegistry, userMgr))
			// Activity alerts from other boards go to the callers here who
			// asked for them, as live toasts.
			svc.SetCentralAlertSink(func(a protocol.CentralAlert) { menuExecutor.DeliverCentralAlert(a, userMgr) })
			v3netService = svc

			// Auto-create message areas for V3Net subscriptions if missing.
			v3net.SyncAreas(v3netConfig.Leaves, messageMgr, confMgr)

			// Configure leaf clients for each subscribed network. The area
			// bindings live in the service (not a local map) so that
			// ReloadLeaves can rebuild them and these callbacks pick up the
			// new set on their next call.
			nodeID := svc.NodeID()
			svc.ConfigureLeaves(v3netConfig.Leaves, messageMgr)

			// Append tearline/origin to local JAM copy for V3Net areas so
			// the user sees the origin on locally-created messages too.
			// v3netOrigin resolves a binding's origin, applying the board-name
			// fallback at use time (through the executor's atomic snapshot)
			// so a renamed board reaches blank-origin areas immediately.
			v3netOrigin := func(binding v3net.AreaBinding) string {
				if binding.Origin != "" {
					return binding.Origin
				}
				return menuExecutor.GetServerConfig().BoardName
			}

			messageMgr.BodyTransform = func(areaID int, body string) string {
				binding, ok := svc.AreaBindingFor(areaID)
				if !ok {
					return body
				}
				// Skip if the body already contains a tearline (e.g. inbound
				// V3Net imports that were written by JAMAdapter with the
				// remote tearline/origin already appended).
				if strings.Contains(body, "\n--- ") || strings.HasPrefix(body, "--- ") {
					return body
				}
				return v3net.AppendV3NetOrigin(body, v3net.DefaultTearline(), v3netOrigin(binding), nodeID)
			}

			// Local posts to V3Net areas are written unprocessed and sent by
			// one outbound sweep, which also retries posts whose send failed
			// and picks up posts written by other programs (helper post).
			// The board name is read through the executor's atomic snapshot
			// at send time, so a renamed board reaches wire messages, matching
			// the message manager's live fallback origin.
			messageMgr.IsV3NetArea = func(areaID int) bool {
				_, ok := svc.AreaBindingFor(areaID)
				return ok
			}
			v3netOutbound := v3net.NewOutbound(messageMgr, svc,
				func() string { return menuExecutor.GetServerConfig().BoardName },
				v3netOrigin, time.Minute)
			messageMgr.OnMessagePosted = func(area *message.MessageArea, msgNum int, from, to, subject, body string) {
				if _, ok := svc.AreaBindingFor(area.ID); ok {
					v3netOutbound.Nudge()
				}
			}

			v3netCtx, v3netCancel := context.WithCancel(context.Background())
			defer func() {
				slog.Info("shutting down V3Net service")
				v3netCancel()
				if cerr := v3netService.Close(); cerr != nil {
					slog.Error("closing V3Net service", "error", cerr)
				}
			}()

			// Offer sysops the areas a hub adds to networks this BBS is on.
			// Set before Start so each leaf's first NAL fetch is seen.
			v3netNodeID := v3netService.NodeID()
			v3netService.SetNALObserver(func(network string, n *protocol.NAL) {
				menuExecutor.NoteV3NetNAL(userMgr, network, n, v3netNodeID)
			})
			// Warn sysops at login when a hub offers a key that differs
			// from the one pinned for the network, and tell them when a
			// signed handover moved a pin (ev.Previous is then set).
			v3netService.SetKeyChangeObserver(func(ev leaf.KeyEvent) {
				if ev.Previous != "" {
					menuExecutor.NoteV3NetKeyHandover(userMgr, ev.Network, string(ev.Kind))
					return
				}
				menuExecutor.NoteV3NetKeyChange(userMgr, ev.Network, string(ev.Kind))
			})
			go v3netService.Start(v3netCtx)
			go v3netOutbound.Run(v3netCtx)
			menuExecutor.V3NetStatus = v3netService
			menuExecutor.V3NetCentral = v3netCentralProvider(v3netService)
			menuExecutor.ChatLeaves = v3netChatProvider(v3netService)
			// Live subscription apply: re-read v3net.json and rebuild the
			// leaf set. Used by the area browser after a subscribe or
			// unsubscribe, and by the config watcher for hand edits.
			menuExecutor.V3NetReload = func() error {
				fresh, lerr := config.LoadV3NetConfig(rootConfigPath)
				if lerr != nil {
					return lerr
				}
				return svc.ReloadLeaves(fresh.Leaves, messageMgr, confMgr)
			}
			slog.Info("V3Net service started",
				"node_id", v3netService.NodeID(),
				"hub", v3netService.HubActive(),
				"leaves", v3netService.LeafCount())
		}
	} else if v3netCfgErr == nil {
		slog.Info("V3Net networking disabled")
	}

	// Start the integrated binkd mailer if enabled (configs/ftn.json "binkd").
	// Failures are warnings: the BBS must come up even if the mailer can't.
	if ftnErr == nil && ftnConfig.Binkd.Enabled {
		mailerFTN := ftnConfig
		mailerFTN.ResolvePaths(basePath)
		mailerSvc, mErr := mailer.New(mailer.Config{
			BBSRoot:   basePath,
			FTN:       mailerFTN,
			Server:    serverConfig,
			MsgMgr:    messageMgr,
			ConfigDir: rootConfigPath, // enables hot-reload of ftn.json without a restart
		})
		if mErr != nil {
			slog.Warn("binkd mailer disabled", "error", mErr)
		} else {
			mailerCtx, mailerCancel := context.WithCancel(context.Background())
			go mailerSvc.Start(mailerCtx)
			defer func() {
				slog.Info("shutting down binkd mailer")
				mailerCancel()
				if err := mailerSvc.Close(); err != nil {
					slog.Error("binkd mailer shutdown", "error", err)
				}
			}()
			slog.Info("binkd mailer enabled", "port", ftnConfig.Binkd.Port)
		}
	}

	// Ensure at least one protocol is enabled
	if !serverConfig.SSHEnabled && !serverConfig.TelnetEnabled {
		logging.Fatal("neither SSH nor Telnet is enabled in config")
	}

	// Start SSH server if enabled
	if serverConfig.SSHEnabled {
		hostKeyPath := filepath.Join(rootConfigPath, "ssh_host_rsa_key")
		if _, err := os.Stat(hostKeyPath); err != nil {
			logging.Fatal("host key not found", "path", hostKeyPath, "error", err)
		}
		slog.Info("host key found", "path", hostKeyPath)

		cleanup, err := startSSHServer(
			hostKeyPath,
			serverConfig.SSHHost,
			serverConfig.SSHPort,
			serverConfig.LegacySSHAlgorithms,
		)
		if err != nil {
			logging.Fatal("failed to start SSH server", "error", err)
		}
		defer cleanup()
	} else {
		slog.Info("SSH server disabled")
	}

	// Start telnet server if enabled
	if serverConfig.TelnetEnabled {
		telnetPort := serverConfig.TelnetPort
		telnetHost := serverConfig.TelnetHost
		slog.Info("configuring telnet server", "host", telnetHost, "port", telnetPort)

		telnetSrv, telnetErr := telnetserver.NewServer(telnetserver.Config{
			Port:           telnetPort,
			Host:           telnetHost,
			SessionHandler: telnetSessionHandler,
		})
		if telnetErr != nil {
			logging.Fatal("failed to create telnet server", "error", telnetErr)
		}
		defer func() { _ = telnetSrv.Close() }() // best-effort shutdown

		go func() {
			if listenErr := telnetSrv.ListenAndServe(); listenErr != nil {
				slog.Error("telnet server error", "error", listenErr)
			}
		}()

		slog.Info("telnet server ready", "host", telnetHost, "port", telnetPort)
	} else {
		slog.Info("telnet server disabled")
	}

	// Start QWK packet API if enabled (Phase 7 — experimental).
	if serverConfig.QWKAPI.Enabled {
		qwkSvc := qwkservice.New(messageMgr, menu.ResolveQWKID(serverConfig), serverConfig.BoardName, serverConfig.SysOpName, messageMgr.DataPath())
		// Private replies uploaded through the API are addressed by handle.
		qwkSvc.SetRecipientResolver(userMgr)
		if confMgr != nil {
			qwkSvc.SetConferenceLister(confMgr)
		}
		apiSrv, apiErr := qwkapi.NewServer(qwkapi.Deps{
			Config:       serverConfig.QWKAPI,
			ConfigDir:    rootConfigPath,
			Users:        userMgr,
			Service:      qwkSvc,
			AuthorizeFor: menu.QWKWriteAuthorizer,
			DenyLogin:    menuExecutor.QWKAPILoginDenial,
			Devices:      userMgr,
			BoardID:      menu.ResolveQWKID(serverConfig),
			Guard:        connectionTracker,
			// The API passes the account as currently saved, not the login
			// snapshot, so the latest Twit List applies to each download.
			TwitMatcherFor: func(u *user.User) *user.TwitMatcher {
				return menuExecutor.TwitMatcher(userMgr, u)
			},
			// Replies uploaded to V3Net areas raise post alerts, for an
			// uploader who shares them, as uploads from the BBS do.
			PostedFor: menuExecutor.QWKAPIPostAlerts(userMgr),
		})
		if apiErr != nil {
			logging.Fatal("failed to create QWK API server", "error", apiErr)
		}
		go func() {
			if err := apiSrv.Start(); err != nil {
				slog.Error("QWK API server error", "error", err)
			}
		}()
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = apiSrv.Shutdown(ctx)
		}()
		slog.Info("QWK API enabled (experimental)", "addr", serverConfig.QWKAPI.ListenAddr())
	} else {
		slog.Info("QWK API disabled")
	}

	// Wait for a shutdown signal. SSH and telnet servers run in background
	// goroutines; blocking here (rather than `select {}`) lets main() return
	// on SIGINT/SIGTERM so all deferred cleanup runs (mailer stop, scheduler
	// cancel, messageMgr close, etc.) instead of leaving them unreachable.
	// Menus are read from disk each time they open, so this is the one place
	// to find a bad ACS string before a caller does. It only logs.
	logACSFindings(basePath)
	// A viewer door config.json names but the BBS can't use falls back to
	// the built-in viewer; say so once, here.
	menuExecutor.WarnViewerDoors()

	slog.Info("Vision/3 BBS running")
	sigCh := make(chan os.Signal, 1)
	// SIGHUP re-reads configuration rather than terminating, matching the
	// convention of long-running daemons (and Synchronet's sbbs, where HUP
	// recycles every server). It is never delivered on Windows.
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	for sig := range sigCh {
		if sig == syscall.SIGHUP {
			slog.Info("SIGHUP received, reloading configuration")
			if configWatcher != nil {
				configWatcher.ReloadAll()
			} else {
				slog.Warn("configuration reload unavailable, watcher failed to start")
			}
			continue
		}
		slog.Info("shutdown signal received, stopping", "signal", sig.String())
		return
	}
}

// The service is the Coordinator Panel's roster provider as well as its
// status provider; the panel finds it by a type assertion, so check here.
var _ menu.V3NetRosterProvider = (*v3net.Service)(nil)

// v3netCentralProvider adapts the V3Net service to menu.V3NetCentralProvider.
func v3netCentralProvider(svc *v3net.Service) menu.V3NetCentralProvider {
	return &centralAdapter{svc: svc}
}

type centralAdapter struct {
	svc *v3net.Service
}

func (a *centralAdapter) CentralNetworks() []menu.CentralNetworkInfo {
	var out []menu.CentralNetworkInfo
	for _, n := range a.svc.CentralNetworks() {
		out = append(out, menu.CentralNetworkInfo{
			Network:          n.Network,
			HubURL:           n.HubURL,
			Enabled:          n.Enabled,
			Publishing:       n.Publishing,
			SupportKnown:     n.SupportKnown,
			Supported:        n.Supported,
			Connected:        n.Connected,
			LastPublished:    n.LastPublished,
			Withdrawn:        n.Withdrawn,
			LastError:        n.LastError,
			DirectoryFetched: n.DirectoryFetched,
			DirectoryCount:   n.DirectoryCount,
			Presence:         centralActivityInfo(n.Presence),
			LastCallers:      centralActivityInfo(n.LastCallers),
			Chat:             menu.CentralChatInfo{Enabled: n.Chat.Enabled, Supported: n.Chat.Supported},
			Alerts:           menu.CentralAlertInfo{Enabled: n.Alerts.Enabled, Supported: n.Alerts.Supported},
			Roster: menu.CentralRosterInfo{Supported: n.Roster.Supported, Held: n.Roster.Held, Open: n.Roster.Open,
				Members: n.Roster.Members, LastError: n.Roster.LastError},
		})
	}
	return out
}

func (a *centralAdapter) CentralDirectory(ctx context.Context, network string, force bool) ([]protocol.CentralDirectoryEntry, error) {
	return a.svc.CentralDirectory(ctx, network, force)
}

// CentralActivity returns network's verified feed of kind.
func (a *centralAdapter) CentralActivity(ctx context.Context, network, kind string, force bool) ([]protocol.CentralActivityBoard, error) {
	return a.svc.CentralActivity(ctx, network, kind, force)
}

// NotifyCentralActivity asks every leaf to republish this board's activity.
func (a *centralAdapter) NotifyCentralActivity() { a.svc.NotifyCentralActivity() }

// NodeID returns this board's V3Net node ID.
func (a *centralAdapter) NodeID() string { return a.svc.NodeID() }

// SendCentralAlert hands a caller's action to every leaf that offers its
// kind, which sends it in the background.
func (a *centralAdapter) SendCentralAlert(network, kind, handle, room, area string) {
	a.svc.SendCentralAlert(network, leaf.AlertSpec{Kind: kind, Handle: handle, Room: room, Area: area})
}

// NetworkForArea returns the network a local area is bound to, or "".
func (a *centralAdapter) NetworkForArea(areaID int) string { return a.svc.NetworkForArea(areaID) }

// centralActivityInfo converts a leaf's activity status for the menus.
func centralActivityInfo(s leaf.ActivityStatus) menu.CentralActivityInfo {
	return menu.CentralActivityInfo{
		Enabled:        s.Enabled,
		Supported:      s.Supported,
		CallersDefault: s.CallersDefault,
		LastPublished:  s.LastPublished,
		LastCount:      s.LastCount,
		LastError:      s.LastError,
	}
}

// v3netChatProvider creates a menu.ChatLeafProvider from the V3Net service.
func v3netChatProvider(svc *v3net.Service) menu.ChatLeafProvider {
	return &chatLeafAdapter{svc: svc}
}

type chatLeafAdapter struct {
	svc *v3net.Service
}

// ActiveChatLeaves returns the subscriptions whose sysop switch offers
// network chat; the rest are not shown to callers at all.
func (a *chatLeafAdapter) ActiveChatLeaves() []menu.ChatLeafInfo {
	var infos []menu.ChatLeafInfo
	for _, l := range a.svc.Leaves() {
		if !l.ChatEnabled() {
			continue
		}
		lCopy := l // capture for closure
		infos = append(infos, menu.ChatLeafInfo{
			NetworkName: lCopy.Network(),
			NewSession: func(handle string) chat.ChatService {
				return lCopy.NewChatSession(handle)
			},
		})
	}
	return infos
}
