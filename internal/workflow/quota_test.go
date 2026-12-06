package workflow_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cloveclovedev/cumin-works/internal/agent"
	"github.com/cloveclovedev/cumin-works/internal/core/state"
	"github.com/cloveclovedev/cumin-works/internal/platform/github/githubtest"
	"github.com/cloveclovedev/cumin-works/internal/workflow"
)

// quotaStopMessages returns the notifications of "stop agent starts".
func (sc *scene) quotaStopMessages() []string {
	var stopNotes []string
	for _, m := range sc.webhook.messagesSent() {
		if strings.HasPrefix(m, "cumin: stop agent starts: ") {
			stopNotes = append(stopNotes, m)
		}
	}
	return stopNotes
}

// A 5h usage at the limit of the time
// band stops "request the implementation" before the label changes. Each poll reads the usage again,
// and the Maintainer hears once.
func TestAFiveHourLimitStopsTheStartAndNotifiesOnce(t *testing.T) {
	sc := newScene(t)
	sc.setQuota(t, 0.90, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
	service := sc.service()
	for range 3 {
		sc.pollAndWait(t, service)
	}

	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs, want 0", n)
	}
	if n := sc.quotaRuns(t); n != 3 {
		t.Errorf("%d minimal runs, want one for each poll", n)
	}
	if n := sc.fake.CountRequests(http.MethodPut, putLabelsPath); n != 0 {
		t.Errorf("%d label changes of #10, want none", n)
	}
	if got := sc.fake.Issue(sc.repo, 10).Labels; !slices.Contains(got, "cumin/status/ready") {
		t.Errorf("labels of #10 = %v, want cumin/status/ready kept", got)
	}
	stopNotes := sc.quotaStopMessages()
	if len(stopNotes) != 1 || !strings.Contains(stopNotes[0], "The 5h quota window reached its limit") || !strings.Contains(stopNotes[0], "issue #10") {
		t.Errorf("quota stop notifications = %q, want one about the 5h window", stopNotes)
	}
	logs := sc.logs.String()
	if !strings.Contains(logs, `"msg":"stop agent starts: the quota limit is reached"`) {
		t.Errorf("the log has no line of the quota stop:\n%s", logs)
	}
}

// CWK-LIMIT-006: a higher quota.five_hour.threshold lets the same usage
// start.
func TestAHigherFiveHourThresholdLetsTheStartGoOn(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	sc.setQuota(t, 0.90, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
	sc.quota.FiveHour.Threshold = 95
	sc.pollAndWait(t, sc.service())

	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("%d agent runs, want 1", n)
	}
	if stopNotes := sc.quotaStopMessages(); len(stopNotes) != 0 {
		t.Errorf("quota stop notifications = %q, want none", stopNotes)
	}
}

// The same weekly usage stops a start early in the week and lets
// it go later, by time alone. After the start, a new stop notifies again.
func TestTheWeeklyPaceStopsEarlyAndResumesLater(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	// One day into the week: the pace limit is 85 x 2 / 7, about 24.
	weeklyReset := sceneNow.Add(6 * 24 * time.Hour)
	sc.setQuota(t, 0.10, sceneNow.Add(time.Hour), 0.40, weeklyReset)
	service := sc.service()
	sc.pollAndWait(t, service)
	sc.pollAndWait(t, service)

	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("early in the week: %d agent runs, want 0", n)
	}
	stopNotes := sc.quotaStopMessages()
	if len(stopNotes) != 1 || !strings.Contains(stopNotes[0], "The weekly quota window reached its pace limit") {
		t.Errorf("quota stop notifications = %q, want one about the weekly window", stopNotes)
	}

	// Two days later the pace limit is 85 x 4 / 7, about 49.
	sc.clock.Set(sceneNow.Add(2 * 24 * time.Hour))
	sc.setQuota(t, 0.10, sceneNow.Add(49*time.Hour), 0.40, weeklyReset)
	sc.pollAndWait(t, service)

	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("later in the week: %d agent runs, want 1", n)
	}
	if got := sc.fake.Issue(sc.repo, 10).Labels; !slices.Contains(got, "cumin/status/checking") {
		t.Errorf("labels of #10 = %v, want the issue claimed and verified", got)
	}
}

// Usage that cannot be read stops the start, with one
// notification across polls. A read that succeeds lets the start go on.
func TestUnreadableUsageStopsTheStartWithOneNotification(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	sc.failQuota(t)
	service := sc.service()
	sc.pollAndWait(t, service)
	sc.pollAndWait(t, service)

	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs, want 0", n)
	}
	if n := sc.fake.CountRequests(http.MethodPut, putLabelsPath); n != 0 {
		t.Errorf("%d label changes of #10, want none", n)
	}
	stopNotes := sc.quotaStopMessages()
	if len(stopNotes) != 1 || !strings.Contains(stopNotes[0], "The quota usage was not read before the start of an agent") {
		t.Errorf("quota stop notifications = %q, want one about the unread usage", stopNotes)
	}

	sc.setQuota(t, 0.10, sceneNow.Add(time.Hour), 0.10, sceneNow.Add(time.Hour))
	sc.pollAndWait(t, service)
	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("after a read: %d agent runs, want 1", n)
	}
}

// "stop agent starts" at the end of a run: the usage that the run reports tells the Maintainer
// that agent starts stop, once.
func TestTheEndOfARunAtALimitNotifiesOnce(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	// The minimal run passes; the agent run reports a weekly usage of 0.51
	// (done.jsonl) against a target of 50.
	sc.setQuota(t, 0.10, sceneNow.Add(time.Hour), 0.10, sceneNow.Add(time.Hour))
	sc.quota.Weekly.Target = 50
	service := sc.service()
	sc.pollAndWait(t, service)

	if n := sc.agentRuns(t); n != 1 {
		t.Fatalf("%d agent runs, want 1", n)
	}
	stopNotes := sc.quotaStopMessages()
	if len(stopNotes) != 1 || !strings.Contains(stopNotes[0], "weekly") {
		t.Errorf("quota stop notifications = %q, want one about the weekly window", stopNotes)
	}
	if !strings.Contains(sc.logs.String(), "stop agent starts: the quota limit is reached at the end of a run") {
		t.Errorf("the log has no line of the quota stop for the end of the run")
	}
}

