package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
	"github.com/ViSiON-3/vision-3-bbs/internal/configmerge"
)

// Toast fade step times, ServerConfig.ToastFadeMs: the default when it is
// unset, and the range it is held to.
const (
	DefaultToastFadeMs = 80
	MinToastFadeMs     = 20
	MaxToastFadeMs     = 500
)

// ToastFadeStep returns how long each step of a toast's fade shows:
// ToastFadeMs held to its range, or the default when it is unset.
func (c ServerConfig) ToastFadeStep() time.Duration {
	ms := c.ToastFadeMs
	switch {
	case ms <= 0:
		ms = DefaultToastFadeMs
	case ms < MinToastFadeMs:
		ms = MinToastFadeMs
	case ms > MaxToastFadeMs:
		ms = MaxToastFadeMs
	}
	return time.Duration(ms) * time.Millisecond
}

// Values of ServerConfig.ToastEdge.
const (
	ToastEdgeTop    = "top"
	ToastEdgeBottom = "bottom"
)

// ServerConfig defines server-wide settings
type ServerConfig struct {
	// TwitListEnabled turns per-user Twit Lists on board-wide; read it
	// through TwitListsOn. nil (the key omitted) means on, so upgraded
	// boards keep filtering. Saved lists are kept while it is off.
	TwitListEnabled          *bool  `json:"twitListEnabled,omitempty"`
	TwitListMax              int    `json:"twitListMax"`     // <=0 defaults to 50
	TwitExemptLevel          int    `json:"twitExemptLevel"` // <=0: only sysops and co-sysops are exempt
	BoardName                string `json:"boardName"`
	SysOpName                string `json:"sysOpName"`
	QWKID                    string `json:"qwkID,omitempty"` // Explicit QWK packet ID; blank = derive from BoardName
	BBSLocation              string `json:"bbsLocation,omitempty"`
	Timezone                 string `json:"timezone,omitempty"`
	SysOpLevel               int    `json:"sysOpLevel"`
	CoSysOpLevel             int    `json:"coSysOpLevel"`
	WFCEnabled               bool   `json:"wfcEnabled"`        // Allow remote WFC sysop console (wfc-admin subsystem)
	PageSysopTimeoutSeconds  int    `json:"pageSysopTimeout"`  // How long PAGESYSOP waits for an answer
	PageSysopCooldownSeconds int    `json:"pageSysopCooldown"` // Minimum gap between one caller's pages
	InvisibleLevel           int    `json:"invisibleLevel"`    // Access level for invisible logon prompt; 0 = use coSysOpLevel
	NewUserLevel             int    `json:"newUserLevel"`      // Access level assigned to new signups
	// AutoValidateNewUsers marks signups validated on creation. Off by
	// default, so an upgrading system keeps its current behaviour. Note this
	// does not affect whether they can log in — that is decided by
	// AccessLevel against LogonLevel — it sets the reviewed flag, which the
	// required-infoforms prompt keys off.
	AutoValidateNewUsers bool `json:"autoValidateNewUsers"`
	// NotifySysopNewUser pages any co-sysop or above who is online when a
	// signup completes, delivered at their next menu prompt. Independent of
	// AutoValidateNewUsers: an auto-validated signup raises nothing to review,
	// but a sysop still wants to know somebody joined.
	NotifySysopNewUser bool `json:"notifySysopNewUser"`
	// SendWelcomeMail sends a new user the welcome letter, the menu set's
	// templates/WELCOME.MSG, as private mail from the SysOp once their
	// account is validated (#263). Off by default.
	SendWelcomeMail bool `json:"sendWelcomeMail"`
	// Theme selects the menu set the board runs; see ThemeSelection.
	Theme ThemeSelection `json:"theme,omitzero"`
	// ToastLogons and ToastLogoffs announce callers coming and going to other
	// online callers at or above ToastAnnounceLevel (#206). Off by default, so
	// an upgrade does not start showing them unasked.
	ToastLogons        bool `json:"toastLogons"`
	ToastLogoffs       bool `json:"toastLogoffs"`
	ToastAnnounceLevel int  `json:"toastAnnounceLevel"`
	// ToastPosts announces a caller's new post or reply, in any public area,
	// to the other online callers at or above ToastAnnounceLevel who may
	// read that area (#1001). Off by default, like ToastLogons.
	ToastPosts bool `json:"toastPosts"`
	// ToastFade fades a toast drawn over the screen in, and out again,
	// through the theme's ToastFadeColors, ToastFadeMs per step (#1002). Off
	// by default: a toast appears and goes at once, as before.
	ToastFade   bool `json:"toastFade"`
	ToastFadeMs int  `json:"toastFadeMs"`
	// ToastEdge and ToastOffset place a toast drawn over a screen: the rows in
	// from the top or bottom edge, so a position holds on any terminal height.
	// An empty edge reads as the bottom. ToastCenter centers on the caller's
	// Konfig screen width in place of ToastCol, where column 0 reads as 1.
	ToastEdge           string `json:"toastEdge"`
	ToastOffset         int    `json:"toastOffset"`
	ToastCenter         bool   `json:"toastCenter"`
	ToastCol            int    `json:"toastCol"`
	RegularUserLevel    int    `json:"regularUserLevel"`
	LogonLevel          int    `json:"logonLevel"`
	AnonymousLevel      int    `json:"anonymousLevel"`
	SSHPort             int    `json:"sshPort"`
	SSHHost             string `json:"sshHost"`
	SSHEnabled          bool   `json:"sshEnabled"`
	TelnetPort          int    `json:"telnetPort"`
	TelnetHost          string `json:"telnetHost"`
	TelnetEnabled       bool   `json:"telnetEnabled"`
	MaxNodes            int    `json:"maxNodes"`
	MaxConnectionsPerIP int    `json:"maxConnectionsPerIP"`
	IPBlocklistPath     string `json:"ipBlocklistPath"`
	IPAllowlistPath     string `json:"ipAllowlistPath"`
	BadUsersPath        string `json:"badUsersPath"` // Blank uses badusers.txt in the selected config directory
	MaxFailedLogins     int    `json:"maxFailedLogins"`
	LockoutMinutes      int    `json:"lockoutMinutes"`
	// AutoBlockFailedLogins adds locked IPs to the configured blocklist.
	AutoBlockFailedLogins bool `json:"autoBlockFailedLogins"`
	// MaxLoginTries is how many wrong passwords a call gets at the login
	// prompt before NICETRY.ANS is shown and it is disconnected. 0 means 3,
	// the BBS standard; see LoginTries.
	MaxLoginTries       int    `json:"maxLoginTries,omitempty"`
	FileListingMode     string `json:"fileListingMode"`
	DoorMenuMode        string `json:"doorMenuMode,omitempty"`
	DoorMenuSort        string `json:"doorMenuSort,omitempty"`
	DoorMenuColumns     int    `json:"doorMenuColumns,omitempty"`
	DoorMenuStatsLimit  int    `json:"doorMenuStatsLimit,omitempty"` // 0 is DefaultDoorMenuStatsLimit
	LegacySSHAlgorithms bool   `json:"legacySSHAlgorithms"`
	AllowNewUsers       bool   `json:"allowNewUsers"`

	// DoorCategories optionally groups the generated door picker.
	DoorCategories []DoorCategory `json:"doorCategories,omitempty"`

	// RequireNewUserEmail makes the final step of signup a private message to
	// the SysOp: the caller is shown NUEMAIL.ANS (customizable) with a pause,
	// then dropped straight into the message editor addressed to the SysOp.
	// Off by default. Useful when signups are not auto-validated, since a caller
	// whose new account cannot log on yet is bounced to the login prompt and
	// would otherwise have no chance to introduce themselves.
	RequireNewUserEmail bool `json:"requireNewUserEmail"`
	// DisableVGAPalette stops UTF-8 sessions from loading the VGA palette
	// into the caller's terminal (see ansi.SetVGAPalette). Negative so that
	// the default — and every config written before the option existed —
	// keeps it on.
	DisableVGAPalette bool `json:"disableVgaPalette"`

	// Challenge Gate — optional pre-login bot challenge (botgate-style).
	EnableChallengeGate          bool   `json:"enableChallengeGate"`          // master on/off
	ChallengeGateFile            string `json:"challengeGateFile"`            // art file in menus ansi dir
	ChallengeGateKey             string `json:"challengeGateKey"`             // "ESC" or a single character
	ChallengeGateTimeoutSeconds  int    `json:"challengeGateTimeoutSeconds"`  // seconds to complete the challenge
	ChallengeGateRequiredPresses int    `json:"challengeGateRequiredPresses"` // presses of the key to pass
	ChallengeGateStrayLimit      int    `json:"challengeGateStrayLimit"`      // non-matching keys that reject (1 = first stray key drops)
	ChallengeGateLiveCountdown   bool   `json:"challengeGateLiveCountdown"`   // live per-second countdown vs static

	// Connection-rate limiter — temp-ban IPs that reconnect too rapidly.
	EnableConnRateLimit        bool `json:"enableConnRateLimit"`
	ConnRateLimitHits          int  `json:"connRateLimitHits"`          // attempts within window that trigger a ban
	ConnRateLimitWindowSeconds int  `json:"connRateLimitWindowSeconds"` // sliding window size
	ConnRateLimitBanMinutes    int  `json:"connRateLimitBanMinutes"`    // temp-ban duration

	// Idle timeout (0 = disabled). Applied across the entire app; any input loop
	// that calls ReadKeyWithTimeout uses this value.
	SessionIdleTimeoutMinutes int `json:"sessionIdleTimeoutMinutes"`

	// Idle timeout in teleconference chat (0 = SessionIdleTimeoutMinutes
	// applies there too). In chat, room traffic counts as activity as well as
	// the caller's own keys.
	ChatIdleTimeoutMinutes int `json:"chatIdleTimeoutMinutes"`

	// Transfer timeout in minutes for file transfers (ZModem, etc.). 0 = no timeout.
	// When exceeded, the transfer process is killed and the session returns to the BBS.
	TransferTimeoutMinutes int `json:"transferTimeoutMinutes"`

	// DataDir is the runtime data directory (set by main at startup, not from JSON).
	DataDir string `json:"-"`

	// Number of days to retain soft-deleted user accounts before they are eligible
	// for permanent purge. 0 = purge immediately; -1 = never purge automatically.
	DeletedUserRetentionDays int `json:"deletedUserRetentionDays"`

	// New User Voting (NUV) — community-based new user approval (V2 NUV system).
	UseNUV      bool `json:"useNuv"`      // enable NUV system
	AutoAddNUV  bool `json:"autoAddNuv"`  // automatically add new registrants to NUV queue
	NUVUseLevel int  `json:"nuvUseLevel"` // minimum access level required to vote
	NUVYesVotes int  `json:"nuvYesVotes"` // yes votes required to auto-validate
	NUVNoVotes  int  `json:"nuvNoVotes"`  // no votes required to auto-delete
	NUVValidate bool `json:"nuvValidate"` // auto-validate user when yes threshold reached
	NUVKill     bool `json:"nuvKill"`     // auto-delete user when no threshold reached
	NUVLevel    int  `json:"nuvLevel"`    // access level assigned on NUV auto-validation
	NUVForm     int  `json:"nuvForm"`     // infoform number (1-5) to display during NUV voting; 0 = disabled

	// DOS emulation — system-wide dosemu2 settings for DOS door games.
	DosemuPath string `json:"dosemuPath,omitempty"` // Path to dosemu2 binary (default: /usr/libexec/dosemu2/dosemu2.bin)

	// QWKAPI configures the optional QWK packet transport HTTP API (Phase 7).
	// Disabled by default.
	QWKAPI QWKAPIConfig `json:"qwkAPI"`

	// WebTerminal configures the optional web terminal. Disabled by default.
	WebTerminal WebTerminalConfig `json:"webTerminal"`

	// EditorAutocorrect is the board-wide default for the message editor's
	// autocorrect: known typos are fixed as each word is finished. A message
	// area's own autocorrect setting overrides it; private mail and the
	// auto-signature editor, which have no area, follow it. Off unless set.
	EditorAutocorrect bool `json:"editorAutocorrect"`

	// CustomPromptACS is who may set a custom menu prompt in User Konfig, and
	// whose stored one is shown in place of the menu's prompt. Blank or "*"
	// is everyone. A string that doesn't parse lets nobody, as ACS strings
	// elsewhere do.
	CustomPromptACS string `json:"customPromptACS,omitempty"`

	// ArchiveViewerDoor and TextViewerDoor are the codes of v3_script doors
	// that view an archive, or any other file, in place of the built-in
	// viewers (ZipLab's contents list and the text pager): from V in both
	// file lists, VIEW_FILE and, for text, TYPE_TEXT_FILE. The script gets
	// the file's area tag and filename after the door's own arguments.
	// Empty, or naming a door that is missing or not a v3_script door: the
	// built-in viewer (the BBS warns once at startup about the latter).
	ArchiveViewerDoor string `json:"archiveViewerDoor,omitempty"`
	TextViewerDoor    string `json:"textViewerDoor,omitempty"`

	// ScriptNetwork limits what v3_script doors may do with v3.http and v3.ws.
	// It is kept as written, bad values included, so the sysop can see and
	// correct them; use its Limits.
	ScriptNetwork ScriptNetworkConfig `json:"scriptNetwork,omitzero"`

	// Logging configuration (file location, level, caching, rolling). Shared by
	// all binaries; each supplies its own default log filename in code.
	Logging LoggingConfig `json:"logging"`
}

