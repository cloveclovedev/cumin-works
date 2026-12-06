package quota

import (
	"math"
	"testing"
	"time"

	"github.com/cloveclovedev/cumin-works/internal/core/config"
)

// defaults are the settings of the settings table: 5h threshold 85, weekly
// target 85, lead one day.
var defaults = config.QuotaSettings{
	FiveHour: config.FiveHourQuota{Threshold: 85},
	Weekly:   config.WeeklyQuota{Target: 85, Lead: 24 * time.Hour},
}

// weeklyReset is the reset of the weekly window in these tests, so its
// start is 7 days earlier.
var weeklyReset = time.Date(2026, 10, 8, 9, 0, 0, 0, time.UTC)

func weekStart() time.Time { return weeklyReset.Add(-week) }

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// The pace limit rises through the week, starts at target x lead / 7 days,
// and never passes the target (the weekly pace).
func TestPaceLimitAtTheStartTheMiddleAndTheEndOfAWeek(t *testing.T) {
	tests := []struct {
		name string
		at   time.Time
		want float64
	}{
		{"before the start", weekStart().Add(-time.Hour), 85.0 / 7},
		{"the start", weekStart(), 85.0 / 7},
		{"the middle", weekStart().Add(week / 2), 85 * (3.5 + 1) / 7},
		{"one day before the end", weeklyReset.Add(-24 * time.Hour), 85},
		{"the end", weeklyReset.Add(-time.Minute), 85},
		{"after the reset", weeklyReset.Add(time.Hour), 85},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PaceLimit(defaults.Weekly, weeklyReset, tt.at); !near(got, tt.want) {
				t.Errorf("PaceLimit = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPaceLimitWithoutLead(t *testing.T) {
	settings := config.WeeklyQuota{Target: 70}
	if got := PaceLimit(settings, weeklyReset, weekStart()); got != 0 {
		t.Errorf("PaceLimit at the start = %v, want 0", got)
	}
	if got := PaceLimit(settings, weeklyReset, weekStart().Add(week*2/7)); !near(got, 20) {
		t.Errorf("PaceLimit after 2 days = %v, want 20", got)
	}
}

// The same weekly usage stops a start early in the week and lets it go
// later, by time alone.
func TestTheSameWeeklyUsageStopsEarlyAndPassesLater(t *testing.T) {
	usage := Usage{Weekly: Window{Utilization: 0.40, ResetsAt: weeklyReset}}
	early := Decide(usage, defaults, Allowance{}, weekStart().Add(24*time.Hour))
	if early.Allows() || len(early.Stopped) != 1 || early.Stopped[0] != Weekly {
		t.Errorf("early in the week: %+v, want stopped by the weekly window", early)
	}
	// 85 x (e + 1 day) / 7 days > 40 from e = 40/85 x 7 - 1 days, about 2.29 days.
	late := Decide(usage, defaults, Allowance{}, weekStart().Add(56*time.Hour))
	if !late.Allows() {
		t.Errorf("later in the week: %+v, want a start", late)
	}
}

// CWK-LIMIT-006: the 5h limit is quota.five_hour.threshold at every time
// of day. A usage at the threshold stops, and a usage just below it passes.
func TestTheFiveHourThresholdHoldsAtEveryTimeOfDay(t *testing.T) {
	settings := defaults
	settings.FiveHour.Threshold = 70
	day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	for minute := 0; minute < 24*60; minute += 30 {
		now := day.Add(time.Duration(minute) * time.Minute)
		usage := func(fiveHour float64) Usage {
			return Usage{
				FiveHour: Window{Utilization: fiveHour, ResetsAt: now.Add(time.Hour)},
				Weekly:   Window{Utilization: 0.10, ResetsAt: weeklyReset},
			}
		}
		at := usage(0.70)
		d := Decide(at, settings, Allowance{}, now)
		if d.FiveHourLimit != 70 || d.Allows() {
			t.Errorf("at %s, usage 70%%: %+v, want stopped at a limit of 70", now.Format("15:04"), d)
		}
		if next, ok := NextTry(at, settings, Allowance{}, now); !ok || !next.Equal(at.FiveHour.ResetsAt) {
			t.Errorf("at %s: NextTry = %v, %v, want the 5h reset", now.Format("15:04"), next, ok)
		}
		if d := Decide(usage(0.69), settings, Allowance{}, now); !d.Allows() {
			t.Errorf("at %s, usage 69%%: %+v, want a start", now.Format("15:04"), d)
		}
	}
}

func TestDecideStopsAtOrAboveTheLimit(t *testing.T) {
	now := weeklyReset.Add(-time.Hour) // the weekly limit is the target
	fiveHourReset := now.Add(time.Hour)
	usage := func(fiveHour, weekly float64) Usage {
		return Usage{
			FiveHour: Window{Utilization: fiveHour, ResetsAt: fiveHourReset},
			Weekly:   Window{Utilization: weekly, ResetsAt: weeklyReset},
		}
	}
	tests := []struct {
		name  string
		usage Usage
		want  []Name
	}{
		{"both below", usage(0.84, 0.84), nil},
		{"5h at the limit", usage(0.85, 0.10), []Name{FiveHour}},
		{"weekly at the limit", usage(0.10, 0.85), []Name{Weekly}},
		{"both above", usage(0.99, 0.90), []Name{FiveHour, Weekly}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := Decide(tt.usage, defaults, Allowance{}, now)
			if len(d.Stopped) != len(tt.want) {
				t.Fatalf("Stopped = %v, want %v", d.Stopped, tt.want)
			}
			for i := range tt.want {
				if d.Stopped[i] != tt.want[i] {
					t.Errorf("Stopped = %v, want %v", d.Stopped, tt.want)
				}
			}
			if d.Allows() != (len(tt.want) == 0) {
				t.Errorf("Allows = %v", d.Allows())
			}
		})
	}
}

// A utilization such as 0.29 is 28.999999999999996 in percent; it still
// reaches a limit of 29.
func TestDecideAbsorbsTheRoundingOfAPercent(t *testing.T) {
	settings := defaults
	settings.FiveHour.Threshold = 29
	now := weeklyReset.Add(-time.Hour)
	d := Decide(Usage{FiveHour: Window{Utilization: 0.29, ResetsAt: now.Add(time.Hour)}}, settings, Allowance{}, now)
	if d.Allows() {
		t.Errorf("0.29 against 29: %+v, want stopped", d)
	}
}

// A usage from before a reset stops nothing.
func TestDecideIgnoresAWindowWhoseResetHasPassed(t *testing.T) {
	now := weeklyReset.Add(time.Minute)
	usage := Usage{
		FiveHour: Window{Utilization: 1, ResetsAt: now.Add(-time.Minute)},
		Weekly:   Window{Utilization: 1, ResetsAt: weeklyReset},
	}
	if d := Decide(usage, defaults, Allowance{}, now); !d.Allows() {
		t.Errorf("Decide = %+v, want a start", d)
	}
}

// "resume agent starts": the next try time of each window, and of both.
func TestNextTryOfEachWindow(t *testing.T) {
	now := time.Date(2026, 10, 2, 10, 0, 0, 0, time.UTC) // 1 day into the week of weeklyReset
	fiveHourReset := now.Add(3 * time.Hour)
	usage := func(fiveHour, weekly float64) Usage {
		return Usage{
			FiveHour: Window{Utilization: fiveHour, ResetsAt: fiveHourReset},
			Weekly:   Window{Utilization: weekly, ResetsAt: weeklyReset},
		}
	}
	// 85 x (e + 1 day) / 7 days = 40 at e = 40/85 x 7 days - 1 day.
	share := 40.0 / 85
	weeklyTime := weekStart().Add(time.Duration(share*float64(week)) - 24*time.Hour + retryMargin)
	tests := []struct {
		name     string
		usage    Usage
		settings config.QuotaSettings
		want     time.Time
	}{
		{"5h: its reset", usage(0.90, 0.10), defaults, fiveHourReset},
		{"weekly: the pace passes the usage", usage(0.10, 0.40), defaults, weeklyTime},
		{"weekly: at the target, its reset", usage(0.10, 0.90), defaults, weeklyReset},
		{"both: the later time", usage(0.90, 0.40), defaults, weeklyTime},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := NextTry(tt.usage, tt.settings, Allowance{}, now)
			if diff := got.Sub(tt.want); !ok || diff < -time.Second || diff > time.Second {
				t.Errorf("NextTry = %v, %v, want %v", got, ok, tt.want)
			}
			// No try before that time can pass, and a try then does.
			if d := Decide(tt.usage, tt.settings, Allowance{}, got.Add(-time.Minute)); d.Allows() && got.Sub(now) > time.Minute {
				t.Errorf("a try one minute earlier passes: %+v", d)
			}
			if d := Decide(tt.usage, tt.settings, Allowance{}, got); !d.Allows() && got.Before(weeklyReset) && !got.Equal(fiveHourReset) {
				t.Errorf("a try at the next try time stops: %+v", d)
			}
		})
	}
	if _, ok := NextTry(usage(0.10, 0.10), defaults, Allowance{}, now); ok {
		t.Error("NextTry without a stop reports a time")
	}
}

