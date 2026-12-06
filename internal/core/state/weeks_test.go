package state_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cloveclovedev/cumin-works/internal/core/state"
)

var weekReset = time.Date(2026, 10, 3, 12, 0, 0, 0, time.UTC)

func TestWeeks_WrittenAndReadBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", state.WeeksFileName)
	want := []state.WeekRecord{{ResetsAt: weekReset, Utilization: 0.42, ReadAt: weekReset.Add(-time.Hour), Target: 85}}
	if err := state.WriteWeeks(path, want); err != nil {
		t.Fatalf("WriteWeeks: %v", err)
	}
	got, err := state.ReadWeeks(path)
	if err != nil || len(got) != 1 || !got[0].ResetsAt.Equal(want[0].ResetsAt) || !got[0].ReadAt.Equal(want[0].ReadAt) ||
		got[0].Utilization != 0.42 || got[0].Target != 85 {
		t.Errorf("ReadWeeks = %+v, %v, want %+v", got, err, want)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, %v, want 0600", info.Mode().Perm(), err)
	}
}

func TestWeeks_AMissingFileIsAnEmptyList(t *testing.T) {
	got, err := state.ReadWeeks(filepath.Join(t.TempDir(), state.WeeksFileName))
	if err != nil || len(got) != 0 {
		t.Errorf("ReadWeeks = %+v, %v, want an empty list and no error", got, err)
	}
}