// Log rolling types persisted in LoggingConfig.Type.
const (
	LogTypeNone  = 0 // append to a single file indefinitely
	LogTypeSize  = 1 // roll by size, keeping MaxFiles numbered backups
	LogTypeDaily = 2 // roll daily, keeping MaxFiles days of dated files
)

// Default logging values, applied when the "logging" key is absent or a field
// is left at its zero value.
const (
	DefaultLogDir       = "data/logs"
	DefaultLogLevel     = "INFO"
	DefaultLogMaxFiles  = 5
	DefaultLogMaxSizeKB = 1024 // 1 MB
)

// LoggingConfig controls log file location, minimum level, write caching, and
// rolling behavior. It is persisted under the "logging" key in config.json.
type LoggingConfig struct {
	Dir       string `json:"dir"`       // directory for log files (default "data/logs")
	Level     string `json:"level"`     // DEBUG|INFO|WARN|ERROR minimum level (default INFO)
	Cache     bool   `json:"cache"`     // buffer writes in an 8KB cache (default true)
	Type      int    `json:"type"`      // 0=none 1=size 2=daily (default 0)
	MaxFiles  int    `json:"maxFiles"`  // retained backups (type 1) / days (type 2)
	MaxSizeKB int    `json:"maxSizeKB"` // rotate threshold in KB (type 1)
}

