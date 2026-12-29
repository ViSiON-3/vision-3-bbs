package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"golang.org/x/crypto/bcrypt"
)

func TestCheckFTNRuntimeReportsInvalidLinkAddress(t *testing.T) {
	var checks []doctorCheck
	add := func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	}

	checkFTNRuntime(config.FTNConfig{
		Networks: map[string]config.FTNNetworkConfig{
			"fsxnet": {
				OwnAddress: "21:1/100",
				Links:      []config.FTNLinkConfig{{Address: "not-an-address"}},
			},
		},
	}, t.TempDir(), add)

	if !hasDoctorCheck(checks, "FTN links", doctorWarn, "invalid address \"not-an-address\"") {
		t.Fatalf("expected invalid FTN link address warning, got %#v", checks)
	}
}

func TestCheckAreasAndConferencesReportsNetworkRoutingProblems(t *testing.T) {
	root := t.TempDir()
	configDir := filepath.Join(root, "configs")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeDoctorFixture(t, filepath.Join(configDir, "conferences.json"), `[]`)
	writeDoctorFixture(t, filepath.Join(configDir, "qwknet.json"), `{
  "networks": {
    "dovenet": {"enabled": true, "hubId": "HUB", "ownId": "DEMO", "host": "hub.example.invalid", "password": "fake"}
  }
}`)
	writeDoctorFixture(t, filepath.Join(configDir, "v3net.json"), `{
  "enabled": true,
  "leaves": [{"hubUrl":"https://hub.example.invalid", "network":"demo-net", "boards":["MISSING"], "pollInterval":"5m"}]
}`)
	writeDoctorFixture(t, filepath.Join(configDir, "message_areas.json"), `[
  {"tag":"QWK_ONE", "base_path":"msgbases/qwk_one", "area_type":"qwknet", "network":"dovenet", "qwk_conference":12},
  {"tag":"QWK_TWO", "base_path":"msgbases/qwk_two", "area_type":"qwknet", "network":"dovenet", "qwk_conference":12},
  {"tag":"V3_GENERAL", "base_path":"msgbases/v3_general", "area_type":"v3net", "network":"demo-net"}
]`)
	writeDoctorFixture(t, filepath.Join(configDir, "file_areas.json"), `[
  {"id":1, "tag":"FSX_FILES", "path":"fileecho", "network":"fsxnet", "file_echo":"FSX_TEST"},
  {"id":2, "tag":"BAD_PATH", "path":"../outside", "network":"fsxnet", "file_echo":"FSX_BAD"}
]`)

	var checks []doctorCheck
	add := func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	}
	checkAreasAndConferences(configDir, root, config.FTNConfig{
		SecureInboundPath: "",
		Networks: map[string]config.FTNNetworkConfig{
			"fsxnet": {
				OwnAddress: "21:1/100",
				Links:      []config.FTNLinkConfig{{Address: "21:1/200"}},
			},
		},
	}, add)

	for _, want := range []struct {
		name    string
		status  doctorSeverity
		message string
	}{
		{"message areas", doctorWarn, "both map to conference 12"},
		{"message areas", doctorWarn, "does not match a local message area tag"},
		{"file echo areas", doctorWarn, "without a tic_password"},
		{"file areas", doctorFail, "unsafe path \"../outside\""},
	} {
		if !hasDoctorCheck(checks, want.name, want.status, want.message) {
			t.Errorf("expected %s check with %q; checks: %#v", want.name, want.message, checks)
		}
	}
}

func TestCheckV3NetReportsInvalidLeafSettings(t *testing.T) {
	configDir := t.TempDir()
	root := filepath.Dir(configDir)
	writeDoctorFixture(t, filepath.Join(configDir, "v3net.json"), `{
  "enabled": true,
  "leaves": [{"hubUrl":"not-a-url", "network":"demo-net", "boards":["GENERAL"], "pollInterval":"soon"}]
}`)

	var checks []doctorCheck
	checkV3Net(configDir, root, func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	})
	if !hasDoctorCheck(checks, "V3Net configuration", doctorWarn, "invalid hubUrl") {
		t.Errorf("expected invalid hub URL warning, got %#v", checks)
	}
	if !hasDoctorCheck(checks, "V3Net configuration", doctorWarn, "invalid pollInterval") {
		t.Errorf("expected invalid poll interval warning, got %#v", checks)
	}
	if !hasDoctorCheck(checks, "V3Net identity", doctorWarn, "keystore is missing") {
		t.Errorf("expected missing identity warning without creating a replacement key, got %#v", checks)
	}
	if _, err := os.Stat(filepath.Join(root, "data", "v3net.key")); !os.IsNotExist(err) {
		t.Errorf("doctor created a missing V3Net key or stat failed unexpectedly: %v", err)
	}
}

