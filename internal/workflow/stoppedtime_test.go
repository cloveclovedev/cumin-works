package workflow_test

import (
	"slices"
	"testing"
	"time"

	"github.com/cloveclovedev/cumin-works/internal/core/state"
	"github.com/cloveclovedev/cumin-works/internal/workflow"
)

// stoppedPollInterval is the poll interval of the tests of the stopped
// time: a step of more than three of them adds nothing.
const stoppedPollInterval = time.Minute

// pollsApart does n polls, the first at start and each later one a
// minute after the one before.
func (sc *scene) pollsApart(t *testing.T, service *workflow.Service, start time.Time, n int) {
	t.Helper()
	for i := range n {
		sc.clock.Set(start.Add(time.Duration(i) * stoppedPollInterval))
		sc.pollAndWait(t, service)
	}
}

// stoppedService returns a service of the scene with the poll interval of
// the tests and a week record file.
func (sc *scene) stoppedService(t *testing.T) (*workflow.Service, string) {
	t.Helper()
	service := sc.service()
	service.PollInterval = stoppedPollInterval
	return service, withWeeks(t, service)
}

// withAWeek writes one record of the week that resets at reset, so that a
// stop that reads no usage has a record to add to.
func withAWeek(t *testing.T, path string, reset time.Time) {
	t.Helper()
	week := state.WeekRecord{ResetsAt: reset, Utilization: 0.10, ReadAt: sceneNow.Add(-time.Hour), Target: 85}
	if err := state.WriteWeeks(path, []state.WeekRecord{week}); err != nil {
		t.Fatal(err)
	}
}

// requireStopped fails the test unless the newest record holds these
// seconds for each cause, and no other cause.
func requireStopped(t *testing.T, path string, want map[string]float64) {
	t.Helper()
	weeks := readWeeks(t, path)
	if len(weeks) == 0 {
		t.Fatal("no record of the week")
	}
	got := weeks[len(weeks)-1].StoppedSeconds
	if len(got) != len(want) {
		t.Fatalf("stopped time = %v, want %v", got, want)
	}
	for cause, seconds := range want {
		if got[cause] != seconds {
			t.Errorf("stopped time = %v, want %v", got, want)
		}
	}
}

