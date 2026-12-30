package main

import "testing"

// The doctor must name a scriptNetwork limit that can't be used, and say
// nothing of ones that can.
func TestDoctorReportsScriptNetworkProblems(t *testing.T) {
	report := inspectBoard(themeBoard(t, `{"scriptNetwork": {"wsQueue": 5000}}`, "v3"))
	if !hasDoctorCheck(report.Checks, "Script networking", doctorWarn, "wsQueue is 5000, must be 1-1024; using the default, 32") {
		t.Errorf("no warning about wsQueue: %+v", report.Checks)
	}
	report = inspectBoard(themeBoard(t, `{"scriptNetwork": {"wsQueue": 16}}`, "v3"))
	if hasDoctorCheck(report.Checks, "Script networking", doctorWarn, "") {
		t.Error("a usable limit was reported")
	}
}