// Normalize fills empty strings with defaults and clamps numeric fields to safe
// lower bounds so a config typo (e.g. MaxSizeKB=0) cannot cause immediate log
// loss or rotate-on-every-write. The level string is validated separately by
// the logging package at Init time.
func (c *LoggingConfig) Normalize() {
	if strings.TrimSpace(c.Dir) == "" {
		c.Dir = DefaultLogDir
	}
	if strings.TrimSpace(c.Level) == "" {
		c.Level = DefaultLogLevel
	}
	// MaxFiles bounds the number of retained backups (type 1) or days (type 2);
	// it must be positive whenever rolling is enabled.
	if c.Type != LogTypeNone && c.MaxFiles < 1 {
		c.MaxFiles = DefaultLogMaxFiles
	}
	// MaxSizeKB only applies to size-based rolling; a non-positive threshold
	// would rotate on every write.
	if c.Type == LogTypeSize && c.MaxSizeKB < 1 {
		c.MaxSizeKB = DefaultLogMaxSizeKB
	}
}

// ErrNoChange is returned by an Update*Config callback that decides there is
// nothing to write; the update then returns it without touching the file.
var ErrNoChange = errors.New("no change")

// defaultServerConfig is the configuration used where config.json does not
// set a value.
func defaultServerConfig() ServerConfig {
	return ServerConfig{
		BoardName:                    "ViSiON/3 BBS",
		Timezone:                     "",
		SysOpLevel:                   DefaultSysOpLevel,
		CoSysOpLevel:                 DefaultCoSysOpLevel,
		WFCEnabled:                   true,
		PageSysopTimeoutSeconds:      60,
		PageSysopCooldownSeconds:     300,
		NewUserLevel:                 1,
		AutoValidateNewUsers:         false,
		NotifySysopNewUser:           true,
		RegularUserLevel:             10,
		LogonLevel:                   10,
		AnonymousLevel:               5,
		SSHPort:                      2222,
		SSHHost:                      "0.0.0.0",
		SSHEnabled:                   true,
		TelnetPort:                   2323,
		TelnetHost:                   "0.0.0.0",
		TelnetEnabled:                false,
		WebTerminal:                  WebTerminalConfig{Host: "127.0.0.1", Port: 8023},
		MaxNodes:                     10,
		MaxConnectionsPerIP:          3,
		BadUsersPath:                 "configs/badusers.txt",
		MaxFailedLogins:              5,
		LockoutMinutes:               30,
		MaxLoginTries:                DefaultLoginTries,
		AllowNewUsers:                true,
		RequireNewUserEmail:          false,
		EnableChallengeGate:          false,
		ChallengeGateFile:            "BOTCHECK.ASC",
		ChallengeGateKey:             "ESC",
		ChallengeGateTimeoutSeconds:  20,
		ChallengeGateRequiredPresses: 2,
		ChallengeGateStrayLimit:      8,
		ChallengeGateLiveCountdown:   true,
		EnableConnRateLimit:          false,
		ConnRateLimitHits:            20,
		ConnRateLimitWindowSeconds:   10,
		ConnRateLimitBanMinutes:      90,
		SessionIdleTimeoutMinutes:    5,
		TransferTimeoutMinutes:       10,
		LegacySSHAlgorithms:          true,
		DeletedUserRetentionDays:     30,
		UseNUV:                       false,
		AutoAddNUV:                   false,
		NUVUseLevel:                  25,
		NUVYesVotes:                  5,
		NUVNoVotes:                   5,
		NUVValidate:                  true,
		NUVKill:                      false,
		NUVLevel:                     25,
		NUVForm:                      1,
		Logging: LoggingConfig{
			Dir:       DefaultLogDir,
			Level:     DefaultLogLevel,
			Cache:     true,
			Type:      LogTypeNone,
			MaxFiles:  DefaultLogMaxFiles,
			MaxSizeKB: DefaultLogMaxSizeKB,
		},
	}
}