func TestCheckChatScreensReportsBrokenScreens(t *testing.T) {
	root := t.TempDir()
	menus := filepath.Join(root, "menus", "v3")
	for _, sub := range []string{"cfg", "ansi"} {
		if err := os.MkdirAll(filepath.Join(menus, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	good := `{"sysop":{"lines":[{"row":2,"from":1,"to":80}]},"caller":{"lines":[{"row":4,"from":1,"to":80}]}}`
	writeDoctorFixture(t, filepath.Join(menus, "cfg", "GOOD.json"), good)
	writeDoctorFixture(t, filepath.Join(menus, "ansi", "GOOD.ANS"), "art")
	writeDoctorFixture(t, filepath.Join(menus, "cfg", "NOART.json"), good)
	writeDoctorFixture(t, filepath.Join(menus, "cfg", "BAD.json"), `{"sysop":{"lines":[]}}`)
	writeDoctorFixture(t, filepath.Join(menus, "ansi", "BAD.ANS"), "art")
	writeDoctorFixture(t, filepath.Join(menus, "theme.json"), `{"sysopChatScreen":"GONE"}`)
	var checks []doctorCheck
	checkChatScreens(menus, func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	})
	if !hasDoctorCheck(checks, "menus/v3/cfg/BAD.json", doctorFail, "sysop has no typing lines") {
		t.Errorf("bad layout not reported: %#v", checks)
	}
	if !hasDoctorCheck(checks, "menus/v3/cfg/NOART.json", doctorFail, "NOART.ANS") {
		t.Errorf("missing art not reported: %#v", checks)
	}
	if !hasDoctorCheck(checks, "theme.json", doctorWarn, `sysopChatScreen "GONE"`) {
		t.Errorf("missing default screen not reported: %#v", checks)
	}
	for _, c := range checks {
		if c.Name == "menus/v3/cfg/GOOD.json" {
			t.Errorf("good screen reported: %#v", c)
		}
	}
	writeDoctorFixture(t, filepath.Join(menus, "theme.json"), `{"sysopChatScreen": `)
	checks = nil
	checkChatScreens(menus, func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	})
	if !hasDoctorCheck(checks, "theme.json", doctorFail, "cannot load theme.json") {
		t.Errorf("broken theme.json not reported: %#v", checks)
	}
}

// random is a valid default, warned about only when no screen loads.
func TestCheckChatScreensAcceptsRandom(t *testing.T) {
	menus := filepath.Join(t.TempDir(), "menus", "v3")
	for _, sub := range []string{"cfg", "ansi"} {
		if err := os.MkdirAll(filepath.Join(menus, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeDoctorFixture(t, filepath.Join(menus, "theme.json"), `{"sysopChatScreen":"random"}`)
	run := func() []doctorCheck {
		var checks []doctorCheck
		checkChatScreens(menus, func(name string, status doctorSeverity, message, fix string) {
			checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
		})
		return checks
	}
	if checks := run(); !hasDoctorCheck(checks, "theme.json", doctorWarn, "no chat screen loads") {
		t.Errorf("random with no screens not reported: %#v", checks)
	}
	good := `{"sysop":{"lines":[{"row":2,"from":1,"to":80}]},"caller":{"lines":[{"row":4,"from":1,"to":80}]}}`
	writeDoctorFixture(t, filepath.Join(menus, "cfg", "GOOD.json"), good)
	writeDoctorFixture(t, filepath.Join(menus, "ansi", "GOOD.ANS"), "art")
	for _, c := range run() {
		if c.Name == "theme.json" {
			t.Errorf("random with a screen reported: %#v", c)
		}
	}
}

func TestCheckMenuFilesReportsDanglingCommandReferences(t *testing.T) {
	root := t.TempDir()
	menus := filepath.Join(root, "menus", "v3")
	cfgDir := filepath.Join(menus, "cfg")
	mnuDir := filepath.Join(menus, "mnu")
	configDir := filepath.Join(root, "configs")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(mnuDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeDoctorFixture(t, filepath.Join(cfgDir, "MAIN.CFG"), `[
  {"KEYS":"A", "CMD":"GOTO:MISSING"},
  {"KEYS":"B", "CMD":"DOOR:UNKNOWN"},
  {"KEYS":"C", "CMD":"RUN:NOTAREALRUNNABLE"},
  {"KEYS":"D", "CMD":"MSGAREA:NO_AREA"}
]`)
	writeDoctorFixture(t, filepath.Join(mnuDir, "MAIN.MNU"), `{}`)
	writeDoctorFixture(t, filepath.Join(configDir, "doors.json"), `{}`)
	writeDoctorFixture(t, filepath.Join(configDir, "message_areas.json"), `[]`)
	var checks []doctorCheck
	checkMenuFiles(menus, configDir, func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	})
	for _, ref := range []string{`menu "MISSING"`, `door "UNKNOWN"`, `RUN target "NOTAREALRUNNABLE"`, `message area "NO_AREA"`} {
		if !hasDoctorCheck(checks, "menu references", doctorWarn, ref) {
			t.Errorf("missing reference warning for %s: %#v", ref, checks)
		}
	}
}

func TestCheckMenuFilesReportsActualOverlaySource(t *testing.T) {
	root := t.TempDir()
	menus := filepath.Join(root, "menus", "v3")
	baseFile := filepath.Join(menus, "cfg", "DOORSM.CFG")
	overlayFile := filepath.Join(root, "menus.d", "v3", "cfg", "DOORSM.CFG")
	for _, path := range []string{baseFile, overlayFile} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeDoctorFixture(t, baseFile, `[{"CMD":"DOOR:BASEONLY"}]`)
	writeDoctorFixture(t, overlayFile, `[{"CMD":"DOOR:OLDOVERLAY"}]`)
	run := func() []doctorCheck {
		var checks []doctorCheck
		checkMenuFiles(menus, filepath.Join(root, "configs"), func(name string, status doctorSeverity, message, fix string) {
			checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
		})
		return checks
	}
	checks := run()
	if !hasDoctorCheck(checks, "menu references", doctorWarn, `menus.d/v3/cfg/DOORSM.CFG references missing door "OLDOVERLAY"`) {
		t.Fatalf("expected actual overlay source: %#v", checks)
	}
	if hasDoctorCheck(checks, "menu references", doctorWarn, "BASEONLY") {
		t.Fatal("checked shadowed base commands")
	}
	writeDoctorFixture(t, overlayFile, `[]`)
	if checks := run(); !hasDoctorCheck(checks, "menu references", doctorOK, "targets resolve") {
		t.Fatalf("removed overlay commands still reported: %#v", checks)
	}
	if err := os.Remove(overlayFile); err != nil {
		t.Fatal(err)
	}
	if checks := run(); !hasDoctorCheck(checks, "menu references", doctorWarn, `menus/v3/cfg/DOORSM.CFG references missing door "BASEONLY"`) {
		t.Fatalf("expected base source after overlay removal: %#v", checks)
	}
}

func TestCheckBinkdAgreementReportsMismatchedHubAndNodeSettings(t *testing.T) {
	root := t.TempDir()
	cfg := config.FTNConfig{
		SecureInboundPath: filepath.Join(root, "secure"),
		InboundPath:       filepath.Join(root, "in"),
		BinkdOutboundPath: filepath.Join(root, "out"),
		Networks: map[string]config.FTNNetworkConfig{"fsxnet": {
			OwnAddress: "21:1/100",
			Links:      []config.FTNLinkConfig{{Address: "21:1/200", PacketPassword: "pkt", SessionPassword: "session", Hostname: "hub.example", Port: 24554}},
		}},
	}
	data := "domain fsxnet " + filepath.Join(root, "out") + " 21\n" +
		"address 21:1/100@fsxnet\nnode 21:1/200@fsxnet hub.example:24554 wrong-session\n" +
		"inbound " + filepath.Join(root, "secure") + "\ninbound-nonsecure " + filepath.Join(root, "in") + "\n"
	var checks []doctorCheck
	checkBinkdAgreement(data, cfg, root, func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	})
	if !hasDoctorCheck(checks, "binkd.conf agreement", doctorWarn, "session password does not match") {
		t.Fatalf("expected session-password mismatch: %#v", checks)
	}
}

func TestCheckBinkdAgreementFollowsSymlinks(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"secure", "in", "out"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(t.TempDir(), "bbs")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	cfg := config.FTNConfig{
		SecureInboundPath: filepath.Join(link, "secure"),
		InboundPath:       filepath.Join(link, "in"),
		BinkdOutboundPath: filepath.Join(link, "out"),
		Networks: map[string]config.FTNNetworkConfig{"fsxnet": {
			OwnAddress: "21:1/100",
		}},
	}
	data := "domain fsxnet " + filepath.Join(root, "out") + " 21\n" +
		"address 21:1/100@fsxnet\n" +
		"inbound " + filepath.Join(root, "secure") + "\ninbound-nonsecure " + filepath.Join(root, "in") + "\n"
	var checks []doctorCheck
	checkBinkdAgreement(data, cfg, root, func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	})
	if hasDoctorCheck(checks, "binkd.conf agreement", doctorWarn, "does not match") {
		t.Fatalf("a symlinked path was reported as a mismatch: %#v", checks)
	}
}

func TestCheckIPListsAcceptsInlineComments(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "blocklist.txt")
	data := "# header\n192.0.2.1 # auto-blocked 2026-10-01: too many failed logins\n198.51.100.0/24 # range\nnot-an-ip # bad\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	var checks []doctorCheck
	checkIPLists(config.ServerConfig{IPBlocklistPath: path}, root, func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	})
	var warnings int
	for _, c := range checks {
		if c.Status == doctorWarn {
			warnings++
		}
	}
	if warnings != 1 || !hasDoctorCheck(checks, "IP blocklist", doctorWarn, `invalid IP address "not-an-ip"`) {
		t.Fatalf("want one warning, for not-an-ip: %#v", checks)
	}
}

