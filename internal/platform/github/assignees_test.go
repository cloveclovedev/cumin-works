package github_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/cloveclovedev/cumin-works/internal/platform/github"
	"github.com/cloveclovedev/cumin-works/internal/platform/github/githubtest"
)

const assigneesPath = "/repos/example-org/example-repo/issues/10/assignees"

// assigneeScene is a requirement issue #6 with two assignees, and its
// sub-issues #10 with none, #11 with one, and #12 with two.
func assigneeScene(t *testing.T) (*githubtest.Fake, *githubtest.Repository, *github.AppClient) {
	t.Helper()
	fake, server := githubtest.New(t)
	repo := fake.AddRepository("example-org", "example-repo")
	fake.AddIssue(repo, &githubtest.Issue{Number: 6, Labels: []string{"cumin/type/requirement"}, Assignees: []string{"the-owner", "a-maintainer"}})
	fake.AddIssue(repo, &githubtest.Issue{Number: 10, Parent: 6, Labels: []string{"cumin/status/ready"}})
	fake.AddIssue(repo, &githubtest.Issue{Number: 11, Parent: 6, Assignees: []string{"the-owner"}})
	fake.AddIssue(repo, &githubtest.Issue{Number: 12, Parent: 6, Assignees: []string{"the-owner", "a-maintainer"}})
	return fake, repo, github.NewAppClient(server.URL, server.Client())
}

// assigneesOf returns the assignees of each issue by its number.
func assigneesOf(issue github.Issue) map[int][]string {
	assignees := map[int][]string{issue.Number: issue.Assignees}
	for _, sub := range issue.SubIssues {
		assignees[sub.Number] = sub.Assignees
	}
	return assignees
}

// The poll query and the queries of one issue read the assignees of each
// requirement issue and each sub-issue: none, one, and two.
func TestReadSnapshot_ReadsTheAssigneesOfEachIssue(t *testing.T) {
	fake, _, client := assigneeScene(t)
	ctx := context.Background()
	want := map[int][]string{
		6:  {"the-owner", "a-maintainer"},
		10: nil,
		11: {"the-owner"},
		12: {"the-owner", "a-maintainer"},
	}
	equal := func(got map[int][]string) bool {
		for number, logins := range want {
			if !slices.Equal(got[number], logins) {
				return false
			}
		}
		return len(got) == len(want)
	}

	snapshot, err := client.ReadSnapshot(ctx, githubtest.Token, "example-org", "example-repo")
	if err != nil {
		t.Fatalf("ReadSnapshot: %v", err)
	}
	if len(snapshot.RequirementIssues) != 1 {
		t.Fatalf("requirement issues = %+v, want only #6", snapshot.RequirementIssues)
	}
	if got := assigneesOf(snapshot.RequirementIssues[0]); !equal(got) {
		t.Errorf("assignees of the snapshot = %v, want %v", got, want)
	}

	requirement, err := client.ReadRequirementIssue(ctx, githubtest.Token, "example-org", "example-repo", 6)
	if err != nil {
		t.Fatalf("ReadRequirementIssue: %v", err)
	}
	if got := assigneesOf(requirement.Issue); !equal(got) {
		t.Errorf("assignees of ReadRequirementIssue = %v, want %v", got, want)
	}
	for _, number := range []int{10, 11, 12} {
		sub, err := client.ReadSubIssue(ctx, githubtest.Token, "example-org", "example-repo", number)
		if err != nil {
			t.Fatalf("ReadSubIssue #%d: %v", number, err)
		}
		if !slices.Equal(sub.Issue.Assignees, want[number]) {
			t.Errorf("assignees of ReadSubIssue #%d = %v, want %v", number, sub.Issue.Assignees, want[number])
		}
	}
	// Every query asks GitHub for the assignees; the fake answers them
	// whatever the query asks.
	for _, r := range fake.Requests() {
		if r.Path == "/graphql" && !strings.Contains(string(r.Body), "assignees(first: 10) { nodes { login } }") {
			t.Errorf("a query does not ask for the assignees: %s", r.Body)
		}
	}
}

// The call sends one POST with the one login. The issue then holds that
// login after the assignees that it had.
func TestAddAssignee_AddsOneLoginAndKeepsTheEarlierAssignees(t *testing.T) {
	fake, repo, client := assigneeScene(t)
	fake.SetPermission("the-owner", "admin", "User")
	fake.SetPermission("a-maintainer", "write", "User")
	ctx := context.Background()
	for _, login := range []string{"the-owner", "a-maintainer"} {
		if err := client.AddAssignee(ctx, githubtest.Token, "example-org", "example-repo", 10, login); err != nil {
			t.Fatalf("AddAssignee %s: %v", login, err)
		}
	}
	if got := fake.Issue(repo, 10).Assignees; !slices.Equal(got, []string{"the-owner", "a-maintainer"}) {
		t.Errorf("assignees = %v, want the-owner, a-maintainer", got)
	}
	var bodies []string
	for _, r := range fake.Requests() {
		if r.Method == http.MethodPost && r.Path == assigneesPath {
			bodies = append(bodies, strings.TrimSpace(string(r.Body)))
		}
	}
	want := []string{`{"assignees":["the-owner"]}`, `{"assignees":["a-maintainer"]}`}
	if !slices.Equal(bodies, want) {
		t.Errorf("bodies of the requests = %v, want %v", bodies, want)
	}
}

// A call that GitHub refuses is an error, and so is an answer that does not
// list the login: GitHub ignores a login that it cannot assign, and still
// answers 201. Each call is sent once: a write is not sent again.
func TestAddAssignee_TellsTheFailuresApart(t *testing.T) {
	ctx := context.Background()
	t.Run("a refused call", func(t *testing.T) {
		fake, repo, client := assigneeScene(t)
		fake.SetPermission("the-owner", "admin", "User")
		fake.FailNext(http.MethodPost, assigneesPath, http.StatusForbidden)
		err := client.AddAssignee(ctx, githubtest.Token, "example-org", "example-repo", 10, "the-owner")
		if err == nil {
			t.Fatal("AddAssignee: no error, want the refusal")
		}
		if n := fake.CountRequests(http.MethodPost, assigneesPath); n != 1 {
			t.Errorf("%d requests, want 1", n)
		}
		if got := fake.Issue(repo, 10).Assignees; len(got) != 0 {
			t.Errorf("assignees = %v, want none", got)
		}
	})
	t.Run("a 500", func(t *testing.T) {
		fake, _, client := assigneeScene(t)
		fake.SetPermission("the-owner", "admin", "User")
		fake.FailNext(http.MethodPost, assigneesPath, http.StatusInternalServerError)
		err := client.AddAssignee(ctx, githubtest.Token, "example-org", "example-repo", 10, "the-owner")
		if !github.IsTemporary(err) {
			t.Fatalf("error = %v, want a temporary failure", err)
		}
		if n := fake.CountRequests(http.MethodPost, assigneesPath); n != 1 {
			t.Errorf("%d requests, want 1", n)
		}
	})
	t.Run("an answer without the login", func(t *testing.T) {
		fake, repo, client := assigneeScene(t)
		fake.SetPermission("a-reader", "read", "User")
		err := client.AddAssignee(ctx, githubtest.Token, "example-org", "example-repo", 10, "a-reader")
		if err == nil || !strings.Contains(err.Error(), "did not assign") {
			t.Fatalf("error = %v, want the login that GitHub did not assign", err)
		}
		if got := fake.Issue(repo, 10).Assignees; len(got) != 0 {
			t.Errorf("assignees = %v, want none", got)
		}
	})
}
