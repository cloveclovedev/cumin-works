package workflow_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cloveclovedev/cumin-works/internal/agent"
	"github.com/cloveclovedev/cumin-works/internal/core/state"
	"github.com/cloveclovedev/cumin-works/internal/workflow"
)

// withWeeks gives the service a week record file in a new directory.
func withWeeks(t *testing.T, service *workflow.Service) string {
	t.Helper()
	service.WeeksPath = filepath.Join(t.TempDir(), state.WeeksFileName)
	return service.WeeksPath
}

// readWeeks reads the week record file and fails the test on an error.
func readWeeks(t *testing.T, path string) []state.WeekRecord {
	t.Helper()
	weeks, err := state.ReadWeeks(path)
	if err != nil {
		t.Fatal(err)
	}
	return weeks
}

// weeklyRead is a read of the usage with this weekly usage and reset time.
func weeklyRead(weekly float64, reset, readAt time.Time) agent.QuotaUsage {
	return agent.QuotaUsage{
		FiveHour: agent.QuotaWindow{Utilization: 0.10, ResetsAt: readAt.Add(2 * time.Hour)},
		Weekly:   agent.QuotaWindow{Utilization: weekly, ResetsAt: reset},
		ReadAt:   readAt,
	}
}

// The minimal run before a start keeps the record of the week: the reset
// time, the weekly usage, the time of the read, and the target of the
// settings (CWK-LIMIT-009, one record for each week).
func TestAReadBeforeAStartKeepsTheRecordOfTheWeek(t *testing.T) {
	sc := newScene(t)
	reset := sceneNow.Add(time.Hour)
	sc.setQuota(t, 0.90, sceneNow.Add(2*time.Hour), 0.10, reset)
	service := sc.service()
	path := withWeeks(t, service)
	sc.pollAndWait(t, service)

	if n := sc.quotaRuns(t); n != 1 {
		t.Fatalf("%d minimal runs, want 1", n)
	}
	weeks := readWeeks(t, path)
	if len(weeks) != 1 {
		t.Fatalf("%d records, want 1: %+v", len(weeks), weeks)
	}
	got := weeks[0]
	if !got.ResetsAt.Equal(reset) || got.Utilization != 0.10 || got.Target != 85 || got.ReadAt.IsZero() {
		t.Errorf("record = %+v, want reset %v, usage 0.10, target 85, and a time of the read", got, reset)
	}
}

// A later read before the reset replaces the record of the week. After the
// clock passes the reset, a new read adds a second record, and the first
// record keeps the last read before the reset. A new service on the same
// file, as after a restart, keeps the records.
func TestTheRecordOfTheWeekFollowsTheReadsAndSurvivesARestart(t *testing.T) {
	sc := newScene(t)
	service := sc.service()
	withState(t, service)
	path := withWeeks(t, service)
	reset := sceneNow.Add(time.Hour)

	workflow.KeepUsage(service, weeklyRead(0.10, reset, sceneNow))
	service.Settings.Quota.Weekly.Target = 70
	workflow.KeepUsage(service, weeklyRead(0.30, reset.Add(time.Minute), sceneNow.Add(30*time.Minute)))
	weeks := readWeeks(t, path)
	if len(weeks) != 1 {
		t.Fatalf("%d records before the reset, want 1: %+v", len(weeks), weeks)
	}
	last := state.WeekRecord{ResetsAt: reset.Add(time.Minute), Utilization: 0.30, ReadAt: sceneNow.Add(30 * time.Minute), Target: 70}
	if !sameRecord(weeks[0], last) {
		t.Errorf("record = %+v, want %+v", weeks[0], last)
	}

	restarted := sc.service()
	restarted.State = service.State
	restarted.WeeksPath = path
	next := reset.Add(7 * 24 * time.Hour)
	workflow.KeepUsage(restarted, weeklyRead(0.02, next, reset.Add(2*time.Minute)))
	weeks = readWeeks(t, path)
	if len(weeks) != 2 {
		t.Fatalf("%d records after the reset, want 2: %+v", len(weeks), weeks)
	}
	if !sameRecord(weeks[0], last) {
		t.Errorf("the record of the past week = %+v, want %+v", weeks[0], last)
	}
	if !weeks[1].ResetsAt.Equal(next) || weeks[1].Utilization != 0.02 {
		t.Errorf("the record of the new week = %+v, want reset %v and usage 0.02", weeks[1], next)
	}
}

