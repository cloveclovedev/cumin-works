package github

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// closerPageSize is the page size of the review threads of a pull request,
// of the comments of one thread, and of the reviews. Threads or comments
// over it are an error, so that the follow-up note never lists a part of
// the comments as all of them. The reviews are read page by page: GitHub
// makes a review of each reply in a thread too.
const closerPageSize = 100

// linkedLimit is the page size of the linked pull requests of one issue.
// More is an error, so that the follow-up note never misses a merged one.
const linkedLimit = 10

// The query of the pull requests that are linked to close one issue, open,
// closed, and merged ("write the follow-up note"). Who closed the issue
// does not matter: since 2026-09-30 GitHub may not close an issue at the
// merge, and cumin or a Maintainer closes it then (docs/ja/designs-old/poll.md,
// the topic on the follow-up notes).
//
// Official, GraphQL schema: Issue.closedByPullRequestsReferences with
// includeClosedPrs. Checked on 2026-09-30; one query cost 1 point.
const linkedQuery = `query($owner: String!, $name: String!, $number: Int!, $linked: Int!) {
  repository(owner: $owner, name: $name) {
    issue(number: $number) {
      closedByPullRequestsReferences(first: $linked, includeClosedPrs: true) {
        pageInfo { hasNextPage }
        nodes { number merged closed }
      }
    }
  }
  rateLimit { cost remaining }
}`

// The query of what the follow-up note copies from one pull request: the
// description, the review threads, and the bodies of the reviews. Official,
// GraphQL schema: PullRequest.reviewThreads and
// PullRequestReviewThread.comments are connections. Checked by introspection
// on 2026-09-30. PullRequest.reviews is a connection of PullRequestReview,
// whose body is a String!. Checked in the public schema on 2026-11-30. From
// the second page of the reviews on, the query reads only the reviews
// (@include). On 2026-11-30 the first page and a later page cost 1 point
// each.
const pullRequestNoteQuery = `query($owner: String!, $name: String!, $number: Int!, $threads: Int!, $after: String, $firstPage: Boolean!) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      number
      merged
      body @include(if: $firstPage)
      reviewThreads(first: $threads) @include(if: $firstPage) {
        pageInfo { hasNextPage }
        nodes {
          path
          line
          originalLine
          comments(first: $threads) {
            pageInfo { hasNextPage }
            nodes { body url author { __typename login } }
          }
        }
      }
      reviews(first: $threads, after: $after) {
        pageInfo { hasNextPage endCursor }
        nodes { body author { __typename login } }
      }
    }
  }
  rateLimit { cost remaining }
}`

// LinkedPullRequest is one pull request that is linked to close an issue.
type LinkedPullRequest struct {
	Number int
	Merged bool
	// Closed is true for a merged pull request too.
	Closed bool
}

// ReadLinkedPullRequests reads the pull requests that are linked to close
// an issue, whatever their state.
func (c *AppClient) ReadLinkedPullRequests(ctx context.Context, token, owner, repo string, number int) ([]LinkedPullRequest, RateLimit, error) {
	fail := func(err error) ([]LinkedPullRequest, RateLimit, error) {
		return nil, RateLimit{}, fmt.Errorf("github: read the linked pull requests of %s/%s#%d: %w", owner, repo, number, err)
	}
	var resp linkedResponse
	request := map[string]any{"query": linkedQuery, "variables": map[string]any{"owner": owner, "name": repo, "number": number, "linked": linkedLimit}}
	if err := c.do(ctx, token, http.MethodPost, "/graphql", "/graphql", request, http.StatusOK, &resp); err != nil {
		return fail(err)
	}
	if len(resp.Errors) > 0 {
		return fail(graphQLErrors(resp.Errors))
	}
	rate := RateLimit{Cost: resp.Data.RateLimit.Cost, Remaining: resp.Data.RateLimit.Remaining}
	if resp.Data.Repository == nil || resp.Data.Repository.Issue == nil {
		return fail(fmt.Errorf("the response has no issue"))
	}
	refs := resp.Data.Repository.Issue.ClosedByPullRequestsReferences
	if refs.PageInfo.HasNextPage {
		return fail(fmt.Errorf("more than %d linked pull requests", linkedLimit))
	}
	linked := make([]LinkedPullRequest, 0, len(refs.Nodes))
	for _, n := range refs.Nodes {
		linked = append(linked, LinkedPullRequest{Number: n.Number, Merged: n.Merged, Closed: n.Closed})
	}
	return linked, rate, nil
}

// ClosingPullRequest is a pull request that is linked to close an issue,
// as much as the follow-up note needs.
type ClosingPullRequest struct {
	Number int
	Merged bool
	// Body is the description of the pull request.
	Body    string
	Threads []ReviewThread
	// Reviews are the reviews of the pull request, in the order of GitHub.
	Reviews []ReviewBody
}

// ReviewBody is the body of one review of a pull request.
type ReviewBody struct {
	// Author is the login as the REST API shows it: a GitHub App is
	// "<slug>[bot]". Empty when the author is gone.
	Author string
	Body   string
}

// ReviewThread is one thread of review comments on a line of a pull
// request, first comment first.
type ReviewThread struct {
	Path string
	// Line is the line of the thread in the file now, or the line that it
	// was written on when the code has moved since. 0 when neither is set.
	Line     int
	Comments []ReviewComment
}

// ReviewComment is one comment of a review thread.
type ReviewComment struct {
	// Author is the login as the REST API shows it: a GitHub App is
	// "<slug>[bot]". Empty when the author is gone.
	Author string
	Body   string
	URL    string
}

