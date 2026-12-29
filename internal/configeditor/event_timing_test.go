package configeditor

import (
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

// editEvent opens the event editor on one event with the given schedule.
func editEvent(t *testing.T, schedule string) Model {
	t.Helper()
	m, _ := newDiskModel(t)
	m.configs.Events.Events = []config.EventConfig{
		{ID: "clean", Name: "Clean up", Schedule: schedule, Enabled: true},
		{ID: "poll", Name: "FTN poll", Schedule: "*/15 * * * *"},
	}
	return press(t, openRecordList(t, m, "event"), "enter")
}

// chooseType picks an Event Type by moving to it in the picker.
func chooseType(t *testing.T, m Model, name string) Model {
	t.Helper()
	m = press(t, gotoField(t, m, "Event Type"), "enter")
	if m.mode != modeLookupPicker {
		t.Fatalf("mode = %v, want the picker", m.mode)
	}
	for m.pickerItems[m.pickerCursor].Value != name {
		before := m.pickerCursor
		if m = press(t, m, "down"); m.pickerCursor == before {
			m = press(t, m, "home")
			for m.pickerItems[m.pickerCursor].Value != name {
				m = press(t, m, "down")
			}
		}
	}
	return press(t, m, "enter")
}

func eventLabels(m Model) string {
	var labels []string
	for _, f := range m.recordFields {
		labels = append(labels, f.Label)
	}
	return strings.Join(labels, ",")
}

func wantSchedule(t *testing.T, m Model, want string) {
	t.Helper()
	if got := m.configs.Events.Events[0].Schedule; got != want {
		t.Errorf("schedule = %q, want %q", got, want)
	}
}

// Each type shows its own fields, and choosing one starts it from something
// that runs.
func TestEventTypeFields(t *testing.T) {
	const days = "Sunday,Monday,Tuesday,Wednesday,Thursday,Friday,Saturday"
	const rest = ",Command,Args,Working Dir,Timeout (sec),Enabled,Run At Start,Run After,Delay After"
	m := editEvent(t, "")
	if got := eventLabels(m); got != "Name,Event Type"+rest {
		t.Errorf("no schedule: %s", got)
	}
	m = chooseType(t, m, "Timed")
	if got := eventLabels(m); got != "Name,Event Type,Time,"+days+rest {
		t.Errorf("timed: %s", got)
	}
	wantSchedule(t, m, "0 3 * * *")
	wantScreen(t, m, "Time             : 03:00", "Days to Run      : Sun Y  Mon Y  Tue Y  Wed Y  Thu Y  Fri Y  Sat Y")
	m = chooseType(t, m, "Interval")
	if got := eventLabels(m); got != "Name,Event Type,Every (min)"+rest {
		t.Errorf("interval: %s", got)
	}
	wantSchedule(t, m, "*/15 * * * *")
	m = chooseType(t, m, "None")
	wantSchedule(t, m, "")
	m = chooseType(t, m, "Advanced (cron)")
	if got := eventLabels(m); got != "Name,Event Type,Schedule"+rest {
		t.Errorf("advanced: %s", got)
	}
	if !m.dirty {
		t.Error("the editor has nothing to save")
	}
}

func TestEventTimeAndDays(t *testing.T) {
	m := editEvent(t, "0 3 * * *")
	m = press(t, gotoField(t, m, "Time"), "enter")
	for _, bad := range []string{"24:00", "3:60", "3", "noon", ""} {
		m = press(t, replaceText(t, m, bad), "enter")
		if m.mode != modeRecordField || !strings.Contains(m.message, "00:00 to 23:59") {
			t.Errorf("%q: mode %v message %q", bad, m.mode, m.message)
		}
	}
	m = press(t, replaceText(t, m, "4:30"), "enter")
	wantSchedule(t, m, "30 4 * * *")

	// The days are one stop for Up and Down, and Left and Right go along them.
	if got := m.recordFields[m.editField].Label; got != "Sunday" {
		t.Fatalf("after Time comes %q, want Sunday", got)
	}
	m = press(t, m, "left") // nothing before Sunday
	m = press(t, m, "space", "right", "right", "right", "right", "right", "right", "enter")
	wantSchedule(t, m, "30 4 * * 1-5")
	m = press(t, m, "right") // nothing after Saturday
	if got := m.recordFields[m.editField].Label; got != "Saturday" {
		t.Errorf("Right from Saturday went to %q", got)
	}
	if m = press(t, m, "down"); m.recordFields[m.editField].Label != "Command" {
		t.Errorf("Down went to %q, want Command", m.recordFields[m.editField].Label)
	}
	if m = press(t, m, "up"); m.recordFields[m.editField].Label != "Sunday" {
		t.Errorf("Up went to %q, want Sunday", m.recordFields[m.editField].Label)
	}
	if m = press(t, m, "up"); m.recordFields[m.editField].Label != "Time" {
		t.Errorf("Up went to %q, want Time", m.recordFields[m.editField].Label)
	}

	// The last day can't be turned off.
	m = editEvent(t, "0 3 * * 2")
	m = press(t, gotoField(t, m, "Sunday"), "right", "right", "space")
	wantSchedule(t, m, "0 3 * * 2")
	wantScreen(t, m, "at least one day must be on")
}

func TestEventInterval(t *testing.T) {
	m := editEvent(t, "*/15 * * * *")
	m = press(t, gotoField(t, m, "Every (min)"), "enter")
	m = press(t, replaceText(t, m, "0"), "enter")
	if m.mode != modeRecordField {
		t.Error("an interval of 0 was taken")
	}
	m = press(t, replaceText(t, m, "45"), "enter")
	wantSchedule(t, m, "@every 45m")
	if got := findField(t, m.recordFields, "Every (min)").Get(); got != "45" {
		t.Errorf("interval reads back as %s", got)
	}
}

// Enter on an interval that was not edited keeps the schedule as written:
// "@every 15m" counts from startup, "*/15" runs on the quarter hours.
func TestEventIntervalUnchanged(t *testing.T) {
	m := editEvent(t, "@every 15m")
	m = press(t, gotoField(t, m, "Every (min)"), "enter", "enter")
	wantSchedule(t, m, "@every 15m")
	m = press(t, gotoField(t, m, "Every (min)"), "enter")
	m = press(t, replaceText(t, m, "20"), "enter")
	wantSchedule(t, m, "*/20 * * * *")
}

// An interval longer than Every (min) can hold is edited as cron, not cut to
// the field's width.
func TestEventIntervalTooLong(t *testing.T) {
	const tenWeeks = "@every 100800m"
	m := editEvent(t, tenWeeks)
	wantScreen(t, m, "Advanced (cron)", tenWeeks)
	m = press(t, gotoField(t, m, "Schedule"), "enter", "enter")
	wantSchedule(t, m, tenWeeks)
	m = chooseType(t, m, "Interval")
	wantSchedule(t, m, "*/15 * * * *")
	findField(t, m.recordFields, "Every (min)")

	m = editEvent(t, "@every 10080m") // a week still fits
	m = press(t, gotoField(t, m, "Every (min)"), "enter", "enter")
	wantSchedule(t, m, "@every 10080m")
}

// A schedule the fields can't express is shown and kept as cron, and one they
// can stays as cron only while the sysop edits it that way.
func TestEventAdvancedSchedule(t *testing.T) {
	m := editEvent(t, "0 3 1 * *")
	wantScreen(t, m, "Advanced (cron)", "0 3 1 * *")
	m = chooseType(t, m, "Advanced (cron)") // as it was
	wantSchedule(t, m, "0 3 1 * *")
	m = press(t, gotoField(t, m, "Schedule"), "enter")
	m = press(t, replaceText(t, m, "61 * * * *"), "enter")
	if m.mode != modeRecordField || !strings.HasPrefix(m.message, "Invalid:") {
		t.Errorf("a bad expression was taken: mode %v message %q", m.mode, m.message)
	}
	m = press(t, replaceText(t, m, "TZ=UTC"), "enter")
	if m.mode != modeRecordField || !strings.HasPrefix(m.message, "Invalid:") {
		t.Errorf("a time zone alone was taken: mode %v message %q", m.mode, m.message)
	}
	m = press(t, replaceText(t, m, "0 5 * * *"), "enter")
	wantSchedule(t, m, "0 5 * * *")
	findField(t, m.recordFields, "Schedule")

	m = press(t, m, "esc", "enter")
	findField(t, m.recordFields, "Time")
	m = chooseType(t, m, "Advanced (cron)")
	wantSchedule(t, m, "0 5 * * *")
	m = press(t, m, "pgdown") // the next event's own type
	findField(t, m.recordFields, "Every (min)")
	m = press(t, m, "pgup")
	findField(t, m.recordFields, "Time")
}

// Looking through an event changes nothing, however its schedule is written.
func TestEventScheduleKeptUntilEdited(t *testing.T) {
	for _, schedule := range []string{"@daily", "0,30 * * * *", "0 8 * * MON-FRI", "*/45 * * * *", "nonsense"} {
		m := editEvent(t, schedule)
		for range m.recordFields {
			m = press(t, m, "down")
		}
		m = press(t, m, "pgdown", "pgup", "esc")
		wantSchedule(t, m, schedule)
		if m.dirty {
			t.Errorf("%q: looking made a change to save", schedule)
		}
	}
}

func TestEventListSaysWhenEventsRun(t *testing.T) {
	m, _ := newDiskModel(t)
	m.configs.Events.Events = []config.EventConfig{
		{ID: "a", Name: "Nightly", Schedule: "0 3 * * *", Enabled: true},
		{ID: "b", Name: "FTN poll", Schedule: "*/15 * * * *", RunAtStartup: true},
		{ID: "c", Name: "Weekday report", Schedule: "0 8 * * 1-5"},
		{ID: "d", Name: "Monthly", Schedule: "0 3 1 * *"},
		{ID: "e", Name: "Daemon", RunAtStartup: true},
		{ID: "f", Name: "Toss", RunAfter: "b"},
		{ID: "g", Name: "Orphan", RunAfter: "gone"},
		{ID: "h", Name: "Idle"},
	}
	m = openRecordList(t, m, "event")
	wantScreen(t, m, "Runs", "Daily at 03:00            Y", "Every 15 minutes +        N", "Mon-Fri at 08:00", "0 3 1 * *",
		"At startup", `After "FTN poll"`, `After "gone"`, "Never")
}

// The widest row and the headings fit the box.
func TestEventListFitsItsBox(t *testing.T) {
	m, _ := newDiskModel(t)
	m.configs.Events.Events = []config.EventConfig{{
		ID: "a", Name: strings.Repeat("Long name ", 8), Schedule: "2,7,12,17,22,27,32,37,42,47,52,57 * * * *", Enabled: true,
	}}
	m = openRecordList(t, m, "event")
	wantScreen(t, m, "On │", "… Y  │")
}