// ParseServerConfig parses config.json's contents over the defaults and
// sanitizes the result the way LoadServerConfig does, without logging. The
// config editor uses it to read the file as the BBS would.
func ParseServerConfig(data []byte) (ServerConfig, error) {
	config := defaultServerConfig()
	// Existing files without this key predate the opt-in default for new boards.
	config.AutoBlockFailedLogins = true
	if err := json.Unmarshal(data, &config); err != nil {
		return defaultServerConfig(), err
	}
	if config.PageSysopTimeoutSeconds <= 0 {
		config.PageSysopTimeoutSeconds = 60
	}
	if config.PageSysopCooldownSeconds < 0 {
		config.PageSysopCooldownSeconds = 0
	}
	config.SanitizeChallengeGate()
	config.SanitizeAccessLevels()
	// New User Voting and auto-validation are mutually exclusive: a candidate
	// that arrives already validated leaves the vote nothing to decide. The
	// config editor refuses to enable either while the other is on, but a
	// hand-edited file can still set both, so enforce it here too.
	//
	// Auto-validation loses. Keeping the review process is the safer of the
	// two outcomes; silently validating every signup is not something to fall
	// into by way of a typo.
	if config.UseNUV && config.AutoValidateNewUsers {
		config.AutoValidateNewUsers = false
	}
	config.SanitizeDoorMenu()
	// A theme.colors value that isn't a colour fails the load, so a reload
	// keeps the configuration that was running.
	if err := config.Theme.Colors.validate(); err != nil {
		return defaultServerConfig(), err
	}
	return config, nil
}

