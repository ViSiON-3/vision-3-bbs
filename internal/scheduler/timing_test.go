package scheduler

import (
	"testing"
	"time"

	"github.com/robfig/cron/v3"
)

// The friendly reading of a schedule, and what is written back for it.
func TestParseTiming(t *testing.T) {
	for _, tc := range []struct {
		expr, says, cron string
		kind             TimingKind
	}{
		{"0 3 * * *", "Daily at 03:00", "0 3 * * *", TimingTimed},
		{"@daily", "Daily at 00:00", "0 0 * * *", TimingTimed},
		{"@weekly", "Sundays at 00:00", "0 0 * * 0", TimingTimed},
		{"30 4 * * SUN", "Sundays at 04:30", "30 4 * * 0", TimingTimed},
		{"0 8 * * 1-5", "Mon-Fri at 08:00", "0 8 * * 1-5", TimingTimed},
		{"0 8 * * 1,2,3,4,5", "Mon-Fri at 08:00", "0 8 * * 1-5", TimingTimed},
		{"59 23 * * 6,0", "Sun,Sat at 23:59", "59 23 * * 0,6", TimingTimed},
		{"0 1 * * 0,2-4,6", "Sun,Tue-Thu,Sat at 01:00", "0 1 * * 0,2-4,6", TimingTimed},
		{"0 0 * * 0-6", "Daily at 00:00", "0 0 * * *", TimingTimed},
		{"* * * * *", "Every minute", "* * * * *", TimingInterval},
		{"*/15 * * * *", "Every 15 minutes", "*/15 * * * *", TimingInterval},
		{"0,30 * * * *", "Every 30 minutes", "*/30 * * * *", TimingInterval},
		{"@hourly", "Every hour", "0 * * * *", TimingInterval},
		{"0 */2 * * *", "Every 2 hours", "0 */2 * * *", TimingInterval},
		{"@every 45m", "Every 45 minutes", "@every 45m", TimingInterval},
		{"@every 1h30m", "Every 90 minutes", "@every 90m", TimingInterval},
		{"@every 24h", "Every 24 hours", "@every 1440m", TimingInterval},
		{"  0 3 * * *  ", "Daily at 03:00", "0 3 * * *", TimingTimed},
		{"", "", "", TimingNone},
	} {
		got := ParseTiming(tc.expr)
		if got.Kind != tc.kind || got.String() != tc.says || got.Cron() != tc.cron {
			t.Errorf("%q: kind %d %q written %q; want kind %d %q written %q",
				tc.expr, got.Kind, got.String(), got.Cron(), tc.kind, tc.says, tc.cron)
		}
	}
	// What the fields can't say is left as it is.
	for _, expr := range []string{
		"*/45 * * * *",       // :00 and :45, not every 45 minutes
		"0 */5 * * *",        // 5 hours, then 4 at midnight
		"5 * * * *",          // hourly, but not on the hour
		"1,16,31,46 * * * *", // every 15 minutes, from :01
		"0 3 1 * *",          // day of the month
		"0 3 1-31 * 1",       // either kind of day: every day
		"0 3 * 6 *",          // month
		"0 3,15 * * *",       // two times a day
		"*/15 8-17 * * *",    // part of the day
		"*/15 * * * 1-5",     // an interval on some days
		"@monthly",
		"@every 90s",
		"TZ=UTC 0 3 * * *",
		"CRON_TZ=Asia/Tokyo 0 3 * * *",
		"TZ=UTC", // a time zone alone, which panics the cron parser
		"CRON_TZ=UTC",
		"0 3 * * 7", // refused by the scheduler
		"nonsense",
	} {
		if got := ParseTiming(expr); got.Kind != TimingCron || got.String() != expr || got.Cron() != expr {
			t.Errorf("%q: kind %d %q written %q, want it kept", expr, got.Kind, got.String(), got.Cron())
		}
	}
}

// A time zone with no schedule after it is refused, not a panic.
func TestValidateScheduleTimeZone(t *testing.T) {
	for _, expr := range []string{"TZ=", "TZ=UTC", "CRON_TZ=UTC", "TZ=UTC "} {
		if err := ValidateSchedule(expr); err == nil {
			t.Errorf("%q was taken", expr)
		}
	}
	for _, expr := range []string{"TZ=UTC 0 3 * * *", "CRON_TZ=UTC @daily"} {
		if err := ValidateSchedule(expr); err != nil {
			t.Errorf("%q: %v", expr, err)
		}
	}
}

// Whatever is written back runs exactly when the original did.
func TestTimingKeepsRunTimes(t *testing.T) {
	start := time.Date(2026, 12, 25, 22, 58, 0, 0, time.Local)
	for _, expr := range []string{"@daily", "@weekly", "@hourly", "0,30 * * * *", "0 8 * * MON-FRI", "0 0 * * 6,0", "0 */6 * * *", "@every 1h30m", "0-59 * * * *"} {
		was, err := cron.ParseStandard(expr)
		if err != nil {
			t.Fatal(err)
		}
		now, err := cron.ParseStandard(ParseTiming(expr).Cron())
		if err != nil {
			t.Errorf("%q: %v", expr, err)
			continue
		}
		a, b := start, start
		for range 400 {
			if a, b = was.Next(a), now.Next(b); !a.Equal(b) {
				t.Errorf("%q written %q: runs at %v, was %v", expr, ParseTiming(expr).Cron(), b, a)
				break
			}
		}
	}
}

// Every interval and every set of days a sysop can choose is one the
// scheduler takes, and reads back the same.
func TestTimingRoundTrips(t *testing.T) {
	for n := 1; n <= 3000; n++ {
		in := Timing{Kind: TimingInterval, Every: n}
		if err := ValidateSchedule(in.Cron()); err != nil {
			t.Fatalf("every %d: %v", n, err)
		}
		if got := ParseTiming(in.Cron()); got.Kind != TimingInterval || got.Every != n {
			t.Errorf("every %d written %q reads as %+v", n, in.Cron(), got)
		}
	}
	for set := 1; set < 1<<7; set++ {
		in := Timing{Kind: TimingTimed, Hour: 23, Minute: 5}
		for d := range in.Days {
			in.Days[d] = set&(1<<d) != 0
		}
		if got := ParseTiming(in.Cron()); got.Kind != TimingTimed || got.Days != in.Days || got.Hour != 23 || got.Minute != 5 {
			t.Errorf("days %v written %q reads as %+v", in.Days, in.Cron(), got)
		}
	}
}