// "stop agent starts" for "request the split": a requirement issue over a limit keeps cumin/status/ready.
func TestASplitOverALimitKeepsTheRequirementIssue(t *testing.T) {
	sc := newPlanScene(t)
	sc.setQuota(t, 0.90, sceneNow.Add(time.Hour), 0.10, sceneNow.Add(time.Hour))
	sc.pollAndWait(t, sc.service())

	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs, want 0", n)
	}
	if n := sc.fake.CountRequests(http.MethodPut, putRequirementLabelsPath); n != 0 {
		t.Errorf("%d label changes of #6, want none", n)
	}
	if stopNotes := sc.quotaStopMessages(); len(stopNotes) != 1 || !strings.Contains(stopNotes[0], "issue #6") {
		t.Errorf("quota stop notifications = %q, want one that links #6", stopNotes)
	}
}

// Info logs hold no usage number: the fake usage 0.90 appears only in the
// debug line of the decision.
func TestInfoLogsHoldNoUsageNumber(t *testing.T) {
	sc := newScene(t)
	sc.setQuota(t, 0.9, sceneNow.Add(2*time.Hour), 0.1, sceneNow.Add(time.Hour))
	sc.pollAndWait(t, sc.service())

	for _, line := range strings.Split(sc.logs.String(), "\n") {
		if strings.Contains(line, `"level":"DEBUG"`) {
			continue
		}
		if logLineHoldsUsage(t, line) {
			t.Errorf("an info line holds the usage:\n%s", line)
		}
	}
	for _, m := range sc.webhook.messagesSent() {
		if strings.Contains(m, "0.9") || strings.Contains(m, "90") {
			t.Errorf("a notification holds the usage:\n%s", m)
		}
	}
}

// logLineHoldsUsage reports whether a JSON log line holds the fake usage
// 0.90 outside of its timestamp: a time such as 12:00:20.9 is not a usage.
func logLineHoldsUsage(t *testing.T, line string) bool {
	t.Helper()
	if line == "" {
		return false
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(line), &fields); err != nil {
		t.Fatalf("a log line is not JSON: %v\n%s", err, line)
	}
	delete(fields, "time")
	rest, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("marshal the fields of a log line: %v", err)
	}
	return strings.Contains(string(rest), "utilization") || strings.Contains(string(rest), "0.9")
}