// Readings that come in any order keep the newest one of each window.
func TestNewerKeepsTheNewestReading(t *testing.T) {
	reset := weeklyReset
	older := Window{Utilization: 0.30, ResetsAt: reset}
	newer := Window{Utilization: 0.40, ResetsAt: reset}
	nextWindow := Window{Utilization: 0.05, ResetsAt: reset.Add(week)}
	tests := []struct {
		a, b, want Window
	}{
		{older, newer, newer},
		{newer, older, newer},
		{newer, nextWindow, nextWindow},
		{nextWindow, newer, nextWindow},
	}
	for _, tt := range tests {
		if got := Newer(tt.a, tt.b); got != tt.want {
			t.Errorf("Newer(%+v, %+v) = %+v, want %+v", tt.a, tt.b, got, tt.want)
		}
	}
}

// An allowance makes the 5h limit 100% until its end, and
// never passes the weekly pace limit.
func TestAnAllowanceLiftsOnlyTheFiveHourLimit(t *testing.T) {
	now := weeklyReset.Add(-time.Hour) // the weekly limit is the target
	fiveHourReset := now.Add(2 * time.Hour)
	allowance := Allowance{FiveHourUntil: fiveHourReset}
	usage := func(fiveHour, weekly float64) Usage {
		return Usage{
			FiveHour: Window{Utilization: fiveHour, ResetsAt: fiveHourReset},
			Weekly:   Window{Utilization: weekly, ResetsAt: weeklyReset},
		}
	}
	if d := Decide(usage(0.95, 0.10), defaults, allowance, now); !d.Allows() || d.FiveHourLimit != 100 {
		t.Errorf("5h over its threshold with an allowance: %+v, want a start at a limit of 100", d)
	}
	if d := Decide(usage(0.95, 0.90), defaults, allowance, now); d.Allows() || d.Stopped[0] != Weekly {
		t.Errorf("weekly over its pace with an allowance: %+v, want stopped by the weekly window", d)
	}
	if d := Decide(usage(0.95, 0.10), defaults, Allowance{FiveHourUntil: now}, now); d.Allows() {
		t.Errorf("an allowance that ended: %+v, want stopped", d)
	}
	if _, ok := NextTry(usage(0.95, 0.10), defaults, allowance, now); ok {
		t.Error("a new allowance does not end the wait")
	}
}

