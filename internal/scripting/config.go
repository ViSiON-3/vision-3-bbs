package scripting

import (
	"io"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

// ScriptConfig holds the configuration for a V3 script execution.
type ScriptConfig struct {
	Script     string   // Main JS file to execute
	WorkingDir string   // Working directory (sandbox root)
	Args       []string // Script arguments (available as v3.args)
	// DataFolder is the script's own folder under scripts/door-data for
	// v3.data and v3.fs, or "" for scripts/data, which scripts share. It must
	// be a checked name (config.DoorConfig.ScriptDataFolder), not a path.
	DataFolder string
	// MaxRunTime is the wall-clock limit on one run of the script: zero
	// means the default of 30 minutes, and a negative value means no limit.
	// It is not a CPU budget; a script waiting on the caller uses it up too.
	// Disconnect and whatever else ends the parent context still stop the
	// script either way.
	MaxRunTime time.Duration
	// AllowedHosts are the servers v3.http and v3.ws may reach, with the headers the
	// BBS adds for each. Empty refuses every request. An entry whose URL
	// config.NormalizeOrigin refuses allows nothing.
	AllowedHosts []config.AllowedHost
	// Network holds the sysop's limits on v3.http and v3.ws. The zero value is
	// the defaults.
	Network config.ScriptNetworkConfig
	// Prompt is the kind of prompt the script stands in for when it runs in
	// place of a strings.json value: PromptYesNo, PromptPause, or "" for a
	// script that is not replacing a prompt. Exposed as v3.prompt.kind.
	Prompt string
	// Menu is the menu the script draws in place of its screen (a .MNU's
	// SCRIPT): the commands the caller may choose, exposed as
	// v3.menu.items. Nil for any other script, which has no v3.menu.
	Menu []MenuItem
	// MenuSetPath is the menu set the session draws from, where the script
	// looks up art: the caller's own theme (#1099), or "" for the one the
	// server runs.
	MenuSetPath string
	// RequestPause schedules the board's pause after the script releases input.
	// Nil for prompt scripts, which must never invoke themselves recursively.
	RequestPause func()
}

// SessionContext holds the BBS session state needed by the V3 script engine.
type SessionContext struct {
	// I/O
	Session    io.ReadWriter
	OutputMode ansi.OutputMode

	// User info
	UserID       int
	UserHandle   string
	UserRealName string
	AccessLevel  int
	TimeLimit    int // minutes
	TimesCalled  int
	Location     string

	// TerminalFields is a per-run copy of the optional login reports.
	TerminalFields map[string]string
	ScreenWidth    int
	ScreenHeight   int
	// ArtWidth is the width art is fitted to: the client's real column count
	// when it exceeds ScreenWidth (a saved preference), else ScreenWidth.
	// Zero means ScreenWidth.
	ArtWidth int

	// Session info
	NodeNumber       int
	SessionStartTime time.Time
	// ChatCredit reports sysop chat time not charged to the caller; may be nil.
	ChatCredit func() time.Duration

	// BBS info
	BoardName  string
	SysOpName  string
	BBSVersion string
}
