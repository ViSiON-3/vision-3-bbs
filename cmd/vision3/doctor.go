package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/acs"
	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
	"github.com/ViSiON-3/vision-3-bbs/internal/conference"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/ftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/menu"
	"github.com/ViSiON-3/vision-3-bbs/internal/menuset"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
	"github.com/ViSiON-3/vision-3-bbs/internal/version"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

const (
	doctorReset   = "\033[0m"
	doctorBold    = "\033[1m"
	doctorCyan    = "\033[36m"
	doctorMagenta = "\033[35m"
	doctorGreen   = "\033[32m"
	doctorYellow  = "\033[33m"
	doctorRed     = "\033[31m"
	doctorDim     = "\033[90m"
	doctorRule    = "────────────────────────────────────────────────────────────────────────"
)

type doctorSeverity string

const (
	doctorOK   doctorSeverity = "ok"
	doctorWarn doctorSeverity = "warning"
	doctorFail doctorSeverity = "failure"
	doctorInfo doctorSeverity = "info"
)

type doctorCheck struct {
	Name    string         `json:"name"`
	Status  doctorSeverity `json:"status"`
	Message string         `json:"message,omitempty"`
	Fix     string         `json:"fix,omitempty"`
}

type doctorReport struct {
	Root    string        `json:"root"`
	Checks  []doctorCheck `json:"checks"`
	Fixes   []doctorFix   `json:"fixes,omitempty"`
	FixMode bool          `json:"fixMode,omitempty"`
	DryRun  bool          `json:"dryRun,omitempty"`
	Summary struct {
		Warnings int `json:"warnings"`
		Failures int `json:"failures"`
	} `json:"summary"`
}

