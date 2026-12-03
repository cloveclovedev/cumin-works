package workflow_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	prefixStop   = "stop agent starts: "
	prefixResume = "resume agent starts: "
)

// infoCauses returns the attribute cause of each info line whose message
// starts with prefix, in the order of the log.
func infoCauses(t *testing.T, logs, prefix string) []string {
	t.Helper()
	var causes []string
	for _, line := range infoLinesWith(t, logs, prefix) {
		cause, _ := line["cause"].(string)
		causes = append(causes, cause)
	}
	return causes
}

// infoLinesWith returns the info lines whose message starts with prefix.
func infoLinesWith(t *testing.T, logs, prefix string) []map[string]any {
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
		message, _ := fields["msg"].(string)
		if fields["level"] == "INFO" && strings.HasPrefix(message, prefix) {
			lines = append(lines, fields)
		}
	}
	return lines
}

// A stop by the 5h window over three polls is one info line with its
// cause. After the reset, the permitted start is one info line of the
// resume. No info line holds a usage number.
func TestAFiveHourStopLogsOneStopAndOneResume(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	reset := sceneNow.Add(2 * time.Hour)
	sc.setQuota(t, 0.90, reset, 0.10, sceneNow.Add(time.Hour))
	service := sc.service()
	for range 3 {
		sc.pollAndWait(t, service)
	}
	if n := sc.quotaRuns(t); n != 3 {
		t.Fatalf("%d minimal runs, want one for each poll", n)
	}
	if got := infoCauses(t, sc.logs.String(), prefixStop); !slices.Equal(got, []string{"5h"}) {
		t.Errorf("causes of the info stop lines = %q, want one 5h:\n%s", got, sc.logs.String())
	}
	if got := infoCauses(t, sc.logs.String(), prefixResume); len(got) != 0 {
		t.Errorf("causes of the info resume lines = %q, want none", got)
	}

	sc.clock.Set(reset)
	sc.setQuota(t, 0.05, reset.Add(5*time.Hour), 0.10, reset.Add(time.Hour))
	sc.pollAndWait(t, service)
	if n := sc.agentRuns(t); n != 1 {
		t.Fatalf("%d agent runs after the reset, want 1", n)
	}
	if got := infoCauses(t, sc.logs.String(), prefixResume); !slices.Equal(got, []string{"5h"}) {
		t.Errorf("causes of the info resume lines = %q, want one 5h:\n%s", got, sc.logs.String())
	}
	for _, prefix := range []string{prefixStop, prefixResume} {
		for _, line := range infoLinesWith(t, sc.logs.String(), prefix) {
			data, err := json.Marshal(line)
			if err != nil {
				t.Fatal(err)
			}
			if logLineHoldsUsage(t, string(data)) {
				t.Errorf("an info line holds the usage:\n%s", data)
			}
		}
	}
}

// When both windows stop the start, the log holds one info line for each
// cause.
func TestBothLimitsLogOneStopForEachCause(t *testing.T) {
	sc := newScene(t)
	weeklyReset := sceneNow.Add(6 * 24 * time.Hour) // early in the week
	sc.setQuota(t, 0.90, sceneNow.Add(time.Hour), 0.40, weeklyReset)
	service := sc.service()
	sc.pollAndWait(t, service)
	sc.pollAndWait(t, service)

	got := infoCauses(t, sc.logs.String(), prefixStop)
	slices.Sort(got)
	if !slices.Equal(got, []string{"5h", "weekly"}) {
		t.Errorf("causes of the info stop lines = %q, want one 5h and one weekly:\n%s", got, sc.logs.String())
	}
}

// An unread usage is one info line with the cause unread and the reason of
// the CLI. The next read that succeeds is one info line of the resume.
func TestAnUnreadUsageLogsOneStopAndOneResume(t *testing.T) {
	const text = "Not logged in · Please run /login"
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	sc.failQuotaWith(t, quotaResultLines(t, text), "1")
	service := sc.service()
	sc.pollAndWait(t, service)
	sc.pollAndWait(t, service)

	lines := infoLinesWith(t, sc.logs.String(), prefixStop)
	if len(lines) != 1 {
		t.Fatalf("%d info stop lines, want 1:\n%s", len(lines), sc.logs.String())
	}
	line := lines[0]
	if line["msg"] != lineStopUnread || line["cause"] != "unread" || line["reason"] != "exit code 1" ||
		line["exit_code"] != float64(1) || line["cli_reason"] != text {
		t.Errorf("the info stop line = %v, want the cause unread, the reason, exit_code, and cli_reason", line)
	}
	if got := logLines(t, sc.logs.String(), lineStopUnread); len(got) != 2 || got[1]["level"] != "DEBUG" {
		t.Errorf("the lines %q = %v, want the second poll at debug level", lineStopUnread, got)
	}

	if err := os.Remove(filepath.Join(sc.cliDir, "quota-exit")); err != nil {
		t.Fatal(err)
	}
	sc.setQuota(t, 0.10, sceneNow.Add(time.Hour), 0.10, sceneNow.Add(time.Hour))
	sc.pollAndWait(t, service)
	if n := sc.agentRuns(t); n != 1 {
		t.Fatalf("after a read: %d agent runs, want 1", n)
	}
	if got := infoCauses(t, sc.logs.String(), prefixResume); !slices.Equal(got, []string{"unread"}) {
		t.Errorf("causes of the info resume lines = %q, want one unread:\n%s", got, sc.logs.String())
	}
}

// A notification that fails leaves the log lines as they are: one info
// line of the stop, though the notification is sent again.
func TestAFailedNotificationKeepsTheLogLines(t *testing.T) {
	sc := newScene(t)
	sc.setQuota(t, 0.90, sceneNow.Add(2*time.Hour), 0.10, sceneNow.Add(time.Hour))
	sc.webhook.fails(http.StatusBadRequest)
	service := sc.service()
	for range 3 {
		sc.pollAndWait(t, service)
	}

	if n := len(sc.quotaStopMessages()); n < 2 {
		t.Fatalf("%d notifications, want one try for each poll", n)
	}
	if got := infoCauses(t, sc.logs.String(), prefixStop); !slices.Equal(got, []string{"5h"}) {
		t.Errorf("causes of the info stop lines = %q, want one 5h:\n%s", got, sc.logs.String())
	}
}

// The end of a run at a limit is one info line with its cause. A later
// poll that the same cause stops adds no info line.
func TestTheEndOfARunAtALimitLogsOneStop(t *testing.T) {
	sc := newScene(t)
	sc.addPullRequest(21, sc.remoteHead, implementerSlug, true)
	// The agent run reports a weekly usage of 0.51 (done.jsonl) against a
	// target of 50.
	sc.setQuota(t, 0.10, sceneNow.Add(time.Hour), 0.10, sceneNow.Add(time.Hour))
	sc.quota.Weekly.Target = 50
	service := sc.service()
	withState(t, service)
	sc.pollAndWait(t, service)
	if n := sc.agentRuns(t); n != 1 {
		t.Fatalf("%d agent runs, want 1", n)
	}
	sc.pollAndWait(t, service)

	lines := infoLinesWith(t, sc.logs.String(), prefixStop)
	if len(lines) != 1 || lines[0]["msg"] != "stop agent starts: the quota limit is reached at the end of a run" || lines[0]["cause"] != "weekly" {
		t.Errorf("info stop lines = %v, want one at the end of the run with the cause weekly:\n%s", lines, sc.logs.String())
	}
}