func TestCheckInfoFormsChecksRequiredLoginHookAndTemplates(t *testing.T) {
	root := t.TempDir()
	configDir := filepath.Join(root, "configs")
	formsDir := filepath.Join(root, "data", "infoforms")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(formsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeDoctorFixture(t, filepath.Join(formsDir, "config.json"), `{"required_forms":"15"}`)
	writeDoctorFixture(t, filepath.Join(configDir, "login.json"), `[]`)
	var checks []doctorCheck
	checkInfoFormSetup(configDir, root, config.ServerConfig{SysOpLevel: 255, CoSysOpLevel: 250}, func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	})
	if !hasDoctorCheck(checks, "InfoForms", doctorWarn, "does not run INFOFORMREQUIRED") {
		t.Errorf("expected missing login hook warning: %#v", checks)
	}
	if !hasDoctorCheck(checks, "InfoForms", doctorWarn, "required form 1 template is missing") {
		t.Errorf("expected required form template warning: %#v", checks)
	}
	if !hasDoctorCheck(checks, "InfoForms", doctorWarn, "required form 5 template is missing") {
		t.Errorf("expected required form template warning: %#v", checks)
	}
}

func TestCheckDefaultSysopPasswordFindsBootstrapCredential(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "data", "users", "users.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	writeDoctorFixture(t, path, `[{"handle":"Felonius","accessLevel":255,"passwordHash":"`+string(hash)+`"}]`)
	var checks []doctorCheck
	checkDefaultSysopPassword(root, config.ServerConfig{SysOpLevel: 255}, func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	})
	if !hasDoctorCheck(checks, "default sysop credentials", doctorWarn, "published default password") {
		t.Fatalf("expected default-password warning: %#v", checks)
	}
}