// CWK-LIMIT-014: while a limit reset is there, the weekly limit is 100% in
// place of the pace limit. At its expiry and after it, the pace limit
// applies again. The 5h limit stays the same.
func TestALimitResetLiftsOnlyTheWeeklyLimit(t *testing.T) {
	now := weekStart().Add(24 * time.Hour) // the pace limit is 85 x 2/7, about 24%
	expiry := now.Add(time.Hour)
	reset := Allowance{WeeklyUntil: expiry}
	usage := func(fiveHour, weekly float64) Usage {
		return Usage{
			FiveHour: Window{Utilization: fiveHour, ResetsAt: now.Add(2 * time.Hour)},
			Weekly:   Window{Utilization: weekly, ResetsAt: weeklyReset},
		}
	}
	pace := PaceLimit(defaults.Weekly, weeklyReset, now)
	if d := Decide(usage(0.10, 0.50), defaults, reset, now); !d.Allows() || d.WeeklyLimit != 100 || !d.LimitReset {
		t.Errorf("weekly between the pace limit and 100%% with a limit reset: %+v, want a start at a limit of 100 with the limit reset", d)
	}
	if d := Decide(usage(0.10, 0.50), defaults, Allowance{}, now); d.Allows() || !near(d.WeeklyLimit, pace) || d.LimitReset {
		t.Errorf("weekly between the pace limit and 100%% without a limit reset: %+v, want stopped at the pace limit %v", d, pace)
	}
	if d := Decide(usage(0.10, 0.50), defaults, Allowance{WeeklyUntil: now}, now); d.Allows() || !near(d.WeeklyLimit, pace) || d.LimitReset {
		t.Errorf("a limit reset at its expiry: %+v, want stopped at the pace limit %v without the limit reset", d, pace)
	}
	if d := Decide(usage(0.10, 0.50), defaults, Allowance{WeeklyUntil: now.Add(-time.Minute)}, now); d.Allows() {
		t.Errorf("a limit reset after its expiry: %+v, want stopped", d)
	}
	if d := Decide(usage(0.90, 0.10), defaults, reset, now); d.Allows() || d.FiveHourLimit != 85 || d.Stopped[0] != FiveHour {
		t.Errorf("5h over its threshold with a limit reset: %+v, want stopped by the 5h window at 85", d)
	}
	if _, ok := NextTry(usage(0.10, 0.50), defaults, reset, now); ok {
		t.Error("a new limit reset does not end the wait")
	}
	if next, ok := NextTry(usage(0.10, 1.00), defaults, reset, now); !ok || !next.Equal(weeklyReset) {
		t.Errorf("weekly at 100%% with a limit reset: next try %v %v, want the weekly reset %v", next, ok, weeklyReset)
	}
}

