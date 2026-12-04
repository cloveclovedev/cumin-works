package config

import "time"

// Defaults and limits of the quota settings, from the settings table.
const (
	defaultQuotaReadInterval = 5 * time.Minute
	defaultQuotaThreshold    = 85 // percent
	defaultWeeklyTarget      = 85 // percent
	defaultWeeklyLead        = 24 * time.Hour
	weeklyWindow             = 7 * 24 * time.Hour
)

// QuotaSettings holds the settings of the limits that stop agent starts. This
// package only loads them. The quota rules ("stop agent starts",
// "resume agent starts") use them.
type QuotaSettings struct {
	// ReadInterval is how long a stored usage is new enough to decide a
	// start without a minimal run (CWK-LIMIT-003). It is more than 0.
	ReadInterval time.Duration
	FiveHour     FiveHourQuota
	Weekly       WeeklyQuota
}

// FiveHourQuota holds the threshold of the 5h window. The threshold holds
// at every time of day (CWK-LIMIT-006).
type FiveHourQuota struct {
	Threshold int // percent
}

// WeeklyQuota holds the pace limit of the weekly window: target x min(1,
// (elapsed + lead) / 7 days). No
// setting holds its reset: the week starts at its reset time minus 7 days.
type WeeklyQuota struct {
	Target int // percent
	Lead   time.Duration
}

type fileQuota struct {
	ReadInterval duration          `toml:"read_interval"`
	FiveHour     fileFiveHourQuota `toml:"five_hour"`
	Weekly       fileWeeklyQuota   `toml:"weekly"`
}

type fileFiveHourQuota struct {
	Threshold int `toml:"threshold"`
}

type fileWeeklyQuota struct {
	Target int      `toml:"target"`
	Lead   duration `toml:"lead"`
}

func defaultQuota() fileQuota {
	return fileQuota{
		ReadInterval: duration(defaultQuotaReadInterval),
		FiveHour:     fileFiveHourQuota{Threshold: defaultQuotaThreshold},
		Weekly:       fileWeeklyQuota{Target: defaultWeeklyTarget, Lead: duration(defaultWeeklyLead)},
	}
}

// settings checks the limits of the quota settings. fail records one problem
// of one key.
func (q fileQuota) settings(fail func(key, format string, args ...any)) QuotaSettings {
	if q.ReadInterval <= 0 {
		fail("quota.read_interval", limitMoreThanZero)
	}
	return QuotaSettings{
		ReadInterval: time.Duration(q.ReadInterval),
		FiveHour:     q.FiveHour.settings("quota.five_hour", fail),
		Weekly:       q.Weekly.settings("quota.weekly", fail),
	}
}

func checkPercent(key string, percent int, fail func(key, format string, args ...any)) {
	if percent < 1 || percent > 100 {
		fail(key, "must be from 1 to 100")
	}
}

func (w fileWeeklyQuota) settings(key string, fail func(key, format string, args ...any)) WeeklyQuota {
	checkPercent(key+".target", w.Target, fail)
	lead := time.Duration(w.Lead)
	if lead < 0 || lead >= weeklyWindow {
		fail(key+".lead", "must be 0 or more, and less than 168h (7 days)")
	}
	return WeeklyQuota{Target: w.Target, Lead: lead}
}

func (w fileFiveHourQuota) settings(key string, fail func(key, format string, args ...any)) FiveHourQuota {
	checkPercent(key+".threshold", w.Threshold, fail)
	return FiveHourQuota{Threshold: w.Threshold}
}
