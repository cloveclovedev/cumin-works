package state

// This file is the week record file of the Host (CWK-LIMIT-009, one record
// for each week of the weekly limit). Only `cumin run` writes it: at each
// read of the quota usage that succeeds, and at the end of a poll that adds
// stopped time (CWK-LIMIT-011). The file keeps the usage of a past
// week after the weekly reset, which the state file loses
// (docs/ja/designs/usage-limits/index.md).

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

// WeeksFileName is the name of the week record file in the state
// directory.
const WeeksFileName = "quota-weeks.json"

// WeekRecord is the record of one week of the weekly limit: the last read
// of the weekly usage before the reset.
type WeekRecord struct {
	// ResetsAt is the reset time of the weekly window.
	ResetsAt time.Time `json:"resets_at"`
	// Utilization is the weekly usage from 0 to 1.
	Utilization float64 `json:"utilization"`
	// ReadAt is when cumin read the usage.
	ReadAt time.Time `json:"read_at"`
	// Target is quota.weekly.target in percent at the time of the read.
	Target int `json:"target"`
	// StoppedSeconds is the time in seconds in which a usage limit kept
	// cumin from starting an agent, for each cause: "5h", "weekly", and
	// "unread" (CWK-LIMIT-011, time for each cause). AddStoppedTime adds
	// to it.
	StoppedSeconds map[string]float64 `json:"stopped_seconds,omitempty"`
	// LimitReset reports whether a limit reset was there at one read of
	// the usage of that week or more (CWK-LIMIT-009). A record without the
	// field, and a record that AddStoppedTime created, hold false.
	LimitReset bool `json:"limit_reset,omitempty"`
}

// CauseUnread is the cause of the stopped time when the usage was not read.
// The other causes are the names of the windows (quota.FiveHour,
// quota.Weekly).
const CauseUnread = "unread"

type weeksFile struct {
	Version int          `json:"version"`
	Weeks   []WeekRecord `json:"weeks"`
}

// weeksVersion is the version of the week record file. It is separate from
// Version, the version of the state file.
const weeksVersion = 1

// ReadWeeks reads the week record file. A missing file is an empty list and
// no error. A file that cannot be read, or of another shape or version, is
// an empty list and an error that names the path; the caller warns and goes
// on with the empty list.
func ReadWeeks(path string) ([]WeekRecord, error) {
	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("weeks: read %s: %w", path, err)
	}
	var read weeksFile
	if err := json.Unmarshal(raw, &read); err != nil {
		return nil, fmt.Errorf("weeks: read %s: %w", path, err)
	}
	if read.Version != weeksVersion {
		return nil, fmt.Errorf("weeks: read %s: version %d, want %d", path, read.Version, weeksVersion)
	}
	return read.Weeks, nil
}

// WriteWeeks writes the week record file through a temporary file and a
// rename, so that a reader never reads half a file.
func WriteWeeks(path string, weeks []WeekRecord) error {
	if weeks == nil {
		weeks = []WeekRecord{}
	}
	raw, err := json.MarshalIndent(weeksFile{Version: weeksVersion, Weeks: weeks}, "", "  ")
	if err != nil {
		return fmt.Errorf("weeks: write %s: %w", path, err)
	}
	return writeFile(path, append(raw, '\n'))
}

// AddWeekRead applies the rule of the week to one read of the usage and
// returns the new list. A read before the reset time of the newest record
// replaces that record, with the reset time of the read. A read at or after
// that reset time adds a new record. No record is removed. Runs that
// overlap can end in any order, so a read that is older than the newest
// record goes to the record of its week: the first record whose reset time
// is after the read. The read replaces that record only when it is newer
// than the read of the record.
func AddWeekRead(weeks []WeekRecord, read WeekRecord) []WeekRecord {
	if len(weeks) == 0 {
		return []WeekRecord{read}
	}
	last := len(weeks) - 1
	newest := weeks[last]
	switch {
	case read.ReadAt.Before(newest.ReadAt):
		for i, week := range weeks {
			if !week.ResetsAt.After(read.ReadAt) {
				continue
			}
			if !read.ReadAt.After(week.ReadAt) {
				return weeks
			}
			return replaceWeek(weeks, i, read)
		}
		return weeks
	case read.ReadAt.Before(newest.ResetsAt):
		return replaceWeek(weeks, last, read)
	default:
		return append(append([]WeekRecord(nil), weeks...), read)
	}
}

// replaceWeek returns a copy of weeks with the record i replaced by read.
// The record keeps its stopped time: a read tells nothing about it. The
// record also keeps a limit reset that an earlier read of the week saw.
func replaceWeek(weeks []WeekRecord, i int, read WeekRecord) []WeekRecord {
	out := append([]WeekRecord(nil), weeks...)
	read.StoppedSeconds = out[i].StoppedSeconds
	read.LimitReset = read.LimitReset || out[i].LimitReset
	out[i] = read
	return out
}

// weekLength is the length of the window of the weekly limit.
const weekLength = 7 * 24 * time.Hour

// HasRead reports whether the record holds a read of the usage. A record
// that AddStoppedTime created holds none: its target is 0, and a read
// always holds quota.weekly.target, which is from 1 to 100.
func (r WeekRecord) HasRead() bool { return r.Target != 0 }

// AddStoppedTime adds one step of stopped time at the time at to each
// cause, and returns the new list (CWK-LIMIT-011, time for each cause).
// The step goes to the newest record. When at is at or after the reset
// time of the newest record, the step goes to a new record whose reset
// time is the first one 7 days later that is after at. That record holds
// no read (HasRead): its utilization and target are 0, and its time of
// the read is
// the start of its week, 7 days before its reset time. Every real read of
// that week is at or after that time, so that it replaces the record, and
// a read of an earlier week still goes to its own record (AddWeekRead).
// Without any record, the list stays empty.
func AddStoppedTime(weeks []WeekRecord, at time.Time, causes []string, step time.Duration) []WeekRecord {
	if len(weeks) == 0 || len(causes) == 0 || step <= 0 {
		return weeks
	}
	out := append([]WeekRecord(nil), weeks...)
	if newest := out[len(out)-1]; !at.Before(newest.ResetsAt) {
		reset := newest.ResetsAt
		for !at.Before(reset) {
			reset = reset.Add(weekLength)
		}
		out = append(out, WeekRecord{ResetsAt: reset, ReadAt: reset.Add(-weekLength)})
	}
	last := &out[len(out)-1]
	stopped := make(map[string]float64, len(last.StoppedSeconds)+len(causes))
	for cause, seconds := range last.StoppedSeconds {
		stopped[cause] = seconds
	}
	for _, cause := range causes {
		stopped[cause] += step.Seconds()
	}
	last.StoppedSeconds = stopped
	return out
}