type doctorFix struct {
	Path    string `json:"path"`
	Action  string `json:"action"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

func runDoctor(root string, jsonOutput, fix, dryRun bool, stdout, stderr io.Writer) int {
	if fix {
		rootAbs, err := filepath.Abs(root)
		if err == nil {
			root = rootAbs
		}
	}
	fixes := []doctorFix(nil)
	if fix {
		fixes = fixDoctorDirectories(root, dryRun)
		fixes = append(fixes, fixThemeOverlay(root, dryRun, time.Now())...)
		fixes = append(fixes, fixThemeColors(root, dryRun, time.Now())...)
		fixes = append(fixes, fixStrings(root, dryRun, time.Now())...)
	}
	report := inspectBoard(root)
	report.Fixes = fixes
	report.FixMode = fix
	report.DryRun = dryRun
	for _, check := range report.Checks {
		switch check.Status {
		case doctorWarn:
			report.Summary.Warnings++
		case doctorFail:
			report.Summary.Failures++
		}
	}
	// A fix that could not be made fails the run, as a failed check does.
	for _, f := range fixes {
		if f.Status == "failed" {
			report.Summary.Failures++
		}
	}

	if jsonOutput {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			_, _ = fmt.Fprintf(stderr, "vision3 doctor: %v\n", err)
			return 2
		}
	} else {
		if err := printDoctorText(stdout, report); err != nil {
			_, _ = fmt.Fprintf(stderr, "vision3 doctor: %v\n", err)
			return 2
		}
	}

	if report.Summary.Failures > 0 {
		return 2
	}
	if report.Summary.Warnings > 0 {
		return 1
	}
	return 0
}

func printDoctorText(w io.Writer, report doctorReport) error {
	output := doctorTextOutput{w: w}
	color := false
	if file, ok := w.(*os.File); ok && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" {
		color = term.IsTerminal(int(file.Fd()))
	}
	paint := func(code, value string) string {
		if !color {
			return value
		}
		return code + value + doctorReset
	}

	output.printf("  %s v%s\n",
		paint(doctorBold, "ViSiON/3 Doctor Utility"), version.Number)
	output.println(paint(doctorDim, doctorRule))
	output.printf("%s  %s\n\n", paint(doctorMagenta, "BOARD"), report.Root)
	if report.FixMode {
		label := "SAFE FIXES"
		if report.DryRun {
			label += " · PREVIEW ONLY"
		}
		output.printf("%s\n", paint(doctorCyan+doctorBold, "  "+label))
		if len(report.Fixes) == 0 {
			output.println("  No safe fixes are needed.")
		}
		for _, fix := range report.Fixes {
			status, tint := "FIXED", doctorGreen
			switch fix.Status {
			case "would-create", "would-fix":
				status, tint = "WOULD", doctorCyan
			case "skip":
				status, tint = "SKIP", doctorYellow
			case "failed":
				status, tint = "ERROR", doctorRed
			}
			output.printf("  %s  %s  %s\n", paint(tint+doctorBold, "["+status+"]"), fix.Action, fix.Path)
			if fix.Message != "" {
				output.printf("         %s\n", fix.Message)
			}
		}
		output.println()
	}

	sections := map[string][]doctorCheck{}
	sectionOrder := []string{"BOARD FILES", "CONFIGURATION", "NETWORK & MESSAGING", "SECURITY", "MENUS & DOORS", "ACCESS CONTROL"}
	for _, check := range report.Checks {
		section := doctorSection(check.Name)
		sections[section] = append(sections[section], check)
	}
	for _, section := range sectionOrder {
		checks := sections[section]
		if len(checks) == 0 {
			continue
		}
		output.printf("%s\n", paint(doctorCyan+doctorBold, "  "+section))
		for _, check := range checks {
			label, tint := "PASS", doctorGreen
			switch check.Status {
			case doctorWarn:
				label, tint = "WARN", doctorYellow
			case doctorFail:
				label, tint = "FAIL", doctorRed
			case doctorInfo:
				label, tint = "INFO", doctorCyan
			}
			output.printf("  %s  %s", paint(tint+doctorBold, "["+label+"]"), check.Name)
			if check.Message != "" {
				output.printf("  %s", check.Message)
			}
			output.println()
			if check.Fix != "" {
				output.printf("         %s %s\n", paint(doctorMagenta, "FIX →"), check.Fix)
			}
		}
		output.println()
	}

	passed := len(report.Checks) - report.Summary.Warnings - report.Summary.Failures
	output.println(paint(doctorDim, doctorRule))
	summary := fmt.Sprintf("%d passed  ·  %d warning(s)  ·  %d failure(s)", passed, report.Summary.Warnings, report.Summary.Failures)
	if report.Summary.Failures > 0 {
		output.printf("%s  %s\n", paint(doctorRed+doctorBold, "NEEDS ATTENTION"), summary)
	} else if report.Summary.Warnings > 0 {
		output.printf("%s  %s\n", paint(doctorYellow+doctorBold, "CHECK WARNINGS"), summary)
	} else {
		output.printf("%s  %s\n", paint(doctorGreen+doctorBold, "ALL CHECKS PASSED"), summary)
	}
	return output.err
}

type doctorTextOutput struct {
	w   io.Writer
	err error
}

func (o *doctorTextOutput) printf(format string, args ...any) {
	if o.err == nil {
		_, o.err = fmt.Fprintf(o.w, format, args...)
	}
}

func (o *doctorTextOutput) println(args ...any) {
	if o.err == nil {
		_, o.err = fmt.Fprintln(o.w, args...)
	}
}

var doctorDirectoryFixes = []string{
	"data/users",
	"data/logs",
	"data/msgbases",
	"data/files",
}

func fixDoctorDirectories(root string, dryRun bool) []doctorFix {
	var fixes []doctorFix
	for _, relative := range doctorDirectoryFixes {
		path := filepath.Join(root, filepath.FromSlash(relative))
		info, err := os.Stat(path)
		if err == nil {
			if !info.IsDir() {
				fixes = append(fixes, doctorFix{
					Path: relative, Action: "create directory", Status: "skip",
					Message: "a non-directory already exists at this path; inspect it manually",
				})
			}
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			fixes = append(fixes, doctorFix{Path: relative, Action: "create directory", Status: "failed", Message: err.Error()})
			continue
		}
		if dryRun {
			fixes = append(fixes, doctorFix{Path: relative, Action: "create directory (mode 0750)", Status: "would-create"})
			continue
		}
		if err := os.MkdirAll(path, 0o750); err != nil {
			fixes = append(fixes, doctorFix{Path: relative, Action: "create directory", Status: "failed", Message: err.Error()})
			continue
		}
		fixes = append(fixes, doctorFix{Path: relative, Action: "create directory (mode 0750)", Status: "fixed"})
	}
	return fixes
}

func doctorSection(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasPrefix(lower, "acs: ") || lower == "acs strings" || lower == "admin roles":
		return "ACCESS CONTROL"
	case strings.Contains(lower, ".cfg") || strings.Contains(lower, ".mnu") || strings.HasPrefix(lower, "doors") || strings.HasPrefix(lower, "menus/"):
		return "MENUS & DOORS"
	case strings.HasPrefix(lower, "ip ") || strings.Contains(lower, "permissions") || strings.Contains(lower, "qwk api") || strings.Contains(lower, "ssh host key"):
		return "SECURITY"
	case strings.Contains(lower, "ftn") || strings.Contains(lower, "binkd") || strings.Contains(lower, "qwknet") || strings.Contains(lower, "qwk network") || strings.Contains(lower, "message area") || strings.Contains(lower, "message base") || strings.Contains(lower, "file area") || strings.Contains(lower, "conference") || strings.Contains(lower, "v3net"):
		return "NETWORK & MESSAGING"
	case strings.HasPrefix(lower, "configs/"):
		return "CONFIGURATION"
	default:
		return "BOARD FILES"
	}
}

// inspectBoard collects configuration, data, and runtime readiness checks for a board.
func inspectBoard(root string) doctorReport {
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer slog.SetDefault(previousLogger)

	absRoot, err := filepath.Abs(root)
	if err == nil {
		root = absRoot
	}
	report := doctorReport{Root: root}
	add := func(name string, status doctorSeverity, message, fix string) {
		report.Checks = append(report.Checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	}

	for _, preflight := range collectPreflightResults(root) {
		if preflight.name == themeCheckName {
			continue // the theme check below reports it, with its own fix
		}
		status := doctorOK
		fix := ""
		if !preflight.ok {
			status = doctorWarn
			fix = "Run the platform setup script or restore the missing path."
			if preflight.critical {
				status = doctorFail
			}
		}
		add(preflight.name, status, preflight.message, fix)
	}

	configDir := filepath.Join(root, "configs")
	jsonFiles, err := filepath.Glob(filepath.Join(configDir, "*.json"))
	if err != nil {
		add("configs/*.json", doctorFail, err.Error(), "Check the configuration directory path.")
	} else {
		sort.Strings(jsonFiles)
		for _, path := range jsonFiles {
			name := filepath.ToSlash(filepath.Join("configs", filepath.Base(path)))
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				add(name, doctorFail, readErr.Error(), "Check file permissions and restore the file if missing.")
				continue
			}
			if !json.Valid(data) {
				add(name, doctorFail, jsonLocationError(data), "Fix the JSON syntax at the reported line and column.")
				continue
			}
			add(name, doctorOK, "parses", "")
		}
	}

	serverCfg, serverErr := config.LoadServerConfig(configDir)
	if serverErr != nil {
		message := jsonFileError(filepath.Join(configDir, "config.json"), &config.ServerConfig{}, serverErr)
		message = "configs/config.json: " + message
		add("configs/config.json", doctorFail, message, "Fix the server configuration JSON and values.")
	} else {
		checkUnknownTopLevelKeys(filepath.Join(configDir, "config.json"), reflect.TypeOf(config.ServerConfig{}), add)
		for _, p := range serverCfg.ScriptNetwork.Problems() {
			add("Script networking", doctorWarn, "scriptNetwork: "+p.Text+"; using "+p.Using,
				"Correct "+p.Setting+" in config.json, or in ./config under System Setup, Script Networking.")
		}
		if serverCfg.QWKAPI.Enabled {
			status := doctorWarn
			message := fmt.Sprintf("QWK API is enabled on %s; this feature is experimental", serverCfg.QWKAPI.ListenAddr())
			if serverCfg.QWKAPI.Host == "" || serverCfg.QWKAPI.Host == "0.0.0.0" || serverCfg.QWKAPI.Host == "::" {
				message += " and is bound to all interfaces"
			}
			if serverCfg.QWKAPI.CertFile == "" || serverCfg.QWKAPI.KeyFile == "" {
				message += " with an automatically generated self-signed certificate"
			}
			add("QWK API", status, message, "Disable qwkAPI.enabled unless you intend to expose this experimental API.")
		}
	}

	ftnCfg, ftnErr := config.LoadFTNConfig(configDir)
	if ftnErr != nil {
		message := jsonFileError(filepath.Join(configDir, "ftn.json"), &config.FTNConfig{}, ftnErr)
		message = "configs/ftn.json: " + message
		add("configs/ftn.json", doctorFail, message, "Fix the FTN configuration JSON and values.")
	} else {
		checkUnknownTopLevelKeys(filepath.Join(configDir, "ftn.json"), reflect.TypeOf(config.FTNConfig{}), add)
		ftnCfg.ResolvePaths(root)
		if err := config.ValidateFTNConfig(ftnCfg); err != nil {
			add("FTN configuration", doctorWarn, err.Error(), "Correct the FTN settings shown in the error.")
		} else {
			add("FTN configuration", doctorOK, "passes existing FTN validation", "")
		}
	}

	checkStringsKeys(configDir, add)
	checkAreasAndConferences(configDir, root, ftnCfg, add)
	checkSponsors(configDir, root, add)
	checkFileSponsors(configDir, root, add)
	checkUserIDMark(root, add)
	checkRetiredHandles(root, add)
	checkHandleCollisions(root, add)
	checkQWKNet(configDir, serverCfg, serverErr, root, add)
	checkV3Net(configDir, root, add)
	checkFTNRuntime(ftnCfg, root, add)
	if serverErr == nil {
		checkIPLists(serverCfg, root, add)
		checkUserAndSecurity(configDir, root, serverCfg, add)
		checkBadUserNames(configDir, add, serverCfg)
	}
	// The menu set of the selected theme. An unusable selection is a
	// failure, as it is at startup, and leaves no menu set to check.
	if menuRoot, themeName, err := config.SelectedMenuSet(root, configDir); err != nil {
		if serverErr == nil { // an unreadable config.json is already reported
			add("theme", doctorFail, err.Error(),
				fmt.Sprintf("Set theme.name in configs/config.json to a directory under menus/, or remove it to run the default theme (%s). The server will not start until then.", menuset.DefaultTheme))
		}
	} else {
		add("theme", doctorOK, fmt.Sprintf("%s (menus/%s)", themeName, themeName), "")
		checkMenuFiles(menuRoot, configDir, add)
		checkChatScreens(menuRoot, add)
		checkThemeOverlay(menuRoot, add)
		checkThemeOverlayColors(menuRoot, configDir, add)
		checkRetiredScreenBars(menuRoot, add)
	}
	checkDoors(configDir, root, add)
	checkACSStrings(root, add)
	checkRoles(root, add)
	checkWritablePaths(root, add)
	return report
}

func checkFTNRuntime(cfg config.FTNConfig, root string, add func(string, doctorSeverity, string, string)) {
	networks := make([]string, 0, len(cfg.Networks))
	for network := range cfg.Networks {
		networks = append(networks, network)
	}
	sort.Strings(networks)
	for _, network := range networks {
		networkCfg := cfg.Networks[network]
		if strings.TrimSpace(networkCfg.OwnAddress) == "" {
			add("FTN addresses", doctorWarn, fmt.Sprintf("network %q has no own_address", network), "Set this network's own_address in configs/ftn.json.")
		} else if err := ftn.ValidateAddress(networkCfg.OwnAddress); err != nil {
			add("FTN addresses", doctorWarn, fmt.Sprintf("network %q has invalid own_address %q: %v", network, networkCfg.OwnAddress, err), "Use a valid FTN address such as 21:1/100.")
		}
		seenLinks := map[string]bool{}
		for i, link := range networkCfg.Links {
			where := fmt.Sprintf("network %q link %d", network, i+1)
			address := strings.TrimSpace(link.Address)
			if address == "" {
				add("FTN links", doctorWarn, where+" has no address", "Set the hub's FTN address in configs/ftn.json.")
				continue
			}
			if err := ftn.ValidateAddress(address); err != nil {
				add("FTN links", doctorWarn, fmt.Sprintf("%s has invalid address %q: %v", where, address, err), "Use a valid FTN address such as 21:1/100.")
			}
			key := strings.ToLower(address)
			if seenLinks[key] {
				add("FTN links", doctorWarn, fmt.Sprintf("network %q lists link address %q more than once", network, address), "Keep one link entry per FTN address.")
			} else {
				seenLinks[key] = true
			}
			if link.Hostname != "" && (link.Port < 0 || link.Port > 65535) {
				add("FTN links", doctorWarn, fmt.Sprintf("%s has invalid BinkP port %d", where, link.Port), "Use a port from 1 to 65535, or leave it blank for the default.")
			}
			if fam, ok := config.NormalizeIPFamily(link.IPFamily); !ok {
				add("FTN links", doctorWarn, fmt.Sprintf("%s has unsupported ip_family %q", where, link.IPFamily), "Use ipv4, ipv6, or leave ip_family empty for automatic selection.")
			} else if link.Hostname != "" {
				if err := config.ValidateLinkIPFamily(link.Hostname, fam); err != nil {
					add("FTN links", doctorWarn, fmt.Sprintf("%s: %v", where, err), "Match ip_family to the address family of the configured host.")
				}
			}
		}
	}
	if cfg.Binkd.Enabled {
		binkdPath := cfg.Binkd.BinaryPath
		if !filepath.IsAbs(binkdPath) {
			binkdPath = filepath.Join(root, binkdPath)
		}
		info, err := os.Stat(binkdPath)
		if err != nil {
			add("binkd binary", doctorWarn, fmt.Sprintf("not found at %s", binkdPath), "Install binkd or correct binkd.binary_path in configs/ftn.json.")
		} else if !info.Mode().IsRegular() {
			add("binkd binary", doctorWarn, fmt.Sprintf("%s is not a regular file", binkdPath), "Point binkd.binary_path at the binkd executable.")
		} else if runtime.GOOS != "windows" && info.Mode()&0111 == 0 {
			add("binkd binary", doctorWarn, fmt.Sprintf("%s is not executable", binkdPath), "Make the binkd binary executable or correct binkd.binary_path.")
		} else {
			add("binkd binary", doctorOK, binkdPath, "")
		}
	}
	confPath := filepath.Join(root, "data", "ftn", "binkd.conf")
	data, err := os.ReadFile(confPath)
	if err != nil {
		if len(cfg.Networks) > 0 || cfg.Binkd.Enabled {
			add("binkd.conf", doctorWarn, fmt.Sprintf("cannot read %s: %v", confPath, err), "Run the FTN Setup Wizard or restore data/ftn/binkd.conf.")
		}
	} else if ftn.HasPlaceholders(string(data), root) {
		add("binkd.conf", doctorWarn, "still contains template placeholders", "Run the FTN Setup Wizard and fill in the network's identity and link settings.")
	} else {
		add("binkd.conf", doctorOK, "contains no template placeholders", "")
		checkBinkdAgreement(string(data), cfg, root, add)
	}
}

func checkBinkdAgreement(contents string, cfg config.FTNConfig, root string, add func(string, doctorSeverity, string, string)) {
	addresses, nodes, domains := map[string]string{}, map[string]string{}, map[string]string{}
	inbound, insecureInbound := "", ""
	for _, line := range strings.Split(contents, "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "address":
			if len(fields) >= 2 {
				addresses[strings.ToLower(fields[1])] = fields[1]
			}
		case "node":
			if len(fields) >= 2 {
				nodes[strings.ToLower(fields[1])] = strings.Join(fields[2:], " ")
			}
		case "domain":
			if len(fields) >= 3 {
				domains[strings.ToLower(fields[1])] = fields[2]
			}
		case "inbound":
			inbound = fields[1]
		case "inbound-nonsecure":
			insecureInbound = fields[1]
		}
	}
	issues := 0
	expectedAddresses, expectedNodes, expectedDomains := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for network, netCfg := range cfg.Networks {
		if addr := strings.TrimSpace(netCfg.OwnAddress); addr != "" {
			key := strings.ToLower(addr + "@" + network)
			expectedAddresses[key] = true
			expectedDomains[strings.ToLower(network)] = true
			if _, ok := addresses[key]; !ok {
				add("binkd.conf agreement", doctorWarn, fmt.Sprintf("network %q own_address %q is missing from binkd.conf address directives", network, addr), "Run the FTN setup wizard to synchronize data/ftn/binkd.conf.")
				issues++
			}
		}
		if expected := cfg.BinkdOutboundFor(network); expected != "" {
			if got, ok := domains[strings.ToLower(network)]; !ok || !samePath(resolveFromRoot(root, got), expected) {
				add("binkd.conf agreement", doctorWarn, fmt.Sprintf("network %q domain outbound path does not match configs/ftn.json (binkd.conf: %q, config: %q)", network, got, expected), "Run the FTN setup wizard to synchronize domain outbound paths.")
				issues++
			}
		}
		for _, link := range netCfg.Links {
			if strings.TrimSpace(link.Address) == "" {
				continue
			}
			if strings.TrimSpace(link.PacketPassword) == "" {
				add("FTN packet password", doctorWarn, fmt.Sprintf("network %q link %q has no packet password", network, link.Address), "Confirm the hub permits passwordless packets, or configure packet_password from the hub operator.")
				issues++
			}
			key := strings.ToLower(strings.TrimSpace(link.Address) + "@" + network)
			if link.HostPort() != "" {
				expectedNodes[key] = true
			}
			args, ok := nodes[key]
			if link.HostPort() == "" {
				continue
			}
			if !ok {
				add("binkd.conf agreement", doctorWarn, fmt.Sprintf("network %q link %q has no matching node directive", network, link.Address), "Run the FTN setup wizard to synchronize link nodes.")
				issues++
				continue
			}
			fields := strings.Fields(args)
			if link.Hostname != "" && len(fields) >= 2 && !strings.EqualFold(fields[len(fields)-2], link.HostPort()) {
				// Node syntax may include an address-family option before host:port.
				add("binkd.conf agreement", doctorWarn, fmt.Sprintf("link %q node host/port %q does not match configs/ftn.json %q", link.Address, fields[len(fields)-2], link.HostPort()), "Run the FTN setup wizard to synchronize BinkP host settings.")
				issues++
			}
			wantPassword := link.SessionPassword
			if wantPassword == "" {
				wantPassword = "-"
			}
			if len(fields) == 0 || fields[len(fields)-1] != wantPassword {
				add("binkd.conf agreement", doctorWarn, fmt.Sprintf("link %q node session password does not match configs/ftn.json", link.Address), "Synchronize the BinkP session password in the FTN setup wizard; the packet password is separate.")
				issues++
			}
		}
	}
	for key := range addresses {
		if !expectedAddresses[key] {
			add("binkd.conf agreement", doctorWarn, fmt.Sprintf("binkd.conf address %q has no matching own_address in configs/ftn.json", addresses[key]), "Remove the stale address or restore the matching FTN network configuration.")
			issues++
		}
	}
	for key := range nodes {
		if !expectedNodes[key] {
			add("binkd.conf agreement", doctorWarn, fmt.Sprintf("binkd.conf node %q has no matching link in configs/ftn.json", key), "Remove the stale node directive or restore the matching link configuration.")
			issues++
		}
	}
	for key := range domains {
		if !expectedDomains[key] {
			add("binkd.conf agreement", doctorWarn, fmt.Sprintf("binkd.conf domain %q has no matching FTN network", key), "Remove the stale domain or restore the matching FTN network configuration.")
			issues++
		}
	}
	wantSecure := filepath.Join(root, "data", "ftn", "secure_in")
	if cfg.SecureInboundPath != "" {
		wantSecure = cfg.SecureInboundPath
	}
	wantInbound := cfg.InboundPath
	if got := strings.TrimSpace(inbound); got == "" {
		add("binkd.conf agreement", doctorWarn, "binkd.conf is missing the inbound directive", "Run the FTN setup wizard to restore inbound paths.")
		issues++
	} else if !samePath(resolveFromRoot(root, got), wantSecure) {
		add("binkd.conf agreement", doctorWarn, fmt.Sprintf("inbound path %q does not match configured secure inbound path %q", got, wantSecure), "Run the FTN setup wizard to synchronize inbound paths.")
		issues++
	}
	if wantInbound != "" && strings.TrimSpace(insecureInbound) == "" {
		add("binkd.conf agreement", doctorWarn, "binkd.conf is missing the inbound-nonsecure directive", "Run the FTN setup wizard to restore inbound paths.")
		issues++
	} else if got := strings.TrimSpace(insecureInbound); got != "" && wantInbound != "" && !samePath(resolveFromRoot(root, got), wantInbound) {
		add("binkd.conf agreement", doctorWarn, fmt.Sprintf("inbound-nonsecure path %q does not match configured inbound path %q", got, wantInbound), "Run the FTN setup wizard to synchronize inbound paths.")
		issues++
	}
	if issues == 0 {
		add("binkd.conf agreement", doctorOK, "addresses, links, passwords, and configured paths agree", "")
	}
}

func checkIPLists(cfg config.ServerConfig, root string, add func(string, doctorSeverity, string, string)) {
	for _, item := range []struct{ name, path string }{
		{name: "IP blocklist", path: cfg.IPBlocklistPath},
		{name: "IP allowlist", path: cfg.IPAllowlistPath},
	} {
		if strings.TrimSpace(item.path) == "" {
			continue
		}
		path := resolveFromRoot(root, item.path)
		data, err := os.ReadFile(path)
		if err != nil {
			add(item.name, doctorWarn, fmt.Sprintf("cannot read %s: %v", path, err), "Restore the configured IP list or clear its path in config.json.")
			continue
		}
		invalid := 0
		for i, line := range strings.Split(string(data), "\n") {
			// Same rule as LoadIPList: # starts a comment, even after an entry,
			// which is how AppendToBlocklist writes an auto-block.
			line, _, _ = strings.Cut(line, "#")
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if strings.Contains(line, "/") {
				if _, _, err := net.ParseCIDR(line); err != nil {
					add(item.name, doctorWarn, fmt.Sprintf("%s:%d has invalid CIDR %q", path, i+1, line), "Correct or remove the invalid address range.")
					invalid++
				}
			} else if net.ParseIP(line) == nil {
				add(item.name, doctorWarn, fmt.Sprintf("%s:%d has invalid IP address %q", path, i+1, line), "Correct or remove the invalid address.")
				invalid++
			}
		}
		if invalid == 0 {
			add(item.name, doctorOK, fmt.Sprintf("%s parses", path), "")
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	sshPath := filepath.Join(root, "configs", "ssh_host_rsa_key")
	if info, err := os.Stat(sshPath); err == nil && info.Mode().Perm()&0o077 != 0 {
		add("SSH host key permissions", doctorWarn, fmt.Sprintf("%s is accessible by group or other users (%04o)", sshPath, info.Mode().Perm()), "Restrict the host key to its owner, for example chmod 600 configs/ssh_host_rsa_key.")
	}
	for _, file := range []string{"ftn.json", "doors.json", "qwknet.json"} {
		path := filepath.Join(root, "configs", file)
		if info, err := os.Stat(path); err == nil && info.Mode().Perm()&0o004 != 0 {
			add(filepath.ToSlash(filepath.Join("configs", file))+" permissions", doctorWarn, "file is readable by all local users and may contain network credentials", "Restrict file permissions to the BBS operator, for example chmod 600 "+filepath.ToSlash(filepath.Join("configs", file))+".")
		}
	}
}

func checkUserAndSecurity(configDir, root string, cfg config.ServerConfig, add func(string, doctorSeverity, string, string)) {
	if cfg.SysOpLevel <= cfg.CoSysOpLevel {
		add("ACS access levels", doctorWarn, fmt.Sprintf("sysOpLevel %d should be higher than coSysOpLevel %d; SYSOP and COSYSOP will overlap", cfg.SysOpLevel, cfg.CoSysOpLevel), "Set sysOpLevel above coSysOpLevel in configs/config.json.")
	} else {
		add("ACS access levels", doctorOK, fmt.Sprintf("SYSOP uses level %d and COSYSOP uses level %d", cfg.SysOpLevel, cfg.CoSysOpLevel), "")
	}
	if cfg.AllowNewUsers {
		add("new user settings", doctorInfo, fmt.Sprintf("signups are enabled at level %d; regular users are level %d; logon threshold is %d; auto-validation is %t", cfg.NewUserLevel, cfg.RegularUserLevel, cfg.LogonLevel, cfg.AutoValidateNewUsers), "Confirm these levels and the validation policy match your signup workflow.")
		if cfg.NewUserLevel < cfg.LogonLevel {
			add("new user settings", doctorWarn, fmt.Sprintf("new users start at level %d, below the logon threshold %d", cfg.NewUserLevel, cfg.LogonLevel), "Raise newUserLevel or lower logonLevel if new signups should be able to log in immediately.")
		}
	} else {
		add("new user settings", doctorInfo, "new signups are disabled", "Enable allowNewUsers when you are ready to accept registrations.")
	}
	checkInfoFormSetup(configDir, root, cfg, add)
	checkDefaultSysopPassword(root, cfg, add)
	checkUserCreationDates(root, add)
}

// checkUserCreationDates lists the users with no sign-up date. The ACS term
// AGE counts days from it, and without one any string with AGE in it fails
// as a whole for that user, which a sysop wouldn't otherwise see. It is a
// warning when one of the board's ACS strings uses AGE, and a note when none
// does. Deleted users are left out.
func checkUserCreationDates(root string, add func(string, doctorSeverity, string, string)) {
	data, err := os.ReadFile(filepath.Join(root, "data", "users", "users.json"))
	if err != nil {
		return
	}
	var users []struct {
		ID          int       `json:"id"`
		Handle      string    `json:"handle"`
		CreatedAt   time.Time `json:"createdAt"`
		DeletedUser bool      `json:"deletedUser"`
	}
	if err := json.Unmarshal(data, &users); err != nil {
		add("user sign-up dates", doctorWarn, "data/users/users.json can't be read: "+jsonErrorLocation(data, err),
			"Repair data/users/users.json while the BBS is stopped; a createdAt must be a full RFC 3339 time such as 2026-01-02T03:04:05Z.")
		return
	}
	var missing []string
	for _, u := range users {
		if u.CreatedAt.IsZero() && !u.DeletedUser {
			missing = append(missing, fmt.Sprintf("%s (#%d)", u.Handle, u.ID))
		}
	}
	if len(missing) == 0 {
		add("user sign-up dates", doctorOK, "every user has a sign-up date, so the ACS term AGE can count from it", "")
		return
	}
	const shown = 10
	list := strings.Join(missing[:min(len(missing), shown)], ", ")
	if len(missing) > shown {
		list += fmt.Sprintf(" and %d more", len(missing)-shown)
	}
	var usedIn []string
	for _, src := range collectACSSources(root) {
		if e := acs.Parse(src.ACS); e.Valid() && e.UsesAge() {
			usedIn = append(usedIn, src.File+" "+src.Record+" "+src.Field)
		}
	}
	if len(usedIn) == 0 {
		add("user sign-up dates", doctorInfo, fmt.Sprintf("%d user(s) have no sign-up date, so any ACS string with AGE in it would fail as a whole for them; none uses AGE now: %s", len(missing), list),
			"Set createdAt for them in data/users/users.json while the BBS is stopped before an ACS string uses AGE.")
		return
	}
	add("user sign-up dates", doctorWarn, fmt.Sprintf("%d user(s) have no sign-up date, so every ACS string with AGE in it fails as a whole for them, whatever its other parts say (used in %s): %s", len(missing), strings.Join(usedIn, ", "), list),
		"Set createdAt for them in data/users/users.json while the BBS is stopped.")
}

// checkBadUserNames validates and counts rules in the configured bad-name list.
// Omitting configs uses the default list path under configDir.
func checkBadUserNames(configDir string, add func(string, doctorSeverity, string, string), configs ...config.ServerConfig) {
	cfg := config.ServerConfig{}
	if len(configs) > 0 {
		cfg = configs[0]
	}
	path := cfg.BadUsersFile(configDir)
	if _, err := config.MatchBadUserName(path, ""); err != nil {
		add("bad user names", doctorWarn, fmt.Sprintf("%s is missing, unreadable or invalid: %v", path, err), "Repair the bad user names list; signups retain their existing checks until repaired.")
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		add("bad user names", doctorWarn, fmt.Sprintf("configs/badusers.txt is missing or unreadable: %v", err), "Restore configs/badusers.txt; the companion signup check uses it to block reserved handles.")
		return
	}
	count := 0
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		count++
	}
	if count == 0 {
		add("bad user names", doctorWarn, fmt.Sprintf("%s has no blocked names", path), "Add at least one reserved handle pattern, one per line.")
		return
	}
	add("bad user names", doctorOK, fmt.Sprintf("%s contains %d blocked name pattern(s)", path, count), "")
}

func checkInfoFormSetup(configDir, root string, cfg config.ServerConfig, add func(string, doctorSeverity, string, string)) {
	path := filepath.Join(root, "data", "infoforms", "config.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if cfg.UseNUV && cfg.NUVForm > 0 {
			add("InfoForms", doctorWarn, fmt.Sprintf("NUV displays form %d but %s is missing", cfg.NUVForm, filepath.ToSlash(filepath.Join("data", "infoforms", "templates", fmt.Sprintf("form_%d.txt", cfg.NUVForm)))), "Restore that InfoForm template or set nuvForm to 0 in configs/config.json.")
		}
		return
	}
	if err != nil {
		add("InfoForms", doctorWarn, "cannot read data/infoforms/config.json: "+err.Error(), "Check the file permissions and restore the InfoForms configuration if needed.")
		return
	}
	var formCfg menu.InfoFormConfig
	if err := json.Unmarshal(data, &formCfg); err != nil {
		add("InfoForms", doctorFail, "data/infoforms/config.json: "+jsonErrorLocation(data, err), "Fix the InfoForms configuration JSON.")
		return
	}
	requiredByLogin := false
	sequence, loginErr := config.LoadLoginSequence(configDir)
	if loginErr == nil {
		for _, item := range sequence {
			if strings.EqualFold(item.Command, "INFOFORMREQUIRED") {
				requiredByLogin = true
			}
		}
	}
	issues := 0
	forms := strings.TrimSpace(formCfg.RequiredForms)
	if forms != "" && !requiredByLogin {
		add("InfoForms", doctorWarn, "required_forms is set but login.json does not run INFOFORMREQUIRED", "Add INFOFORMREQUIRED to configs/login.json if users must complete these forms during login.")
		issues++
	}
	checked := map[int]bool{}
	for _, r := range forms {
		if r < '1' || r > '5' {
			add("InfoForms", doctorWarn, fmt.Sprintf("required_forms contains invalid form number %q", r), "Use only form numbers 1 through 5 in data/infoforms/config.json.")
			issues++
			continue
		}
		n := int(r - '0')
		if checked[n] {
			continue
		}
		checked[n] = true
		template := filepath.Join(root, "data", "infoforms", "templates", fmt.Sprintf("form_%d.txt", n))
		if info, statErr := os.Stat(template); statErr != nil || !info.Mode().IsRegular() {
			add("InfoForms", doctorWarn, fmt.Sprintf("required form %d template is missing: %s", n, template), "Restore or create the required form template.")
			issues++
		}
	}
	if cfg.UseNUV && cfg.NUVForm > 0 {
		template := filepath.Join(root, "data", "infoforms", "templates", fmt.Sprintf("form_%d.txt", cfg.NUVForm))
		if cfg.NUVForm > 5 {
			add("InfoForms", doctorWarn, fmt.Sprintf("nuvForm %d is outside the supported range 1–5", cfg.NUVForm), "Set nuvForm to a form number from 1 through 5, or 0 to disable.")
			issues++
		} else if _, statErr := os.Stat(template); statErr != nil {
			add("InfoForms", doctorWarn, fmt.Sprintf("NUV form template is missing: %s", template), "Restore the selected InfoForm template or disable NUV form display.")
			issues++
		}
	}
	if issues == 0 && (forms != "" || (cfg.UseNUV && cfg.NUVForm > 0)) {
		add("InfoForms", doctorOK, "configured required and NUV forms have templates", "")
	}
}

func checkDefaultSysopPassword(root string, cfg config.ServerConfig, add func(string, doctorSeverity, string, string)) {
	path := filepath.Join(root, "data", "users", "users.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var users []struct {
		Handle       string `json:"handle"`
		AccessLevel  int    `json:"accessLevel"`
		PasswordHash string `json:"passwordHash"`
	}
	if json.Unmarshal(data, &users) != nil {
		return
	}
	for _, u := range users {
		if u.AccessLevel < cfg.SysOpLevel || !strings.EqualFold(strings.TrimSpace(u.Handle), "Felonius") {
			continue
		}
		if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte("password")) == nil {
			add("default sysop credentials", doctorWarn, "Felonius still uses the published default password", "Log in and change the password, or update the account with ./ue.")
			return
		}
	}
	add("default sysop credentials", doctorOK, "no published default sysop password detected", "")
}

// checkChatScreens loads every chat screen in the menu set (cfg/NAME.json
// with ansi/NAME.ANS) the way split-screen chat would, so a layout that
// would make chat fall back to the built-in screen is reported here instead
// of in the log during a chat. It also checks the default screen theme.json
// names exists, or that random has a screen to pick.
func checkChatScreens(menuRoot string, add func(string, doctorSeverity, string, string)) {
	menuSet := menuset.FromPath(menuRoot)
	names := menu.ChatScreens(menuSet)
	setName := filepath.Base(menuRoot)
	bad := 0
	for _, name := range names {
		rel := filepath.ToSlash(filepath.Join("menus", setName, "cfg", name+".json"))
		if err := menu.CheckChatScreen(menuSet, name); err != nil {
			bad++
			add(rel, doctorFail, err.Error(), fmt.Sprintf("Fix the layout or add the ansi/%s.ANS art it needs; chat uses the built-in layout until then.", name))
		}
	}
	if len(names) > 0 && bad == 0 {
		add("chat screens", doctorOK, fmt.Sprintf("%d chat screen(s) load", len(names)), "")
	}
	theme, err := config.LoadThemeConfig(menuRoot)
	if err != nil {
		add("theme.json", doctorFail, fmt.Sprintf("cannot load theme.json: %v", err), "Fix the JSON in theme.json; the board runs on the default theme until then.")
		return
	}
	def := theme.SysopChatScreen
	if strings.EqualFold(def, menu.ChatScreenRandom) {
		if len(names)-bad == 0 {
			add("theme.json", doctorWarn, "sysopChatScreen is random but no chat screen loads; chat uses the built-in layout",
				"Add a chat screen to the menu set, or set sysopChatScreen to \"\" for the built-in layout.")
		}
		return
	}
	if def == "" || strings.EqualFold(def, menu.ChatScreenBuiltin) || slices.Contains(names, def) {
		return
	}
	add("theme.json", doctorWarn, fmt.Sprintf("sysopChatScreen %q has no cfg/%s.json; chat uses the built-in layout", def, def),
		"Create the screen, or set sysopChatScreen to one that exists or to \"\" for the built-in layout.")
}

// checkThemeOverlay notes the keys of an overlay theme.json
// (menus.d/<theme>/theme.json) that only repeat what the shipped theme
// gives, as the config editor used to write when it copied the whole file.
// The overlay is merged over the shipped theme.json key by key, so those
// keys change nothing today, but they pin the board to today's value when
// a later theme changes it. doctor --fix removes them.
func checkThemeOverlay(menuRoot string, add func(string, doctorSeverity, string, string)) {
	keys, total, err := redundantThemeOverlay(menuRoot)
	if err != nil || len(keys) == 0 {
		return // an unreadable theme.json is reported by the theme load
	}
	rel := themeOverlayRel(menuRoot)
	if len(keys) == total {
		add(rel, doctorInfo, "only repeats the shipped theme's values, so it pins them if a later theme changes one",
			"Run ./vision3 doctor --fix to remove it (backed up first). Set the board's own colours under Theme in ./config, which saves them to config.json.")
		return
	}
	add(rel, doctorInfo,
		fmt.Sprintf("%d of %d keys only repeat the shipped theme's values, so they pin them if a later theme changes one: %s", len(keys), total, strings.Join(keys, ", ")),
		"Run ./vision3 doctor --fix to remove those keys (the file is backed up first). The rest stay.")
}

// redundantThemeOverlay returns the overlay theme.json's redundant keys
// and how many keys it has.
func redundantThemeOverlay(menuRoot string) (keys []string, total int, err error) {
	return config.RedundantThemeOverlayKeys(menuRoot)
}

func themeOverlayRel(menuRoot string) string {
	return filepath.ToSlash(filepath.Join("menus.d", filepath.Base(menuRoot), "theme.json"))
}

// checkThemeOverlayColors notes the colours an overlay theme.json sets
// that theme.colors could hold instead, which doctor --fix moves there.
func checkThemeOverlayColors(menuRoot, configDir string, add func(string, doctorSeverity, string, string)) {
	board, err := config.BoardColorsFromConfigDir(configDir)
	if err != nil {
		return // reported by the config.json check
	}
	move, err := config.PlanThemeColorMove(menuRoot, board)
	if err != nil || len(move.Moved) == 0 {
		return
	}
	add(themeOverlayRel(menuRoot), doctorInfo,
		fmt.Sprintf("sets %d colour(s) of its own, which apply to this theme only: %s", len(move.Moved), strings.Join(move.Moved, ", ")),
		"Run ./vision3 doctor --fix to move them to config.json theme.colors, where ./config edits them (both files are backed up first; add --dry-run to preview). Board colours apply whatever theme is selected.")
}

// fixThemeColors moves the colours of the selected theme's overlay
// theme.json into config.json's theme.colors, after copying both files to
// data/backups. config.json is written first, so the board looks the same
// if the overlay cannot then be trimmed.
func fixThemeColors(root string, dryRun bool, now time.Time) []doctorFix {
	configDir := filepath.Join(root, "configs")
	menuRoot, themeName, err := config.SelectedMenuSet(root, configDir)
	if err != nil {
		return nil // reported by the theme check
	}
	rel := themeOverlayRel(menuRoot)
	fail := func(action string, err error) []doctorFix {
		return []doctorFix{{Path: rel, Action: action, Status: "failed", Message: err.Error()}}
	}
	board, err := config.BoardColorsFromConfigDir(configDir)
	if err != nil {
		return fail("move colours to config.json theme.colors", err)
	}
	move, err := config.PlanThemeColorMove(menuRoot, board)
	if err != nil {
		return fail("move colours to config.json theme.colors", err)
	}
	if move.Empty() {
		return nil
	}
	action := themeColorMoveAction(move)
	if dryRun {
		return []doctorFix{{Path: rel, Action: action, Status: "would-fix"}}
	}

	var backups []string
	if len(move.Moved) > 0 {
		path := filepath.Join(configDir, "config.json")
		switch _, statErr := os.Stat(path); {
		case statErr == nil:
			b, err := backupForDoctor(root, path, "config.json", now)
			if err != nil {
				return fail(action, err)
			}
			backups = append(backups, b)
		case !errors.Is(statErr, fs.ErrNotExist):
			return fail(action, statErr)
		}
	}
	overlay := menuset.FromPath(menuRoot).Path(menuset.LayerOverlay, "theme.json")
	b, err := backupForDoctor(root, overlay, fmt.Sprintf("menus.d-%s-theme.json", themeName), now)
	if err != nil {
		return fail(action, err)
	}
	backups = append(backups, b)

	if err := config.CheckThemeColorMove(menuRoot, move); err != nil {
		return fail(action, err)
	}
	if len(move.Moved) > 0 {
		_, err = config.UpdateServerConfig(configDir, func(cfg *config.ServerConfig) error {
			if cfg.Theme.Colors != board {
				return fmt.Errorf("config.json theme.colors changed while doctor ran; run it again")
			}
			cfg.Theme.Colors = move.Board
			return nil
		})
		if err != nil {
			return fail(action, err)
		}
	}
	if err := config.ApplyThemeColorMove(menuRoot, move); err != nil {
		return fail(action, err)
	}
	return []doctorFix{{Path: rel, Action: action, Status: "fixed", Message: "backup: " + strings.Join(backups, ", ")}}
}

// themeColorMoveAction describes a move for the fix report.
func themeColorMoveAction(move config.ThemeColorMove) string {
	var parts []string
	if len(move.Moved) > 0 {
		parts = append(parts, "move "+strings.Join(move.Moved, ", ")+" to config.json theme.colors")
	}
	if len(move.Overlay) == 0 {
		parts = append(parts, "remove the file (nothing is left)")
	} else if len(move.Removed) > 0 {
		parts = append(parts, "remove "+strings.Join(move.Removed, ", ")+" from it")
	}
	if len(move.Kept) > 0 {
		parts = append(parts, "keep "+strings.Join(move.Kept, ", ")+" (theme.colors already sets them)")
	}
	return strings.Join(parts, "; ")
}

// doctorBackupDir is where doctor --fix copies a file before changing it.
const doctorBackupDir = "data/backups"

// fixThemeOverlay removes the redundant keys of the selected theme's
// overlay theme.json, after copying the file to data/backups.
func fixThemeOverlay(root string, dryRun bool, now time.Time) []doctorFix {
	menuRoot, themeName, err := config.SelectedMenuSet(root, filepath.Join(root, "configs"))
	if err != nil {
		return nil // reported by the theme check
	}
	keys, total, err := redundantThemeOverlay(menuRoot)
	if err != nil || len(keys) == 0 {
		return nil
	}
	rel := themeOverlayRel(menuRoot)
	action := fmt.Sprintf("remove %d key(s) that repeat the shipped theme: %s", len(keys), strings.Join(keys, ", "))
	if len(keys) == total {
		action = "remove (it only repeats the shipped theme)"
	}
	if dryRun {
		return []doctorFix{{Path: rel, Action: action, Status: "would-fix"}}
	}
	path := menuset.FromPath(menuRoot).Path(menuset.LayerOverlay, "theme.json")
	backup, err := backupForDoctor(root, path, fmt.Sprintf("menus.d-%s-theme.json", themeName), now)
	if err == nil {
		err = config.TrimThemeOverlay(menuRoot, keys)
	}
	if err != nil {
		return []doctorFix{{Path: rel, Action: action, Status: "failed", Message: err.Error()}}
	}
	return []doctorFix{{Path: rel, Action: action, Status: "fixed", Message: "backup: " + backup}}
}

// backupForDoctor copies src to data/backups/<name>.<date>-<time>, never
// over an existing backup, and returns the backup's path relative to root.
func backupForDoctor(root, src, name string, now time.Time) (string, error) {
	data, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, filepath.FromSlash(doctorBackupDir))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	base := name + "." + now.Format("20060102-150405")
	for i := 1; ; i++ {
		file := base
		if i > 1 {
			file = fmt.Sprintf("%s-%d", base, i)
		}
		path := filepath.Join(dir, file)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(data)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return "", err
		}
		return filepath.ToSlash(filepath.Join(doctorBackupDir, file)), nil
	}
}

// retiredScreenBars are the highlight BARs the stock theme shipped until
// the lightbar roles made them redundant (#1079): each only repeated the
// shared highlight, colour 31 over regular 7.
var retiredScreenBars = []string{"FILELISTHI", "MSGAREAHI", "MSGCONFHI"}

// retiredFileListCmdBar is the records of the FILELISTCMD.BAR the stock
// theme shipped until #1092: the file list's built-in commands, in colours
// 31 and 7. Without the file the BBS builds the same commands in the
// lightbar colours.
var retiredFileListCmdBar = []string{
	"0,0,31,7, ,mark,Mark",
	"0,0,31,7,i,info,Info",
	"0,0,31,7,v,view,View",
	"0,0,31,7,d,download,Download",
	"0,0,31,7,u,upload,Upload",
	"0,0,31,7,q,quit,Quit",
}

// checkRetiredScreenBars notes a retired stock BAR left in the shipped
// menu set by an upgrade that copied the new files over the old ones. It
// still draws the colours it always did, but it pins its screen to them,
// so a change to the shared lightbar colours passes the screen by. A BAR
// with other content, one in the overlay, or one in a theme other than
// the stock one is the sysop's own and is not mentioned.
func checkRetiredScreenBars(menuRoot string, add func(string, doctorSeverity, string, string)) {
	// Only the stock theme shipped these files. In another theme a BAR
	// with the same colours is that theme's own choice.
	if filepath.Base(menuRoot) != menuset.DefaultTheme {
		return
	}
	set := menuset.FromPath(menuRoot)
	shipped := func(name string) ([]byte, bool) {
		if set.HasOverlay() {
			if _, err := os.Stat(set.Path(menuset.LayerOverlay, "bar", name+".BAR")); err == nil {
				return nil, false // the overlay's file is the one in use
			}
		}
		data, err := os.ReadFile(set.Path(menuset.LayerBase, "bar", name+".BAR"))
		return data, err == nil
	}
	rel := func(name string) string {
		return filepath.ToSlash(filepath.Join("menus", filepath.Base(menuRoot), "bar", name+".BAR"))
	}
	for _, name := range retiredScreenBars {
		data, ok := shipped(name)
		if !ok {
			continue
		}
		if hi, lo, ok := menuset.BarHighlight(data); !ok || hi != 31 || lo != 7 {
			continue
		}
		add(rel(name), doctorInfo, "a stock file ViSiON/3 no longer ships; it keeps this screen's highlight at colour 31 whatever the shared lightbar colours are",
			"Delete it, or choose Inherit for the screen under Theme > Screen Overrides in ./config, so the screen follows the lightbar colours.")
	}
	if data, ok := shipped("FILELISTCMD"); ok && slices.Equal(menuset.BarLines(data), retiredFileListCmdBar) {
		add(rel("FILELISTCMD"), doctorInfo, "a stock file ViSiON/3 no longer ships; it keeps the file list's command bar at colours 31 and 7 whatever the shared lightbar colours are",
			"Delete it: the file list builds the same commands in the lightbar colours without it.")
	}
}

func checkWritablePaths(root string, add func(string, doctorSeverity, string, string)) {
	for _, rel := range []string{"data", "data/users", "data/logs", "data/msgbases", "data/files"} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			continue
		}
		if !doctorPathWritable(info) {
			add("writable paths", doctorWarn, fmt.Sprintf("%s does not appear writable by the account running the doctor", rel), "Grant the BBS service account write and execute access to this directory.")
		}
	}
}

func checkMenuFiles(menuRoot, configDir string, add func(string, doctorSeverity, string, string)) {
	count := 0
	menuSet := menuset.FromPath(menuRoot)
	type menuCommand struct{ file, command string }
	var menuCommands []menuCommand
	for _, subdir := range []string{"cfg", "mnu"} {
		entries, err := menuSet.ReadDir(subdir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			add(filepath.ToSlash(filepath.Join("menus", filepath.Base(menuRoot), subdir)), doctorFail, err.Error(), "Check the menu directory and its permissions.")
			continue
		}
		for _, entry := range entries {
			ext := strings.ToUpper(filepath.Ext(entry.Name))
			if (subdir == "cfg" && ext != ".CFG") || (subdir == "mnu" && ext != ".MNU") {
				continue
			}
			count++
			// Report the file actually read: an overlay may shadow the base
			// file, and naming the base sends sysops to the wrong commands.
			name := entry.Path
			if rel, err := filepath.Rel(filepath.Dir(filepath.Dir(menuRoot)), entry.Path); err == nil {
				name = rel
			}
			name = filepath.ToSlash(name)
			data, err := os.ReadFile(entry.Path)
			if err != nil {
				add(name, doctorFail, err.Error(), "Check file permissions and restore the menu file if missing.")
				continue
			}
			var parseErr error
			if subdir == "cfg" {
				if len(data) != 0 {
					var records []menu.CommandRecord
					parseErr = json.Unmarshal(data, &records)
					if parseErr == nil {
						for _, command := range records {
							menuCommands = append(menuCommands, menuCommand{file: name, command: command.Command})
						}
					}
				}
			} else {
				var menuRecord menu.MenuRecord
				parseErr = json.Unmarshal(data, &menuRecord)
			}
			if parseErr != nil {
				add(name, doctorFail, jsonErrorLocation(data, parseErr), "Fix the menu data at the reported line and column.")
				continue
			}
			add(name, doctorOK, "parses", "")
		}
	}
	if count == 0 {
		add(filepath.ToSlash(filepath.Join("menus", filepath.Base(menuRoot))), doctorWarn, "no .CFG or .MNU files found", "Restore the menu set or run setup.")
	}
	areas := loadDoctorAreaTags(configDir)
	doors, _ := config.LoadDoors(filepath.Join(configDir, "doors.json"))
	issues := 0
	for _, item := range menuCommands {
		parts := strings.SplitN(strings.TrimSpace(item.command), ":", 2)
		if len(parts) != 2 {
			action := strings.ToUpper(strings.TrimSpace(item.command))
			switch action {
			case "LOGOFF", "LOGIN", "NEWUSER", "CHECKACCESS", "DISCONNECT", "QUIT":
			default:
				add("menu references", doctorWarn, fmt.Sprintf("%s references unknown command action %q", item.file, item.command), "Correct the command to a supported ViSiON/3 menu action.")
				issues++
			}
			continue
		}
		action, target := strings.ToUpper(strings.TrimSpace(parts[0])), strings.TrimSpace(parts[1])
		missing := ""
		switch action {
		case "GOTO":
			exists, err := menuSet.Exists("mnu", strings.ToUpper(target)+".MNU")
			if err != nil {
				missing = fmt.Sprintf("menu %q (could not inspect: %v)", target, err)
			} else if !exists {
				missing = fmt.Sprintf("menu %q", target)
			}
		case "DOOR":
			doorName := strings.Fields(target)
			if len(doorName) == 0 {
				missing = "door with an empty name"
			} else if _, ok := doors[strings.ToUpper(doorName[0])]; !ok {
				missing = fmt.Sprintf("door %q", doorName[0])
			}
		case "RUN":
			runTarget := strings.Fields(target)
			if len(runTarget) == 0 {
				missing = "RUN target with an empty name"
			} else if !menu.IsKnownRunnableTarget(runTarget[0]) {
				missing = fmt.Sprintf("RUN target %q", runTarget[0])
			}
		case "MSGAREA":
			if !areas[strings.ToLower(target)] {
				missing = fmt.Sprintf("message area %q", target)
			}
		default:
			missing = fmt.Sprintf("command action %q", action)
		}
		if missing != "" {
			add("menu references", doctorWarn, fmt.Sprintf("%s references missing %s", item.file, missing), "Correct the command or add the referenced menu, door, runnable, or message area.")
			issues++
		}
	}
	if count > 0 && issues == 0 {
		add("menu references", doctorOK, "GOTO, DOOR, RUN, and MSGAREA targets resolve", "")
	}
}

func loadDoctorAreaTags(configDir string) map[string]bool {
	data, err := os.ReadFile(filepath.Join(configDir, "message_areas.json"))
	if err != nil {
		return nil
	}
	var areas []message.MessageArea
	if json.Unmarshal(data, &areas) != nil {
		return nil
	}
	tags := make(map[string]bool, len(areas))
	for _, area := range areas {
		tags[strings.ToLower(strings.TrimSpace(area.Tag))] = true
	}
	return tags
}

func checkDoors(configDir, root string, add func(string, doctorSeverity, string, string)) {
	path := filepath.Join(configDir, "doors.json")
	doors, err := config.LoadDoors(path)
	if err != nil {
		message := jsonFileError(path, &[]config.DoorConfig{}, err)
		message = "configs/doors.json: " + message
		add("doors", doctorFail, message, "Fix configs/doors.json.")
		return
	}
	issues := 0
	codes := make([]string, 0, len(doors))
	for code := range doors {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	for _, code := range codes {
		door := doors[code]
		if door.IsMenuCommand() {
			if err := menu.ValidateDoorCommand(door.Command); err != nil {
				add("doors", doctorWarn, fmt.Sprintf("door %q: %v", code, err), "Use RUN:TOPTEN, RUN:TERMINFO or RUN:DOORMENU with a statistics view.")
				issues++
			}
			continue
		}
		if err := door.ValidateRemote(); err != nil {
			add("doors", doctorWarn, err.Error(), "Correct the remote door settings.")
			issues++
			continue
		}
		if door.IsRemote() {
			continue
		}
		if door.Type == "synchronet_js" || door.Type == "v3_script" {
			script := door.Script
			if !filepath.IsAbs(script) {
				script = filepath.Join(door.WorkingDirectory, script)
			}
			if script != "" && !fileExists(resolveFromRoot(root, script)) {
				add("doors", doctorWarn, fmt.Sprintf("door %q script does not exist: %s", code, script), "Correct the script path or restore the script file.")
				issues++
			}
			continue
		}
		if len(door.Commands) == 0 || door.UseShell {
			continue
		}
		executable := door.Commands[0]
		if filepath.IsAbs(executable) || strings.ContainsAny(executable, `/\\`) {
			path := executable
			if !filepath.IsAbs(path) {
				path = filepath.Join(door.WorkingDirectory, path)
			}
			if !fileExists(resolveFromRoot(root, path)) {
				add("doors", doctorWarn, fmt.Sprintf("door %q executable does not exist: %s", code, path), "Correct the command path or restore the executable.")
				issues++
			}
		}
	}
	if issues == 0 {
		add("doors", doctorOK, fmt.Sprintf("%d door(s) load and remote settings are valid", len(doors)), "")
	}
}

func resolveFromRoot(root, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(root, path)
}

// samePath reports whether two paths name the same location, so an install
// reached through a symlink (/v3 -> /opt/v3) is not reported as a mismatch. A path
// that cannot be resolved, such as one not created yet, is compared as written.
func samePath(a, b string) bool {
	return realPath(a) == realPath(b)
}

func realPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func checkAreasAndConferences(configDir, root string, ftnCfg config.FTNConfig, add func(string, doctorSeverity, string, string)) {
	areasPath := filepath.Join(configDir, "message_areas.json")
	areaData, err := os.ReadFile(areasPath)
	if err != nil {
		return // Preflight already reports this optional file.
	}
	var areas []message.MessageArea
	if len(areaData) > 0 {
		if err := json.Unmarshal(areaData, &areas); err != nil {
			add("message areas", doctorFail, "configs/message_areas.json: "+jsonErrorLocation(areaData, err), "Fix configs/message_areas.json.")
			return
		}
	}
	conferences := make(map[int]bool)
	confData, err := os.ReadFile(filepath.Join(configDir, "conferences.json"))
	if err == nil && len(confData) > 0 {
		var confs []conference.Conference
		if err := json.Unmarshal(confData, &confs); err != nil {
			add("conferences", doctorFail, "configs/conferences.json: "+jsonErrorLocation(confData, err), "Fix configs/conferences.json.")
			return
		}
		for _, conf := range confs {
			conferences[conf.ID] = true
		}
	}
	seenTags, seenBases := map[string]string{}, map[string]string{}
	areaTags := make(map[string]bool, len(areas))
	for _, area := range areas {
		areaTags[strings.ToLower(strings.TrimSpace(area.Tag))] = true
	}
	ftnNetworks := make(map[string]bool, len(ftnCfg.Networks))
	for key := range ftnCfg.Networks {
		ftnNetworks[strings.ToLower(key)] = true
	}
	qwkCfg, _ := config.LoadQWKNetConfig(configDir)
	qwkNetworks := make(map[string]bool, len(qwkCfg.Networks))
	qwkConferences := make(map[string]map[int]string)
	for key := range qwkCfg.Networks {
		qwkNetworks[strings.ToLower(key)] = true
		qwkConferences[strings.ToLower(key)] = make(map[int]string)
	}
	v3Cfg, _ := config.LoadV3NetConfig(configDir)
	v3Networks := make(map[string]bool)
	for _, network := range v3Cfg.Hub.Networks {
		v3Networks[strings.ToLower(strings.TrimSpace(network.Name))] = true
	}
	issues := 0
	for _, leaf := range v3Cfg.Leaves {
		v3Networks[strings.ToLower(strings.TrimSpace(leaf.Network))] = true
		for _, board := range leaf.Boards {
			if !areaTags[strings.ToLower(strings.TrimSpace(board))] {
				add("message areas", doctorWarn, fmt.Sprintf("V3Net leaf %q board %q does not match a local message area tag", leaf.Network, board), "Correct the board tag in configs/v3net.json or add the corresponding message area.")
				issues++
			}
		}
	}
	for _, area := range areas {
		if area.ConferenceID != 0 && !conferences[area.ConferenceID] {
			add("message areas", doctorFail, fmt.Sprintf("area %q refers to missing conference %d", area.Tag, area.ConferenceID), "Add the conference or change the area's conference_id.")
			issues++
		}
		tag := strings.ToLower(strings.TrimSpace(area.Tag))
		if tag != "" {
			if previous, ok := seenTags[tag]; ok {
				add("message areas", doctorFail, fmt.Sprintf("areas %q and %q share tag %q", previous, area.Tag, area.Tag), "Give each message area a unique tag.")
				issues++
			} else {
				seenTags[tag] = area.Tag
			}
		}
		base := strings.ToLower(filepath.Clean(strings.TrimSpace(area.BasePath)))
		if base != "" && base != "." {
			if previous, ok := seenBases[base]; ok {
				add("message areas", doctorFail, fmt.Sprintf("areas %q and %q share JAM base path %q", previous, area.Tag, area.BasePath), "Give each area a unique base_path.")
				issues++
			} else {
				seenBases[base] = area.Tag
			}
		}
		switch strings.ToLower(strings.TrimSpace(area.AreaType)) {
		case "echomail", "netmail":
			if area.Network == "" {
				add("message areas", doctorWarn, fmt.Sprintf("%s area %q has no FTN network", area.AreaType, area.Tag), "Choose a network in the area's configuration, or change its area_type if it is local.")
				issues++
			} else if !ftnNetworks[strings.ToLower(area.Network)] {
				add("message areas", doctorWarn, fmt.Sprintf("%s area %q references unknown FTN network %q", area.AreaType, area.Tag, area.Network), "Add that network in configs/ftn.json or correct the area's network field.")
				issues++
			} else if len(lookupFTNNetwork(ftnCfg.Networks, area.Network).Links) == 0 {
				add("message areas", doctorWarn, fmt.Sprintf("%s area %q uses FTN network %q, which has no links", area.AreaType, area.Tag, area.Network), "Add at least one hub/link under that network in configs/ftn.json.")
				issues++
			}
		case message.AreaTypeQWKNet:
			if area.Network == "" || !qwkNetworks[strings.ToLower(area.Network)] {
				add("message areas", doctorWarn, fmt.Sprintf("QWKnet area %q references unconfigured network %q", area.Tag, area.Network), "Add the network in configs/qwknet.json or correct the area's network field.")
				issues++
			} else if !qwkCfg.Networks[lookupKey(qwkCfg.Networks, area.Network)].Enabled {
				add("message areas", doctorWarn, fmt.Sprintf("QWKnet area %q is attached to disabled network %q", area.Tag, area.Network), "Enable the network in configs/qwknet.json or change the area's network field.")
				issues++
			}
			if area.QWKConference <= 0 {
				add("message areas", doctorWarn, fmt.Sprintf("QWKnet area %q has no valid qwk_conference number", area.Tag), "Set qwk_conference to the conference number assigned by the hub.")
				issues++
			} else if area.Network != "" && qwkNetworks[strings.ToLower(area.Network)] {
				networkKey := lookupKey(qwkCfg.Networks, area.Network)
				seen := qwkConferences[strings.ToLower(networkKey)]
				if previous, exists := seen[area.QWKConference]; exists {
					add("message areas", doctorWarn, fmt.Sprintf("QWKnet areas %q and %q both map to conference %d on %q", previous, area.Tag, area.QWKConference, networkKey), "Give each area the conference number published by the hub; each number must map to one local area per network.")
					issues++
				} else {
					seen[area.QWKConference] = area.Tag
				}
			}
		case "v3net":
			if area.Network == "" || !v3Networks[strings.ToLower(area.Network)] {
				add("message areas", doctorWarn, fmt.Sprintf("V3Net area %q references network %q, which is not listed in v3net.json", area.Tag, area.Network), "Add the network to the hub or leaves list in configs/v3net.json, or correct the area's network field.")
				issues++
			}
		}
		if base := strings.TrimSpace(area.BasePath); base != "" {
			path := base
			if !filepath.IsAbs(path) {
				path = filepath.Join(root, "data", path)
			}
			issues += checkDoctorJAMBase(area.Tag, path, add)
		}
	}
	issues += checkFileEchoAreas(configDir, ftnCfg, conferences, add)
	if issues == 0 {
		add("message areas", doctorOK, "conference references, tags, base paths, and FTN network references are consistent", "")
	}
}

// checkDoctorJAMBase checks the four files used by a JAM base without opening
// the base through jam.Open, which may create or recreate files as a side effect.
func checkDoctorJAMBase(areaTag, basePath string, add func(string, doctorSeverity, string, string)) int {
	const fixAccess = "Check the path and filesystem permissions for the BBS process."
	suffixes := []string{".jhr", ".jdt", ".jdx", ".jlr"}
	paths := make([]string, len(suffixes))
	infos := make([]os.FileInfo, len(suffixes))
	missing := make([]string, 0, len(suffixes))
	issues := 0

	for i, suffix := range suffixes {
		paths[i] = basePath + suffix
		info, err := os.Stat(paths[i])
		if errors.Is(err, os.ErrNotExist) {
			missing = append(missing, suffix)
			continue
		}
		if err != nil {
			add("message bases", doctorWarn, fmt.Sprintf("cannot access area %q JAM file %s: %v", areaTag, paths[i], err), fixAccess)
			issues++
			continue
		}
		if !info.Mode().IsRegular() {
			add("message bases", doctorWarn, fmt.Sprintf("area %q JAM path is not a regular file: %s", areaTag, paths[i]), "Replace the non-regular path with the corresponding JAM base file.")
			issues++
			continue
		}
		infos[i] = info
	}

	if len(missing) == len(suffixes) {
		add("message bases", doctorInfo, fmt.Sprintf("area %q JAM base is not created yet: %s", areaTag, basePath), "The message base is created when the area is first opened; check this path if messages fail to load.")
		parent := filepath.Dir(basePath)
		for {
			if parentInfo, err := os.Stat(parent); err == nil && parentInfo.IsDir() {
				if !doctorPathWritable(parentInfo) {
					add("message bases", doctorWarn, fmt.Sprintf("area %q base cannot be created under non-writable directory %s", areaTag, parent), "Grant the BBS service account write and execute access to the parent directory.")
					issues++
				}
				break
			}
			next := filepath.Dir(parent)
			if next == parent {
				break
			}
			parent = next
		}
		return issues
	}

	if len(missing) > 0 {
		add("message bases", doctorWarn, fmt.Sprintf("area %q JAM base is incomplete; missing %s", areaTag, strings.Join(missing, ", ")), "Restore the missing JAM files from backup or move the incomplete base aside before allowing it to be recreated.")
		issues++
	}

	for i, info := range infos {
		if info == nil {
			continue
		}
		file, err := os.OpenFile(paths[i], os.O_RDWR, 0)
		if err != nil {
			add("message bases", doctorWarn, fmt.Sprintf("area %q JAM file is not accessible for read/write: %s: %v", areaTag, paths[i], err), fixAccess)
			issues++
			continue
		}
		if err := file.Close(); err != nil {
			add("message bases", doctorWarn, fmt.Sprintf("cannot close area %q JAM file %s: %v", areaTag, paths[i], err), fixAccess)
			issues++
		}
	}
	return issues
}

func checkFileEchoAreas(configDir string, ftnCfg config.FTNConfig, conferences map[int]bool, add func(string, doctorSeverity, string, string)) int {
	path := filepath.Join(configDir, "file_areas.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			add("file areas", doctorWarn, "cannot read configs/file_areas.json: "+err.Error(), "Check permissions and restore the file if needed.")
			return 1
		}
		return 0
	}
	var areas []struct {
		ID           int    `json:"id"`
		Tag          string `json:"tag"`
		Path         string `json:"path"`
		ConferenceID int    `json:"conference_id"`
		Network      string `json:"network"`
		FileEcho     string `json:"file_echo"`
	}
	if err := json.Unmarshal(data, &areas); err != nil {
		add("file areas", doctorFail, "configs/file_areas.json: "+jsonErrorLocation(data, err), "Fix configs/file_areas.json at the reported line and column.")
		return 1
	}
	issues, fileEchoCount := 0, 0
	seenTags, seenPaths, seenEchoes := map[string]string{}, map[string]string{}, map[string]string{}
	for _, area := range areas {
		label := area.Tag
		if label == "" {
			label = fmt.Sprintf("ID %d", area.ID)
		}
		if area.ConferenceID != 0 && !conferences[area.ConferenceID] {
			add("file areas", doctorWarn, fmt.Sprintf("file area %q references missing conference %d", label, area.ConferenceID), "Add the conference or change the area's conference_id.")
			issues++
		}
		if area.Tag != "" {
			key := strings.ToLower(strings.TrimSpace(area.Tag))
			if prev, ok := seenTags[key]; ok {
				add("file areas", doctorWarn, fmt.Sprintf("file areas %q and %q share tag %q", prev, label, area.Tag), "Give each file area a unique tag.")
				issues++
			} else {
				seenTags[key] = label
			}
		}
		if area.Path != "" {
			key := strings.ToLower(filepath.Clean(area.Path))
			if prev, ok := seenPaths[key]; ok {
				add("file areas", doctorWarn, fmt.Sprintf("file areas %q and %q share path %q", prev, label, area.Path), "Give each file area its own path under data/files.")
				issues++
			} else {
				seenPaths[key] = label
			}
			clean := filepath.Clean(area.Path)
			if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
				add("file areas", doctorFail, fmt.Sprintf("file area %q has unsafe path %q; the file manager will skip it", label, area.Path), "Use a relative directory contained under data/files, such as uploads or utilities.")
				issues++
			}
		} else {
			add("file areas", doctorFail, fmt.Sprintf("file area %q has no path; the file manager will skip it", label), "Set path to a unique relative directory under data/files.")
			issues++
		}
		configuredNetwork, configuredEcho := strings.TrimSpace(area.Network) != "", strings.TrimSpace(area.FileEcho) != ""
		if configuredNetwork != configuredEcho {
			add("file echo areas", doctorWarn, fmt.Sprintf("file area %q has only one of network/file_echo configured", label), "Set both fields for an FTN file echo, or clear both for a local area.")
			issues++
			continue
		}
		if !configuredNetwork {
			continue
		}
		fileEchoCount++
		network, exists := lookupFTNNetwork(ftnCfg.Networks, area.Network), false
		for key := range ftnCfg.Networks {
			if strings.EqualFold(key, area.Network) {
				exists = true
				break
			}
		}
		if !exists {
			add("file echo areas", doctorWarn, fmt.Sprintf("file area %q references unknown FTN network %q", label, area.Network), "Add that network in configs/ftn.json or correct the file area's network field.")
			issues++
			continue
		}
		echoKey := strings.ToLower(area.Network + "/" + area.FileEcho)
		if prev, ok := seenEchoes[echoKey]; ok {
			add("file echo areas", doctorWarn, fmt.Sprintf("file echo %q on network %q is assigned to both %q and %q", area.FileEcho, area.Network, prev, label), "Assign each network/file echo pair to one file area.")
			issues++
		} else {
			seenEchoes[echoKey] = label
		}
		if len(network.Links) == 0 {
			add("file echo areas", doctorWarn, fmt.Sprintf("file area %q uses FTN network %q, which has no links", label, area.Network), "Add a hub/link under that network in configs/ftn.json.")
			issues++
		} else if strings.TrimSpace(ftnCfg.SecureInboundPath) == "" {
			for _, link := range network.Links {
				if strings.TrimSpace(link.TICPassword) == "" {
					add("file echo areas", doctorWarn, fmt.Sprintf("file area %q receives TIC files from %s without a tic_password, and no secure_inbound_path is configured", label, link.Address), "Set tic_password for this link or configure a secure_inbound_path that only authenticated BinkP sessions can write to.")
					issues++
				}
			}
		}
		clean := filepath.Clean(area.Path)
		if area.Path == "" || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			continue // The unsafe or empty path was reported above.
		}
		if _, statErr := os.Stat(filepath.Join(filepath.Dir(configDir), "data", "files", clean)); errors.Is(statErr, os.ErrNotExist) {
			add("file echo areas", doctorInfo, fmt.Sprintf("file area %q directory will be created on startup; until then, inbound TIC files have nowhere to land", label), "Confirm the BBS process can create data/files/"+filepath.ToSlash(clean)+".")
		} else if statErr != nil {
			add("file echo areas", doctorWarn, fmt.Sprintf("cannot access directory for file area %q: %v", label, statErr), "Check the BBS process's permissions under data/files.")
			issues++
		} else if info, statErr := os.Stat(filepath.Join(filepath.Dir(configDir), "data", "files", clean)); statErr == nil && !info.IsDir() {
			add("file echo areas", doctorWarn, fmt.Sprintf("file area %q path is not a directory", label), "Move the conflicting file and allow the file manager to create its directory.")
			issues++
		}
	}
	if fileEchoCount > 0 && issues == 0 {
		add("file echo areas", doctorOK, fmt.Sprintf("%d FTN file echo area(s) have matching networks and unique routing", fileEchoCount), "")
	}
	return issues
}

func lookupFTNNetwork(networks map[string]config.FTNNetworkConfig, name string) config.FTNNetworkConfig {
	for key, value := range networks {
		if strings.EqualFold(key, name) {
			return value
		}
	}
	return config.FTNNetworkConfig{}
}

func lookupKey(networks map[string]config.QWKNetworkConfig, name string) string {
	for key := range networks {
		if strings.EqualFold(key, name) {
			return key
		}
	}
	return name
}

func checkV3Net(configDir, root string, add func(string, doctorSeverity, string, string)) {
	cfg, err := config.LoadV3NetConfig(configDir)
	if err != nil {
		add("V3Net configuration", doctorFail, "configs/v3net.json: "+err.Error(), "Fix configs/v3net.json.")
		return
	}
	if !cfg.Enabled {
		return
	}
	issues := 0
	keyPath := strings.TrimSpace(cfg.KeystorePath)
	if keyPath == "" {
		keyPath = filepath.Join("data", "v3net.key")
	}
	keyPath = resolveFromRoot(root, keyPath)
	keyData, keyErr := os.ReadFile(keyPath)
	if keyErr != nil {
		add("V3Net identity", doctorWarn, fmt.Sprintf("keystore is missing or unreadable at %s: %v", keyPath, keyErr), "Configure or restore the V3Net identity keystore; the doctor will not generate a replacement key.")
		issues++
	} else {
		var key struct {
			Private string `json:"privkey_b64"`
			Public  string `json:"pubkey_b64"`
		}
		parseErr := json.Unmarshal(keyData, &key)
		private, privateErr := base64.StdEncoding.DecodeString(key.Private)
		public, publicErr := base64.StdEncoding.DecodeString(key.Public)
		validKeypair := parseErr == nil && privateErr == nil && publicErr == nil && len(private) == ed25519.PrivateKeySize && len(public) == ed25519.PublicKeySize
		if validKeypair {
			derivedPrivate := ed25519.NewKeyFromSeed(private[:ed25519.SeedSize])
			validKeypair = bytes.Equal(private, derivedPrivate) && bytes.Equal(public, derivedPrivate.Public().(ed25519.PublicKey))
		}
		if !validKeypair {
			add("V3Net identity", doctorWarn, "keystore is not a valid Ed25519 identity keypair", "Restore the matching keystore backup; generating a new identity changes this board's V3Net identity.")
			issues++
		} else {
			add("V3Net identity", doctorOK, "Ed25519 keypair is present and structurally valid", "")
			if runtime.GOOS != "windows" {
				if info, statErr := os.Stat(keyPath); statErr == nil && info.Mode().Perm()&0o077 != 0 {
					add("V3Net keystore permissions", doctorWarn, fmt.Sprintf("private key is accessible by group or other users (%04o)", info.Mode().Perm()), "Restrict the keystore to the BBS operator, for example chmod 600 "+keyPath+".")
					issues++
				}
			}
		}
	}
	seen := map[string]bool{}
	for _, network := range cfg.Hub.Networks {
		key := strings.ToLower(strings.TrimSpace(network.Name))
		if key == "" {
			add("V3Net configuration", doctorWarn, "hub network has an empty name", "Give each hub network a name; leaves and areas use this value.")
			issues++
		} else if seen[key] {
			add("V3Net configuration", doctorWarn, fmt.Sprintf("hub network name %q is duplicated", network.Name), "Use a unique name for each V3Net network.")
			issues++
		} else {
			seen[key] = true
		}
	}
	for i, leaf := range cfg.Leaves {
		label := fmt.Sprintf("leaf %d", i+1)
		parsed, parseErr := url.ParseRequestURI(strings.TrimSpace(leaf.HubURL))
		if parseErr != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
			add("V3Net configuration", doctorWarn, fmt.Sprintf("%s has invalid hubUrl %q", label, leaf.HubURL), "Use the hub's full http:// or https:// URL.")
			issues++
		}
		if strings.TrimSpace(leaf.Network) == "" {
			add("V3Net configuration", doctorWarn, label+" has no network name", "Set network to the name published by the hub.")
			issues++
		}
		if interval, intervalErr := time.ParseDuration(leaf.PollInterval); intervalErr != nil || interval <= 0 {
			add("V3Net configuration", doctorWarn, fmt.Sprintf("%s has invalid pollInterval %q", label, leaf.PollInterval), "Use a positive duration such as 5m or 1h.")
			issues++
		}
		if len(leaf.Boards) == 0 && !leaf.CentralEnabled() && !leaf.CentralPublishes() && !leaf.CentralChat() {
			add("V3Net configuration", doctorWarn, label+" has no boards", "Select at least one local board to receive this network's messages, or turn on V3Net Central or Lobby Chat for it.")
			issues++
		}
		for _, pin := range []struct{ field, value string }{
			{"coordinatorPubKey", leaf.CoordinatorPubKey},
			{"hubPubKey", leaf.HubPubKey},
		} {
			if strings.TrimSpace(pin.value) != "" && !config.ValidV3NetPubKey(pin.value) {
				add("V3Net configuration", doctorWarn, fmt.Sprintf("%s has an invalid %s", label, pin.field), "Paste the network's base64 ed25519 key, or blank it to pin the key on first use.")
				issues++
			}
		}
		if leaf.Central != nil {
			for _, a := range leaf.Central.Addresses {
				if err := protocol.ValidateCentralAddress(a); err != nil {
					add("V3Net configuration", doctorWarn, fmt.Sprintf("%s has an invalid central address %q: %v", label, a, err), "Use scheme://host[:port] with scheme telnet, ssh, rlogin, http or https, or blank the list to publish the server's own addresses.")
					issues++
				}
			}
		}
		for _, pending := range []struct{ field, pin, value string }{
			{"pendingCoordinatorPubKey", "coordinatorPubKey", leaf.PendingCoordinatorPubKey},
			{"pendingHubPubKey", "hubPubKey", leaf.PendingHubPubKey},
		} {
			if pending.value != "" {
				add("V3Net configuration", doctorWarn, fmt.Sprintf("%s: the hub offered a changed key (%s), which is being rejected", label, pending.field), "Confirm the new key with the network operator, then copy it into "+pending.pin+" (see Coordinator Key Pinning in docs/sysop/v3net/nal.md).")
				issues++
			}
		}
	}
	if cfg.Hub.Enabled && len(cfg.Hub.Networks) == 0 {
		add("V3Net configuration", doctorWarn, "hub is enabled but publishes no networks", "Add at least one named network under hub.networks.")
		issues++
	}
	if issues == 0 {
		add("V3Net configuration", doctorOK, fmt.Sprintf("enabled; %d hub network(s), %d leaf subscription(s)", len(cfg.Hub.Networks), len(cfg.Leaves)), "")
	}
}

func checkQWKNet(configDir string, serverCfg config.ServerConfig, serverErr error, root string, add func(string, doctorSeverity, string, string)) {
	cfg, err := config.LoadQWKNetConfig(configDir)
	if err != nil {
		message := jsonFileError(filepath.Join(configDir, "qwknet.json"), &config.QWKNetConfig{}, err)
		message = "configs/qwknet.json: " + message
		add("QWKnet configuration", doctorFail, message, "Fix configs/qwknet.json.")
		return
	}
	if len(cfg.Networks) == 0 {
		return
	}
	systemID := ""
	if serverErr == nil {
		systemID = serverCfg.QWKID
	}
	issues := 0
	for _, key := range cfg.NetworkKeys() {
		if err := config.ValidateQWKNetwork(key, cfg.Networks[key], systemID); err != nil {
			add("QWKnet configuration", doctorWarn, err.Error(), "Correct the QWKnet settings before enabling this network.")
			issues++
		}
	}
	cfg.ResolvePaths(root)
	if err := cfg.ValidateHubIDs(); err != nil {
		add("QWKnet configuration", doctorWarn, err.Error(), "Use a unique hubId for each QWK network.")
		issues++
	}
	if issues == 0 {
		add("QWKnet configuration", doctorOK, fmt.Sprintf("%d network(s) pass existing validation", len(cfg.Networks)), "")
	}
}

// checkStringsKeys looks at configs/strings.json against the shipped
// strings (#1100). The file should hold only the sysop's own wording: a
// string still holding text it shipped with, from this release or an older
// one, keeps that text when a release rewords it, and a key the BBS doesn't
// read (a retired or misspelt string) does nothing. doctor --fix removes
// both. It also notes customised strings whose shipped default has changed
// since the sysop set them.
func checkStringsKeys(configDir string, add func(string, doctorSeverity, string, string)) {
	data, err := os.ReadFile(filepath.Join(configDir, "strings.json"))
	if err != nil {
		return
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil {
		return // a broken file is reported by the parse check
	}
	tr := config.TrimStrings(raw)
	var parts []string
	if n := len(tr.Shipped); n > 0 {
		parts = append(parts, fmt.Sprintf("%d string(s) hold text they shipped with, so they keep it when a release rewords them", n))
	}
	if n := len(tr.Unknown); n > 0 {
		parts = append(parts, fmt.Sprintf("%d key(s) the BBS does not read: %s", n, strings.Join(tr.Unknown, ", ")))
	}
	if len(parts) > 0 {
		add("configs/strings.json", doctorInfo, strings.Join(parts, "; "),
			"Run ./vision3 doctor --fix to remove them (the file is backed up to data/backups/ first). Your own strings stay.")
	}
	if changed := config.ChangedStringDefaults(raw); len(changed) > 0 {
		add("configs/strings.json", doctorInfo,
			fmt.Sprintf("the shipped default changed under %d string(s) you customised: %s", len(changed), strings.Join(changed, ", ")),
			"Open ./strings to compare: F4 takes the new default, F5 keeps yours.")
	}
}

// fixStrings trims configs/strings.json to the sysop's own strings, after
// copying it to data/backups.
func fixStrings(root string, dryRun bool, now time.Time) []doctorFix {
	path := filepath.Join(root, "configs", "strings.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil {
		return nil
	}
	tr := config.TrimStrings(raw)
	if len(tr.Shipped)+len(tr.Unknown) == 0 {
		return nil
	}
	const rel = "configs/strings.json"
	action := fmt.Sprintf("remove %d string(s) holding shipped text and %d key(s) the BBS does not read; keep %d of your own",
		len(tr.Shipped), len(tr.Unknown), ownStrings(tr.Kept))
	if dryRun {
		return []doctorFix{{Path: rel, Action: action, Status: "would-fix"}}
	}
	backup, err := backupForDoctor(root, path, "strings.json", now)
	if err == nil {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err = enc.Encode(tr.Kept); err == nil {
			err = atomicfile.WriteFile(path, buf.Bytes(), 0o644)
		}
	}
	if err != nil {
		return []doctorFix{{Path: rel, Action: action, Status: "failed", Message: err.Error()}}
	}
	return []doctorFix{{Path: rel, Action: action, Status: "fixed", Message: "backup: " + backup}}
}

// ownStrings counts the strings in a trimmed strings.json, leaving out
// metadata and the legacy colour slot numbers.
func ownStrings(kept map[string]json.RawMessage) int {
	n := 0
	for k := range kept {
		if config.IsStringKey(k) {
			n++
		}
	}
	return n
}

func checkUnknownTopLevelKeys(path string, typ reflect.Type, add func(string, doctorSeverity, string, string)) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var value json.RawMessage = data
	unknown := collectUnknownJSONKeys(value, typ, "")
	if len(unknown) == 0 {
		return
	}
	sort.Strings(unknown)
	add(filepath.ToSlash(filepath.Join("configs", filepath.Base(path))), doctorWarn, "unknown key(s): "+strings.Join(unknown, ", "), "Check for misspelled or obsolete setting names.")
}

func collectUnknownJSONKeys(raw json.RawMessage, typ reflect.Type, prefix string) []string {
	if len(raw) == 0 || typ == nil || typ == reflect.TypeOf(json.RawMessage{}) {
		return nil
	}
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	switch typ.Kind() {
	case reflect.Struct:
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil || fields == nil {
			return nil
		}
		known := make(map[string]reflect.Type, typ.NumField())
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			name := strings.Split(field.Tag.Get("json"), ",")[0]
			if name == "" {
				name = field.Name
			}
			if name != "-" {
				known[name] = field.Type
			}
		}
		keys := make([]string, 0, len(fields))
		for key := range fields {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		var unknown []string
		for _, key := range keys {
			if key == "_comment" {
				continue
			}
			fieldType, ok := known[key]
			if !ok {
				// encoding/json matches field names without regard to
				// case, so "PauseString" sets pauseString: it is read.
				for name, t := range known {
					if strings.EqualFold(name, key) {
						fieldType, ok = t, true
						break
					}
				}
			}
			path := key
			if prefix != "" {
				path = prefix + "." + key
			}
			if !ok {
				unknown = append(unknown, path)
				continue
			}
			unknown = append(unknown, collectUnknownJSONKeys(fields[key], fieldType, path)...)
		}
		return unknown
	case reflect.Slice, reflect.Array:
		if typ.Elem().Kind() == reflect.Uint8 {
			return nil
		}
		var values []json.RawMessage
		if json.Unmarshal(raw, &values) != nil {
			return nil
		}
		var unknown []string
		for i, value := range values {
			path := fmt.Sprintf("%s[%d]", prefix, i)
			unknown = append(unknown, collectUnknownJSONKeys(value, typ.Elem(), path)...)
		}
		return unknown
	case reflect.Map:
		var values map[string]json.RawMessage
		if json.Unmarshal(raw, &values) != nil {
			return nil
		}
		var unknown []string
		for key, value := range values {
			path := key
			if prefix != "" {
				path = prefix + "." + key
			}
			unknown = append(unknown, collectUnknownJSONKeys(value, typ.Elem(), path)...)
		}
		return unknown
	}
	return nil
}

func jsonLocationError(data []byte) string {
	if err := json.Unmarshal(data, new(any)); err != nil {
		return jsonErrorLocation(data, err)
	}
	return "invalid JSON"
}

func jsonFileError(path string, dst any, fallback error) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return fallback.Error()
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return jsonErrorLocation(data, err)
	}
	return fallback.Error()
}

func jsonErrorLocation(data []byte, err error) string {
	var offset int64
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntaxErr):
		offset = syntaxErr.Offset
	case errors.As(err, &typeErr):
		offset = typeErr.Offset
	default:
		return err.Error()
	}
	if offset <= 0 {
		return err.Error()
	}

	// encoding/json offsets count bytes from one. Clamp the reported location
	// to the input so truncated documents still get a useful end-of-file spot.
	index := int(offset - 1)
	if index > len(data) {
		index = len(data)
	}
	line, column := 1, 1
	for remaining := data[:index]; len(remaining) > 0; {
		r, size := utf8.DecodeRune(remaining)
		if r == '\n' {
			line++
			column = 1
		} else {
			column++
		}
		remaining = remaining[size:]
	}
	return fmt.Sprintf("line %d, column %d: %s", line, column, err)
}
