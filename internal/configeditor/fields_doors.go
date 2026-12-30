package configeditor

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/acs"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/uitext"
)

// Door text fields fill the 70-column record box (2 pad + 19 label + the
// cursor cell) and scroll horizontally past it, since paths and command
// lines often run longer than any box.
const (
	doorTextWidth  = 48
	doorTextMaxLen = 1024
)

// sliceToCSV joins a string slice with ", " for display.
func sliceToCSV(s []string) string {
	return strings.Join(s, ", ")
}

// csvToSlice splits a comma-separated string into a trimmed string slice.
// Returns nil for empty input.
func csvToSlice(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

// doorCommandsGet returns the command string for display.
// Native doors: "command arg1, arg2, ..." (Commands[0] + Commands[1:])
// DOS doors: "cmd1, cmd2, ..." (each Commands entry is a batch line)
func doorCommandsGet(d *doorEditProxy) string {
	if len(d.Commands) == 0 {
		return ""
	}
	if d.IsDOS {
		return sliceToCSV(d.Commands)
	}
	// Native: first entry is command, rest are args
	return cmdArgsGet(d.Commands[0], d.Commands[1:])
}

// cmdArgsGet formats a native command and its args as "cmd arg1, arg2".
// A lone arg holding whitespace gets a trailing comma so cmdArgsSplit
// reads it back as one arg rather than splitting it on the spaces.
func cmdArgsGet(cmd string, args []string) string {
	switch {
	case len(args) == 0:
		return cmd
	case len(args) == 1 && strings.ContainsAny(args[0], " \t"):
		return cmd + " " + args[0] + ","
	}
	return cmd + " " + sliceToCSV(args)
}

// cmdArgsSplit parses "cmd args..." into the command and its args. Args are
// comma-separated when the text has a comma, so one arg can hold spaces;
// otherwise they are space-separated, as on a shell command line.
func cmdArgsSplit(val string) (string, []string) {
	fields := strings.Fields(val)
	if len(fields) == 0 {
		return "", nil
	}
	rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(val), fields[0]))
	if strings.Contains(rest, ",") {
		return fields[0], csvToSlice(rest)
	}
	if len(fields) == 1 {
		return fields[0], nil
	}
	return fields[0], fields[1:]
}

// doorCommandsSet parses the command string back into the Commands field.
// Native doors: first token is command, rest are args (see cmdArgsSplit).
// DOS doors: comma-separated list of batch commands.
func doorCommandsSet(d *doorEditProxy, val string) {
	if d.IsDOS {
		d.Commands = csvToSlice(val)
		return
	}
	cmd, args := cmdArgsSplit(val)
	if cmd == "" {
		d.Commands = nil
		return
	}
	d.Commands = append([]string{cmd}, args...)
}

// envMapToCSV serializes a map[string]string as "KEY=VALUE, KEY2=VALUE2" for display.
// Keys are sorted for stable output.
func envMapToCSV(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(m))
	for _, k := range keys {
		pairs = append(pairs, k+"="+m[k])
	}
	return strings.Join(pairs, ", ")
}

// csvToEnvMap parses "KEY=VALUE, KEY2=VALUE2" into a map[string]string.
// Returns nil for empty input.
func csvToEnvMap(s string) (map[string]string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	parts := strings.Split(s, ",")
	result := make(map[string]string, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		kv := strings.SplitN(p, "=", 2)
		if len(kv) != 2 {
			return nil, fmt.Errorf("invalid entry %q: expected KEY=VALUE", p)
		}
		key := strings.TrimSpace(kv[0])
		val := strings.TrimSpace(kv[1])
		if key == "" {
			return nil, fmt.Errorf("empty key in %q", p)
		}
		result[key] = val
	}
	if len(result) == 0 {
		return nil, nil
	}
	return result, nil
}

// allowedHostsGet lists the URLs of a door's allowed hosts for display. Their
// headers may hold passwords, so they are left to doors.json.
func allowedHostsGet(hosts []config.AllowedHost) string {
	urls := make([]string, len(hosts))
	for i, h := range hosts {
		urls[i] = h.URL
	}
	return sliceToCSV(urls)
}