// ReadPullRequestNote reads the description, the review threads, and the
// bodies of all reviews of one pull request, as much as the follow-up note
// needs.
func (c *AppClient) ReadPullRequestNote(ctx context.Context, token, owner, repo string, number int) (*ClosingPullRequest, RateLimit, error) {
	fail := func(err error) (*ClosingPullRequest, RateLimit, error) {
		return nil, RateLimit{}, fmt.Errorf("github: read pull request %s/%s#%d: %w", owner, repo, number, err)
	}
	var rate RateLimit
	readPage := func(after *string) (*pullRequestNoteNode, error) {
		variables := map[string]any{"owner": owner, "name": repo, "number": number, "threads": closerPageSize, "after": after, "firstPage": after == nil}
		var resp pullRequestNoteResponse
		request := map[string]any{"query": pullRequestNoteQuery, "variables": variables}
		if err := c.do(ctx, token, http.MethodPost, "/graphql", "/graphql", request, http.StatusOK, &resp); err != nil {
			return nil, err
		}
		if len(resp.Errors) > 0 {
			return nil, graphQLErrors(resp.Errors)
		}
		rate.Cost += resp.Data.RateLimit.Cost
		rate.Remaining = resp.Data.RateLimit.Remaining
		if resp.Data.Repository == nil || resp.Data.Repository.PullRequest == nil {
			return nil, fmt.Errorf("the response has no pull request")
		}
		return resp.Data.Repository.PullRequest, nil
	}
	closer, err := readPage(nil)
	if err != nil {
		return fail(err)
	}
	if closer.ReviewThreads.PageInfo.HasNextPage {
		return fail(fmt.Errorf("more than %d review threads", closerPageSize))
	}
	pr := &ClosingPullRequest{Number: closer.Number, Merged: closer.Merged, Body: closer.Body}
	for _, t := range closer.ReviewThreads.Nodes {
		if t.Comments.PageInfo.HasNextPage {
			return fail(fmt.Errorf("a review thread has more than %d comments", closerPageSize))
		}
		thread := ReviewThread{Path: t.Path}
		switch {
		case t.Line != nil:
			thread.Line = *t.Line
		case t.OriginalLine != nil:
			thread.Line = *t.OriginalLine
		}
		for _, n := range t.Comments.Nodes {
			comment := ReviewComment{Body: n.Body, URL: n.URL}
			if n.Author != nil {
				comment.Author = restLogin(n.Author.TypeName, n.Author.Login)
			}
			thread.Comments = append(thread.Comments, comment)
		}
		pr.Threads = append(pr.Threads, thread)
	}
	for page := closer; ; {
		for _, n := range page.Reviews.Nodes {
			review := ReviewBody{Body: n.Body}
			if n.Author != nil {
				review.Author = restLogin(n.Author.TypeName, n.Author.Login)
			}
			pr.Reviews = append(pr.Reviews, review)
		}
		if !page.Reviews.PageInfo.HasNextPage {
			return pr, rate, nil
		}
		if page, err = readPage(&page.Reviews.PageInfo.EndCursor); err != nil {
			return fail(err)
		}
	}
}

// graphQLErrors joins the messages of a GraphQL response.
func graphQLErrors(errs []struct {
	Message string `json:"message"`
}) error {
	var messages []string
	for _, e := range errs {
		messages = append(messages, e.Message)
	}
	return fmt.Errorf("%s", strings.Join(messages, "; "))
}

// The GraphQL responses. They stop in this package.
type linkedResponse struct {
	Data struct {
		Repository *struct {
			Issue *struct {
				ClosedByPullRequestsReferences struct {
					PageInfo struct {
						HasNextPage bool `json:"hasNextPage"`
					} `json:"pageInfo"`
					Nodes []struct {
						Number int  `json:"number"`
						Merged bool `json:"merged"`
						Closed bool `json:"closed"`
					} `json:"nodes"`
				} `json:"closedByPullRequestsReferences"`
			} `json:"issue"`
		} `json:"repository"`
		RateLimit struct {
			Cost      int `json:"cost"`
			Remaining int `json:"remaining"`
		} `json:"rateLimit"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

type pullRequestNoteResponse struct {
	Data struct {
		Repository *struct {
			PullRequest *pullRequestNoteNode `json:"pullRequest"`
		} `json:"repository"`
		RateLimit struct {
			Cost      int `json:"cost"`
			Remaining int `json:"remaining"`
		} `json:"rateLimit"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

type pullRequestNoteNode struct {
	Number        int    `json:"number"`
	Merged        bool   `json:"merged"`
	Body          string `json:"body"`
	ReviewThreads struct {
		PageInfo struct {
			HasNextPage bool `json:"hasNextPage"`
		} `json:"pageInfo"`
		Nodes []struct {
			Path         string `json:"path"`
			Line         *int   `json:"line"`
			OriginalLine *int   `json:"originalLine"`
			Comments     struct {
				PageInfo struct {
					HasNextPage bool `json:"hasNextPage"`
				} `json:"pageInfo"`
				Nodes []struct {
					Body   string `json:"body"`
					URL    string `json:"url"`
					Author *struct {
						TypeName string `json:"__typename"`
						Login    string `json:"login"`
					} `json:"author"`
				} `json:"nodes"`
			} `json:"comments"`
		} `json:"nodes"`
	} `json:"reviewThreads"`
	Reviews struct {
		PageInfo struct {
			HasNextPage bool   `json:"hasNextPage"`
			EndCursor   string `json:"endCursor"`
		} `json:"pageInfo"`
		Nodes []struct {
			Body   string `json:"body"`
			Author *struct {
				TypeName string `json:"__typename"`
				Login    string `json:"login"`
			} `json:"author"`
		} `json:"nodes"`
	} `json:"reviews"`
}
