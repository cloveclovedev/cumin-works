package workflow_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cloveclovedev/cumin-works/internal/agent"
	"github.com/cloveclovedev/cumin-works/internal/core/state"
	"github.com/cloveclovedev/cumin-works/internal/workflow"
)

// This file proves "read after the removal" of the limit reset
// (CWK-LIMIT-013): a stored usage from before the removal decides no
// start, and the next read replaces it.

// removeLimitReset writes the limit reset file of the service, as cumin
// quota reset remove does at the time at.
func removeLimitReset(t *testing.T, service *workflow.Service, at time.Time) {
	t.Helper()
	if service.LimitResetPath == "" {
		service.LimitResetPath = filepath.Join(t.TempDir(), state.LimitResetFileName)
	}
	if err := state.WriteLimitReset(service.LimitResetPath, state.LimitReset{RemovedAt: at}); err != nil {
		t.Fatal(err)
	}
}

// stoppedByTheWeeklyWindow makes one poll keep a weekly usage of 90%, which
// stops the start until the weekly reset in one hour. It returns the reset
// times of the 5h and the weekly window.
func (sc *scene) stoppedByTheWeeklyWindow(t *testing.T, service *workflow.Service) (time.Time, time.Time) {
	t.Helper()
	fiveHourReset, weeklyReset := sceneNow.Add(2*time.Hour), sceneNow.Add(time.Hour)
	sc.setQuota(t, 0.10, fiveHourReset, 0.90, weeklyReset)
	sc.pollAndWait(t, service)
	if n := sc.agentRuns(t); n != 0 {
		t.Fatalf("%d agent runs before the removal, want 0", n)
	}
	if n := sc.quotaRuns(t); n != 1 {
		t.Fatalf("%d minimal runs before the removal, want 1", n)
	}
	return fiveHourReset, weeklyReset
}

// CWK-LIMIT-013: after cumin quota reset remove, one minimal run reads the
// usage before the next start, within quota.read_interval and before the
// next try time. The lower usage of the same window replaces the stored
// one, and the start goes on. A later poll reads nothing more.
func TestReadAfterTheRemoval_ReadsTheUsageOnceBeforeTheNextStart(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	service := sc.service()
	withState(t, service)
	fiveHourReset, weeklyReset := sc.stoppedByTheWeeklyWindow(t, service)

	// One minute later, the stored usage is new enough and the next try
	// time is the weekly reset: without the removal, nothing reads.
	sc.clock.Set(sceneNow.Add(time.Minute))
	removeLimitReset(t, service, sceneNow.Add(time.Minute))
	sc.setQuota(t, 0.10, fiveHourReset, 0.05, weeklyReset)
	sc.pollAndWait(t, service)
	if n := sc.quotaRuns(t); n != 2 {
		t.Errorf("%d minimal runs after the removal, want 2: one read after the removal", n)
	}
	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("%d agent runs after the removal, want 1", n)
	}

	sc.clock.Set(sceneNow.Add(2 * time.Minute))
	sc.pollAndWait(t, service)
	if n := sc.quotaRuns(t); n != 2 {
		t.Errorf("%d minimal runs at the next poll, want 2: the removal reads once", n)
	}
}

// CWK-LIMIT-013: the rule reads only the state file and the limit reset
// file, so it holds across a restart of cumin, before and after the read.
func TestReadAfterTheRemoval_HoldsAcrossARestart(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	first := sc.service()
	path := withState(t, first)
	fiveHourReset, weeklyReset := sc.stoppedByTheWeeklyWindow(t, first)
	removeLimitReset(t, first, sceneNow.Add(time.Minute))
	sc.setQuota(t, 0.10, fiveHourReset, 0.05, weeklyReset)

	restart := func() *workflow.Service {
		again := sc.service()
		again.State = state.Open(path, nil)
		again.LimitResetPath = first.LimitResetPath
		return again
	}
	sc.clock.Set(sceneNow.Add(2 * time.Minute))
	sc.pollAndWait(t, restart())
	if n := sc.quotaRuns(t); n != 2 {
		t.Errorf("%d minimal runs after the first restart, want 2", n)
	}
	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("%d agent runs after the first restart, want 1", n)
	}

	sc.clock.Set(sceneNow.Add(3 * time.Minute))
	sc.pollAndWait(t, restart())
	if n := sc.quotaRuns(t); n != 2 {
		t.Errorf("%d minimal runs after the second restart, want 2: the removal reads once", n)
	}
}