func TestWeeks_ABrokenFileIsAnEmptyListAndAnErrorThatNamesThePath(t *testing.T) {
	for name, content := range map[string]string{
		"not JSON":      "{",
		"other version": `{"version":99,"weeks":[{"resets_at":"2026-10-03T12:00:00Z"}]}`,
		"no version":    `{"weeks":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), state.WeeksFileName)
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := state.ReadWeeks(path)
			if len(got) != 0 || err == nil || !strings.Contains(err.Error(), path) {
				t.Errorf("ReadWeeks = %+v, %v, want an empty list and an error that names %s", got, err, path)
			}
		})
	}
}

// The rule of the week: a read before the reset time of the newest record
// replaces that record, a read at or after it adds a record, and an older
// read changes nothing.
func TestAddWeekRead_TheRuleOfTheWeek(t *testing.T) {
	first := state.WeekRecord{ResetsAt: weekReset, Utilization: 0.10, ReadAt: weekReset.Add(-2 * time.Hour), Target: 85}
	weeks := state.AddWeekRead(nil, first)
	if len(weeks) != 1 || !reflect.DeepEqual(weeks[0], first) {
		t.Fatalf("first read: %+v, want one record %+v", weeks, first)
	}

	later := state.WeekRecord{ResetsAt: weekReset.Add(time.Second), Utilization: 0.30, ReadAt: weekReset.Add(-time.Hour), Target: 70}
	weeks = state.AddWeekRead(weeks, later)
	if len(weeks) != 1 || !reflect.DeepEqual(weeks[0], later) {
		t.Fatalf("read before the reset: %+v, want one record %+v", weeks, later)
	}

	older := state.WeekRecord{ResetsAt: weekReset, Utilization: 0.20, ReadAt: weekReset.Add(-90 * time.Minute), Target: 85}
	weeks = state.AddWeekRead(weeks, older)
	if len(weeks) != 1 || !reflect.DeepEqual(weeks[0], later) {
		t.Fatalf("older read: %+v, want the record %+v unchanged", weeks, later)
	}

	next := state.WeekRecord{ResetsAt: weekReset.Add(7 * 24 * time.Hour), Utilization: 0.01, ReadAt: later.ResetsAt, Target: 70}
	weeks = state.AddWeekRead(weeks, next)
	if len(weeks) != 2 || !reflect.DeepEqual(weeks[0], later) || !reflect.DeepEqual(weeks[1], next) {
		t.Fatalf("read at the reset: %+v, want %+v then %+v", weeks, later, next)
	}

	// A long run reports at its end a read from just before the reset,
	// after the record of the new week exists. The read goes to the record
	// of its week.
	late := state.WeekRecord{ResetsAt: later.ResetsAt, Utilization: 0.40, ReadAt: weekReset.Add(-time.Minute), Target: 70}
	weeks = state.AddWeekRead(weeks, late)
	if len(weeks) != 2 || !reflect.DeepEqual(weeks[0], late) || !reflect.DeepEqual(weeks[1], next) {
		t.Fatalf("late read of the past week: %+v, want %+v then %+v", weeks, late, next)
	}

	// A late read that is older than the record of its week changes
	// nothing.
	stale := state.WeekRecord{ResetsAt: later.ResetsAt, Utilization: 0.35, ReadAt: weekReset.Add(-30 * time.Minute), Target: 70}
	weeks = state.AddWeekRead(weeks, stale)
	if len(weeks) != 2 || !reflect.DeepEqual(weeks[0], late) || !reflect.DeepEqual(weeks[1], next) {
		t.Errorf("stale read of the past week: %+v, want %+v then %+v", weeks, late, next)
	}
}

// A step of stopped time goes to the newest record for each cause, and a
// later read of the same week keeps the sums (CWK-LIMIT-011).
func TestWeeks_TheStoppedTimeGoesToTheNewestRecordAndAReadKeepsIt(t *testing.T) {
	read := state.WeekRecord{ResetsAt: weekReset, Utilization: 0.42, ReadAt: weekReset.Add(-2 * time.Hour), Target: 85}
	weeks := []state.WeekRecord{read}
	weeks = state.AddStoppedTime(weeks, weekReset.Add(-time.Hour), []string{"5h", "weekly"}, time.Minute)
	weeks = state.AddStoppedTime(weeks, weekReset.Add(-time.Hour+time.Minute), []string{"5h"}, time.Minute)
	if len(weeks) != 1 || weeks[0].StoppedSeconds["5h"] != 120 || weeks[0].StoppedSeconds["weekly"] != 60 || weeks[0].StoppedSeconds["unread"] != 0 {
		t.Fatalf("records = %+v, want one record with 120 s of 5h and 60 s of weekly", weeks)
	}
	weeks = state.AddWeekRead(weeks, state.WeekRecord{ResetsAt: weekReset, Utilization: 0.50, ReadAt: weekReset.Add(-30 * time.Minute), Target: 85})
	if len(weeks) != 1 || weeks[0].Utilization != 0.50 || weeks[0].StoppedSeconds["5h"] != 120 {
		t.Errorf("records after a read = %+v, want the read with the stopped time kept", weeks)
	}
}

// After the reset of the newest record, the time goes to a new record
// with a reset time 7 days later. A read of the new week replaces that
// record and keeps the time, and a late read of the past week goes to the
// past week. Without any record, no time is kept.
func TestWeeks_TheStoppedTimeAfterTheResetGoesToANewWeek(t *testing.T) {
	if got := state.AddStoppedTime(nil, weekReset, []string{"5h"}, time.Minute); len(got) != 0 {
		t.Errorf("records without a record = %+v, want none", got)
	}
	past := state.WeekRecord{ResetsAt: weekReset, Utilization: 0.42, ReadAt: weekReset.Add(-2 * time.Hour), Target: 85}
	at := weekReset.Add(time.Hour)
	weeks := state.AddStoppedTime([]state.WeekRecord{past}, at, []string{"unread"}, time.Minute)
	next := weekReset.Add(7 * 24 * time.Hour)
	if len(weeks) != 2 || weeks[0].StoppedSeconds != nil || !weeks[1].ResetsAt.Equal(next) || weeks[1].StoppedSeconds["unread"] != 60 {
		t.Fatalf("records = %+v, want a new week that resets at %v with 60 s of unread", weeks, next)
	}
	// The record holds no read: its time of the read is the start of its
	// week, so that a read of the week that came in late is newer.
	if !weeks[1].ReadAt.Equal(weekReset) || weeks[1].Utilization != 0 || weeks[1].Target != 0 {
		t.Fatalf("the new record = %+v, want no read, with the time of the read at %v", weeks[1], weekReset)
	}
	if weeks[1].HasRead() || !weeks[0].HasRead() {
		t.Fatalf("HasRead of the records = %v, %v, want true, false", weeks[0].HasRead(), weeks[1].HasRead())
	}
	early := state.WeekRecord{ResetsAt: next, Utilization: 0.02, ReadAt: weekReset.Add(2 * time.Minute), Target: 85}
	if got := state.AddWeekRead(weeks, early); len(got) != 2 || got[1].Utilization != 0.02 || got[1].StoppedSeconds["unread"] != 60 {
		t.Fatalf("records after a read of the new week from before the step = %+v, want the read with the stopped time kept", got)
	}

	late := state.WeekRecord{ResetsAt: weekReset, Utilization: 0.45, ReadAt: weekReset.Add(-time.Minute), Target: 85}
	weeks = state.AddWeekRead(weeks, late)
	if len(weeks) != 2 || weeks[0].Utilization != 0.45 || weeks[1].StoppedSeconds["unread"] != 60 {
		t.Fatalf("records after a late read = %+v, want the late read in the past week", weeks)
	}
	read := state.WeekRecord{ResetsAt: next.Add(time.Minute), Utilization: 0.05, ReadAt: at.Add(time.Hour), Target: 85}
	weeks = state.AddWeekRead(weeks, read)
	if len(weeks) != 2 || !weeks[1].ResetsAt.Equal(read.ResetsAt) || weeks[1].Utilization != 0.05 || weeks[1].StoppedSeconds["unread"] != 60 {
		t.Errorf("records after a read of the new week = %+v, want the read with the stopped time kept", weeks)
	}

	// Two weeks with no step: the new record is the first week after at.
	weeks = state.AddStoppedTime([]state.WeekRecord{past}, weekReset.Add(8*24*time.Hour), []string{"5h"}, time.Minute)
	if want := weekReset.Add(14 * 24 * time.Hour); len(weeks) != 2 || !weeks[1].ResetsAt.Equal(want) {
		t.Errorf("records = %+v, want a new record that resets at %v", weeks, want)
	}
}

// A read with a limit reset sets the mark in the record of its week. A
// later read of the same week without a limit reset keeps the mark, also
// a late read of a past week. A new week, and a record that the stopped
// time created, hold no mark (CWK-LIMIT-009).
func TestWeeks_AReadKeepsTheLimitResetOfItsWeek(t *testing.T) {
	marked := state.WeekRecord{ResetsAt: weekReset, Utilization: 0.95, ReadAt: weekReset.Add(-3 * time.Hour), Target: 85, LimitReset: true}
	weeks := state.AddWeekRead(nil, marked)
	weeks = state.AddWeekRead(weeks, state.WeekRecord{ResetsAt: weekReset, Utilization: 0.96, ReadAt: weekReset.Add(-2 * time.Hour), Target: 85})
	if len(weeks) != 1 || weeks[0].Utilization != 0.96 || !weeks[0].LimitReset {
		t.Fatalf("records = %+v, want the later read with the limit reset kept", weeks)
	}
	weeks = state.AddStoppedTime(weeks, weekReset.Add(time.Hour), []string{"5h"}, time.Minute)
	if len(weeks) != 2 || weeks[1].LimitReset {
		t.Fatalf("records = %+v, want a new week without a limit reset", weeks)
	}
	next := weekReset.Add(7 * 24 * time.Hour)
	weeks = state.AddWeekRead(weeks, state.WeekRecord{ResetsAt: next, Utilization: 0.01, ReadAt: weekReset.Add(2 * time.Hour), Target: 85})
	weeks = state.AddWeekRead(weeks, state.WeekRecord{ResetsAt: weekReset, Utilization: 0.97, ReadAt: weekReset.Add(-time.Hour), Target: 85})
	if len(weeks) != 2 || weeks[0].Utilization != 0.97 || !weeks[0].LimitReset || weeks[1].LimitReset {
		t.Errorf("records = %+v, want the past week with the limit reset and the new week without one", weeks)
	}
}

// A week record file from before the mark of the limit reset reads as no
// limit reset, with every record. A file with the mark is still version 1.
func TestWeeks_AFileWithoutTheLimitResetReadsAsNone(t *testing.T) {
	path := filepath.Join(t.TempDir(), state.WeeksFileName)
	old := `{"version":1,"weeks":[` +
		`{"resets_at":"2026-10-03T12:00:00Z","utilization":0.9,"read_at":"2026-10-03T11:00:00Z","target":85,"stopped_seconds":{"5h":60}},` +
		`{"resets_at":"2026-10-10T12:00:00Z","utilization":0.1,"read_at":"2026-10-04T11:00:00Z","target":85}]}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	weeks, err := state.ReadWeeks(path)
	if err != nil || len(weeks) != 2 || weeks[0].LimitReset || weeks[1].LimitReset || weeks[0].StoppedSeconds["5h"] != 60 {
		t.Fatalf("ReadWeeks = %+v, %v, want 2 records without a limit reset", weeks, err)
	}
	weeks[1].LimitReset = true
	if err := state.WriteWeeks(path, weeks); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), `"version": 1`) || strings.Count(string(raw), `"limit_reset": true`) != 1 {
		t.Errorf("file = %s, %v, want version 1 with one limit reset", raw, err)
	}
	if got, err := state.ReadWeeks(path); err != nil || len(got) != 2 || got[0].LimitReset || !got[1].LimitReset {
		t.Errorf("ReadWeeks = %+v, %v, want the limit reset in the second record only", got, err)
	}
}