// TwitListsOn reports whether callers may keep Twit Lists and have them
// applied. Omitting twitListEnabled leaves the feature on.
func (c ServerConfig) TwitListsOn() bool {
	return c.TwitListEnabled == nil || *c.TwitListEnabled
}

// LoadServerConfig loads the server configuration from config.json
func LoadServerConfig(configPath string) (ServerConfig, error) {
	filePath := filepath.Join(configPath, "config.json")
	slog.Info("loading server configuration", "path", filePath)

	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			slog.Warn("config.json not found, using default settings", "path", filePath)
			return defaultServerConfig(), nil
		}
		return defaultServerConfig(), fmt.Errorf("failed to read config file %s: %w", filePath, err)
	}

	config, err := ParseServerConfig(data)
	if err != nil {
		slog.Error("failed to parse config JSON, using default settings", "path", filePath, "error", err)
		return config, fmt.Errorf("failed to parse config JSON from %s: %w", filePath, err)
	}
	slog.Info("loaded server configuration", "path", filePath)

	var raw struct {
		UseNUV               bool `json:"useNuv"`
		AutoValidateNewUsers bool `json:"autoValidateNewUsers"`
	}
	if json.Unmarshal(data, &raw) == nil && raw.UseNUV && raw.AutoValidateNewUsers {
		slog.Error("autoValidateNewUsers and useNuv are mutually exclusive; disabling autoValidateNewUsers for this run",
			"path", filePath, "fix", "set one of them to false in config.json")
	}
	for _, p := range config.ScriptNetwork.Problems() {
		slog.Warn("config.json scriptNetwork limit can't be used", "path", filePath, "setting", p.Setting, "problem", p.Text, "using", p.Using)
	}
	return config, nil
}

