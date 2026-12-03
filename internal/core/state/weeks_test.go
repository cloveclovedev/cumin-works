package state_test

import (
	"os"
	"path/filepath"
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
	if len(weeks) != 1 || weeks[0] != first {
		t.Fatalf("first read: %+v, want one record %+v", weeks, first)
	}

	later := state.WeekRecord{ResetsAt: weekReset.Add(time.Second), Utilization: 0.30, ReadAt: weekReset.Add(-time.Hour), Target: 70}
	weeks = state.AddWeekRead(weeks, later)
	if len(weeks) != 1 || weeks[0] != later {
		t.Fatalf("read before the reset: %+v, want one record %+v", weeks, later)
	}

	older := state.WeekRecord{ResetsAt: weekReset, Utilization: 0.20, ReadAt: weekReset.Add(-90 * time.Minute), Target: 85}
	weeks = state.AddWeekRead(weeks, older)
	if len(weeks) != 1 || weeks[0] != later {
		t.Fatalf("older read: %+v, want the record %+v unchanged", weeks, later)
	}

	next := state.WeekRecord{ResetsAt: weekReset.Add(7 * 24 * time.Hour), Utilization: 0.01, ReadAt: later.ResetsAt, Target: 70}
	weeks = state.AddWeekRead(weeks, next)
	if len(weeks) != 2 || weeks[0] != later || weeks[1] != next {
		t.Fatalf("read at the reset: %+v, want %+v then %+v", weeks, later, next)
	}

	// A long run reports at its end a read from just before the reset,
	// after the record of the new week exists. The read goes to the record
	// of its week.
	late := state.WeekRecord{ResetsAt: later.ResetsAt, Utilization: 0.40, ReadAt: weekReset.Add(-time.Minute), Target: 70}
	weeks = state.AddWeekRead(weeks, late)
	if len(weeks) != 2 || weeks[0] != late || weeks[1] != next {
		t.Fatalf("late read of the past week: %+v, want %+v then %+v", weeks, late, next)
	}

	// A late read that is older than the record of its week changes
	// nothing.
	stale := state.WeekRecord{ResetsAt: later.ResetsAt, Utilization: 0.35, ReadAt: weekReset.Add(-30 * time.Minute), Target: 70}
	weeks = state.AddWeekRead(weeks, stale)
	if len(weeks) != 2 || weeks[0] != late || weeks[1] != next {
		t.Errorf("stale read of the past week: %+v, want %+v then %+v", weeks, late, next)
	}
}
