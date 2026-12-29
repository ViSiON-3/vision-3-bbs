package scheduler

import (
	"fmt"
	"math/bits"
	"strconv"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

// TimingKind is how an event's schedule reads to a sysop.
type TimingKind int

// The kinds of schedule.
const (
	TimingNone     TimingKind = iota // no schedule: started at boot or after another event
	TimingTimed                      // at a time of day, on some weekdays
	TimingInterval                   // every so many minutes
	TimingCron                       // a cron expression that is neither
)

// Timing is an event's schedule in a sysop's terms. ParseTiming reads one
// from a cron expression and Cron writes it back.
type Timing struct {
	Kind         TimingKind
	Hour, Minute int     // TimingTimed
	Days         [7]bool // TimingTimed, by time.Weekday
	Every        int     // TimingInterval, in minutes
	Expr         string  // the expression as it was read; what TimingCron writes
}

// EveryDay is Timing.Days with every weekday on.
var EveryDay = [7]bool{true, true, true, true, true, true, true}

const minutesPerDay = 24 * 60

// ParseTiming reads a schedule from events.json. Whatever the friendly kinds
// can't express exactly, an expression the scheduler would refuse included,
// is TimingCron, so writing a Timing back never changes when an event runs.
func ParseTiming(expr string) Timing {
	expr = strings.TrimSpace(expr)
	t := Timing{Kind: TimingCron, Expr: expr}
	if expr == "" {
		t.Kind = TimingNone
		return t
	}
	parsed, err := parseCron(expr)
	if err != nil || strings.Contains(expr, "TZ=") {
		return t
	}
	switch s := parsed.(type) {
	case cron.ConstantDelaySchedule:
		if s.Delay%time.Minute == 0 {
			t.Kind, t.Every = TimingInterval, int(s.Delay/time.Minute)
		}
	case *cron.SpecSchedule:
		// With a day of the month given as well, cron runs on either day,
		// so only a plain * there leaves the weekdays in charge.
		const star = 1 << 63
		if s.Dom&star == 0 || !allSet(s.Month, 1, 12) {
			return t
		}
		if bits.OnesCount64(s.Minute&^star) == 1 && bits.OnesCount64(s.Hour&^star) == 1 {
			t.Kind = TimingTimed
			t.Minute, t.Hour = bits.TrailingZeros64(s.Minute), bits.TrailingZeros64(s.Hour)
			for d := range t.Days {
				t.Days[d] = s.Dow&(1<<d) != 0
			}
		} else if every := clockInterval(s.Minute, s.Hour); every > 0 && allSet(s.Dow, 0, 6) {
			t.Kind, t.Every = TimingInterval, every
		}
	}
	return t
}

// allSet reports whether a cron field matches every value from lo to hi.
func allSet(field uint64, lo, hi int) bool {
	for i := lo; i <= hi; i++ {
		if field&(1<<i) == 0 {
			return false
		}
	}
	return true
}

// clockInterval is the number of minutes between runs of a schedule that
// starts at midnight and is evenly spaced all day, or 0 for any other. A step
// that doesn't divide the hour isn't: */45 runs at :00 and :45.
func clockInterval(minute, hour uint64) int {
	if n := evenStep(minute, 60); n > 0 && n < 60 {
		if allSet(hour, 0, 23) {
			return n
		}
		return 0
	} else if n == 60 {
		return evenStep(hour, 24) * 60
	}
	return 0
}

// evenStep is the step n when a field matches exactly 0, n, 2n... below size
// and n divides size; size itself when it matches only 0; else 0.
func evenStep(field uint64, size int) int {
	field &^= 1 << 63
	count := bits.OnesCount64(field)
	if count == 0 || size%count != 0 {
		return 0
	}
	step := size / count
	for i := 0; i < size; i += step {
		if field&(1<<i) == 0 {
			return 0
		}
	}
	return step
}

// Cron is the schedule as events.json stores it. An interval that fits the
// clock is written so that it runs at the same minutes whenever the board
// started; any other counts from when the schedule was loaded.
func (t Timing) Cron() string {
	switch t.Kind {
	case TimingTimed:
		return fmt.Sprintf("%d %d * * %s", t.Minute, t.Hour, cronDays(t.Days))
	case TimingInterval:
		switch n := t.Every; {
		case n == 1:
			return "* * * * *"
		case n < 60 && 60%n == 0:
			return fmt.Sprintf("*/%d * * * *", n)
		case n == 60:
			return "0 * * * *"
		case n < minutesPerDay && n%60 == 0 && minutesPerDay%n == 0:
			return fmt.Sprintf("0 */%d * * *", n/60)
		default:
			return fmt.Sprintf("@every %dm", n)
		}
	case TimingCron:
		return t.Expr
	}
	return ""
}

// cronDays is a weekday field, "*" for every day.
func cronDays(days [7]bool) string {
	if days == EveryDay {
		return "*"
	}
	return dayRuns(days, strconv.Itoa)
}

// dayRuns lists the days that are on, with three or more in a row as a range.
func dayRuns(days [7]bool, name func(int) string) string {
	var parts []string
	for d := 0; d < len(days); d++ {
		if !days[d] {
			continue
		}
		end := d
		for end+1 < len(days) && days[end+1] {
			end++
		}
		if end-d >= 2 {
			parts = append(parts, name(d)+"-"+name(end))
			d = end
			continue
		}
		parts = append(parts, name(d))
	}
	return strings.Join(parts, ",")
}

// String says when the event runs: "Daily at 03:00", "Sundays at 04:30",
// "Mon-Fri at 08:00", "Every 15 minutes". TimingCron is its expression and
// TimingNone is "".
func (t Timing) String() string {
	switch t.Kind {
	case TimingTimed:
		return fmt.Sprintf("%s at %02d:%02d", describeDays(t.Days), t.Hour, t.Minute)
	case TimingInterval:
		switch {
		case t.Every == 1:
			return "Every minute"
		case t.Every == 60:
			return "Every hour"
		case t.Every%60 == 0:
			return fmt.Sprintf("Every %d hours", t.Every/60)
		}
		return fmt.Sprintf("Every %d minutes", t.Every)
	case TimingCron:
		return t.Expr
	}
	return ""
}

func describeDays(days [7]bool) string {
	if days == EveryDay {
		return "Daily"
	}
	only, count := 0, 0
	for d, on := range days {
		if on {
			only, count = d, count+1
		}
	}
	if count == 1 {
		return time.Weekday(only).String() + "s"
	}
	return dayRuns(days, func(d int) string { return time.Weekday(d).String()[:3] })
}

// ValidateSchedule returns why the scheduler would refuse a cron expression,
// nil when it would run it.
func ValidateSchedule(expr string) error {
	_, err := parseCron(expr)
	return err
}

// parseCron is cron.ParseStandard, which panics on a time zone with no space
// after it, with an error for that.
func parseCron(expr string) (cron.Schedule, error) {
	hasZone := strings.HasPrefix(expr, "TZ=") || strings.HasPrefix(expr, "CRON_TZ=")
	if hasZone && !strings.Contains(expr, " ") {
		return nil, fmt.Errorf("no schedule after the time zone: %s", expr)
	}
	return cron.ParseStandard(expr)
}