// DefaultSysOpLevel and DefaultCoSysOpLevel are the stock sysOpLevel and
// coSysOpLevel.
const (
	DefaultSysOpLevel   = 255
	DefaultCoSysOpLevel = 250
)

// SanitizeAccessLevels replaces a non-positive sysOpLevel or coSysOpLevel
// with its default. Every user has at least level 0, so a zero threshold
// would make every caller a sysop; this keeps a typo or a blanked field in
// config.json from opening the sysop commands to everyone.
func (c *ServerConfig) SanitizeAccessLevels() {
	if c.SysOpLevel <= 0 {
		c.SysOpLevel = DefaultSysOpLevel
	}
	if c.CoSysOpLevel <= 0 {
		c.CoSysOpLevel = DefaultCoSysOpLevel
	}
}

// SanitizeChallengeGate fills invalid/zero Challenge Gate values with safe
// defaults, and also clamps the connection-rate-limit fields. Called after
// load so a hand-edited config.json can't disable the gate through
// out-of-range numbers or empty required strings. Note this does not
// guarantee the connection-rate limiter stays enabled: a negative
// ConnRateLimitHits clamps to 0, and 0 (or lower) hits is treated as
// "disabled" by SetConnRateLimit.
func (c *ServerConfig) SanitizeChallengeGate() {
	if c.ChallengeGateFile == "" {
		c.ChallengeGateFile = "BOTCHECK.ASC"
	}
	if c.ChallengeGateKey == "" {
		c.ChallengeGateKey = "ESC"
	}
	if c.ChallengeGateTimeoutSeconds < 1 {
		c.ChallengeGateTimeoutSeconds = 20
	}
	if c.ChallengeGateRequiredPresses < 1 {
		c.ChallengeGateRequiredPresses = 2
	}
	if c.ChallengeGateStrayLimit < 1 {
		c.ChallengeGateStrayLimit = 8
	}
	if c.ConnRateLimitHits < 0 {
		c.ConnRateLimitHits = 0
	}
	if c.ConnRateLimitWindowSeconds < 1 {
		c.ConnRateLimitWindowSeconds = 10
	}
	if c.ConnRateLimitBanMinutes < 1 {
		c.ConnRateLimitBanMinutes = 90
	}
}

