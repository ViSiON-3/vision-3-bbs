package config

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"time"
)

// DoorConfig defines the configuration for one door or built-in menu command.
type DoorConfig struct {
	Category    string `json:"category,omitempty"`
	Description string `json:"description,omitempty"`
	Hidden      bool   `json:"hidden,omitempty"`
	SortOrder   int    `json:"sort_order,omitempty"`
	ConfigOrder int    `json:"-"` // Original position in doors.json, retained by the editor.

	Code                 string            `json:"code"`                             // Unique internal code used in DOOR:CODE commands (uppercase slug)
	Name                 string            `json:"name"`                             // Display label shown to users (free-form, case preserved)
	WorkingDirectory     string            `json:"working_directory,omitempty"`      // Directory to run the command in (optional)
	Commands             []string          `json:"commands,omitempty"`               // Commands to execute (native: [0]=executable, [1:]=args; DOS: batch lines)
	DropfileType         string            `json:"dropfile_type,omitempty"`          // Type of dropfile ("DOOR.SYS", "CHAIN.TXT", "DOORDROP.INI", "NONE") (optional, defaults to NONE)
	DropfileLocation     string            `json:"dropfile_location,omitempty"`      // Where to write dropfile: "startup" (working dir, default; per-node temp dir if none) or "node" (per-node temp dir)
	DropfileCase         string            `json:"dropfile_case,omitempty"`          // Dropfile filename case: "upper" (default) or "lower"
	DropfileHidePersonal bool              `json:"dropfile_hide_personal,omitempty"` // DOORDROP.INI: leave out the user's real name, location and IP address
	IOMode               string            `json:"io_mode,omitempty"`                // I/O handling ("STDIO", "SOCKET") (optional, defaults to STDIO)
	RequiresRawTerminal  bool              `json:"requires_raw_terminal,omitempty"`  // Whether the BBS should attempt to put the terminal in raw mode (optional, defaults to false)
	UseShell             bool              `json:"use_shell,omitempty"`              // Wrap command in /bin/sh -c (Linux) or cmd /c (Windows)
	SingleInstance       bool              `json:"single_instance,omitempty"`        // Only allow one node to run this door at a time
	MinAccessLevel       int               `json:"min_access_level,omitempty"`       // Minimum user access level required (0 = no restriction)
	ACS                  string            `json:"acs,omitempty"`                    // ACS string the caller must also pass (empty = no further restriction)
	CleanupCommand       string            `json:"cleanup_command,omitempty"`        // Command to run after door exits (optional)
	CleanupArgs          []string          `json:"cleanup_args,omitempty"`           // Arguments for cleanup command (supports placeholders)
	EnvironmentVars      map[string]string `json:"environment_variables,omitempty"`  // Additional environment variables (optional)

	Command      string   `json:"command,omitempty"`       // A single RUN: report for a menu_command door.
	Type         string   `json:"type,omitempty"`          // "menu_command", "synchronet_js", "v3_script", "rlogin", "telnet", or empty (legacy native/DOS)
	Script       string   `json:"script,omitempty"`        // Main JS file to execute (relative to working_directory)
	LibraryPaths []string `json:"library_paths,omitempty"` // Search paths for load()/require()
	Args         []string `json:"args,omitempty"`          // Script arguments (available as argv in JS)
	ExecDir      string   `json:"exec_dir,omitempty"`      // Synchronet exec directory (system.exec_dir)
	// MaxRunMinutes is the wall-clock limit on one run of a v3_script door:
	// 0 for the default of 30 minutes, -1 for no limit. See ScriptRunLimit.
	MaxRunMinutes int `json:"max_run_minutes,omitempty"`
	// AllowedHosts are the servers a v3_script door may connect to with
	// v3.http and v3.ws. Empty means none.
	AllowedHosts []AllowedHost `json:"allowed_hosts,omitempty"`
	// AllMessageAreas lets a v3_script door read and post in every message
	// area, whoever the caller is. Off, it has the caller's own access.
	AllMessageAreas bool `json:"all_message_areas,omitempty"`
	// DataFolder is a v3_script door's own folder for the data its script
	// saves; blank is the folder such doors share. See ScriptDataFolder.
	DataFolder string `json:"data_folder,omitempty"`
	// DOS door fields
	IsDOS        bool   `json:"is_dos,omitempty"`        // true = DOS door launched via a DOS emulator
	DriveCPath   string `json:"drive_c_path,omitempty"`  // Path to drive_c directory (default: ~/.dosemu/drive_c)
	DOSEmulator  string `json:"dos_emulator,omitempty"`  // Emulator to use: "auto" (default) or "dosemu"
	FossilDriver string `json:"fossil_driver,omitempty"` // DOS FOSSIL driver command (e.g. "C:\\UTILS\\X00.EXE eliminate")
	// dosemu2-specific fields (Linux x86 only)
	DosemuConfig string `json:"dosemu_config,omitempty"` // Path to custom .dosemurc (optional)
	// Remote door fields (type "rlogin" or "telnet"): an outbound connection to a door server
	Host           string `json:"host,omitempty"`            // Door server hostname or IP
	Port           int    `json:"port,omitempty"`            // Door server TCP port (0 = 513 for rlogin, 23 for telnet)
	ClientUsername string `json:"client_username,omitempty"` // RLogin client-user-name field (placeholders supported)
	ServerUsername string `json:"server_username,omitempty"` // RLogin server-user-name field (placeholders supported)
	TerminalType   string `json:"terminal_type,omitempty"`   // RLogin terminal-type field, e.g. "xtrn=LORD"; the terminal type a telnet door reports (placeholders supported)
	ConnectTimeout int    `json:"connect_timeout,omitempty"` // Seconds to wait for the connection (0 = 10)
	DisconnectKey  string `json:"disconnect_key,omitempty"`  // Local hang-up key, e.g. "^]" (empty = "^]", "none" = disabled)
	// Telnet door fields
	SendOnConnect string `json:"send_on_connect,omitempty"` // Sent to the server once connected, e.g. a login (placeholders supported)
	RawTCP        bool   `json:"raw_tcp,omitempty"`         // Plain TCP: no telnet negotiation or escaping
}