// allowedHostsSet parses a comma-separated list of server URLs. A server
// already in old keeps its headers. The first of two entries for one server
// counts, as it does when a script connects.
func allowedHostsSet(old []config.AllowedHost, val string) ([]config.AllowedHost, error) {
	headers := make(map[string]map[string]string, len(old))
	for _, h := range old {
		origin, err := config.NormalizeOrigin(h.URL)
		if _, seen := headers[origin]; err == nil && !seen {
			headers[origin] = h.Headers
		}
	}
	var hosts []config.AllowedHost
	seen := make(map[string]bool)
	for _, raw := range csvToSlice(val) {
		origin, err := config.NormalizeOrigin(raw)
		if err != nil {
			return nil, err
		}
		if seen[origin] {
			continue
		}
		seen[origin] = true
		hosts = append(hosts, config.AllowedHost{URL: raw, Headers: headers[origin]})
	}
	return hosts, nil
}

// doorEditProxy wraps DoorConfig fields for in-place editing via closures.
type doorEditProxy = config.DoorConfig

// doorTypeLabel returns a short label for the door type, used in list views.
func doorTypeLabel(d *config.DoorConfig) string {
	switch d.Type {
	case "menu_command":
		return "Menu"
	case "synchronet_js":
		return "SyncJS"
	case "v3_script":
		return "VPL"
	case "rlogin":
		return "RLogin"
	case "telnet":
		return "Telnet"
	}
	if d.IsDOS {
		return "DOS"
	}
	return "Native"
}

// isSyncJS returns true if the door is a Synchronet JS door.
func isSyncJS(d *doorEditProxy) bool {
	return d.Type == "synchronet_js"
}

// isV3Script returns true if the door is a Vision/3 VPL script.
func isV3Script(d *doorEditProxy) bool {
	return d.Type == "v3_script"
}

// isRLogin returns true if the door is an outbound RLogin door-server link.
func isRLogin(d *doorEditProxy) bool {
	return d.Type == "rlogin"
}

// isTelnet returns true if the door is an outbound Telnet door-server link.
func isTelnet(d *doorEditProxy) bool {
	return d.Type == "telnet"
}

