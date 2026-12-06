// Package quota holds the pure rules of the quota limits ("stop agent
// starts" and the two "resume agent starts" of
// docs/ja/requirements/workflow/issue-states.md): the pace limit of the
// weekly window, the threshold of the 5h window, whether a
// window stops the start of an agent, and whether a stored usage is new enough to
// decide a start, also after the removal of a limit reset. docs/ja/designs/usage-limits/index.md records the design.
//
// Nothing here reads a clock, a file, or a CLI. The caller gives the usage,
// the settings, and the time, so that a test can try any time of a week.
package quota

import (
	"time"

	"github.com/cloveclovedev/cumin-works/internal/core/config"
)

// week is the length of the weekly window. Its start is its reset time
// minus one week; no setting holds the day or the hour of the reset.
const week = 7 * 24 * time.Hour

// Window is the usage of one quota window.
type Window struct {
	// Utilization is from 0 to 1 (measured-constraints.md row 1).
	Utilization float64
	// ResetsAt is when the window resets.
	ResetsAt time.Time
}

// Usage is the usage of the two quota windows.
type Usage struct {
	FiveHour Window
	Weekly   Window
}

// Name names a quota window in logs and notifications.
type Name string

// The quota windows, in the order in which Decide reports them.
const (
	FiveHour Name = "5h"
	Weekly   Name = "weekly"
)

// Allowance holds what the Operator registered to raise the limits. The
// zero value raises nothing.
type Allowance struct {
	// FiveHourUntil is the end of the allowance to use the rest of one 5h
	// window ("resume agent starts"): the 5h limit is 100% before it, the
	// reset of that window. It never raises the weekly limit.
	FiveHourUntil time.Time
	// WeeklyUntil is the expiry of the registered limit reset
	// (CWK-LIMIT-014): the weekly limit is 100% before it, in place of the
	// pace limit. It never raises the 5h limit.
	WeeklyUntil time.Time
}

// Decision is the result of Decide.
type Decision struct {
	// FiveHourLimit and WeeklyLimit are the limits at the time of the
	// decision, in percent.
	FiveHourLimit float64
	WeeklyLimit   float64
	// LimitReset says that a limit reset is there at the time of the
	// decision (CWK-LIMIT-014), so that the notification of a weekly stop
	// tells to use it (CWK-LIMIT-015).
	LimitReset bool
	// Stopped are the windows whose usage is at or above their limit. It
	// is empty when a start may go on.
	Stopped []Name
}

// Allows reports whether an agent may start.
func (d Decision) Allows() bool { return len(d.Stopped) == 0 }

// Decide compares the usage with the limit of each window at now. The 5h
// limit is its threshold at every time of day. A window whose reset time
// has passed stops nothing: its usage is from before the reset. An
// allowance that holds at now makes the 5h limit 100%. A limit reset that
// is there at now makes the weekly limit 100%.
func Decide(usage Usage, settings config.QuotaSettings, allowance Allowance, now time.Time) Decision {
	fiveHourLimit := float64(settings.FiveHour.Threshold)
	if now.Before(allowance.FiveHourUntil) {
		fiveHourLimit = 100
	}
	weeklyLimit := PaceLimit(settings.Weekly, usage.Weekly.ResetsAt, now)
	limitReset := now.Before(allowance.WeeklyUntil)
	if limitReset {
		weeklyLimit = 100
	}
	d := Decision{
		FiveHourLimit: fiveHourLimit,
		WeeklyLimit:   weeklyLimit,
		LimitReset:    limitReset,
	}
	if reached(usage.FiveHour, d.FiveHourLimit, now) {
		d.Stopped = append(d.Stopped, FiveHour)
	}
	if reached(usage.Weekly, d.WeeklyLimit, now) {
		d.Stopped = append(d.Stopped, Weekly)
	}
	return d
}

// PaceLimit is the weekly limit at now, in percent:
// target x min(1, (elapsed + lead) / 7 days). The elapsed time counts from
// the start of the window, resetsAt minus 7 days, and stays within the
// window.
func PaceLimit(settings config.WeeklyQuota, resetsAt, now time.Time) float64 {
	elapsed := now.Sub(resetsAt.Add(-week))
	elapsed = max(0, min(week, elapsed))
	fraction := min(1, float64(elapsed+settings.Lead)/float64(week))
	return float64(settings.Target) * fraction
}

// epsilon absorbs the rounding of a utilization such as 0.29 that becomes
// 28.999999999999996 in percent.
const epsilon = 1e-9

// reached reports whether a window is at or above its limit.
func reached(w Window, limit float64, now time.Time) bool {
	if !now.Before(w.ResetsAt) {
		return false
	}
	return w.Utilization*100 >= limit-epsilon
}

// retryMargin is added to the time at which the pace limit meets the
// usage: at that very time the usage is still at the limit, and a try then
// would stop again.
const retryMargin = time.Minute