// The check of the info logs does not depend on the clock: a timestamp that
// holds "0.9" is no usage, and a usage in any other field is found.
func TestTheCheckOfTheInfoLogsIgnoresTheTimestamp(t *testing.T) {
	for _, tc := range []struct {
		name string
		line string
		want bool
	}{
		{"a timestamp that holds 0.9", `{"time":"2026-01-01T12:00:20.9Z","level":"INFO","msg":"stop agent starts: the quota limit is reached"}`, false},
		{"a usage in a field", `{"time":"2026-01-01T12:00:00Z","level":"INFO","msg":"stop agent starts","five_hour":0.9}`, true},
		{"a usage in the message", `{"time":"2026-01-01T12:00:00Z","level":"INFO","msg":"usage 0.90"}`, true},
		{"a field named utilization", `{"time":"2026-01-01T12:00:00Z","level":"INFO","msg":"stop agent starts","utilization":1}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := logLineHoldsUsage(t, tc.line); got != tc.want {
				t.Errorf("logLineHoldsUsage = %v, want %v", got, tc.want)
			}
		})
	}
}

// "stop agent starts": a notification that the channel did not take is sent again at the
// next poll that is still stopped, and then no more.
func TestAFailedNotificationIsSentAgain(t *testing.T) {
	sc := newScene(t)
	sc.setQuota(t, 0.90, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
	sc.webhook.fails(http.StatusBadRequest)
	service := sc.service()
	sc.pollAndWait(t, service)
	failed := len(sc.quotaStopMessages())
	if failed == 0 {
		t.Fatal("the first poll sent nothing")
	}

	sc.webhook.fails(0)
	sc.pollAndWait(t, service)
	sc.pollAndWait(t, service)
	if got := len(sc.quotaStopMessages()) - failed; got != 1 {
		t.Errorf("%d notifications after the channel recovered, want 1", got)
	}
}

// "stop agent starts": a window that resumes and stops again is a new stop, even while the
// other window still stops the starts.
func TestAWindowThatStopsAgainNotifiesAgain(t *testing.T) {
	sc := newScene(t)
	weeklyReset := sceneNow.Add(6 * 24 * time.Hour) // early in the week
	sc.setQuota(t, 0.90, sceneNow.Add(time.Hour), 0.40, weeklyReset)
	service := sc.service()
	sc.pollAndWait(t, service)
	if got := len(sc.quotaStopMessages()); got != 2 {
		t.Fatalf("%d notifications, want one for each window", got)
	}

	// The 5h window resets; the weekly window still stops the start.
	sc.setQuota(t, 0.10, sceneNow.Add(6*time.Hour), 0.40, weeklyReset)
	sc.pollAndWait(t, service)
	// The new 5h window reaches its limit again.
	sc.setQuota(t, 0.90, sceneNow.Add(6*time.Hour), 0.40, weeklyReset)
	sc.pollAndWait(t, service)

	stopNotes := sc.quotaStopMessages()
	if len(stopNotes) != 3 || !strings.Contains(stopNotes[2], "5h") {
		t.Errorf("quota stop notifications = %q, want a second one for the 5h window", stopNotes)
	}
}

// withState gives the service a state file, where the usage is kept.
func withState(t *testing.T, service *workflow.Service) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	service.State = state.Open(path, nil)
	return path
}

// "resume agent starts": a stop by the 5h window makes no minimal run before its reset. After
// the reset, the check before the start reads again, and the start goes on.
func TestAFiveHourStopWaitsForItsResetWithoutAMinimalRun(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	reset := sceneNow.Add(2 * time.Hour)
	sc.setQuota(t, 0.90, reset, 0.10, sceneNow.Add(time.Hour))
	service := sc.service()
	withState(t, service)
	for range 3 {
		sc.pollAndWait(t, service)
	}
	sc.clock.Set(reset.Add(-time.Minute))
	sc.pollAndWait(t, service)
	if n := sc.quotaRuns(t); n != 1 {
		t.Errorf("%d minimal runs before the reset, want 1", n)
	}
	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs before the reset, want 0", n)
	}

	sc.clock.Set(reset)
	sc.setQuota(t, 0.05, reset.Add(5*time.Hour), 0.10, reset.Add(time.Hour))
	sc.pollAndWait(t, service)
	if n := sc.quotaRuns(t); n != 2 {
		t.Errorf("%d minimal runs after the reset, want 2", n)
	}
	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("%d agent runs after the reset, want 1", n)
	}
}

// A stop by the weekly pace resumes by time alone, with no
// minimal run while the stored usage stops the start.
func TestTheWeeklyPaceResumesByTimeAloneWithoutAMinimalRun(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	weeklyReset := sceneNow.Add(6 * 24 * time.Hour) // one day into the week
	sc.setQuota(t, 0.10, sceneNow.Add(time.Hour), 0.40, weeklyReset)
	service := sc.service()
	withState(t, service)
	sc.pollAndWait(t, service)

	// 85 x (e + 1 day) / 7 days passes 40 at e of about 2.29 days: about
	// 31 hours after sceneNow, which is one day into the week.
	sc.clock.Set(sceneNow.Add(30 * time.Hour))
	sc.pollAndWait(t, service)
	if n := sc.quotaRuns(t); n != 1 {
		t.Errorf("%d minimal runs before the pace passes the usage, want 1", n)
	}

	sc.clock.Set(sceneNow.Add(32 * time.Hour))
	sc.pollAndWait(t, service)
	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("%d agent runs after the pace passed the usage, want 1", n)
	}
}

// "resume agent starts": after a restart, the stored usage keeps cumin stopped without a
// minimal run.
func TestARestartWhileStoppedMakesNoMinimalRun(t *testing.T) {
	sc := newScene(t)
	sc.setQuota(t, 0.90, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
	first := sc.service()
	path := withState(t, first)
	sc.pollAndWait(t, first)

	// The restart is later than the 5 minutes of a new enough usage, so the
	// next try time keeps the stop, with no second notification. A restart
	// within the 5 minutes decides from the stored usage, and the marks of
	// the notifications are in memory, so it can notify once more.
	sc.clock.Set(sceneNow.Add(5*time.Minute + time.Second))
	again := sc.service()
	again.State = state.Open(path, nil)
	sc.pollAndWait(t, again)
	if n := sc.quotaRuns(t); n != 1 {
		t.Errorf("%d minimal runs across the restart, want 1", n)
	}
	if got := len(sc.quotaStopMessages()); got != 1 {
		t.Errorf("%d quota stop notifications, want 1", got)
	}
}

// "stop agent starts": a usage that cumin keeps, as at the end of a run, is a read that
// succeeded, so a later unread usage is a new failure and notifies again.
func TestAKeptUsageEndsTheSilenceAfterAnUnreadUsage(t *testing.T) {
	sc := newScene(t, cliOptions{commit: true})
	sc.fake.AddIssue(sc.repo, &githubtest.Issue{Number: 11, Parent: 6, Title: "second", Labels: []string{"cumin/status/ready", "risk/low"}})
	sc.failQuota(t)
	service := sc.service()
	service.Settings.MaxIssuesInProgress = 2
	// #10 waits for a check fix, and #11 is ready: both wait for a read.
	sc.failingCheck(t, service, 0)
	sc.pollAndWait(t, service)
	if n := sc.agentRuns(t); n != 0 {
		t.Fatalf("%d agent runs without a usage, want 0", n)
	}
	// The end of a run keeps its usage. The usage is older than what is new
	// enough, so the next start reads again.
	storeUsage(service, 0.10, sceneNow.Add(-10*time.Minute))
	sc.pollAndWait(t, service)

	var unread int
	for _, m := range sc.quotaStopMessages() {
		if strings.Contains(m, "was not read") {
			unread++
		}
	}
	if unread != 2 {
		t.Errorf("%d notifications about an unread usage, want 2 (before and after the usage of a run)", unread)
	}
}

// "resume agent starts": an older reading that arrives after a newer one never replaces it,
// and the decision uses the newer one.
func TestAnOlderReadingNeverReplacesANewerOne(t *testing.T) {
	sc := newScene(t)
	service := sc.service()
	withState(t, service)
	reset := sceneNow.Add(2 * time.Hour)
	newer := agent.QuotaUsage{
		FiveHour: agent.QuotaWindow{Utilization: 0.90, ResetsAt: reset},
		Weekly:   agent.QuotaWindow{Utilization: 0.20, ResetsAt: sceneNow.Add(time.Hour)},
	}
	older := newer
	older.FiveHour.Utilization = 0.50
	workflow.KeepUsage(service, newer)
	got := workflow.KeepUsage(service, older)
	if got.FiveHour.Utilization != 0.90 {
		t.Errorf("the decision uses %v, want the newer reading 0.90", got.FiveHour.Utilization)
	}
	if stored, _ := service.State.Quota(); stored.FiveHour.Utilization != 0.90 {
		t.Errorf("the state holds %v, want the newer reading 0.90", stored.FiveHour.Utilization)
	}
}

// allow writes the allowance file of the service, as cumin quota allow does.
func allow(t *testing.T, service *workflow.Service, until time.Time) {
	t.Helper()
	if service.AllowancePath == "" {
		service.AllowancePath = filepath.Join(t.TempDir(), state.AllowanceFileName)
	}
	if err := state.WriteAllowance(service.AllowancePath, state.Allowance{FiveHourUntil: until}); err != nil {
		t.Fatal(err)
	}
}

// After cumin quota allow, the next poll starts the issue
// that the 5h window stopped, without waiting for the next try time.
func TestQuotaAllowResumesTheStart(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	reset := sceneNow.Add(2 * time.Hour)
	sc.setQuota(t, 0.90, reset, 0.10, sceneNow.Add(time.Hour))
	service := sc.service()
	withState(t, service)
	sc.pollAndWait(t, service)
	if n := sc.agentRuns(t); n != 0 {
		t.Fatalf("%d agent runs before the allowance, want 0", n)
	}

	allow(t, service, reset)
	sc.pollAndWait(t, service)
	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("%d agent runs after the allowance, want 1", n)
	}
	if stopNotes := sc.quotaStopMessages(); len(stopNotes) != 1 || !strings.Contains(stopNotes[0], "cumin quota allow") {
		t.Errorf("quota stop notifications = %q, want one that names cumin quota allow", stopNotes)
	}
}

// Cumin quota allow never passes the weekly pace limit.
func TestQuotaAllowDoesNotPassTheWeeklyPace(t *testing.T) {
	sc := newScene(t)
	reset := sceneNow.Add(2 * time.Hour)
	sc.setQuota(t, 0.90, reset, 0.90, sceneNow.Add(time.Hour))
	service := sc.service()
	withState(t, service)
	allow(t, service, reset)
	sc.pollAndWait(t, service)
	sc.pollAndWait(t, service)

	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs, want 0", n)
	}
	if n := sc.quotaRuns(t); n != 1 {
		t.Errorf("%d minimal runs, want 1: the allowance does not end the weekly wait", n)
	}
}

// "resume agent starts": the allowance ends at the reset of the 5h window that it names. A
// new window at its limit stops the start again.
func TestTheAllowanceEndsAtTheResetOfItsWindow(t *testing.T) {
	sc := newScene(t)
	reset := sceneNow.Add(time.Hour)
	sc.setQuota(t, 0.90, reset.Add(5*time.Hour), 0.10, sceneNow.Add(time.Hour))
	service := sc.service()
	allow(t, service, reset)
	sc.clock.Set(reset)
	sc.pollAndWait(t, service)
	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs after the allowance ended, want 0", n)
	}
}

// "resume agent starts": an allowance file that cannot be read is no allowance, with one
// warning across polls.
func TestABrokenAllowanceFileWarnsOnce(t *testing.T) {
	sc := newScene(t)
	sc.setQuota(t, 0.90, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
	service := sc.service()
	service.AllowancePath = filepath.Join(t.TempDir(), state.AllowanceFileName)
	if err := os.WriteFile(service.AllowancePath, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	sc.pollAndWait(t, service)
	sc.pollAndWait(t, service)

	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs, want 0", n)
	}
	if n := strings.Count(sc.logs.String(), "the allowance file was not read"); n != 1 {
		t.Errorf("%d warnings, want 1", n)
	}
}

// registerLimitReset writes the limit reset file of the service, as cumin
// quota reset add does.
func registerLimitReset(t *testing.T, service *workflow.Service, expiry time.Time) {
	t.Helper()
	if service.LimitResetPath == "" {
		service.LimitResetPath = filepath.Join(t.TempDir(), state.LimitResetFileName)
	}
	if err := state.WriteLimitReset(service.LimitResetPath, state.LimitReset{ExpiresAt: expiry}); err != nil {
		t.Fatal(err)
	}
}

// CWK-LIMIT-014: a weekly usage between the pace limit and 100% stops the
// start without a limit reset. A new registration starts the agent at the
// next poll, without waiting for the next try time.
func TestALimitResetStartsAnAgentBelowFullWeeklyUsage(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 0.90, sceneNow.Add(time.Hour))
	service := sc.service()
	withState(t, service)
	sc.pollAndWait(t, service)
	if n := sc.agentRuns(t); n != 0 {
		t.Fatalf("%d agent runs before the limit reset, want 0", n)
	}

	registerLimitReset(t, service, sceneNow.Add(24*time.Hour))
	sc.pollAndWait(t, service)
	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("%d agent runs after the limit reset, want 1", n)
	}
}

// CWK-LIMIT-014: a limit reset never passes a weekly usage of 100%, and the
// next try time is the weekly reset: the next poll reads nothing.
func TestALimitResetStopsAtFullWeeklyUsage(t *testing.T) {
	sc := newScene(t)
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 1.00, sceneNow.Add(time.Hour))
	service := sc.service()
	withState(t, service)
	registerLimitReset(t, service, sceneNow.Add(24*time.Hour))
	sc.pollAndWait(t, service)
	sc.pollAndWait(t, service)

	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs, want 0", n)
	}
	if n := sc.quotaRuns(t); n != 1 {
		t.Errorf("%d minimal runs, want 1: the wait lasts until the weekly reset", n)
	}
}

// CWK-LIMIT-014: at its expiry, the limit reset is no longer there, and the
// pace limit stops the start again. The 5h threshold stays with a limit
// reset.
func TestALimitResetEndsAtItsExpiryAndKeepsTheFiveHourLimit(t *testing.T) {
	for _, tt := range []struct {
		name             string
		fiveHour, weekly float64
		expiry           time.Time
	}{
		{"at the expiry", 0.10, 0.90, sceneNow},
		{"5h over its threshold", 0.90, 0.10, sceneNow.Add(24 * time.Hour)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sc := newScene(t)
			sc.setQuota(t, tt.fiveHour, sceneNow.Add(2*time.Hour), tt.weekly, sceneNow.Add(time.Hour))
			service := sc.service()
			registerLimitReset(t, service, tt.expiry)
			sc.pollAndWait(t, service)
			if n := sc.agentRuns(t); n != 0 {
				t.Errorf("%d agent runs, want 0", n)
			}
		})
	}
}

// CWK-LIMIT-014: a limit reset file that cannot be read is no limit reset,
// with one warning across polls.
func TestABrokenLimitResetFileWarnsOnce(t *testing.T) {
	sc := newScene(t)
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 0.90, sceneNow.Add(time.Hour))
	service := sc.service()
	service.LimitResetPath = filepath.Join(t.TempDir(), state.LimitResetFileName)
	if err := os.WriteFile(service.LimitResetPath, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	sc.pollAndWait(t, service)
	sc.pollAndWait(t, service)

	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs, want 0", n)
	}
	if n := strings.Count(sc.logs.String(), "the limit reset file was not read"); n != 1 {
		t.Errorf("%d warnings, want 1", n)
	}
}

// limitResetMessages returns the notifications of "stop agent starts" that
// tell to use the limit reset (CWK-LIMIT-015).
func (sc *scene) limitResetMessages() []string {
	var told []string
	for _, m := range sc.quotaStopMessages() {
		if strings.Contains(m, "Use the limit reset before it expires, then run the command cumin quota reset remove.") {
			told = append(told, m)
		}
	}
	return told
}

// CWK-LIMIT-015: a weekly stop while a limit reset is there tells to use
// the limit reset and to remove it after, once until the weekly limit
// resumes. The notification holds no usage number.
func TestAWeeklyStopWithALimitResetTellsToUseItOnce(t *testing.T) {
	sc := newScene(t)
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 1.00, sceneNow.Add(time.Hour))
	service := sc.service()
	withState(t, service)
	registerLimitReset(t, service, sceneNow.Add(24*time.Hour))
	for range 3 {
		sc.pollAndWait(t, service)
	}

	stopNotes := sc.quotaStopMessages()
	if len(stopNotes) != 1 || len(sc.limitResetMessages()) != 1 {
		t.Fatalf("quota stop notifications = %q, want one that tells to use the limit reset", stopNotes)
	}
	if strings.Contains(stopNotes[0], "pace limit") || strings.Contains(stopNotes[0], "100") {
		t.Errorf("the notification names the pace limit or a usage number: %q", stopNotes[0])
	}
}

// CWK-LIMIT-015: a registration after the notification of the weekly stop
// sends the notification of the limit reset at the next check, also while
// the request waits for the next try time with no minimal run.
func TestALimitResetAfterAWeeklyStopIsToldAtTheNextCheck(t *testing.T) {
	for _, tt := range []struct {
		name      string
		withState bool
		reads     int
	}{
		{"while the request waits for the next try time", true, 1},
		{"after a new read", false, 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sc := newScene(t)
			sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 1.00, sceneNow.Add(time.Hour))
			service := sc.service()
			if tt.withState {
				withState(t, service)
			}
			sc.pollAndWait(t, service)
			if stopNotes := sc.quotaStopMessages(); len(stopNotes) != 1 || !strings.Contains(stopNotes[0], "reached its pace limit") {
				t.Fatalf("quota stop notifications before the registration = %q, want one of the pace limit", stopNotes)
			}

			registerLimitReset(t, service, sceneNow.Add(24*time.Hour))
			sc.pollAndWait(t, service)
			sc.pollAndWait(t, service)

			if got := len(sc.limitResetMessages()); got != 1 {
				t.Errorf("%d notifications of the limit reset, want 1: %q", got, sc.quotaStopMessages())
			}
			if got := len(sc.quotaStopMessages()); got != 2 {
				t.Errorf("%d quota stop notifications, want 2", got)
			}
			if n := sc.quotaRuns(t); n != tt.reads {
				t.Errorf("%d minimal runs, want %d", n, tt.reads)
			}
		})
	}
}

// CWK-LIMIT-015: the mark of the notification of the limit reset holds
// for one registration. After the expiry or the removal of the limit
// reset, a new registration in the same weekly stop is told again.
func TestANewLimitResetInTheSameWeeklyStopIsToldAgain(t *testing.T) {
	for _, tt := range []struct {
		name string
		end  func(t *testing.T, sc *scene, service *workflow.Service)
	}{
		{"after the expiry", func(t *testing.T, sc *scene, service *workflow.Service) {
			sc.clock.Set(sceneNow.Add(15 * time.Minute))
		}},
		{"after the removal", func(t *testing.T, sc *scene, service *workflow.Service) {
			sc.clock.Set(sceneNow.Add(time.Minute))
			if err := state.WriteLimitReset(service.LimitResetPath, state.LimitReset{RemovedAt: sceneNow.Add(time.Minute)}); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sc := newScene(t)
			sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 1.00, sceneNow.Add(time.Hour))
			service := sc.service()
			withState(t, service)
			registerLimitReset(t, service, sceneNow.Add(10*time.Minute))
			sc.pollAndWait(t, service)
			if got := len(sc.limitResetMessages()); got != 1 {
				t.Fatalf("%d notifications of the first limit reset, want 1", got)
			}

			tt.end(t, sc, service)
			sc.pollAndWait(t, service)
			if got := len(sc.limitResetMessages()); got != 1 {
				t.Fatalf("%d notifications of the limit reset without a limit reset, want 1", got)
			}

			registerLimitReset(t, service, sceneNow.Add(50*time.Minute))
			sc.pollAndWait(t, service)
			sc.pollAndWait(t, service)
			if got := len(sc.limitResetMessages()); got != 2 {
				t.Errorf("%d notifications of the limit reset, want 2: one for each registration", got)
			}
		})
	}
}

// CWK-LIMIT-015: a notification of the limit reset that the channel did
// not take is sent again at a later check, and then no more.
func TestAFailedLimitResetNotificationIsSentAgain(t *testing.T) {
	sc := newScene(t)
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 1.00, sceneNow.Add(time.Hour))
	service := sc.service()
	withState(t, service)
	registerLimitReset(t, service, sceneNow.Add(24*time.Hour))
	sc.webhook.fails(http.StatusBadRequest)
	sc.pollAndWait(t, service)
	failed := len(sc.limitResetMessages())
	if failed == 0 {
		t.Fatal("the first poll sent nothing")
	}

	sc.webhook.fails(0)
	sc.pollAndWait(t, service)
	sc.pollAndWait(t, service)
	if got := len(sc.limitResetMessages()) - failed; got != 1 {
		t.Errorf("%d notifications of the limit reset after the channel recovered, want 1", got)
	}
}

// "resume agent starts": a reading that comes in late never makes the stored time of the
// read earlier.
func TestALateReadingKeepsTheLaterReadTime(t *testing.T) {
	sc := newScene(t)
	service := sc.service()
	withState(t, service)
	reset := sceneNow.Add(2 * time.Hour)
	newer := agent.QuotaUsage{
		FiveHour: agent.QuotaWindow{Utilization: 0.90, ResetsAt: reset},
		Weekly:   agent.QuotaWindow{Utilization: 0.20, ResetsAt: sceneNow.Add(time.Hour)},
		ReadAt:   sceneNow,
	}
	older := newer
	older.FiveHour.Utilization = 0.50
	older.ReadAt = sceneNow.Add(-10 * time.Minute)
	workflow.KeepUsage(service, newer)
	workflow.KeepUsage(service, older)
	if stored, _ := service.State.Quota(); !stored.ReadAt.Equal(sceneNow) {
		t.Errorf("read_at = %v, want the later %v", stored.ReadAt, sceneNow)
	}
}

// storeUsage keeps a usage that cumin read at readAt, as the end of an
// agent run does.
func storeUsage(service *workflow.Service, fiveHour float64, readAt time.Time) {
	workflow.KeepUsage(service, agent.QuotaUsage{
		FiveHour: agent.QuotaWindow{Utilization: fiveHour, ResetsAt: sceneNow.Add(2 * time.Hour)},
		Weekly:   agent.QuotaWindow{Utilization: 0.10, ResetsAt: sceneNow.Add(time.Hour)},
		ReadAt:   readAt,
	})
}

// A start within 5 minutes after a read makes no minimal run: the stored
// usage decides it. A minimal run would read a usage at the limit here, and
// would stop the start.
func TestAStoredUsageThatIsNewEnoughDecidesTheStartWithoutAMinimalRun(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	sc.setQuota(t, 0.90, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
	service := sc.service()
	withState(t, service)
	storeUsage(service, 0.10, sceneNow.Add(-5*time.Minute))
	sc.pollAndWait(t, service)

	if n := sc.quotaRuns(t); n != 0 {
		t.Errorf("%d minimal runs, want 0", n)
	}
	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("%d agent runs, want 1", n)
	}
}

// CWK-LIMIT-003: with quota.read_interval of 10 minutes, a start 8 minutes
// after a read makes no minimal run. A minimal run would read a usage at
// the limit here, and would stop the start.
func TestAStoredUsageWithinALongerReadIntervalDecidesTheStartWithoutAMinimalRun(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	sc.setQuota(t, 0.90, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
	sc.quota.ReadInterval = 10 * time.Minute
	service := sc.service()
	withState(t, service)
	storeUsage(service, 0.10, sceneNow.Add(-8*time.Minute))
	sc.pollAndWait(t, service)

	if n := sc.quotaRuns(t); n != 0 {
		t.Errorf("%d minimal runs, want 0", n)
	}
	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("%d agent runs, want 1", n)
	}
}

// A start more than 5 minutes after the read makes exactly one minimal
// run, and the usage of that run decides.
func TestAStoredUsageThatIsOlderCostsOneMinimalRun(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
	service := sc.service()
	withState(t, service)
	storeUsage(service, 0.10, sceneNow.Add(-5*time.Minute-time.Second))
	sc.pollAndWait(t, service)

	if n := sc.quotaRuns(t); n != 1 {
		t.Errorf("%d minimal runs, want 1", n)
	}
	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("%d agent runs, want 1", n)
	}
}

// A stored usage at a limit that is new enough stops the start with no
// minimal run, and the Maintainer hears once over several polls.
func TestAStoredUsageAtALimitThatIsNewEnoughStopsTheStartAndNotifiesOnce(t *testing.T) {
	sc := newScene(t)
	// A minimal run would read a usage below the limit, and would start.
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
	service := sc.service()
	withState(t, service)
	storeUsage(service, 0.90, sceneNow.Add(-time.Minute))
	for range 3 {
		sc.pollAndWait(t, service)
	}

	if n := sc.quotaRuns(t); n != 0 {
		t.Errorf("%d minimal runs, want 0", n)
	}
	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs, want 0", n)
	}
	if got := sc.fake.Issue(sc.repo, 10).Labels; !slices.Contains(got, "cumin/status/ready") {
		t.Errorf("labels of #10 = %v, want cumin/status/ready kept", got)
	}
	stopNotes := sc.quotaStopMessages()
	if len(stopNotes) != 1 || !strings.Contains(stopNotes[0], "The 5h quota window reached its limit") {
		t.Errorf("quota stop notifications = %q, want one about the 5h window", stopNotes)
	}
}

// A start with no stored usage makes one minimal run.
func TestAStartWithNoStoredUsageCostsOneMinimalRun(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
	service := sc.service()
	withState(t, service)
	sc.pollAndWait(t, service)

	if n := sc.quotaRuns(t); n != 1 {
		t.Errorf("%d minimal runs, want 1", n)
	}
	if n := sc.agentRuns(t); n != 1 {
		t.Errorf("%d agent runs, want 1", n)
	}
}

// A read of the usage that fails is kept for the rest of the poll: two
// waiting requests of one poll cost one minimal run, and neither changes a
// label, counts a request, or starts an agent. The next poll reads again,
// and both requests start when that read succeeds.
func TestAFailedReadOfTheUsageIsKeptForTheRestOfThePoll(t *testing.T) {
	sc := newScene(t, cliOptions{})
	sc.fake.AddIssue(sc.repo, &githubtest.Issue{Number: 11, Parent: 6, Title: "second", Labels: []string{"cumin/status/ready", "risk/low"}})
	sc.failQuota(t)
	service := sc.service()
	service.Settings.MaxIssuesInProgress = 2
	sc.failingCheck(t, service, 0)
	sc.pollAndWait(t, service)

	if n := sc.quotaRuns(t); n != 1 {
		t.Errorf("%d minimal runs in the poll, want 1 for two waiting requests", n)
	}
	sc.assertNoStartAtTheLimit(t, []string{"cumin/status/checking", "risk/low"})
	if n := service.State.Issue("example-org/example-repo", 10).CheckFixRequests; n != 0 {
		t.Errorf("the state file counts %d check fix requests, want none", n)
	}
	if got := sc.fake.Issue(sc.repo, 11).Labels; !slices.Equal(got, []string{"cumin/status/ready", "risk/low"}) {
		t.Errorf("labels of #11 = %v, want the ready issue as it was", got)
	}
	stopNotes := sc.quotaStopMessages()
	if len(stopNotes) != 1 || !strings.Contains(stopNotes[0], "The quota usage was not read before the start of an agent") {
		t.Errorf("quota stop notifications = %q, want one about the unread usage", stopNotes)
	}

	// The next poll reads again: the mark does not outlive the poll.
	sc.pollAndWait(t, service)
	if n := sc.quotaRuns(t); n != 2 {
		t.Errorf("%d minimal runs after two polls, want 2: one for each poll", n)
	}
	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs while the usage is not read, want 0", n)
	}

	// A read that succeeds sets no mark: both requests start in the same
	// poll. The run of #11 ends with no pull request, so cumin requests its
	// implementation again: the runs are counted for each issue.
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
	sc.pollAndWait(t, service)
	if id := service.State.Issue("example-org/example-repo", 11).SessionID; id == "" {
		t.Error("the state file holds no session of #11 after the read, want its implementation started")
	}
	if n := service.State.Issue("example-org/example-repo", 10).CheckFixRequests; n != 1 {
		t.Errorf("the state file counts %d check fix requests after the read, want 1", n)
	}
	if got := sc.fake.Issue(sc.repo, 11).Labels; slices.Contains(got, "cumin/status/ready") {
		t.Errorf("labels of #11 after the read = %v, want the issue out of cumin/status/ready", got)
	}
}

// runEnd is the time at which the Implementer run of implementerRunEnded
// ends: more than 5 minutes after the minimal run before it. The usage of
// that minimal run is then too old for the next start, so that only the
// usage of the run end can save a minimal run.
var runEnd = sceneNow.Add(10 * time.Minute)

// implementerRunEnded polls once on a ready issue: one minimal run reads a
// usage below every limit at sceneNow, and the Implementer run ends through
// the fake CLI at runEnd, where its done.jsonl reports a usage below every
// limit too. cumin stores that usage by itself (quotaAfterRun); the test
// writes no usage. Every agent run of the scene holds until a release.
func implementerRunEnded(t *testing.T) (*scene, *workflow.Service) {
	t.Helper()
	sc := newScene(t, cliOptions{reviews: []string{"NONE", "APPROVE"}, holds: true})
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	sc.setQuota(t, 0.10, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
	service := sc.service()
	withState(t, service)
	if err := service.Poll(context.Background()); err != nil {
		t.Fatalf("Poll: %v", err)
	}
	waitForAgentRun(t, sc)
	if n := sc.quotaRuns(t); n != 1 {
		t.Fatalf("%d minimal runs before the Implementer, want 1", n)
	}
	sc.clock.Set(runEnd)
	sc.release(t)
	service.Wait()
	if n := sc.agentRuns(t); n != 1 {
		t.Fatalf("%d agent runs after the first poll, want 1: the Implementer", n)
	}
	if got := sc.fake.Issue(sc.repo, 10).Labels; !slices.Contains(got, "cumin/status/checking") {
		t.Fatalf("labels of #10 after the Implementer = %v, want cumin/status/checking", got)
	}
	// The state holds the usage that done.jsonl reports, read at the end
	// of the run.
	stored, ok := service.State.Quota()
	if !ok || !stored.ReadAt.Equal(runEnd) || stored.Weekly.Utilization != 0.51 {
		t.Fatalf("stored usage = %+v, %v, want the weekly 0.51 of the run, read at %v", stored, ok, runEnd)
	}
	return sc, service
}

// reviewerStartsAt polls at the time, and checks that the poll starts the
// Reviewer as the second agent run. It lets that run end.
func (sc *scene) reviewerStartsAt(t *testing.T, service *workflow.Service, at time.Time) {
	t.Helper()
	sc.clock.Set(at)
	if err := service.Poll(context.Background()); err != nil {
		t.Fatalf("Poll: %v", err)
	}
	waitForAgentRun(t, sc)
	sc.release(t)
	service.Wait()
	if n := sc.agentRuns(t); n != 2 {
		t.Fatalf("%d agent runs, want 2: the Implementer and the Reviewer", n)
	}
	if text := promptOf(t, sc.record(t, "agent.args")); !strings.Contains(text, "Request: review") {
		t.Errorf("the second request is not a review:\n%s", text)
	}
}

// The usage that the end of an Implementer run reports reaches the next
// start: the checks pass, the Reviewer starts 5 minutes after the end of
// the run, and no minimal run happens before it. The minimal run before
// the Implementer is 15 minutes old then, so the usage of the run end alone
// saves the minimal run. The two starts cost one minimal run.
func TestTheUsageOfARunEndLetsTheNextStartSkipTheMinimalRun(t *testing.T) {
	sc, service := implementerRunEnded(t)
	sc.reviewerStartsAt(t, service, runEnd.Add(5*time.Minute))

	if n := sc.quotaRuns(t); n != 1 {
		t.Errorf("%d minimal runs, want 1: none before the Reviewer", n)
	}
}

// The usage of a run end is new enough for 5 minutes only: a Reviewer that
// starts later than that costs exactly one more minimal run.
func TestTheUsageOfARunEndThatIsOlderCostsOneMinimalRun(t *testing.T) {
	sc, service := implementerRunEnded(t)
	sc.reviewerStartsAt(t, service, runEnd.Add(5*time.Minute+time.Second))

	if n := sc.quotaRuns(t); n != 2 {
		t.Errorf("%d minimal runs, want 2: exactly one before the Reviewer", n)
	}
}

// logLines returns the JSON log lines with this message, as maps.
func logLines(t *testing.T, logs, message string) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for _, line := range strings.Split(logs, "\n") {
		if line == "" {
			continue
		}
		var fields map[string]any
		if err := json.Unmarshal([]byte(line), &fields); err != nil {
			t.Fatalf("a log line is not JSON: %v\n%s", err, line)
		}
		if fields["msg"] == message {
			lines = append(lines, fields)
		}
	}
	return lines
}

// quotaResultLines is the output of a minimal run that ends with a result
// event with is_error true and this text.
func quotaResultLines(t *testing.T, text string) string {
	t.Helper()
	quoted, err := json.Marshal(text)
	if err != nil {
		t.Fatal(err)
	}
	return `{"type":"system","subtype":"init","skills":[],"session_id":"22222222-2222-4333-8444-555555555555","plugins":[],"mcp_servers":[]}` + "\n" +
		`{"type":"result","subtype":"success","is_error":true,"session_id":"22222222-2222-4333-8444-555555555555","num_turns":1,"result":` + string(quoted) + "}\n"
}

const (
	lineQuotaNotRead = "quota usage not read"
	lineStopUnread   = "stop agent starts: the quota usage was not read"
)

// The stop after a failed read logs the exit code and the text of the CLI,
// in the line of the adapter and in the line of the stop. The
// notification keeps the text of today and holds no text of the CLI.
func TestTheStopAfterAnUnreadUsageLogsTheReasonOfTheCLI(t *testing.T) {
	const text = "Not logged in · Please run /login"
	sc := newScene(t)
	sc.failQuotaWith(t, quotaResultLines(t, text), "1")
	service := sc.service()
	sc.pollAndWait(t, service)
	sc.pollAndWait(t, service)

	for _, message := range []string{lineQuotaNotRead, lineStopUnread} {
		lines := logLines(t, sc.logs.String(), message)
		if len(lines) != 2 {
			t.Fatalf("%d lines %q, want one for each poll:\n%s", len(lines), message, sc.logs.String())
		}
		for i, line := range lines {
			// The stop goes on at the second poll, so its line is a debug
			// line there (CWK-LIMIT-012).
			level := "INFO"
			if message == lineStopUnread && i == 1 {
				level = "DEBUG"
			}
			if line["level"] != level || line["exit_code"] != float64(1) || line["cli_reason"] != text || line["reason"] != "exit code 1" {
				t.Errorf("the line %q = %v, want level %s, exit_code 1, the text of the CLI, and the reason of today", message, line, level)
			}
		}
	}
	stopNotes := sc.quotaStopMessages()
	const today = "The quota usage was not read before the start of an agent (exit code 1). cumin starts no agent until a read succeeds."
	if len(stopNotes) != 1 || !strings.Contains(stopNotes[0], today) {
		t.Errorf("quota stop notifications = %q, want one with the text of today", stopNotes)
	}
	for _, m := range sc.webhook.messagesSent() {
		if strings.Contains(m, "Not logged in") || strings.Contains(m, "/login") {
			t.Errorf("a notification holds the text of the CLI:\n%s", m)
		}
	}
	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs, want 0", n)
	}
	if n := sc.fake.CountRequests(http.MethodPut, putLabelsPath); n != 0 {
		t.Errorf("%d label changes of #10, want none", n)
	}
}

// The text of the CLI in the log holds no usage number and is cut at 200
// characters.
func TestTheReasonOfTheCLIHoldsNoUsageAndIsCut(t *testing.T) {
	text := "You used 91% of the limit. " + strings.Repeat("x", 1000)
	sc := newScene(t)
	sc.failQuotaWith(t, quotaResultLines(t, text), "1")
	sc.pollAndWait(t, sc.service())

	for _, message := range []string{lineQuotaNotRead, lineStopUnread} {
		lines := logLines(t, sc.logs.String(), message)
		if len(lines) != 1 {
			t.Fatalf("%d lines %q, want 1", len(lines), message)
		}
		reason, _ := lines[0]["cli_reason"].(string)
		if !strings.HasPrefix(reason, "You used [usage] of the limit. xxx") || len([]rune(reason)) > 200 {
			t.Errorf("cli_reason of %q = %q (%d characters), want the safe text of at most 200 characters", message, reason, len([]rune(reason)))
		}
	}
	for _, line := range strings.Split(sc.logs.String(), "\n") {
		if line == "" || strings.Contains(line, `"level":"DEBUG"`) {
			continue
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &fields); err != nil {
			t.Fatal(err)
		}
		for key, value := range fields {
			if key != "time" && strings.Contains(string(value), "91") {
				t.Errorf("an info line holds 91 in %s:\n%s", key, line)
			}
		}
	}
	for _, m := range sc.webhook.messagesSent() {
		if strings.Contains(m, "You used") {
			t.Errorf("a notification holds the text of the CLI:\n%s", m)
		}
	}
}

// A failed read without a part leaves out the field of that part.
func TestTheStopAfterAnUnreadUsageLeavesOutAMissingField(t *testing.T) {
	for _, tc := range []struct {
		name   string
		fail   func(sc *scene)
		fields []string
	}{
		// The run ends normally, with no rate_limit_event and no text.
		{"no rate_limit_event", func(sc *scene) { sc.failQuota(t) }, []string{"exit_code"}},
		// A signal ends the run: no exit code and no text.
		{"an end by a signal", func(sc *scene) { sc.failQuotaWith(t, "", "KILL") }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sc := newScene(t)
			tc.fail(sc)
			sc.pollAndWait(t, sc.service())

			for _, message := range []string{lineQuotaNotRead, lineStopUnread} {
				lines := logLines(t, sc.logs.String(), message)
				if len(lines) != 1 {
					t.Fatalf("%d lines %q, want 1:\n%s", len(lines), message, sc.logs.String())
				}
				var got []string
				for _, key := range []string{"exit_code", "cli_reason"} {
					if _, ok := lines[0][key]; ok {
						got = append(got, key)
					}
				}
				if !slices.Equal(got, tc.fields) {
					t.Errorf("the line %q has the fields %q, want %q", message, got, tc.fields)
				}
			}
			if stopNotes := sc.quotaStopMessages(); len(stopNotes) != 1 {
				t.Errorf("quota stop notifications = %q, want one", stopNotes)
			}
		})
	}
}