// IsMenuCommand reports whether the door runs a report inside the menu session.
func (d DoorConfig) IsMenuCommand() bool { return d.Type == "menu_command" }

// IsRemote reports whether the door is an outbound connection to a door
// server rather than a program run on this machine.
func (d DoorConfig) IsRemote() bool {
	return d.Type == "rlogin" || d.Type == "telnet"
}

// RemoteProtocol names a remote door's protocol as a sysop would write it, or
// "" for a door that is not remote.
func (d DoorConfig) RemoteProtocol() string {
	switch d.Type {
	case "rlogin":
		return "RLogin"
	case "telnet":
		return "Telnet"
	}
	return ""
}

// ScriptRunLimit is the wall-clock limit MaxRunMinutes sets for a v3_script
// door, in the form scripting.ScriptConfig.MaxRunTime takes: zero for the
// engine's default, a negative duration for no limit (any negative setting
// counts as -1), otherwise the minutes as a duration. A setting above
// MaxScriptRunMinutes (only possible by editing doors.json by hand) counts as
// MaxScriptRunMinutes, so a huge value can't overflow the duration.
//
// No limit leaves the door to the checks every door gets: it still ends when
// the caller is idle too long, runs out of time or hangs up.
func (d DoorConfig) ScriptRunLimit() time.Duration {
	if d.MaxRunMinutes < 0 {
		return -1
	}
	return time.Duration(min(d.MaxRunMinutes, MaxScriptRunMinutes)) * time.Minute
}

// MaxScriptRunMinutes is the largest max_run_minutes a v3_script door can
// set: the most the config editor accepts, and what ScriptRunLimit uses for
// anything larger.
const MaxScriptRunMinutes = 9999

// dataFolderPattern is what a data folder may be called: one plain directory
// name that means the same on every system the BBS runs on.
var dataFolderPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// deviceNamePattern matches the names Windows keeps for devices, which can't
// be directories there.
var deviceNamePattern = regexp.MustCompile(`^(con|prn|aux|nul|com[0-9]|lpt[0-9])$`)

// ScriptDataFolder is DataFolder in the form scripting.ScriptConfig.DataFolder
// takes: trimmed and in lower case, or "" for the shared folder. A name that
// can't be used is an error, never the shared folder, so a typing mistake
// can't put a door's data among other doors'.
func (d DoorConfig) ScriptDataFolder() (string, error) {
	name := strings.ToLower(strings.TrimSpace(d.DataFolder))
	if name == "" {
		return "", nil
	}
	if !dataFolderPattern.MatchString(name) {
		return "", fmt.Errorf("data folder %q: use up to 32 letters, digits, - and _, starting with a letter or digit", d.DataFolder)
	}
	if deviceNamePattern.MatchString(name) {
		return "", fmt.Errorf("data folder %q: Windows keeps that name for a device", d.DataFolder)
	}
	return name, nil
}

// DefaultDisconnectKey is the control character that hangs up a remote door
// session from the caller's end. Ctrl-] is what Synchronet's gateway uses, so
// it is what users of other BBS software will already reach for.
const DefaultDisconnectKey = 0x1D // Ctrl-]

