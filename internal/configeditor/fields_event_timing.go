package configeditor

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/scheduler"
	"github.com/ViSiON-3/vision-3-bbs/internal/uitext"
)

// The fields that say when an event runs. events.json keeps its cron
// expression; these show it as a time and days or an interval, and write it
// back as cron. One they can't express is edited as cron.

// eventTimingKinds are the Event Type choices, in the picker's order.
var eventTimingKinds = []struct {
	kind          scheduler.TimingKind
	name, explain string
}{
	{scheduler.TimingTimed, "Timed", "at a set time, on the days you choose"},
	{scheduler.TimingInterval, "Interval", "every so many minutes"},
	{scheduler.TimingNone, "None", "only at start or after another event"},
	{scheduler.TimingCron, "Advanced (cron)", "a cron expression"},
}

// maxEventInterval is the longest interval the editor takes, a week.
const maxEventInterval = 7 * 24 * 60

// eventTiming is the event's schedule as its fields show it: as cron, whatever
// it says, once the sysop has chosen Advanced for this record.
func (m *Model) eventTiming(e *config.EventConfig) scheduler.Timing {
	t := editableTiming(e)
	if m.eventAsCron {
		t.Kind = scheduler.TimingCron
	}
	return t
}

// editableTiming is the event's schedule, as cron when it is an interval too
// long for its field.
func editableTiming(e *config.EventConfig) scheduler.Timing {
	t := scheduler.ParseTiming(e.Schedule)
	if t.Kind == scheduler.TimingInterval && t.Every > maxEventInterval {
		t.Kind = scheduler.TimingCron
	}
	return t
}

// eventTimingFields returns the Event Type field and the ones that go with
// the type, from row on.
func (m *Model) eventTimingFields(e *config.EventConfig, row int) []fieldDef {
	fields := []fieldDef{{
		Label: "Event Type", Help: "When to run it; Run At Start and Run After also apply", Type: ftLookup, Col: 3, Row: row, Width: 20,
		Get: func() string {
			for _, k := range eventTimingKinds {
				if k.kind == m.eventTiming(e).Kind {
					return k.name
				}
			}
			return ""
		},
		Set: func(val string) error { return setEventTimingKind(e, val) },
		AfterSet: func(cur *Model, val string) {
			cur.eventAsCron = val == eventTimingName(scheduler.TimingCron)
		},
		LookupItems: func() []LookupItem {
			var items []LookupItem
			for _, k := range eventTimingKinds {
				items = append(items, LookupItem{Value: k.name, Display: k.name + " - " + k.explain})
			}
			return items
		},
	}}
	switch m.eventTiming(e).Kind {
	case scheduler.TimingTimed:
		fields = append(fields, fieldDef{
			Label: "Time", Help: "Time of day, 00:00 to 23:59", Type: ftString, Col: 3, Row: row + 1, Width: 5,
			Get: func() string {
				t := scheduler.ParseTiming(e.Schedule)
				return fmt.Sprintf("%02d:%02d", t.Hour, t.Minute)
			},
			Set: func(val string) error {
				t := scheduler.ParseTiming(e.Schedule)
				var err error
				if t.Hour, t.Minute, err = parseEventTime(val); err != nil {
					return err
				}
				e.Schedule = t.Cron()
				return nil
			},
		})
		for d := range 7 {
			name := time.Weekday(d).String()
			fields = append(fields, fieldDef{
				Label: name, Strip: "Days to Run", StripName: name[:3],
				Help: "Run on " + name + "s; Left and Right choose a day", Type: ftYesNo, Col: 3, Row: row + 2, Width: 1,
				Get: func() string { return uitext.BoolToYN(scheduler.ParseTiming(e.Schedule).Days[d]) },
				Set: func(val string) error {
					t := scheduler.ParseTiming(e.Schedule)
					t.Days[d] = uitext.YNToBool(val)
					if t.Days == [7]bool{} {
						return errors.New("at least one day must be on (Enabled stops an event)")
					}
					e.Schedule = t.Cron()
					return nil
				},
			})
		}
	case scheduler.TimingInterval:
		fields = append(fields, fieldDef{
			Label: "Every (min)", Help: "Minutes between runs, such as 15, or 120 for every 2 hours", Type: ftInteger, Col: 3, Row: row + 1, Width: 5, Min: 1, Max: maxEventInterval,
			Get: func() string { return strconv.Itoa(scheduler.ParseTiming(e.Schedule).Every) },
			Set: func(val string) error {
				n, err := strconv.Atoi(val)
				if err != nil {
					return err
				}
				if n == scheduler.ParseTiming(e.Schedule).Every {
					return nil // "@every 15m" and "*/15" run at different minutes
				}
				e.Schedule = scheduler.Timing{Kind: scheduler.TimingInterval, Every: n}.Cron()
				return nil
			},
		})
	case scheduler.TimingCron:
		fields = append(fields, fieldDef{
			Label: "Schedule", Help: "Cron: minute hour day month weekday, e.g. 0 3 1 * * for 3am on the 1st of the month", Type: ftString, Col: 3, Row: row + 1, Width: 45, MaxLen: 200,
			Get: func() string { return e.Schedule },
			Set: func(val string) error {
				val = strings.TrimSpace(val)
				if val != "" {
					if err := scheduler.ValidateSchedule(val); err != nil {
						return err
					}
				}
				e.Schedule = val
				return nil
			},
		})
	}
	return fields
}

func eventTimingName(kind scheduler.TimingKind) string {
	for _, k := range eventTimingKinds {
		if k.kind == kind {
			return k.name
		}
	}
	return ""
}

// setEventTimingKind changes e's schedule to the type named: as it is when it
// already reads as that type, else a usual one to start from.
func setEventTimingKind(e *config.EventConfig, name string) error {
	was := editableTiming(e)
	for _, k := range eventTimingKinds {
		if k.name != name {
			continue
		}
		if k.kind == was.Kind {
			return nil
		}
		switch k.kind {
		case scheduler.TimingTimed:
			e.Schedule = scheduler.Timing{Kind: k.kind, Hour: 3, Days: scheduler.EveryDay}.Cron()
		case scheduler.TimingInterval:
			e.Schedule = scheduler.Timing{Kind: k.kind, Every: 15}.Cron()
		case scheduler.TimingNone:
			e.Schedule = ""
		}
		return nil
	}
	return fmt.Errorf("unknown event type %q", name)
}

// parseEventTime reads a time of day typed as H:MM or HH:MM.
func parseEventTime(s string) (hour, minute int, err error) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, 0, errors.New("must be a time from 00:00 to 23:59")
	}
	return t.Hour(), t.Minute(), nil
}

// eventRuns says when an event runs, for the event list: its schedule, else
// what else starts it. A + marks one that also has another trigger.
func eventRuns(events []config.EventConfig, e config.EventConfig) string {
	after := ""
	if e.RunAfter != "" {
		name := e.RunAfter
		for _, other := range events {
			if other.ID == e.RunAfter && other.Name != "" {
				name = other.Name
			}
		}
		after = fmt.Sprintf("After %q", name)
	}
	var runs []string
	if schedule := scheduler.ParseTiming(e.Schedule).String(); schedule != "" {
		runs = append(runs, schedule)
	}
	if e.RunAtStartup {
		runs = append(runs, "At startup")
	}
	if after != "" {
		runs = append(runs, after)
	}
	switch len(runs) {
	case 0:
		return "Never"
	case 1:
		return runs[0]
	}
	return runs[0] + " +"
}