// CWK-LIMIT-003: a stored usage is new enough for quota.read_interval
// after its read, the end included. A missing time of the read and a time
// after now are not new enough.
func TestFresh_AStoredUsageIsNewEnoughForTheReadInterval(t *testing.T) {
	now := weeklyReset.Add(-time.Hour)
	tests := []struct {
		name     string
		interval time.Duration
		readAt   time.Time
		want     bool
	}{
		{"read now", 5 * time.Minute, now, true},
		{"read one minute ago", 5 * time.Minute, now.Add(-time.Minute), true},
		{"read 5 minutes ago", 5 * time.Minute, now.Add(-5 * time.Minute), true},
		{"read 5 minutes and one second ago", 5 * time.Minute, now.Add(-5*time.Minute - time.Second), false},
		{"read 8 minutes ago, interval 10m", 10 * time.Minute, now.Add(-8 * time.Minute), true},
		{"read 10 minutes and one second ago, interval 10m", 10 * time.Minute, now.Add(-10*time.Minute - time.Second), false},
		{"read one hour ago", 5 * time.Minute, now.Add(-time.Hour), false},
		{"never read", 5 * time.Minute, time.Time{}, false},
		{"read after now", 5 * time.Minute, now.Add(time.Second), false},
	}
	for _, tt := range tests {
		if got := Fresh(tt.readAt, now, tt.interval); got != tt.want {
			t.Errorf("%s: Fresh = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// CWK-LIMIT-013: a usage that cumin read before the last removal of the
// limit reset decides no start.
func TestReadBeforeRemoval_AUsageFromBeforeTheRemovalDecidesNoStart(t *testing.T) {
	now := weeklyReset.Add(-time.Hour)
	removedAt := now.Add(-time.Minute)
	tests := []struct {
		name      string
		readAt    time.Time
		removedAt time.Time
		want      bool
	}{
		{"read before the removal", removedAt.Add(-time.Second), removedAt, true},
		{"read at the removal", removedAt, removedAt, false},
		{"read after the removal", now, removedAt, false},
		{"never read", time.Time{}, removedAt, true},
		{"no removal", now.Add(-time.Hour), time.Time{}, false},
		{"removal after now", now, now.Add(time.Second), false},
	}
	for _, tt := range tests {
		if got := ReadBeforeRemoval(tt.readAt, tt.removedAt, now); got != tt.want {
			t.Errorf("%s: ReadBeforeRemoval = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// CWK-LIMIT-010 (read before the reset): cumin reads the usage once in the
// 10 minutes before the weekly reset, unless it already read in them.
func TestReadsBeforeReset_OnceInTheTenMinutesBeforeTheWeeklyReset(t *testing.T) {
	longAgo := weeklyReset.Add(-24 * time.Hour)
	tests := []struct {
		name   string
		reset  time.Time
		readAt time.Time
		now    time.Time
		want   bool
	}{
		{"5 minutes before the reset", weeklyReset, longAgo, weeklyReset.Add(-5 * time.Minute), true},
		{"10 minutes before the reset", weeklyReset, longAgo, weeklyReset.Add(-10 * time.Minute), true},
		{"11 minutes before the reset", weeklyReset, longAgo, weeklyReset.Add(-11 * time.Minute), false},
		{"at the reset", weeklyReset, longAgo, weeklyReset, false},
		{"after the reset", weeklyReset, longAgo, weeklyReset.Add(time.Minute), false},
		{"read 3 minutes ago, inside the 10 minutes", weeklyReset, weeklyReset.Add(-8 * time.Minute), weeklyReset.Add(-5 * time.Minute), false},
		{"read just before the 10 minutes", weeklyReset, weeklyReset.Add(-10*time.Minute - time.Second), weeklyReset.Add(-5 * time.Minute), true},
		{"never read", weeklyReset, time.Time{}, weeklyReset.Add(-5 * time.Minute), true},
		{"no reset time", time.Time{}, longAgo, weeklyReset.Add(-5 * time.Minute), false},
		{"read after now", weeklyReset, weeklyReset.Add(time.Hour), weeklyReset.Add(-5 * time.Minute), true},
		{"a reset of the week before, 5 minutes before the next reset", weeklyReset.Add(-week), longAgo, weeklyReset.Add(-5 * time.Minute), true},
		{"a reset of two weeks before, 5 minutes before the next reset", weeklyReset.Add(-2 * week), longAgo, weeklyReset.Add(-5 * time.Minute), true},
		{"a reset of the week before, 11 minutes before the next reset", weeklyReset.Add(-week), longAgo, weeklyReset.Add(-11 * time.Minute), false},
	}
	for _, tt := range tests {
		reset, got := ReadsBeforeReset(tt.reset, tt.readAt, tt.now)
		if got != tt.want {
			t.Errorf("%s: ReadsBeforeReset = %v, want %v", tt.name, got, tt.want)
		}
		if got && !reset.Equal(weeklyReset) {
			t.Errorf("%s: the reset of the read = %v, want %v", tt.name, reset, weeklyReset)
		}
	}
}