func sameRecord(a, b state.WeekRecord) bool {
	return a.ResetsAt.Equal(b.ResetsAt) && a.ReadAt.Equal(b.ReadAt) && a.Utilization == b.Utilization && a.Target == b.Target
}

// A broken week record file is an empty list with one warning. The agent
// starts go on, and the next write repairs the file.
func TestABrokenWeekRecordFileWarnsOnceAndTheStartGoesOn(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
	service := sc.service()
	path := withWeeks(t, service)
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	sc.pollAndWait(t, service)

	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("%d agent runs, want 1", n)
	}
	if n := strings.Count(sc.logs.String(), "the week record file was not read"); n != 1 {
		t.Errorf("%d warnings, want 1", n)
	}
	if weeks := readWeeks(t, path); len(weeks) != 1 {
		t.Errorf("%d records, want 1: %+v", len(weeks), weeks)
	}
}

// A failed write of the week record is logged and stops no start. The
// info logs hold no usage number.
func TestAFailedWriteOfTheWeekRecordStopsNoStart(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 0.90, sceneNow.Add(time.Hour))
	sc.quota.Weekly.Target = 95
	service := sc.service()
	// A file where the directory should be makes every write fail.
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	service.WeeksPath = filepath.Join(blocker, state.WeeksFileName)
	sc.pollAndWait(t, service)

	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("%d agent runs, want 1", n)
	}
	if !strings.Contains(sc.logs.String(), "the week record was not kept") {
		t.Errorf("the log has no line of the failed write")
	}
	for _, line := range strings.Split(sc.logs.String(), "\n") {
		if strings.Contains(line, `"level":"DEBUG"`) {
			continue
		}
		if logLineHoldsUsage(t, line) {
			t.Errorf("an info line holds the usage:\n%s", line)
		}
	}
}

// A read while a limit reset is there marks the record of its week. A
// later read of the same week after the expiry keeps the mark. A read of
// the next week without a limit reset holds no mark (CWK-LIMIT-009).
func TestAReadWithALimitResetMarksTheRecordOfTheWeek(t *testing.T) {
	sc := newScene(t)
	service := sc.service()
	withState(t, service)
	path := withWeeks(t, service)
	reset := sceneNow.Add(time.Hour)
	registerLimitReset(t, service, sceneNow.Add(10*time.Minute))

	workflow.KeepUsage(service, weeklyRead(0.95, reset, sceneNow))
	if weeks := readWeeks(t, path); len(weeks) != 1 || !weeks[0].LimitReset {
		t.Fatalf("records = %+v, want one record with the limit reset", weeks)
	}
	workflow.KeepUsage(service, weeklyRead(0.97, reset, sceneNow.Add(30*time.Minute)))
	if weeks := readWeeks(t, path); len(weeks) != 1 || weeks[0].Utilization != 0.97 || !weeks[0].LimitReset {
		t.Fatalf("records = %+v, want the later read with the limit reset kept", weeks)
	}
	workflow.KeepUsage(service, weeklyRead(0.01, reset.Add(7*24*time.Hour), reset.Add(time.Minute)))
	weeks := readWeeks(t, path)
	if len(weeks) != 2 || !weeks[0].LimitReset || weeks[1].LimitReset {
		t.Errorf("records = %+v, want the past week with the limit reset and the new week without one", weeks)
	}
}

// A read without a registered limit reset holds no mark.
func TestAReadWithoutALimitResetLeavesTheRecordUnmarked(t *testing.T) {
	sc := newScene(t)
	service := sc.service()
	withState(t, service)
	path := withWeeks(t, service)
	registerLimitReset(t, service, time.Time{})

	workflow.KeepUsage(service, weeklyRead(0.50, sceneNow.Add(time.Hour), sceneNow))
	if weeks := readWeeks(t, path); len(weeks) != 1 || weeks[0].LimitReset {
		t.Errorf("records = %+v, want one record without a limit reset", weeks)
	}
}