// CWK-LIMIT-013: a read after the removal that fails stops the start and
// notifies as every failed read. The next poll reads again.
func TestReadAfterTheRemoval_AFailedReadStopsTheStartAndReadsAgain(t *testing.T) {
	sc := newScene(t)
	service := sc.service()
	withState(t, service)
	sc.stoppedByTheWeeklyWindow(t, service)
	removeLimitReset(t, service, sceneNow.Add(time.Minute))
	sc.clock.Set(sceneNow.Add(time.Minute))
	sc.failQuota(t)
	sc.pollAndWait(t, service)
	sc.pollAndWait(t, service)

	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs, want 0", n)
	}
	if n := sc.quotaRuns(t); n != 3 {
		t.Errorf("%d minimal runs, want 3: each poll after the removal reads again", n)
	}
	var unread int
	for _, m := range sc.quotaStopMessages() {
		if strings.Contains(m, "The quota usage was not read before the start of an agent") {
			unread++
		}
	}
	if unread != 1 {
		t.Errorf("%d notifications of the unread usage, want 1", unread)
	}
}

// CWK-LIMIT-013: a reading from after the removal replaces the stored
// usage of both windows, also a lower one with the same reset time. A
// reading from before the removal that comes in late keeps the rule of
// quota.Newer before the replacement, and changes no window after it.
func TestReadAfterTheRemoval_ReplacesTheStoredUsage(t *testing.T) {
	sc := newScene(t)
	service := sc.service()
	withState(t, service)
	fiveHourReset, weeklyReset := sceneNow.Add(2*time.Hour), sceneNow.Add(time.Hour)
	reading := func(fiveHour, weekly float64, readAt time.Time) agent.QuotaUsage {
		return agent.QuotaUsage{
			FiveHour: agent.QuotaWindow{Utilization: fiveHour, ResetsAt: fiveHourReset},
			Weekly:   agent.QuotaWindow{Utilization: weekly, ResetsAt: weeklyReset},
			ReadAt:   readAt,
		}
	}
	workflow.KeepUsage(service, reading(0.50, 0.90, sceneNow.Add(-10*time.Minute)))
	removeLimitReset(t, service, sceneNow.Add(-5*time.Minute))

	late := workflow.KeepUsage(service, reading(0.40, 0.80, sceneNow.Add(-8*time.Minute)))
	if late.FiveHour.Utilization != 0.50 || late.Weekly.Utilization != 0.90 {
		t.Errorf("usage after a late reading from before the removal = %v, want the higher stored usage", late)
	}
	kept := workflow.KeepUsage(service, reading(0.10, 0.05, sceneNow))
	if kept.FiveHour.Utilization != 0.10 || kept.Weekly.Utilization != 0.05 {
		t.Errorf("usage after the read after the removal = %v, want 5h 0.10 and weekly 0.05", kept)
	}
	if stored, _ := service.State.Quota(); !stored.ReadAt.Equal(sceneNow) {
		t.Errorf("stored read time = %v, want %v", stored.ReadAt, sceneNow)
	}

	afterReplacement := workflow.KeepUsage(service, reading(0.50, 0.92, sceneNow.Add(-6*time.Minute)))
	if afterReplacement.FiveHour.Utilization != 0.10 || afterReplacement.Weekly.Utilization != 0.05 {
		t.Errorf("usage after a late reading that came in after the replacement = %v, want 5h 0.10 and weekly 0.05", afterReplacement)
	}
	stored, _ := service.State.Quota()
	if stored.FiveHour.Utilization != 0.10 || stored.Weekly.Utilization != 0.05 || !stored.ReadAt.Equal(sceneNow) {
		t.Errorf("stored usage after a late reading = %+v, want 5h 0.10, weekly 0.05, read at %v", stored, sceneNow)
	}
}