// A start that the 5h limit stops at three polls, 60 seconds apart, adds
// 120 seconds to 5h and nothing to the other causes (CWK-LIMIT-011).
func TestAFiveHourStopAddsTheTimeBetweenThePolls(t *testing.T) {
	sc := newScene(t)
	sc.setQuota(t, 0.90, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
	service, path := sc.stoppedService(t)
	sc.pollsApart(t, service, sceneNow, 3)

	if n := sc.agentRuns(t); n != 0 {
		t.Fatalf("%d agent runs, want 0", n)
	}
	requireStopped(t, path, map[string]float64{"5h": 120})
}

// When both limits stop the start, the time goes to 5h and to weekly.
func TestAStopByBothLimitsAddsTheTimeToBoth(t *testing.T) {
	sc := newScene(t)
	// One day into the week: the pace limit is 85 x 2 / 7, about 24.
	sc.setQuota(t, 0.90, sceneNow.Add(2*time.Hour), 0.40, sceneNow.Add(6*24*time.Hour))
	service, path := sc.stoppedService(t)
	sc.pollsApart(t, service, sceneNow, 2)

	requireStopped(t, path, map[string]float64{"5h": 60, "weekly": 60})
}

// A start that waits because the usage could not be read adds the time
// to unread.
func TestAStopByAnUnreadUsageAddsTheTimeToUnread(t *testing.T) {
	sc := newScene(t)
	sc.failQuota(t)
	service, path := sc.stoppedService(t)
	withAWeek(t, path, sceneNow.Add(time.Hour))
	sc.pollsApart(t, service, sceneNow, 2)

	requireStopped(t, path, map[string]float64{"unread": 60})
}

// A usage over the threshold with no agent to start adds no time, and
// neither does a start that waits only for a tool check.
func TestNoTimeIsAddedWhenTheQuotaStopsNoStart(t *testing.T) {
	t.Run("no agent to start", func(t *testing.T) {
		sc := newScene(t)
		if err := sc.fake.SetLabels(sc.repo, 10, []string{"risk/low"}); err != nil {
			t.Fatal(err)
		}
		service, path := sc.stoppedService(t)
		withState(t, service)
		workflow.KeepUsage(service, weeklyRead(0.90, sceneNow.Add(time.Hour), sceneNow))
		sc.setQuota(t, 0.90, sceneNow.Add(2*time.Hour), 0.90, sceneNow.Add(time.Hour))
		sc.pollsApart(t, service, sceneNow, 3)

		requireStopped(t, path, nil)
	})
	t.Run("a tool check fails", func(t *testing.T) {
		sc := newScene(t)
		sc.withAToolCheck(t)
		sc.setQuota(t, 0.90, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
		service, path := sc.stoppedService(t)
		withAWeek(t, path, sceneNow.Add(time.Hour))
		sc.pollsApart(t, service, sceneNow, 3)

		if n := sc.quotaRuns(t); n != 0 {
			t.Fatalf("%d minimal runs, want 0", n)
		}
		requireStopped(t, path, nil)
	})
}

// The sums survive a restart. The time between the last poll of one run
// of cumin and the first poll of the next is not added, and a step of
// more than 3 poll intervals is not added. Time after the weekly reset
// goes to the record of the new week.
func TestTheStoppedTimeSurvivesARestartAndFollowsTheWeek(t *testing.T) {
	sc := newScene(t)
	weeklyReset := sceneNow.Add(time.Hour)
	sc.setQuota(t, 0.90, sceneNow.Add(2*time.Hour), 0.10, weeklyReset)
	service, path := sc.stoppedService(t)
	statePath := withState(t, service)
	sc.pollsApart(t, service, sceneNow, 2)
	requireStopped(t, path, map[string]float64{"5h": 60})

	// The next run of cumin: its first poll adds no time, the next one
	// does.
	restarted := sc.service()
	restarted.PollInterval = stoppedPollInterval
	restarted.WeeksPath = path
	restarted.State = state.Open(statePath, nil)
	sc.pollsApart(t, restarted, sceneNow.Add(10*time.Minute), 2)
	requireStopped(t, path, map[string]float64{"5h": 120})

	// A step of more than 3 poll intervals adds nothing.
	sc.clock.Set(sceneNow.Add(15 * time.Minute))
	sc.pollAndWait(t, restarted)
	requireStopped(t, path, map[string]float64{"5h": 120})

	// After the weekly reset, a read of the new week adds its record,
	// and the time goes there.
	nextReset := weeklyReset.Add(7 * 24 * time.Hour)
	sc.setQuota(t, 0.90, weeklyReset.Add(2*time.Hour), 0.01, nextReset)
	sc.pollsApart(t, restarted, weeklyReset.Add(time.Minute), 3)
	weeks := readWeeks(t, path)
	if len(weeks) != 2 || weeks[0].StoppedSeconds["5h"] != 120 || !weeks[1].ResetsAt.Equal(nextReset) {
		t.Fatalf("records = %+v, want the past week with 120 s and a new week that resets at %v", weeks, nextReset)
	}
	requireStopped(t, path, map[string]float64{"5h": 120})
}

// The rule of one step of the stopped time: the causes that both polls
// note get the time between the ends of the polls. The first poll after a
// start, a step back of the clock, and a step of more than 3 poll
// intervals add nothing (CWK-LIMIT-011).
func TestStoppedStep(t *testing.T) {
	end := sceneNow
	noted := func(at time.Time, causes ...string) workflow.StoppedPoll {
		poll := workflow.StoppedPoll{At: at, Causes: map[string]bool{}}
		for _, cause := range causes {
			poll.Causes[cause] = true
		}
		return poll
	}
	tests := []struct {
		name       string
		before     workflow.StoppedPoll
		now        workflow.StoppedPoll
		wantCauses []string
		wantStep   time.Duration
	}{
		{"the causes that both polls note", noted(end, "5h", "unread"), noted(end.Add(time.Minute), "weekly", "5h", "unread"), []string{"5h", "unread"}, time.Minute},
		{"both windows", noted(end, "weekly", "5h"), noted(end.Add(time.Minute), "5h", "weekly"), []string{"5h", "weekly"}, time.Minute},
		{"a cause that only this poll notes", noted(end), noted(end.Add(time.Minute), "5h"), nil, 0},
		{"the first poll after a start", noted(time.Time{}), noted(end, "5h"), nil, 0},
		{"a step back of the clock", noted(end, "5h"), noted(end.Add(-time.Second), "5h"), nil, 0},
		{"a step of exactly 3 poll intervals", noted(end, "5h"), noted(end.Add(3*time.Minute), "5h"), []string{"5h"}, 3 * time.Minute},
		{"a step of more than 3 poll intervals", noted(end, "5h"), noted(end.Add(3*time.Minute+time.Second), "5h"), nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			causes, step := workflow.StoppedStep(tt.before, tt.now, time.Minute)
			if !slices.Equal(causes, tt.wantCauses) || step != tt.wantStep {
				t.Errorf("StoppedStep = %v, %v, want %v, %v", causes, step, tt.wantCauses, tt.wantStep)
			}
		})
	}
}