// NextTry is the earliest time at which the stored usage could pass the
// limits that stop it now ("resume agent starts" at the next try time,
// issue-states.md). Usage only rises until
// a reset, so no earlier try can pass. For each window that stops:
//
//   - 5h: its reset.
//   - weekly: the time at which the pace limit passes the usage, or its
//     reset, whichever comes first. A usage that stops at 100%, while a
//     limit reset is there, is at or above the target: its reset.
//
// When both windows stop, the later of the two times counts. The second
// value is false when nothing stops at now, an allowance or a limit reset
// included: a new registration ends the wait at once.
func NextTry(usage Usage, settings config.QuotaSettings, allowance Allowance, now time.Time) (time.Time, bool) {
	d := Decide(usage, settings, allowance, now)
	if d.Allows() {
		return time.Time{}, false
	}
	var next time.Time
	for _, window := range d.Stopped {
		var t time.Time
		switch window {
		case FiveHour:
			t = usage.FiveHour.ResetsAt
		case Weekly:
			t = weeklyNextTry(usage.Weekly, settings.Weekly)
		}
		if t.After(next) {
			next = t
		}
	}
	return next, true
}

func weeklyNextTry(w Window, settings config.WeeklyQuota) time.Time {
	percent := w.Utilization * 100
	if settings.Target <= 0 || percent >= float64(settings.Target)-epsilon {
		return w.ResetsAt
	}
	// target x (e + lead) / 7 days = percent, so e = percent / target x 7 days - lead.
	elapsed := time.Duration(percent/float64(settings.Target)*float64(week)) - settings.Lead
	t := w.ResetsAt.Add(-week).Add(elapsed).Add(retryMargin)
	if t.After(w.ResetsAt) {
		return w.ResetsAt
	}
	return t
}

// Fresh reports whether a usage that cumin read at readAt is new enough at
// now to decide a start without a minimal run: it is at most interval old,
// the setting quota.read_interval (CWK-LIMIT-003). A missing time of the read,
// and a time of the read after now, are not new enough: one minimal run
// reads the usage again.
func Fresh(readAt, now time.Time, interval time.Duration) bool {
	// Round(0) removes the monotonic clock reading, so that the two times
	// compare by the wall clock. The monotonic clock can stop while the
	// Host sleeps, and a usage from before the sleep would stay new enough.
	readAt, now = readAt.Round(0), now.Round(0)
	if readAt.IsZero() || readAt.After(now) {
		return false
	}
	return now.Sub(readAt) <= interval
}

// ReadBeforeRemoval reports whether a usage that cumin read at readAt is
// from before the last removal of the limit reset at removedAt
// (CWK-LIMIT-013, "read after the removal"): such a usage decides no
// start, and the read after the removal costs one minimal run. A missing removal, and a removal
// after now, as after the clock moved back, count as no removal, so that
// a read at now ends the rule. The times compare by the wall clock.
func ReadBeforeRemoval(readAt, removedAt, now time.Time) bool {
	readAt, removedAt, now = readAt.Round(0), removedAt.Round(0), now.Round(0)
	if removedAt.IsZero() || removedAt.After(now) {
		return false
	}
	return readAt.Before(removedAt)
}

// Newer returns the newer of two readings of the same window, whatever
// order they came in: runs that overlap can end in any order. A later
// reset time is a newer window. In the same window, usage only rises, so
// the higher usage is the newer reading.
func Newer(a, b Window) Window {
	switch {
	case a.ResetsAt.After(b.ResetsAt):
		return a
	case b.ResetsAt.After(a.ResetsAt):
		return b
	case a.Utilization >= b.Utilization:
		return a
	default:
		return b
	}
}

// ReadBeforeReset is the time before the weekly reset in which cumin reads
// the usage once, also with no agent to start (CWK-LIMIT-010, read before
// the reset). It is a fixed value, not a setting
// (docs/ja/designs/usage-limits/index.md).
const ReadBeforeReset = 10 * time.Minute

// ReadsBeforeReset reports whether cumin reads the usage at now because
// the weekly reset is near (CWK-LIMIT-010, read before the reset), and
// which reset that read is for. A weekly reset that has passed moves
// forward by whole weeks: with no agent start, nothing reads the reset of
// the next week, and the reset time does not move in a week. cumin reads
// when now is in the ReadBeforeReset before that reset, and the stored
// usage was read at readAt, before that span. A read time after now, as
// after the clock moved back, also reads, as in Fresh. A missing reset
// time reads nothing. The times compare by the wall clock.
func ReadsBeforeReset(weeklyReset, readAt, now time.Time) (time.Time, bool) {
	weeklyReset, readAt, now = weeklyReset.Round(0), readAt.Round(0), now.Round(0)
	if weeklyReset.IsZero() {
		return time.Time{}, false
	}
	if !weeklyReset.After(now) {
		weeks := now.Sub(weeklyReset)/week + 1
		weeklyReset = weeklyReset.Add(weeks * week)
	}
	start := weeklyReset.Add(-ReadBeforeReset)
	if now.Before(start) {
		return time.Time{}, false
	}
	return weeklyReset, readAt.Before(start) || readAt.After(now)
}