// ServerConfigFile describes config.json for configmerge.SaveFile.
func ServerConfigFile(configPath string) configmerge.File[ServerConfig] {
	return configmerge.File[ServerConfig]{
		Path:    filepath.Join(configPath, "config.json"),
		Parse:   ParseServerConfig,
		Marshal: marshalServerConfig,
	}
}

func marshalServerConfig(cfg ServerConfig) ([]byte, error) {
	cfg.DoorCategories = append([]DoorCategory(nil), cfg.DoorCategories...)
	if err := cfg.ValidateDoorMenu(); err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal server config: %w", err)
	}
	return data, nil
}

// SaveServerConfig writes the ServerConfig back to config.json in the given
// configPath directory, under the file's cross-process lock. It replaces the
// whole file; to change a setting in place use UpdateServerConfig, which
// keeps changes other programs made.
func SaveServerConfig(configPath string, cfg ServerConfig) error {
	f := ServerConfigFile(configPath)
	lock, err := configmerge.Lock(f.Path)
	if err != nil {
		return err
	}
	defer lock.Release()
	return writeServerConfig(f.Path, cfg)
}

func writeServerConfig(filePath string, cfg ServerConfig) error {
	data, err := marshalServerConfig(cfg)
	if err != nil {
		return err
	}
	if err := atomicfile.WriteFile(filePath, data, configmerge.FileMode(filePath, 0644)); err != nil {
		return fmt.Errorf("failed to write config file %s: %w", filePath, err)
	}
	slog.Info("server configuration saved", "path", filePath)
	return nil
}

// UpdateServerConfig applies fn to config.json as it is on disk now and
// writes the result, holding the file's lock throughout, so another
// program's change made since this process loaded the file is kept. It
// returns the configuration written. fn may return ErrNoChange to leave the
// file as it is; UpdateServerConfig then returns ErrNoChange.
func UpdateServerConfig(configPath string, fn func(*ServerConfig) error) (ServerConfig, error) {
	f := ServerConfigFile(configPath)
	lock, err := configmerge.Lock(f.Path)
	if err != nil {
		return ServerConfig{}, err
	}
	defer lock.Release()

	cfg := defaultServerConfig()
	data, err := os.ReadFile(f.Path)
	switch {
	case err == nil:
		if cfg, err = ParseServerConfig(data); err != nil {
			return ServerConfig{}, fmt.Errorf("failed to parse config JSON from %s: %w", f.Path, err)
		}
	case !os.IsNotExist(err):
		return ServerConfig{}, err
	}
	if err := fn(&cfg); err != nil {
		return cfg, err // ErrNoChange included: nothing is written
	}
	return cfg, writeServerConfig(f.Path, cfg)
}

// DefaultLoginTries is the BBS standard: three wrong passwords, then the
// call is dropped.
const DefaultLoginTries = 3

// LoginTries is MaxLoginTries, or DefaultLoginTries when it is not set.
func (c ServerConfig) LoginTries() int {
	if c.MaxLoginTries > 0 {
		return c.MaxLoginTries
	}
	return DefaultLoginTries
}