// ParseDisconnectKey resolves a door's disconnect_key setting to the control
// byte the session should watch for.
//
// An empty setting means the default rather than "disabled": a user whose door
// server stops responding must always have a way out, so opting out of that is
// something a sysop has to write down ("none") rather than something they get
// by leaving a field blank.
func ParseDisconnectKey(setting string) (key byte, enabled bool, err error) {
	setting = strings.TrimSpace(setting)
	switch {
	case setting == "":
		return DefaultDisconnectKey, true, nil
	case strings.EqualFold(setting, "none"):
		return 0, false, nil
	}
	// "^X" notation: the control character is the letter with bits 6 and 7
	// cleared, which is also how ^@ through ^_ map onto 0x00-0x1F.
	if len(setting) == 2 && setting[0] == '^' {
		c := strings.ToUpper(setting[1:])[0]
		if c >= '@' && c <= '_' {
			return c & 0x1F, true, nil
		}
	}
	return 0, false, fmt.Errorf("disconnect key must be \"none\" or a control key such as \"^]\", got %q", setting)
}

// ValidateRemote checks the settings a remote door cannot run without.
//
// It is deliberately limited to remote doors and to settings whose absence is
// unambiguously a mistake. LoadDoors does not call it: a door configuration
// error is fatal at startup, and refusing to boot the whole BBS over one
// mistyped door would be a worse outcome than the door failing when somebody
// opens it. The config editor calls it instead, where a sysop can see the
// message and fix the record in front of them.
//
// Doors of other types are accepted unchanged, so this can never reject a
// configuration that already worked.
func (d DoorConfig) ValidateRemote() error {
	if !d.IsRemote() {
		return nil
	}
	if strings.TrimSpace(d.Host) == "" {
		// "an RLogin door", "a Telnet door"
		article := "a"
		if d.Type == "rlogin" {
			article = "an"
		}
		return fmt.Errorf("door %q: %s %s door needs a host", d.Code, article, d.RemoteProtocol())
	}
	if d.Port < 0 || d.Port > 65535 {
		return fmt.Errorf("door %q: port must be 0-65535, got %d", d.Code, d.Port)
	}
	if d.ConnectTimeout < 0 {
		return fmt.Errorf("door %q: connect timeout cannot be negative, got %d", d.Code, d.ConnectTimeout)
	}
	if _, _, err := ParseDisconnectKey(d.DisconnectKey); err != nil {
		return fmt.Errorf("door %q: %w", d.Code, err)
	}
	return nil
}

// doorCodeRE validates a door code after uppercasing: the code keys the door
// registry and appears in DOOR:CODE menu commands, so it must be a short slug
// with no spaces or punctuation.
var doorCodeRE = regexp.MustCompile(`^[A-Z0-9_-]{1,16}$`)

// NormalizeDoorCode trims and uppercases a door code and validates it against
// the required format. Both the loader and the config editor use this, so the
// contract is enforced identically for hand-edited and TUI-edited configs.
func NormalizeDoorCode(code string) (string, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if !doorCodeRE.MatchString(code) {
		return "", fmt.Errorf("door code must be 1-16 chars: A-Z, 0-9, _ or -")
	}
	return code, nil
}

// LoadDoors loads the door configuration from the specified file path.
func LoadDoors(filePath string) (map[string]DoorConfig, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		// If the file doesn't exist, return an empty map and no error, as doors are optional.
		if os.IsNotExist(err) {
			return make(map[string]DoorConfig), nil
		}
		return nil, fmt.Errorf("failed to read doors file %s: %w", filePath, err)
	}

	var doors []DoorConfig
	err = json.Unmarshal(data, &doors)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal doors JSON from %s: %w", filePath, err)
	}

	// Key by uppercased Code: menu lookups uppercase the door code before
	// consulting the registry, so codes must normalize or the door is
	// unreachable. Name is a display label and is left untouched.
	doorMap := make(map[string]DoorConfig)
	for position, door := range doors {
		door.ConfigOrder = position
		// A hand-edited "acs": " " means no rule, as blank does; untrimmed it
		// would fail to parse and deny everyone.
		door.ACS = strings.TrimSpace(door.ACS)
		for i, host := range door.AllowedHosts {
			// Kept, so saving from the config editor does not lose its
			// headers; a script cannot use it until it is corrected.
			if _, err := NormalizeOrigin(host.URL); err != nil {
				slog.Warn("door has an invalid allowed_hosts entry; ignoring it", "door", door.Code, "entry", i+1, "error", err)
			}
		}
		if door.Category != "" {
			// An unusable category is not worth refusing every door over:
			// clear it, which lists the door under Other.
			normalized, err := NormalizeDoorCode(door.Category)
			if err != nil {
				slog.Warn("door has an invalid category; listing it under Other", "door", door.Code, "category", door.Category, "error", err)
				normalized = ""
			}
			door.Category = normalized
		}
		code, err := NormalizeDoorCode(door.Code)
		if err != nil {
			return nil, fmt.Errorf("door %q in %s: %w", door.Name, filePath, err)
		}
		if _, exists := doorMap[code]; exists {
			return nil, fmt.Errorf("duplicate door code found in %s: %s", filePath, door.Code)
		}
		door.Code = code
		doorMap[code] = door
	}

	return doorMap, nil
}