// TestCheckUserCreationDates: users with no sign-up date are listed, as a
// note while no ACS string uses AGE and a warning once one does, since the
// whole string then fails for them; deleted users are left out, and a board
// where every user has one says so.
func TestCheckUserCreationDates(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "data", "users", "users.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	run := func() []doctorCheck {
		var checks []doctorCheck
		checkUserCreationDates(root, func(name string, status doctorSeverity, message, fix string) {
			checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
		})
		return checks
	}
	writeDoctorFixture(t, path, `[{"id":1,"handle":"Sysop","createdAt":"2026-01-02T03:04:05Z"},
		{"id":2,"handle":"Old Timer"},
		{"id":3,"handle":"Gone","deletedUser":true}]`)
	checks := run()
	if !hasDoctorCheck(checks, "user sign-up dates", doctorInfo, "none uses AGE now: Old Timer (#2)") {
		t.Fatalf("checks = %#v", checks)
	}
	// Once a string uses AGE, it fails as a whole for them: a warning.
	if err := os.MkdirAll(filepath.Join(root, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeDoctorFixture(t, filepath.Join(root, "configs", "conferences.json"), `[{"id": 1, "tag": "VETS", "acs": "SYSOP|AGE>=30"}]`)
	checks = run()
	if !hasDoctorCheck(checks, "user sign-up dates", doctorWarn, "fails as a whole for them, whatever its other parts say (used in configs/conferences.json conference 1 (VETS) acs): Old Timer (#2)") {
		t.Fatalf("checks = %#v", checks)
	}
	writeDoctorFixture(t, path, `[{"id":1,"handle":"Sysop","createdAt":"2026-01-02T03:04:05Z"}]`)
	if checks := run(); !hasDoctorCheck(checks, "user sign-up dates", doctorOK, "every user has a sign-up date") {
		t.Fatalf("checks = %#v", checks)
	}
	writeDoctorFixture(t, path, `[{"id":1,"handle":"Sysop","createdAt":"2026-01-02"}]`)
	if checks := run(); !hasDoctorCheck(checks, "user sign-up dates", doctorWarn, "users.json can't be read") {
		t.Fatalf("checks = %#v", checks)
	}
}

func TestCheckShippedMenuReferencesResolve(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	var checks []doctorCheck
	checkMenuFiles(filepath.Join(root, "menus", "v3"), filepath.Join(root, "templates", "configs"), func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	})
	for _, check := range checks {
		if check.Name == "menu references" && check.Status != doctorOK {
			t.Errorf("shipped menu reference check is %s: %s", check.Status, check.Message)
		}
	}
}

