package workflow_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/cloveclovedev/cumin-works/internal/platform/github/githubtest"
)

const (
	// lineAssigned is the log line of "assign the issue" after GitHub
	// assigned the Maintainer.
	lineAssigned = "assign the issue: assigned the Maintainer who added cumin/status/ready"
	// lineNotAssigned is the log line of "assign the issue" after GitHub
	// refused the assignment.
	lineNotAssigned = "assign the issue: the Maintainer was not assigned; the poll goes on"
)

// assignScenes are the two kinds of issue that "assign the issue" covers
// with one rule: a requirement issue before "request the split", and an
// implementation issue before "request the implementation".
var assignScenes = []struct {
	name   string
	number int
	// claimed is the status label of the claim that comes before the
	// request.
	claimed string
	scene   func(*testing.T) *scene
}{
	{name: "a requirement issue", number: 6, claimed: "cumin/status/planning", scene: newPlanScene},
	{name: "an implementation issue", number: 10, claimed: "cumin/status/implementing", scene: newAssignImplementationScene},
}

// newAssignImplementationScene is the scene of an implementation issue
// whose Implementer pushes a pull request, so that the run ends in
// cumin/status/checking and starts no second run.
func newAssignImplementationScene(t *testing.T) *scene {
	t.Helper()
	sc := newScene(t)
	sc.addUnlinkedPullRequest(21, sc.remoteHead)
	return sc
}

// assigneesPath is the path of "Add assignees to an issue" of the issue.
func assigneesPath(number int) string {
	return fmt.Sprintf("/repos/example-org/example-repo/issues/%d/assignees", number)
}

// pollThreeTimes runs three polls and waits for the agent runs.
func pollThreeTimes(sc *scene) {
	service := sc.service()
	for range 3 {
		_ = service.Poll(context.Background())
	}
	service.Wait()
}

// "assign the issue" (CWK-ACCESS-010, cumin sets the assignee): an issue
// with cumin/status/ready of a Maintainer and no assignee gets that
// Maintainer as its only assignee, and its agent gets exactly one request.
func TestAReadyIssueWithNoAssigneeIsAssignedToTheMaintainer(t *testing.T) {
	for _, s := range assignScenes {
		t.Run(s.name, func(t *testing.T) {
			sc := s.scene(t)
			sc.repo.Issues[s.number].LabelEvents = []githubtest.LabelEvent{readyBy(theMaintainer, 5)}
			sc.fake.SetPermission(theMaintainer, "write", "User")

			pollThreeTimes(sc)

			if got := sc.fake.Issue(sc.repo, s.number).Assignees; !slices.Equal(got, []string{theMaintainer}) {
				t.Errorf("assignees of #%d = %v, want [%s]", s.number, got, theMaintainer)
			}
			if n := sc.fake.CountRequests(http.MethodPost, assigneesPath(s.number)); n != 1 {
				t.Errorf("%d assignments of #%d, want 1", n, s.number)
			}
			if n := sc.agentRuns(t); n != 1 {
				t.Errorf("%d agent runs, want 1", n)
			}
			if lines := logLines(t, sc.logs.String(), lineAssigned); len(lines) != 1 {
				t.Errorf("%d log lines %q, want 1:\n%s", len(lines), lineAssigned, sc.logs.String())
			}
		})
	}
}

// An issue that already has an assignee keeps it, also when the assignee
// is another account than the Maintainer who added cumin/status/ready.
// cumin sends no assignment.
func TestAReadyIssueWithAnAssigneeKeepsIt(t *testing.T) {
	for _, s := range assignScenes {
		for _, assignee := range []string{theMaintainer, "another-account"} {
			t.Run(s.name+"/"+assignee, func(t *testing.T) {
				sc := s.scene(t)
				sc.repo.Issues[s.number].LabelEvents = []githubtest.LabelEvent{readyBy(theMaintainer, 5)}
				sc.repo.Issues[s.number].Assignees = []string{assignee}
				sc.fake.SetPermission(theMaintainer, "write", "User")

				pollThreeTimes(sc)

				if got := sc.fake.Issue(sc.repo, s.number).Assignees; !slices.Equal(got, []string{assignee}) {
					t.Errorf("assignees of #%d = %v, want [%s]", s.number, got, assignee)
				}
				if n := sc.fake.CountRequests(http.MethodPost, assigneesPath(s.number)); n != 0 {
					t.Errorf("%d assignments of #%d, want none", n, s.number)
				}
				if n := sc.agentRuns(t); n != 1 {
					t.Errorf("%d agent runs, want 1", n)
				}
			})
		}
	}
}

// A cumin/status/ready of an account that is not a Maintainer assigns
// nobody.
func TestAReadyOfAnotherAccountAssignsNobody(t *testing.T) {
	for _, s := range assignScenes {
		for _, tt := range notMaintainers {
			t.Run(s.name+"/"+tt.name, func(t *testing.T) {
				sc := s.scene(t)
				sc.repo.Issues[s.number].LabelEvents = []githubtest.LabelEvent{tt.event}
				setNotMaintainerPermissions(sc)

				pollThreeTimes(sc)

				if got := sc.fake.Issue(sc.repo, s.number).Assignees; len(got) != 0 {
					t.Errorf("assignees of #%d = %v, want none", s.number, got)
				}
				if n := sc.fake.CountRequests(http.MethodPost, assigneesPath(s.number)); n != 0 {
					t.Errorf("%d assignments of #%d, want none", n, s.number)
				}
			})
		}
	}
}

// When GitHub refuses the assignment, cumin logs one error line, the claim
// and the request go out in the same poll, and the later polls send no
// second request.
func TestARefusedAssignmentStillSendsTheRequestOnce(t *testing.T) {
	for _, s := range assignScenes {
		t.Run(s.name, func(t *testing.T) {
			sc := s.scene(t)
			sc.repo.Issues[s.number].LabelEvents = []githubtest.LabelEvent{readyBy(theMaintainer, 5)}
			sc.fake.SetPermission(theMaintainer, "write", "User")
			sc.fake.FailNext(http.MethodPost, assigneesPath(s.number), http.StatusUnprocessableEntity)
			service := sc.service()

			_ = service.Poll(context.Background())
			if got := sc.fake.Issue(sc.repo, s.number).Labels; !slices.Contains(got, s.claimed) {
				t.Errorf("labels of #%d after the first poll = %v, want %s", s.number, got, s.claimed)
			}
			for range 2 {
				_ = service.Poll(context.Background())
			}
			service.Wait()

			if n := sc.agentRuns(t); n != 1 {
				t.Errorf("%d agent runs, want 1", n)
			}
			if got := sc.fake.Issue(sc.repo, s.number).Assignees; len(got) != 0 {
				t.Errorf("assignees of #%d = %v, want none", s.number, got)
			}
			lines := logLines(t, sc.logs.String(), lineNotAssigned)
			if len(lines) != 1 || lines[0]["level"] != "ERROR" {
				t.Errorf("log lines %q = %v, want one at ERROR", lineNotAssigned, lines)
			}
		})
	}
}