// fieldsDoor returns fields for editing a door program.
// Fields shown depend on door type: native, DOS, or synchronet_js.
func (m *Model) fieldsDoor() []fieldDef {
	keys := m.doorKeys()
	idx := m.recordEditIdx
	if idx < 0 || idx >= len(keys) {
		return nil
	}
	key := keys[idx]
	d := m.configs.Doors[key]
	dPtr := &d

	// Store back closure to update the map entry
	save := func() {
		m.configs.Doors[key] = *dPtr
	}

	row := 1
	fields := []fieldDef{
		{
			// Code is the door's identity: doors.json is saved as an array and
			// re-keyed by Code on load, and DOOR:CODE menu lookups uppercase the
			// input — so renaming re-keys the map and normalizes to uppercase.
			Label: "Code", Help: "Code for DOOR:CODE menu commands (A-Z 0-9 _ - , max 16)", Type: ftString, Col: 3, Row: row, Width: 16,
			Get: func() string { return dPtr.Code },
			Set: func(rawVal string) error {
				val, err := config.NormalizeDoorCode(rawVal)
				if err != nil {
					return err
				}
				for k := range m.configs.Doors {
					if k != key && strings.EqualFold(k, val) {
						return fmt.Errorf("door %q already exists", k)
					}
				}
				cfg := m.configs.Doors[key]
				cfg.Code = val
				m.configs.Doors[val] = cfg
				if val != key {
					delete(m.configs.Doors, key)
				}
				dPtr.Code = val // keep display current until fields are rebuilt
				return nil
			},
			// AfterSet runs on the current model (not the stale captured pointer), so index
			// updates here are correctly applied before buildRecordFields is called.
			AfterSet: func(cur *Model, val string) {
				val = strings.ToUpper(strings.TrimSpace(val))
				newKeys := cur.doorKeys()
				idx := sort.SearchStrings(newKeys, val)
				if idx < len(newKeys) && newKeys[idx] == val {
					cur.recordEditIdx = idx
					cur.recordCursor = idx // keep list selection in sync for when user exits edit
				}
				cur.stayOnField = true // Stay on Code so user can see the updated value
			},
		},
	}

	row++
	fields = append(fields, fieldDef{
		Label: "Name", Help: "Display name shown to users (case preserved)", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
		Get: func() string { return dPtr.Name },
		Set: func(val string) error { dPtr.Name = val; save(); return nil },
	})

	// Door type selector — determines which type-specific fields are shown
	row++
	fields = append(fields, fieldDef{
		Label: "Type", Help: "Door type: Native, DOS (dosemu2), Synchronet JS, VPL, Menu Command, RLogin or Telnet", Type: ftLookup, Col: 3, Row: row, Width: 20,
		Get: func() string {
			switch dPtr.Type {
			case "menu_command":
				return dPtr.Type
			case "synchronet_js":
				return "synchronet_js"
			case "v3_script":
				return "v3_script"
			case "rlogin":
				return "rlogin"
			case "telnet":
				return "telnet"
			}
			if dPtr.IsDOS {
				return "dos"
			}
			return "native"
		},
		Set: func(val string) error {
			switch val {
			case "menu_command":
				dPtr.Type = val
				dPtr.IsDOS = false
			case "synchronet_js":
				dPtr.Type = "synchronet_js"
				dPtr.IsDOS = false
			case "v3_script":
				dPtr.Type = "v3_script"
				dPtr.IsDOS = false
			case "rlogin":
				dPtr.Type = "rlogin"
				dPtr.IsDOS = false
			case "telnet":
				dPtr.Type = "telnet"
				dPtr.IsDOS = false
			case "dos":
				dPtr.Type = ""
				dPtr.IsDOS = true
			default:
				dPtr.Type = ""
				dPtr.IsDOS = false
			}
			save()
			return nil
		},
		LookupItems: func() []LookupItem {
			return []LookupItem{
				{Value: "native", Display: "Native - Linux/macOS/Windows binary"},
				{Value: "dos", Display: "DOS - DOS door via dosemu2"},
				{Value: "synchronet_js", Display: "Synchronet JS - JavaScript door game"},
				{Value: "v3_script", Display: "VPL Script - Vision/3 JavaScript script"},
				{Value: "menu_command", Display: "Menu Command - built-in report"},
				{Value: "rlogin", Display: "RLogin - Outbound link to a door server"},
				{Value: "telnet", Display: "Telnet - Outbound link to a door server"},
			}
		},
	})

	row++
	menuCommand := dPtr.IsMenuCommand()
	if menuCommand {
		fields = append(fields, fieldDef{Label: "Command", Help: "RUN:TOPTEN posts, RUN:TERMINFO or RUN:DOORMENU @RECENT", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
			Get: func() string { return dPtr.Command }, Set: func(v string) error { dPtr.Command = strings.TrimSpace(v); save(); return nil }})
	} else {
		fields = append(fields, fieldDef{
			Label: "Working Dir", Help: "Directory to run the door in", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
			Get: func() string { return dPtr.WorkingDirectory },
			Set: func(val string) error { dPtr.WorkingDirectory = val; save(); return nil },
		})
	}
	if isSyncJS(dPtr) {
		// Synchronet JS-specific fields
		row++
		fields = append(fields, fieldDef{
			Label: "Script", Help: "Main JS file to execute (relative to working dir)", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
			Get: func() string { return dPtr.Script },
			Set: func(val string) error { dPtr.Script = val; save(); return nil },
		})
		row++
		fields = append(fields, fieldDef{
			Label: "Exec Dir", Help: "Synchronet exec directory (system.exec_dir)", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
			Get: func() string { return dPtr.ExecDir },
			Set: func(val string) error { dPtr.ExecDir = val; save(); return nil },
		})
		row++
		fields = append(fields, fieldDef{
			Label: "Library Paths", Help: "Search paths for load()/require(), comma-separated", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
			Get: func() string { return sliceToCSV(dPtr.LibraryPaths) },
			Set: func(val string) error { dPtr.LibraryPaths = csvToSlice(val); save(); return nil },
		})
		row++
		fields = append(fields, fieldDef{
			Label: "Script Args", Help: "Arguments passed to script (available as argv), comma-separated", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
			Get: func() string { return sliceToCSV(dPtr.Args) },
			Set: func(val string) error { dPtr.Args = csvToSlice(val); save(); return nil },
		})
	} else if isV3Script(dPtr) {
		// VPL script fields — Script and Args only (no Exec Dir or Library Paths)
		row++
		fields = append(fields, fieldDef{
			Label: "Script", Help: "Main JS file to execute (relative to working dir)", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
			Get: func() string { return dPtr.Script },
			Set: func(val string) error { dPtr.Script = val; save(); return nil },
		})
		row++
		fields = append(fields, fieldDef{
			Label: "Script Args", Help: "Arguments passed to script (available as v3.args), comma-separated", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
			Get: func() string { return sliceToCSV(dPtr.Args) },
			Set: func(val string) error { dPtr.Args = csvToSlice(val); save(); return nil },
		})
		row++
		fields = append(fields, fieldDef{
			Label: "Max Run Mins", Help: "Wall-clock limit per run (0=30 minutes, -1=none); idle and time left still apply", Type: ftInteger, Col: 3, Row: row, Width: 5, Min: -1, Max: config.MaxScriptRunMinutes,
			Get: func() string { return strconv.Itoa(dPtr.MaxRunMinutes) },
			Set: func(val string) error {
				v, err := strconv.Atoi(strings.TrimSpace(val))
				if err != nil || v < -1 {
					return fmt.Errorf("max run minutes must be -1, 0 or a number of minutes")
				}
				dPtr.MaxRunMinutes = v
				save()
				return nil
			},
		})
		row++
		fields = append(fields, fieldDef{
			Label: "All Msg Areas", Help: "Y: the script uses every message area, not only those the caller may", Type: ftYesNo, Col: 3, Row: row, Width: 1,
			Get: func() string { return uitext.BoolToYN(dPtr.AllMessageAreas) },
			Set: func(val string) error { dPtr.AllMessageAreas = uitext.YNToBool(val); save(); return nil },
		})
		row++
		fields = append(fields, fieldDef{
			Label: "Data Folder", Help: "The script's own folder in scripts/door-data for what it saves (blank=shared)", Type: ftString, Col: 3, Row: row, Width: 32, MaxLen: 32,
			Get: func() string { return dPtr.DataFolder },
			Set: func(val string) error {
				folder, err := config.DoorConfig{DataFolder: val}.ScriptDataFolder()
				if err != nil {
					return err
				}
				dPtr.DataFolder = folder
				save()
				return nil
			},
		})
		row++
		fields = append(fields, fieldDef{
			Label: "Allowed Hosts", Help: "Servers the script may reach: https://api.example.com, comma-separated", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
			Get: func() string { return allowedHostsGet(dPtr.AllowedHosts) },
			Set: func(val string) error {
				hosts, err := allowedHostsSet(dPtr.AllowedHosts, val)
				if err != nil {
					return err
				}
				dPtr.AllowedHosts = hosts
				save()
				return nil
			},
		})
	} else if isRLogin(dPtr) || isTelnet(dPtr) {
		// Outbound door-server fields. There is no local program, so nothing
		// here concerns commands, dropfiles or the environment. Host, port,
		// timeout and the hang-up key are the same for either protocol;
		// what identifies the caller to the server is not.
		portHelp := "Door server TCP port (0 = 513, the RLogin default)"
		if isTelnet(dPtr) {
			portHelp = "Door server TCP port (0 = 23, the Telnet default)"
		}
		row++
		fields = append(fields, fieldDef{
			Label: "Host", Help: "Door server hostname or IP address", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
			Get: func() string { return dPtr.Host },
			Set: func(val string) error { dPtr.Host = strings.TrimSpace(val); save(); return nil },
		})
		row++
		fields = append(fields, fieldDef{
			Label: "Port", Help: portHelp, Type: ftInteger, Col: 3, Row: row, Width: 6, Min: 0, Max: 65535,
			Get: func() string { return strconv.Itoa(dPtr.Port) },
			Set: func(val string) error {
				v, err := strconv.Atoi(strings.TrimSpace(val))
				if err != nil || v < 0 || v > 65535 {
					return fmt.Errorf("port must be 0-65535")
				}
				dPtr.Port = v
				save()
				return nil
			},
		})
		if isRLogin(dPtr) {
			row++
			fields = append(fields, fieldDef{
				Label: "Client User", Help: "RLogin client-user-name; some servers expect a password here (blank = {USERHANDLE})", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
				Get: func() string { return dPtr.ClientUsername },
				Set: func(val string) error { dPtr.ClientUsername = val; save(); return nil },
			})
			row++
			fields = append(fields, fieldDef{
				Label: "Server User", Help: "RLogin server-user-name, e.g. [TAG]{USERHANDLE} (blank = {USERHANDLE})", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
				Get: func() string { return dPtr.ServerUsername },
				Set: func(val string) error { dPtr.ServerUsername = val; save(); return nil },
			})
			row++
			fields = append(fields, fieldDef{
				Label: "Terminal Type", Help: "RLogin terminal-type; door servers read the door code here, e.g. xtrn=LORD (blank = ANSI/38400)", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
				Get: func() string { return dPtr.TerminalType },
				Set: func(val string) error { dPtr.TerminalType = val; save(); return nil },
			})
		} else {
			row++
			fields = append(fields, fieldDef{
				Label: "Terminal Type", Help: "Terminal type reported to the server when it asks (blank = ANSI)", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
				Get: func() string { return dPtr.TerminalType },
				Set: func(val string) error { dPtr.TerminalType = val; save(); return nil },
			})
			row++
			fields = append(fields, fieldDef{
				Label: "Send On Connect", Help: "Sent once connected, e.g. a login: {USERHANDLE}\\rsecret\\r (\\r = Enter, \\n = LF, \\\\ = backslash)", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
				Get: func() string { return showControlEscapes(dPtr.SendOnConnect) },
				Set: func(val string) error {
					parsed, err := parseControlEscapes(val)
					if err != nil {
						return err
					}
					dPtr.SendOnConnect = parsed
					save()
					return nil
				},
			})
			row++
			fields = append(fields, fieldDef{
				Label: "Raw TCP", Help: "Plain TCP with no Telnet negotiation, for a server that does not speak Telnet", Type: ftYesNo, Col: 3, Row: row, Width: 1,
				Get: func() string { return uitext.BoolToYN(dPtr.RawTCP) },
				Set: func(val string) error { dPtr.RawTCP = uitext.YNToBool(val); save(); return nil },
			})
		}
		row++
		fields = append(fields, fieldDef{
			Label: "Connect Timeout", Help: "Seconds to wait for the door server (0 = 10)", Type: ftInteger, Col: 3, Row: row, Width: 5, Min: 0, Max: 300,
			Get: func() string { return strconv.Itoa(dPtr.ConnectTimeout) },
			Set: func(val string) error {
				v, err := strconv.Atoi(strings.TrimSpace(val))
				if err != nil || v < 0 || v > 300 {
					return fmt.Errorf("timeout must be 0-300 seconds")
				}
				dPtr.ConnectTimeout = v
				save()
				return nil
			},
		})
		row++
		fields = append(fields, fieldDef{
			Label: "Disconnect Key", Help: "Key that hangs up the remote session, e.g. ^] (blank = ^], 'none' = disabled)", Type: ftString, Col: 3, Row: row, Width: 10,
			Get: func() string { return dPtr.DisconnectKey },
			Set: func(val string) error {
				val = strings.TrimSpace(val)
				if _, _, err := config.ParseDisconnectKey(val); err != nil {
					return err
				}
				dPtr.DisconnectKey = val
				save()
				return nil
			},
		})
	} else if !menuCommand {
		// Native and DOS doors have commands and dropfiles
		row++
		fields = append(fields, fieldDef{
			Label: "Commands", Help: "Native: cmd + args (space- or comma-sep). Placeholders: {NODEDIR} {DROPFILE} {NODE} {PORT} — add trailing / if the door needs it, e.g. {NODEDIR}/", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
			Get: func() string { return doorCommandsGet(dPtr) },
			Set: func(val string) error { doorCommandsSet(dPtr, val); save(); return nil },
		})

		row++
		fields = append(fields, fieldDef{
			Label: "Dropfile Type", Help: "Dropfile format", Type: ftLookup, Col: 3, Row: row, Width: 15,
			Get: func() string { return dPtr.DropfileType },
			Set: func(val string) error { dPtr.DropfileType = val; save(); return nil },
			LookupItems: func() []LookupItem {
				return []LookupItem{
					{Value: "", Display: "(none)"},
					{Value: "DOOR.SYS", Display: "DOOR.SYS"},
					{Value: "DOOR32.SYS", Display: "DOOR32.SYS"},
					{Value: "CHAIN.TXT", Display: "CHAIN.TXT"},
					{Value: "DORINFO1.DEF", Display: "DORINFO1.DEF"},
					{Value: "DOORDROP.INI", Display: "DOORDROP.INI"},
				}
			},
		})

		// DOS doors always get their dropfiles in C:\NODES\TEMPn inside
		// drive_c, whatever this says, so hide it for DOS.
		if !dPtr.IsDOS {
			row++
			fields = append(fields, fieldDef{
				Label: "Dropfile Location", Help: "Where to write dropfile", Type: ftLookup, Col: 3, Row: row, Width: 10,
				Get: func() string { return dPtr.DropfileLocation },
				Set: func(val string) error { dPtr.DropfileLocation = val; save(); return nil },
				LookupItems: func() []LookupItem {
					return []LookupItem{
						{Value: "startup", Display: "startup - Working directory (or node)"},
						{Value: "node", Display: "node - Per-node temp directory"},
					}
				},
			})
		}

		// Offered for every native and DOS door: a DOS door is given every
		// dropfile format, DOORDROP.INI included, whatever its type says.
		row++
		fields = append(fields, fieldDef{
			Label: "Hide Personal", Help: "DOORDROP.INI: leave out the user's real name, location and IP address", Type: ftYesNo, Col: 3, Row: row, Width: 1,
			Get: func() string { return uitext.BoolToYN(dPtr.DropfileHidePersonal) },
			Set: func(val string) error { dPtr.DropfileHidePersonal = uitext.YNToBool(val); save(); return nil },
		})

		// Dropfile Case only affects native/Windows doors; DOS doors use a
		// separate dosDropfileName path that ignores it, so hide it for DOS.
		if !dPtr.IsDOS {
			row++
			fields = append(fields, fieldDef{
				Label: "Dropfile Case", Help: "Filename case for the dropfile (native/Windows only)", Type: ftLookup, Col: 3, Row: row, Width: 10,
				Get: func() string {
					if dPtr.DropfileCase == "" {
						return "upper"
					}
					return dPtr.DropfileCase
				},
				Set: func(val string) error {
					if strings.EqualFold(val, "upper") {
						// Preserve byte-identical legacy configs: empty means the default "upper".
						dPtr.DropfileCase = ""
					} else {
						dPtr.DropfileCase = val
					}
					save()
					return nil
				},
				LookupItems: func() []LookupItem {
					return []LookupItem{
						{Value: "upper", Display: "upper - DOOR32.SYS (default)"},
						{Value: "lower", Display: "lower - door32.sys"},
					}
				},
			})
		}
	}

	// Common fields for all door types
	row++
	fields = append(fields, fieldDef{
		Label: "Min Access Level", Help: "Minimum user access level (0=no restriction)", Type: ftInteger, Col: 3, Row: row, Width: 5, Min: 0, Max: 255,
		Get: func() string { return strconv.Itoa(dPtr.MinAccessLevel) },
		Set: func(val string) error {
			v, err := strconv.Atoi(strings.TrimSpace(val))
			if err != nil {
				return fmt.Errorf("access level must be 0-255")
			}
			dPtr.MinAccessLevel = v
			save()
			return nil
		},
	})

	row++
	fields = append(fields, fieldDef{
		Label: "ACS", Help: "Access string the caller must also pass, with Min Access Level (blank=none)", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
		Get: func() string { return dPtr.ACS },
		Set: func(val string) error {
			val = strings.TrimSpace(val)
			if err := acs.FieldError(val); err != nil {
				return err
			}
			dPtr.ACS = val
			save()
			return nil
		},
	})

	if !menuCommand {
		row++
		fields = append(fields, fieldDef{
			Label: "Single Instance", Help: "Only allow one node to run this door at a time", Type: ftYesNo, Col: 3, Row: row, Width: 1,
			Get: func() string { return uitext.BoolToYN(dPtr.SingleInstance) },
			Set: func(val string) error { dPtr.SingleInstance = uitext.YNToBool(val); save(); return nil },
		})
	}
	if !menuCommand && !isSyncJS(dPtr) && !isV3Script(dPtr) {
		// Cleanup and env vars for native/DOS doors only
		row++
		fields = append(fields, fieldDef{
			Label: "Cleanup Command", Help: "Command to run after door exits (blank=none); args space- or comma-sep", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
			Get: func() string {
				if dPtr.CleanupCommand == "" {
					return ""
				}
				return cmdArgsGet(dPtr.CleanupCommand, dPtr.CleanupArgs)
			},
			Set: func(val string) error {
				dPtr.CleanupCommand, dPtr.CleanupArgs = cmdArgsSplit(val)
				save()
				return nil
			},
		})

		// Environment variables need a local process to apply to, so they are
		// not offered for a door that is only a socket to somewhere else.
		if !dPtr.IsRemote() {
			row++
			fields = append(fields, fieldDef{
				Label: "Env Vars", Help: "Environment variables: KEY=VALUE, KEY2=VALUE2", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
				Get: func() string { return envMapToCSV(dPtr.EnvironmentVars) },
				Set: func(val string) error {
					m, err := csvToEnvMap(val)
					if err != nil {
						return err
					}
					dPtr.EnvironmentVars = m
					save()
					return nil
				},
			})
		}
	}

	if !menuCommand && dPtr.IsDOS && !isSyncJS(dPtr) && !isV3Script(dPtr) {
		// DOS-specific fields
		row++
		fields = append(fields, fieldDef{
			Label: "Drive C Path", Help: "Drive C directory path (blank=~/.dosemu/drive_c)", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
			Get: func() string { return dPtr.DriveCPath },
			Set: func(val string) error { dPtr.DriveCPath = val; save(); return nil },
		})
		row++
		fields = append(fields, fieldDef{
			Label: "DOS Emulator", Help: "DOS emulator to use", Type: ftLookup, Col: 3, Row: row, Width: 10,
			Get: func() string { return dPtr.DOSEmulator },
			Set: func(val string) error { dPtr.DOSEmulator = val; save(); return nil },
			LookupItems: func() []LookupItem {
				return []LookupItem{
					{Value: "auto", Display: "auto - Detect available emulator"},
					{Value: "dosemu", Display: "dosemu - dosemu2 (Linux only)"},
				}
			},
		})
		row++
		fields = append(fields, fieldDef{
			Label: "FOSSIL Driver", Help: "DOS FOSSIL driver command (e.g. C:\\UTILS\\X00.EXE eliminate)", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
			Get: func() string { return dPtr.FossilDriver },
			Set: func(val string) error { dPtr.FossilDriver = val; save(); return nil },
		})
		row++
		fields = append(fields, fieldDef{
			Label: "DOSemu Config", Help: "Custom .dosemurc config file (optional)", Type: ftString, Col: 3, Row: row, Width: doorTextWidth, MaxLen: doorTextMaxLen,
			Get: func() string { return dPtr.DosemuConfig },
			Set: func(val string) error { dPtr.DosemuConfig = val; save(); return nil },
		})
	} else if !menuCommand && !dPtr.IsDOS && !isSyncJS(dPtr) && !isV3Script(dPtr) && !dPtr.IsRemote() {
		// Native-specific fields
		row++
		fields = append(fields, fieldDef{
			Label: "I/O Mode", Help: "I/O handling mode", Type: ftLookup, Col: 3, Row: row, Width: 15,
			Get: func() string { return dPtr.IOMode },
			Set: func(val string) error { dPtr.IOMode = val; save(); return nil },
			LookupItems: func() []LookupItem {
				return []LookupItem{
					{Value: "STDIO", Display: "STDIO - Standard I/O redirection"},
					{Value: "SOCKET", Display: "SOCKET - Pass socket FD to door"},
				}
			},
		})
		row++
		fields = append(fields, fieldDef{
			Label: "Raw Terminal", Help: "Allocate PTY for raw terminal I/O", Type: ftYesNo, Col: 3, Row: row, Width: 1,
			Get: func() string { return uitext.BoolToYN(dPtr.RequiresRawTerminal) },
			Set: func(val string) error { dPtr.RequiresRawTerminal = uitext.YNToBool(val); save(); return nil },
		})
		row++
		fields = append(fields, fieldDef{
			Label: "Use Shell", Help: "Wrap command in /bin/sh -c (Linux) or cmd /c (Windows)", Type: ftYesNo, Col: 3, Row: row, Width: 1,
			Get: func() string { return uitext.BoolToYN(dPtr.UseShell) },
			Set: func(val string) error { dPtr.UseShell = uitext.YNToBool(val); save(); return nil },
		})
	}

	fields = append(fields,
		fieldDef{Label: "Category", Help: "Generated menu category (empty = Other)", Type: ftLookup, Col: 3, Row: row + 1, Width: 16,
			Get: func() string { return dPtr.Category }, Set: func(v string) error { dPtr.Category = v; save(); return nil },
			LookupItems: func() []LookupItem {
				items := []LookupItem{{Value: "", Display: "Other (uncategorized)"}}
				for _, c := range m.configs.Server.DoorCategories {
					items = append(items, LookupItem{Value: c.Code, Display: c.Code + " - " + c.Name})
				}
				return items
			}},
		fieldDef{Label: "Description", Help: "Generated menu description (^DS)", Type: ftString, Col: 3, Row: row + 2, Width: doorTextWidth, MaxLen: doorTextMaxLen, Get: func() string { return dPtr.Description }, Set: func(v string) error { dPtr.Description = v; save(); return nil }},
		fieldDef{Label: "Hidden", Help: "Hide from the generated menu; DOOR:CODE still works", Type: ftYesNo, Col: 3, Row: row + 3, Width: 1, Get: func() string { return uitext.BoolToYN(dPtr.Hidden) }, Set: func(v string) error { dPtr.Hidden = uitext.YNToBool(v); save(); return nil }},
		fieldDef{Label: "Sort Order", Help: "Position when generated menu sort is manual", Type: ftInteger, Col: 3, Row: row + 4, Width: 6, Min: 0, Max: 999999, Get: func() string { return strconv.Itoa(dPtr.SortOrder) }, Set: func(v string) error {
			n, err := strconv.Atoi(v)
			if err != nil {
				return err
			}
			dPtr.SortOrder = n
			save()
			return nil
		}},
	)
	return fields
}