func TestCheckBadUserNamesRequiresAtLeastOnePattern(t *testing.T) {
	configDir := t.TempDir()
	path := filepath.Join(configDir, "badusers.txt")
	writeDoctorFixture(t, path, "; comments only\n# no rules\n\n")
	var checks []doctorCheck
	checkBadUserNames(configDir, func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	})
	if !hasDoctorCheck(checks, "bad user names", doctorWarn, "no blocked names") {
		t.Fatalf("expected empty-list warning: %#v", checks)
	}
	writeDoctorFixture(t, path, "admin*\n")
	checks = nil
	checkBadUserNames(configDir, func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	})
	if !hasDoctorCheck(checks, "bad user names", doctorOK, "1 blocked name pattern") {
		t.Fatalf("expected non-empty list pass: %#v", checks)
	}
}

func TestCheckUnknownTopLevelKeysFindsNestedTypos(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ftn.json")
	writeDoctorFixture(t, path, `{"_comment":"allowed metadata","networks":{"fsxnet":{"own_addres":"21:1/100"}}}`)
	var checks []doctorCheck
	checkUnknownTopLevelKeys(path, reflect.TypeOf(config.FTNConfig{}), func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	})
	if !hasDoctorCheck(checks, "configs/ftn.json", doctorWarn, "networks.fsxnet.own_addres") {
		t.Fatalf("expected nested key typo warning: %#v", checks)
	}
	if strings.Contains(checks[0].Message, "_comment") {
		t.Fatalf("expected _comment to be accepted: %#v", checks)
	}
}

