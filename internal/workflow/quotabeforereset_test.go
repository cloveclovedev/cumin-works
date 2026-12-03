package workflow_test

import (
	"strings"
	"testing"
	"time"

	"github.com/cloveclovedev/cumin-works/internal/workflow"
)

// The tests of CWK-LIMIT-010 (read before the reset): in the 10 minutes
// before the weekly reset, a poll reads the usage once.

// noIssueToStart takes the status label off the ready sub-issue of the
// scene, so that a poll starts no agent.
func noIssueToStart(t *testing.T, sc *scene) {
	t.Helper()
	if err := sc.fake.SetLabels(sc.repo, 10, []string{"risk/low"}); err != nil {
		t.Fatal(err)
	}
}

// storeOldUsage keeps a usage that cumin read one hour before the scene
// time, with this weekly usage and reset time.
func storeOldUsage(service *workflow.Service, weekly float64, reset time.Time) {
	workflow.KeepUsage(service, weeklyRead(weekly, reset, sceneNow.Add(-time.Hour)))
}

// With no issue to start, a poll 5 minutes before the weekly reset makes
// one minimal run, and the record of the week holds its usage. A second
// poll in the same 10 minutes makes no minimal run.
func TestAPollBeforeTheResetReadsTheUsageOnce(t *testing.T) {
	sc := newScene(t)
	noIssueToStart(t, sc)
	reset := sceneNow.Add(5 * time.Minute)
	service := sc.service()
	withState(t, service)
	path := withWeeks(t, service)
	storeOldUsage(service, 0.40, reset)
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 0.55, reset)

	sc.pollAndWait(t, service)
	if n := sc.quotaRuns(t); n != 1 {
		t.Fatalf("%d minimal runs, want 1", n)
	}
	weeks := readWeeks(t, path)
	if len(weeks) != 1 || weeks[0].Utilization != 0.55 || !weeks[0].ResetsAt.Equal(reset) {
		t.Errorf("records = %+v, want one record with usage 0.55 and reset %v", weeks, reset)
	}

	sc.clock.Set(sceneNow.Add(2 * time.Minute))
	sc.pollAndWait(t, service)
	if n := sc.quotaRuns(t); n != 1 {
		t.Errorf("%d minimal runs after the second poll, want 1", n)
	}
	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs, want 0", n)
	}
}

// In a week with no agent start, the stored usage holds the reset of the
// week before. The read before the reset still happens 5 minutes before
// the reset of this week, and the week record gets a record for it.
func TestAPollBeforeTheResetReadsInAWeekWithNoStart(t *testing.T) {
	sc := newScene(t)
	noIssueToStart(t, sc)
	reset := sceneNow.Add(5 * time.Minute)
	lastWeek := reset.Add(-7 * 24 * time.Hour)
	service := sc.service()
	withState(t, service)
	path := withWeeks(t, service)
	workflow.KeepUsage(service, weeklyRead(0.60, lastWeek, lastWeek.Add(-5*time.Minute)))
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 0.30, reset)

	sc.pollAndWait(t, service)
	if n := sc.quotaRuns(t); n != 1 {
		t.Fatalf("%d minimal runs, want 1", n)
	}
	weeks := readWeeks(t, path)
	if len(weeks) != 2 || !weeks[1].ResetsAt.Equal(reset) || weeks[1].Utilization != 0.30 {
		t.Errorf("records = %+v, want a second record with reset %v and usage 0.30", weeks, reset)
	}
}

// A poll 11 minutes before the weekly reset, and a poll after the reset,
// make no minimal run.
func TestAPollOutsideTheTenMinutesBeforeTheResetReadsNothing(t *testing.T) {
	sc := newScene(t)
	noIssueToStart(t, sc)
	reset := sceneNow.Add(11 * time.Minute)
	service := sc.service()
	withState(t, service)
	storeOldUsage(service, 0.40, reset)

	sc.pollAndWait(t, service)
	sc.clock.Set(reset.Add(time.Minute))
	sc.pollAndWait(t, service)
	if n := sc.quotaRuns(t); n != 0 {
		t.Errorf("%d minimal runs, want 0", n)
	}
}

// A stored usage that cumin read 3 minutes before the poll, inside the 10
// minutes, makes no minimal run.
func TestAUsageReadInTheTenMinutesBeforeTheResetIsNotReadAgain(t *testing.T) {
	sc := newScene(t)
	noIssueToStart(t, sc)
	reset := sceneNow.Add(5 * time.Minute)
	service := sc.service()
	withState(t, service)
	workflow.KeepUsage(service, weeklyRead(0.40, reset, sceneNow.Add(-3*time.Minute)))

	sc.pollAndWait(t, service)
	if n := sc.quotaRuns(t); n != 0 {
		t.Errorf("%d minimal runs, want 0", n)
	}
}

// While the weekly limit stops the agent starts and the next try time is
// the reset, the read before the reset still happens. The start then
// decides from that read, with no second minimal run.
func TestTheReadBeforeTheResetHappensWhileTheStartsWait(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	reset := sceneNow.Add(5 * time.Minute)
	service := sc.service()
	withState(t, service)
	storeOldUsage(service, 0.95, reset)
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 0.96, reset)

	sc.pollAndWait(t, service)
	if n := sc.quotaRuns(t); n != 1 {
		t.Errorf("%d minimal runs, want 1", n)
	}
	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs, want 0", n)
	}
}

// A failed read before the weekly reset sends no notification about the
// quota. A start of
// an agent in the same poll still reads the usage and starts.
func TestAFailedReadBeforeTheResetStopsNoStart(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	reset := sceneNow.Add(5 * time.Minute)
	service := sc.service()
	withState(t, service)
	storeOldUsage(service, 0.10, reset)
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 0.10, reset)
	sc.failQuotaOnce(t)

	sc.pollAndWait(t, service)
	if n := sc.quotaRuns(t); n != 2 {
		t.Errorf("%d minimal runs, want 2: the failed read and the read before the start", n)
	}
	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("%d agent runs, want 1", n)
	}
	for _, msg := range sc.webhook.messagesSent() {
		if strings.Contains(msg, "quota") {
			t.Errorf("a notification about the quota: %s", msg)
		}
	}
}

// After a failed read before the weekly reset, cumin does not try again
// before this reset, and sends no notification about the quota.
func TestAFailedReadBeforeTheResetIsNotTriedAgain(t *testing.T) {
	sc := newScene(t)
	noIssueToStart(t, sc)
	reset := sceneNow.Add(5 * time.Minute)
	service := sc.service()
	withState(t, service)
	storeOldUsage(service, 0.40, reset)
	sc.failQuota(t)

	sc.pollAndWait(t, service)
	sc.clock.Set(sceneNow.Add(2 * time.Minute))
	sc.pollAndWait(t, service)
	if n := sc.quotaRuns(t); n != 1 {
		t.Errorf("%d minimal runs, want 1", n)
	}
	for _, msg := range sc.webhook.messagesSent() {
		if strings.Contains(msg, "quota") {
			t.Errorf("a notification about the quota: %s", msg)
		}
	}
}
