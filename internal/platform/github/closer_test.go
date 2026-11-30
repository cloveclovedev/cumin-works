package github_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/cloveclovedev/cumin-works/internal/platform/github"
	"github.com/cloveclovedev/cumin-works/internal/platform/github/githubtest"
)

// All reviews are read, over as many pages as they fill, with the author as
// the REST API shows it. GitHub makes a review of each reply in a thread, so
// one pull request can have more reviews than a page. Only the first page
// asks for the description and the threads: the fake reads the variable
// firstPage and not the query, so the test checks the query too.
func TestReadPullRequestNote_ReadsTheBodiesOfAllReviews(t *testing.T) {
	fake, server := githubtest.New(t)
	repo := fake.AddRepository("example-org", "example-repo")
	reviews := []githubtest.Review{{Author: "octocat", State: "APPROVED", Body: "body 0"}}
	for i := 1; i < 230; i++ {
		reviews = append(reviews, githubtest.Review{Author: "example-reviewer", AuthorIsBot: true, State: "COMMENTED", Body: fmt.Sprintf("body %d", i)})
	}
	threads := []githubtest.ReviewThread{{Path: "a.go", Line: 1}}
	fake.AddPullRequest(repo, &githubtest.PullRequest{Number: 21, Closed: true, Merged: true, Body: "the description", Threads: threads, Reviews: reviews})
	client := github.NewAppClient(server.URL, server.Client())

	pr, _, err := client.ReadPullRequestNote(context.Background(), githubtest.Token, "example-org", "example-repo", 21)
	if err != nil {
		t.Fatalf("ReadPullRequestNote: %v", err)
	}
	if len(pr.Reviews) != 230 {
		t.Fatalf("%d reviews, want 230", len(pr.Reviews))
	}
	for i, review := range pr.Reviews {
		author := "example-reviewer[bot]"
		if i == 0 {
			author = "octocat"
		}
		if review.Author != author || review.Body != fmt.Sprintf("body %d", i) {
			t.Errorf("review %d = %+v, want body %d of %s", i, review, i, author)
		}
	}
	if len(pr.Threads) != 1 || pr.Body != "the description" {
		t.Errorf("%d threads and the description %q, want 1 thread and the description", len(pr.Threads), pr.Body)
	}
	var firstPages []bool
	var query string
	for _, r := range fake.Requests() {
		var body struct {
			Query     string `json:"query"`
			Variables struct {
				FirstPage bool `json:"firstPage"`
			} `json:"variables"`
		}
		if err := json.Unmarshal(r.Body, &body); err != nil {
			t.Fatal(err)
		}
		firstPages = append(firstPages, body.Variables.FirstPage)
		query = strings.Join(strings.Fields(body.Query), " ")
	}
	if !slices.Equal(firstPages, []bool{true, false, false}) {
		t.Errorf("firstPage of the requests = %v, want true, false, false", firstPages)
	}
	for _, want := range []string{"merged body @include(if: $firstPage)", "reviewThreads(first: $threads) @include(if: $firstPage)"} {
		if !strings.Contains(query, want) {
			t.Errorf("the query of the last page has no %q:\n%s", want, query)
		}
	}
}