func TestFixDoctorDirectoriesDryRunDoesNotCreatePaths(t *testing.T) {
	root := t.TempDir()
	fixes := fixDoctorDirectories(root, true)
	if len(fixes) != len(doctorDirectoryFixes) {
		t.Fatalf("got %d planned fixes, want %d", len(fixes), len(doctorDirectoryFixes))
	}
	for i, fix := range fixes {
		if fix.Status != "would-create" {
			t.Errorf("fix %q status = %q, want would-create", fix.Path, fix.Status)
		}
		if fix.Path != doctorDirectoryFixes[i] {
			t.Errorf("fix %d path = %q, want %q", i, fix.Path, doctorDirectoryFixes[i])
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(fix.Path))); !os.IsNotExist(err) {
			t.Errorf("dry run created %q or returned unexpected stat error: %v", fix.Path, err)
		}
	}
}

func TestFixDoctorDirectoriesCreatesMissingPaths(t *testing.T) {
	root := t.TempDir()
	fixes := fixDoctorDirectories(root, false)
	if len(fixes) != len(doctorDirectoryFixes) {
		t.Fatalf("got %d fixes, want %d", len(fixes), len(doctorDirectoryFixes))
	}
	for _, fix := range fixes {
		path := filepath.Join(root, filepath.FromSlash(fix.Path))
		info, err := os.Stat(path)
		if err != nil {
			t.Errorf("stat created directory %q: %v", fix.Path, err)
			continue
		}
		if !info.IsDir() {
			t.Errorf("created path %q is not a directory", fix.Path)
		}
		if fix.Status != "fixed" {
			t.Errorf("fix %q status = %q, want fixed", fix.Path, fix.Status)
		}
	}
}

func TestJSONErrorLocationIncludesLineAndColumn(t *testing.T) {
	data := []byte("{\n  \"name\": true,\n  \"count\": ]\n}")
	var decoded struct {
		Name string `json:"name"`
	}
	err := json.Unmarshal(data, &decoded)
	if err == nil {
		t.Fatal("expected malformed JSON error")
	}
	got := jsonErrorLocation(data, err)
	if !strings.Contains(got, "line 3, column") {
		t.Fatalf("location = %q, want line 3 and a column", got)
	}
}

func hasDoctorCheck(checks []doctorCheck, name string, status doctorSeverity, messagePart string) bool {
	for _, check := range checks {
		if check.Name == name && check.Status == status && strings.Contains(check.Message, messagePart) {
			return true
		}
	}
	return false
}

func writeDoctorFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestCheckBadUserNamesConfiguredInvalidFile checks that doctor uses the selected
// rules file and reports invalid content as a warning.
func TestCheckBadUserNamesConfiguredInvalidFile(t *testing.T) {
	dir := t.TempDir()
	custom := filepath.Join(dir, "custom.txt")
	writeDoctorFixture(t, custom, "admin*\n")
	var checks []doctorCheck
	add := func(name string, status doctorSeverity, message, fix string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Message: message, Fix: fix})
	}
	checkBadUserNames(dir, add, config.ServerConfig{BadUsersPath: custom})
	if !hasDoctorCheck(checks, "bad user names", doctorOK, "1 blocked name pattern") {
		t.Fatalf("configured file: %#v", checks)
	}
	writeDoctorFixture(t, custom, "admin*\n\xff")
	checks = nil
	checkBadUserNames(dir, add, config.ServerConfig{BadUsersPath: custom})
	if !hasDoctorCheck(checks, "bad user names", doctorWarn, "invalid") {
		t.Fatalf("invalid file: %#v", checks)
	}
}

func TestDoctorWarnsOnMissingAndUnknownMenuCommands(t *testing.T) {
	dir := t.TempDir()
	writeDoctorFixture(t, filepath.Join(dir, "doors.json"), `[
 {"code":"EMPTY","type":"menu_command"},
 {"code":"BAD","type":"menu_command","command":"RUN:UNKNOWN"},
 {"code":"OK","type":"menu_command","command":"RUN:TERMINFO","commands":["./missing"]}
 ]`)
	var warnings []string
	checkDoors(dir, dir, func(_ string, status doctorSeverity, msg, _ string) {
		if status == doctorWarn {
			warnings = append(warnings, msg)
		}
	})
	if len(warnings) != 2 || !strings.Contains(warnings[0], "BAD") || !strings.Contains(warnings[1], "EMPTY") {
		t.Fatalf("warnings %v", warnings)
	}
}
