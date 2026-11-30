package workflow_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cloveclovedev/cumin-works/internal/platform/github/githubtest"
	"github.com/cloveclovedev/cumin-works/internal/workflow"
	"github.com/cloveclovedev/cumin-works/templates"
)

const (
	// cuminSlug is the App of cumin-core in the scene. The comments that
	// cumin writes carry it as their author.
	cuminSlug  = "example-cumin-core"
	cuminLogin = cuminSlug + "[bot]"
	// reviewerSlug is the author of the review comments. The fake knows
	// one App, so the Reviewer is the bot of that App.
	reviewerSlug = implementerSlug
)

// followUpBody is a pull request description with text under "Follow-up".
const followUpBody = `## What
Add the login screen.

## Follow-up
- The error text of the login screen is not translated yet.
`

// followUpScene changes the scene of "write the follow-up note".
type followUpScene struct {
	// notLinked leaves #21 without the link that closes #10.
	notLinked bool
	// notMerged closes #21 without a merge.
	notMerged bool
	// requirementClosed closes the requirement issue #6.
	requirementClosed bool
}

// newFollowUpScene is the scene of "write the follow-up note": the sub-issue #10 of the open
// requirement issue #6 was closed an hour ago, and the merged pull request
// #21 is linked to close it. The fake does not say who closed #10: "write the follow-up note"
// decides from the link and the merge alone. The fake CLI answers as a
// Planner that returned done, for the
// acceptance check that "request the acceptance check" asks for.
func newFollowUpScene(t *testing.T, body string, threads []githubtest.ReviewThread, opts ...followUpScene) *scene {
	t.Helper()
	var o followUpScene
	if len(opts) > 0 {
		o = opts[0]
	}
	sc := newScene(t, cliOptions{fixture: "planner-done.jsonl"})
	sc.fake.SetCommentAuthor(cuminSlug)
	closes := []int{10}
	if o.notLinked {
		closes = nil
	}
	sc.fake.AddIssue(sc.repo, &githubtest.Issue{
		Number: 10, Parent: 6, Title: subIssueTitle, Closed: true, ClosedAt: sceneNow.Add(-time.Hour),
		Labels: []string{"risk/low"},
	})
	if o.requirementClosed {
		sc.fake.AddIssue(sc.repo, &githubtest.Issue{Number: 6, Closed: true, Labels: []string{githubtest.RequirementLabel, "cumin/status/implementing"}})
	}
	sc.fake.AddPullRequest(sc.repo, &githubtest.PullRequest{
		Number: 21, Closed: true, Merged: !o.notMerged, Closes: closes, Body: body, Threads: threads,
	})
	return sc
}

// reviewComment is the first comment of a thread by the Reviewer App.
func reviewComment(body, url string) githubtest.ReviewComment {
	return githubtest.ReviewComment{Author: reviewerSlug, AuthorIsBot: true, Body: body, URL: url}
}

// reply is a reply of the Implementer App in a thread.
func reply(body string) githubtest.ReviewComment {
	return githubtest.ReviewComment{Author: implementerSlug, AuthorIsBot: true, Body: body}
}

// followUpNotes returns the comments on the requirement issue #6 that are
// follow-up notes.
func followUpNotes(sc *scene) []githubtest.Comment {
	var notes []githubtest.Comment
	for _, c := range sc.fake.Comments(sc.repo, 6) {
		if strings.HasPrefix(c.Body, "## Follow-up from ") {
			notes = append(notes, c)
		}
	}
	return notes
}

// closerReads counts the queries of "write the follow-up note" about pull requests: the linked
// pull requests of an issue, and one pull request.
func closerReads(t *testing.T, sc *scene) int {
	t.Helper()
	n := 0
	for _, r := range sc.fake.Requests() {
		if r.Path != "/graphql" {
			continue
		}
		var body struct {
			Variables map[string]any `json:"variables"`
		}
		if err := json.Unmarshal(r.Body, &body); err != nil {
			t.Fatal(err)
		}
		_, linked := body.Variables["linked"]
		_, threads := body.Variables["threads"]
		if linked || threads {
			n++
		}
	}
	return n
}

// The test of a top-level requirement in cumin-core.md: a merged pull request with text under
// "Follow-up" and suggestions gives one note in the form of the template.
// Every suggestion that the Implementer did not fix is listed, whatever its
// label. A restart of cumin adds no second note.
func TestANoteInTheFixedFormOnceAcrossRestarts(t *testing.T) {
	threads := []githubtest.ReviewThread{
		{Path: "lib/login.dart", Line: 12, Comments: []githubtest.ReviewComment{
			reviewComment("suggestion (non-blocking): Move the validation into its own function.\n\nWhy: shorter.", "https://example.test/c1"),
			reply("Deferred: outside the scope of the issue."),
		}},
		{Path: "lib/login.dart", Line: 30, Comments: []githubtest.ReviewComment{
			reviewComment("nitpick (non-blocking): Rename the variable.", "https://example.test/c2"),
			reply("Fixed in abc1234."),
		}},
		{Path: "lib/login.dart", Line: 40, Comments: []githubtest.ReviewComment{
			reviewComment("praise (non-blocking): Clear tests.", "https://example.test/c3"),
		}},
		{Path: "lib/login.dart", Line: 50, Comments: []githubtest.ReviewComment{
			reviewComment("issue (blocking): The token is logged.", "https://example.test/c4"),
		}},
		{Path: "lib/login.dart", Line: 60, Comments: []githubtest.ReviewComment{
			{Author: "octocat", Body: "suggestion (non-blocking): A comment of another account.", URL: "https://example.test/c5"},
		}},
	}
	sc := newFollowUpScene(t, followUpBody, threads)

	sc.pollAndWait(t, sc.service())
	notes := followUpNotes(sc)
	if len(notes) != 1 {
		t.Fatalf("%d follow-up notes, want 1", len(notes))
	}
	want := "## Follow-up from #21 (" + subIssueTitle + ")\n\n" +
		"### From the pull request description\n#### F21-1\n- The error text of the login screen is not translated yet.\n\n" +
		"### Suggestions that are not fixed\n" +
		"- F21-2: `lib/login.dart:12` — suggestion (non-blocking): Move the validation into its own function. (https://example.test/c1)\n" +
		"- F21-3: `lib/login.dart:40` — praise (non-blocking): Clear tests. (https://example.test/c3)\n\n" +
		"### Pre-existing problems\nNone\n\n" +
		"To do any of this work: write a new requirement issue that names the items. This list is only a record.\n\n" +
		"<!-- cumin:follow-up-note issue=10 pull-request=21 notes=21 -->\n"
	if notes[0].Body != want {
		t.Errorf("the note:\n%s\nwant:\n%s", notes[0].Body, want)
	}

	service := sc.service()
	sc.pollAndWait(t, service)
	sc.pollAndWait(t, service)
	if n := len(followUpNotes(sc)); n != 1 {
		t.Errorf("%d follow-up notes after a restart, want 1", n)
	}
	// With the note in place, the sub-issue is not read again: one read
	// of the linked pull requests and one of #21, in the first poll.
	if n := closerReads(t, sc); n != 2 {
		t.Errorf("%d reads of pull requests, want 2", n)
	}
}

// CWK-MERGE-016 and CWK-MERGE-017: "Follow-up" is None and every suggestion
// is Fixed, so the note says in one line that nothing is left. A restart of
// cumin adds no second note and reads no pull request again, and the
// acceptance check does not wait.
func TestNothingLeftGivesOneNoteOfOneLineAcrossRestarts(t *testing.T) {
	body := "## What\nAdd the login screen.\n\n## Follow-up\n<!-- Work outside the scope. Or \"None\". -->\nNone\n"
	threads := []githubtest.ReviewThread{
		{Path: "lib/login.dart", Line: 12, Comments: []githubtest.ReviewComment{
			reviewComment("suggestion (non-blocking): Move the validation.", "https://example.test/c1"),
			reply("Fixed in abc1234."),
		}},
		{Path: "lib/login.dart", Line: 20, Comments: []githubtest.ReviewComment{
			reviewComment("issue (blocking): The token is logged.", "https://example.test/c2"),
		}},
	}
	sc := newFollowUpScene(t, body, threads)
	sc.pollAndWait(t, sc.service())

	notes := followUpNotes(sc)
	if len(notes) != 1 {
		t.Fatalf("%d follow-up notes, want 1", len(notes))
	}
	want := "## Follow-up from #21 (" + subIssueTitle + ")\n\n" +
		"Nothing is left.\n\n" +
		"<!-- cumin:follow-up-note issue=10 pull-request=21 notes=21 -->\n"
	if notes[0].Body != want {
		t.Errorf("the note:\n%s\nwant:\n%s", notes[0].Body, want)
	}
	// The fake Planner leaves no comment, so the acceptance check runs a
	// second time.
	if n := sc.agentRuns(t); n != 2 {
		t.Errorf("%d agent runs, want 2", n)
	}

	service := sc.service()
	sc.pollAndWait(t, service)
	sc.pollAndWait(t, service)
	if n := len(followUpNotes(sc)); n != 1 {
		t.Errorf("%d follow-up notes after a restart, want 1", n)
	}
	if n := closerReads(t, sc); n != 2 {
		t.Errorf("%d reads of pull requests, want 2", n)
	}
}

// CWK-MERGE-020: cumin creates no issue after it wrote a follow-up note,
// through REST or GraphQL, also in the polls that follow.
func TestAFollowUpNoteCreatesNoIssue(t *testing.T) {
	for _, body := range []string{followUpBody, "## Follow-up\nNone\n"} {
		t.Run(body, func(t *testing.T) {
			sc := newFollowUpScene(t, body, nil)
			service := sc.service()
			sc.pollAndWait(t, service)
			sc.pollAndWait(t, service)

			if n := len(followUpNotes(sc)); n != 1 {
				t.Fatalf("%d follow-up notes, want 1", n)
			}
			for _, r := range sc.fake.Requests() {
				if r.Method == "POST" && strings.HasSuffix(r.Path, "/issues") {
					t.Errorf("a request to create an issue: %s %s", r.Method, r.Path)
				}
				if r.Path == "/graphql" && strings.Contains(string(r.Body), "createIssue") {
					t.Errorf("a GraphQL request to create an issue: %s", r.Body)
				}
			}
		})
	}
}

// Principle 6 (issue-states.md): cumin does nothing on a closed
// requirement issue. It writes no note and reads none of its sub-issues.
func TestAClosedRequirementIssueGetsNoNote(t *testing.T) {
	sc := newFollowUpScene(t, followUpBody, nil, followUpScene{requirementClosed: true})
	sc.pollAndWait(t, sc.service())

	if n := len(followUpNotes(sc)); n != 0 {
		t.Errorf("%d follow-up notes, want none", n)
	}
	if n := closerReads(t, sc); n != 0 {
		t.Errorf("%d reads of a pull request, want none", n)
	}
}

// A sub-issue without a linked pull request, or whose linked pull request
// was not merged, has no work to copy. A sub-issue closed by hand with a
// merged linked pull request gets its note: that is every other test of
// this file, because the fake does not say who closed an issue.
func TestASubIssueWithoutAMergedLinkedPullRequestGetsNoNote(t *testing.T) {
	tests := []struct {
		name  string
		scene followUpScene
	}{
		{"no linked pull request", followUpScene{notLinked: true}},
		{"a linked pull request that was not merged", followUpScene{notMerged: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sc := newFollowUpScene(t, followUpBody, nil, tt.scene)
			sc.pollAndWait(t, sc.service())

			if n := len(followUpNotes(sc)); n != 0 {
				t.Errorf("%d follow-up notes, want none", n)
			}
		})
	}
}

// The repository may be public, so a marker in a comment of another
// account does not count as the note of cumin.
func TestAMarkerOfAnotherAuthorDoesNotStopTheNote(t *testing.T) {
	sc := newFollowUpScene(t, followUpBody, nil)
	sc.fake.AddComment(sc.repo, 6, githubtest.Comment{
		Author: "octocat", At: sceneNow.Add(-time.Minute),
		Body: "Nothing here.\n\n" + workflow.FollowUpMarker(10, 21, []int{21}) + "\n",
	})
	sc.pollAndWait(t, sc.service())

	if n := len(followUpNotes(sc)); n != 1 {
		t.Errorf("%d follow-up notes, want 1", n)
	}
}

// A failed write leaves no note; the next poll writes it.
func TestAFailedWriteIsTriedAgainAtTheNextPoll(t *testing.T) {
	sc := newFollowUpScene(t, followUpBody, nil)
	sc.fake.FailNext("POST", "/repos/example-org/example-repo/issues/6/comments", 500)
	service := sc.service()
	sc.pollAndWait(t, service)
	if n := len(followUpNotes(sc)); n != 0 {
		t.Fatalf("%d follow-up notes after the failure, want none", n)
	}
	sc.pollAndWait(t, service)
	if n := len(followUpNotes(sc)); n != 1 {
		t.Errorf("%d follow-up notes, want 1", n)
	}
}

// The note that cumin writes follows templates/follow-up-note.md: every
// line of the template block with a fixed text, in the same order.
func TestFollowUpNote_FollowsTheTemplate(t *testing.T) {
	t.Parallel()
	template, err := templates.Read("follow-up-note.md")
	if err != nil {
		t.Fatal(err)
	}
	pr := workflow.MergedPullRequest{Number: 21, Merged: true, Body: followUpBody, Threads: []workflow.ReviewThread{
		{Path: "a.go", Line: 3, Comments: []workflow.ReviewComment{{Author: "r[bot]", Body: "todo (non-blocking): Add a test.", URL: "https://example.test/c"}}},
	}, Reviews: []workflow.ReviewBody{{Author: "r[bot]", Body: "### Pre-existing problems\n- issue (pre-existing): `b.go:7` The error is lost."}}}
	note := workflow.FollowUpNote(workflow.SubIssue{Number: 10, Title: "Title"}, pr, "r[bot]", "i[bot]", nil)
	fields := []string{"## Follow-up from #", "### From the pull request description", "#### F", "### Suggestions that are not fixed", "- F", ": `", "### Pre-existing problems", " (pre-existing): `", "To do any of this work: write a new requirement issue that names the items. This list is only a record.", "<!-- cumin:follow-up-note issue="}
	at := -1
	for _, field := range fields {
		if !strings.Contains(template, field) {
			t.Errorf("the template has no %q", field)
		}
		i := strings.Index(note, field)
		if i < 0 {
			t.Errorf("the note has no %q:\n%s", field, note)
			continue
		}
		if i < at {
			t.Errorf("the note has %q out of the order of the template:\n%s", field, note)
		}
		at = i
	}
	if strings.Contains(note, "**") {
		t.Error("the note uses bold text")
	}
}

// The note of a pull request that leaves nothing follows the block "Template:
// nothing is left" of templates/follow-up-note.md. The test reads that block
// alone, because the block above it has the same heading and marker line.
func TestFollowUpNote_NothingLeftFollowsItsTemplateBlock(t *testing.T) {
	t.Parallel()
	template, err := templates.Read("follow-up-note.md")
	if err != nil {
		t.Fatal(err)
	}
	_, block, found := strings.Cut(template, "## Template: nothing is left\n\n```markdown\n")
	block, _, closed := strings.Cut(block, "```")
	if !found || !closed {
		t.Fatalf("the template has no block \"Template: nothing is left\":\n%s", template)
	}
	want := strings.NewReplacer(
		"<pull request>", "21",
		"<implementation issue title>", "Title",
		"<implementation issue>", "10",
		"<the pull requests of the issue that need a note, comma-separated>", "21,22",
	).Replace(block)
	note := workflow.FollowUpNote(workflow.SubIssue{Number: 10, Title: "Title"}, workflow.MergedPullRequest{Number: 21, Merged: true}, "r[bot]", "i[bot]", []int{21, 22})
	if note != want {
		t.Errorf("the note:\n%s\nwant the block of the template:\n%s", note, want)
	}
}

// Either part may be empty; the empty part says None.
func TestFollowUpNote_AnEmptyPartSaysNone(t *testing.T) {
	t.Parallel()
	sub := workflow.SubIssue{Number: 10, Title: "Title"}
	onlyText := workflow.FollowUpNote(sub, workflow.MergedPullRequest{Number: 21, Body: followUpBody}, "r[bot]", "i[bot]", nil)
	if !strings.Contains(onlyText, "### Suggestions that are not fixed\nNone\n") {
		t.Errorf("a note without suggestions:\n%s", onlyText)
	}
	threads := []workflow.ReviewThread{{Path: "a.go", Comments: []workflow.ReviewComment{{Author: "r[bot]", Body: "todo (non-blocking): Add a test.", URL: "u"}}}}
	onlyComments := workflow.FollowUpNote(sub, workflow.MergedPullRequest{Number: 21, Threads: threads}, "r[bot]", "i[bot]", nil)
	if !strings.Contains(onlyComments, "### From the pull request description\nNone\n") {
		t.Errorf("a note without follow-up text:\n%s", onlyComments)
	}
	// A thread without a line names the file only.
	if !strings.Contains(onlyComments, "- F21-1: `a.go` — todo (non-blocking): Add a test. (u)") {
		t.Errorf("a comment without a line:\n%s", onlyComments)
	}
}

// CWK-MERGE-017 and CWK-REVIEW-013: each pre-existing problem of a review of
// the Reviewer App is one item, with the next IDs after the suggestions. The
// same text in a later review is the same item, and a review of another
// account is not read.
func TestPreExistingProblemsAreItemsAfterTheSuggestions(t *testing.T) {
	first := "Result: Changes requested (round 1 of 5)\r\n\r\n### Acceptance criteria\r\n- None\r\n\r\n### Pre-existing problems\r\n" +
		"- issue (pre-existing): `lib/api.dart:7` The error is lost.\r\n- todo (pre-existing): `lib/api.dart:9` No test covers the timeout,\r\n  which is 30 seconds.\r\n"
	threads := []githubtest.ReviewThread{{Path: "lib/login.dart", Line: 12, Comments: []githubtest.ReviewComment{
		reviewComment("suggestion (non-blocking): Move the validation.", "https://example.test/c1"),
	}}}
	sc := newFollowUpScene(t, followUpBody, threads)
	sc.repo.PullRequests[21].Reviews = []githubtest.Review{
		{Author: "octocat", State: "COMMENTED", Body: "### Pre-existing problems\n- issue (pre-existing): `a.dart:1` Of another account."},
		{Author: reviewerSlug, AuthorIsBot: true, State: "CHANGES_REQUESTED", Body: first},
		{Author: reviewerSlug, AuthorIsBot: true, State: "APPROVED", Body: "### Pre-existing problems\n- issue (pre-existing): `lib/api.dart:7` The error is lost."},
	}
	sc.pollAndWait(t, sc.service())

	notes := followUpNotes(sc)
	if len(notes) != 1 {
		t.Fatalf("%d follow-up notes, want 1", len(notes))
	}
	want := "- F21-2: `lib/login.dart:12` — suggestion (non-blocking): Move the validation. (https://example.test/c1)\n\n" +
		"### Pre-existing problems\n" +
		"- F21-3: issue (pre-existing): `lib/api.dart:7` The error is lost.\n" +
		"- F21-4: todo (pre-existing): `lib/api.dart:9` No test covers the timeout,\n  which is 30 seconds.\n\n" +
		"To do any of this work"
	if !strings.Contains(notes[0].Body, want) {
		t.Errorf("the note:\n%s\nwant the part:\n%s", notes[0].Body, want)
	}
}

// CWK-MERGE-017: a pull request with only a pre-existing problem gets a note
// with that item.
func TestOnlyAPreExistingProblemGivesANoteWithThatItem(t *testing.T) {
	sc := newFollowUpScene(t, "## Follow-up\nNone\n", nil)
	sc.repo.PullRequests[21].Reviews = []githubtest.Review{{Author: reviewerSlug, AuthorIsBot: true, State: "APPROVED",
		Body: "### Pre-existing problems\n- issue (pre-existing): `lib/api.dart:7` The error is lost.\n"}}
	sc.pollAndWait(t, sc.service())

	notes := followUpNotes(sc)
	want := "### From the pull request description\nNone\n\n### Suggestions that are not fixed\nNone\n\n" +
		"### Pre-existing problems\n- F21-1: issue (pre-existing): `lib/api.dart:7` The error is lost.\n"
	if len(notes) != 1 || !strings.Contains(notes[0].Body, want) {
		t.Errorf("the notes: %v\nwant one with the part:\n%s", notes, want)
	}
}

// The section of the pre-existing problems in the body of a review, in the
// form of templates/review.md.
func TestPreExistingProblems(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, body string
		want       []string
	}{
		{"no section", "Result: Approved (round 1 of 5)\n- One.", nil},
		{"None", "### Pre-existing problems\nNone", nil},
		{"None as a bullet", "### Pre-existing problems\n- None.", nil},
		{"the next heading ends the section", "### Pre-existing problems\n- One.\n\n### Other\n- No.", []string{"One."}},
		{"a heading of level 1 ends the section", "### Pre-existing problems\n- One.\n# Other\n- No.", []string{"One."}},
		{"a heading of level 4 ends the section", "### Pre-existing problems\nNone\n#### Long checks\n- Ran 10 of 50.", nil},
		{"a line that starts with # and a number is no heading", "### Pre-existing problems\n#12 is open.\n- One.", []string{"One."}},
		{"a rule ends the section", "### Pre-existing problems\n- One.\n\n---\n- No.", []string{"One."}},
		{"an indented line belongs to the item above", "### Pre-existing problems\r\n- One,\r\n  continued.\r\n  - Nested.\r\n- Two.", []string{"One,\n  continued.\n  - Nested.", "Two."}},
		{"a line without an indent ends the item", "### Pre-existing problems\n- One.\nNo.\n  No.\n- Two.", []string{"One.", "Two."}},
		{"a bullet in another form is an item", "### Pre-existing problems\n- The error is lost.", []string{"The error is lost."}},
		{"the same text twice", "### Pre-existing problems\n- One.\n- One. ", []string{"One."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			reviews := []workflow.ReviewBody{{Author: "r[bot]", Body: tt.body}}
			if got := workflow.PreExistingProblems(reviews, "r[bot]"); !slices.Equal(got, tt.want) {
				t.Errorf("PreExistingProblems = %q, want %q", got, tt.want)
			}
		})
	}
}

// CWK-MERGE-017: each bullet of "Follow-up" is one item with the ID
// F<pull request>-<n>, and the suggestions continue the count.
func TestFollowUpNote_EachBulletIsOneItemWithAnID(t *testing.T) {
	t.Parallel()
	body := "## Follow-up\n- Translate the error text.\n- Add the password reset.\n- Remove the old screen.\n\n---\nsignature\n"
	threads := []workflow.ReviewThread{{Path: "a.go", Line: 3, Comments: []workflow.ReviewComment{{Author: "r[bot]", Body: "todo (non-blocking): Add a test.", URL: "u"}}}}
	note := workflow.FollowUpNote(workflow.SubIssue{Number: 10, Title: "Title"}, workflow.MergedPullRequest{Number: 21, Body: body, Threads: threads}, "r[bot]", "i[bot]", nil)
	want := "### From the pull request description\n" +
		"#### F21-1\n- Translate the error text.\n\n" +
		"#### F21-2\n- Add the password reset.\n\n" +
		"#### F21-3\n- Remove the old screen.\n\n" +
		"### Suggestions that are not fixed\n" +
		"- F21-4: `a.go:3` — todo (non-blocking): Add a test. (u)\n\n"
	if !strings.Contains(note, want) {
		t.Errorf("the note:\n%s\nwant the part:\n%s", note, want)
	}
}

// The items of "Follow-up", as the table of
// docs/ja/designs/review-follow-up/index.md splits them.
func TestFollowUpItems(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		section string
		want    []string
	}{
		{"empty", "", nil},
		{"three bullets", "- One.\n- Two.\n- Three.", []string{"- One.", "- Two.", "- Three."}},
		{"an empty line between bullets", "- One.\n\n- Two.", []string{"- One.", "- Two."}},
		{"every other line belongs to the bullet above", "- One,\ncontinued.\n  - Nested.\n\nMore of one.\n* Of one too.\n- Two.", []string{"- One,\ncontinued.\n  - Nested.\n\nMore of one.\n* Of one too.", "- Two."}},
		{"text before the first bullet is one item", "First.\n\nSecond.\n- One.", []string{"First.\n\nSecond.", "- One."}},
		{"text only", "First.\n\nSecond.", []string{"First.\n\nSecond."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := workflow.FollowUpItems(tt.section); !slices.Equal(got, tt.want) {
				t.Errorf("FollowUpItems = %q, want %q", got, tt.want)
			}
		})
	}
}

// CWK-MERGE-017 and docs/ja/designs/review-follow-up/index.md: a suggestion
// is every thread that the Reviewer App starts with "(non-blocking)",
// whatever its label. Only a reply of the Implementer App that starts with
// "Fixed" takes it from the list.
func TestUnfixedSuggestions(t *testing.T) {
	t.Parallel()
	thread := func(line int, first string, replies ...workflow.ReviewComment) workflow.ReviewThread {
		comments := []workflow.ReviewComment{{Author: "r[bot]", Body: first, URL: "u"}}
		return workflow.ReviewThread{Path: "a.go", Line: line, Comments: append(comments, replies...)}
	}
	implementer := func(body string) workflow.ReviewComment {
		return workflow.ReviewComment{Author: "i[bot]", Body: body}
	}
	threads := []workflow.ReviewThread{
		thread(1, "question (non-blocking): Why a map?", implementer("Answer: the order does not matter.")),
		thread(2, "praise (non-blocking): Clear tests."),
		thread(3, "note (non-blocking): This matches the design."),
		thread(4, "suggestion (non-blocking): Move the check.", implementer("Deferred: needs a decision.")),
		thread(5, "nitpick (non-blocking): Rename it.", implementer("Not changed: the name is in the design.")),
		thread(6, "suggestion (non-blocking): Add a test.", implementer("Fixed in abc1234.")),
		thread(7, "suggestion (non-blocking): Add a log line.", implementer("Fixed in abc1234."), workflow.ReviewComment{Author: "r[bot]", Body: "Thanks."}),
		thread(8, "suggestion (non-blocking): Remove the copy.", workflow.ReviewComment{Author: "octocat", Body: "Fixed, I think."}),
		thread(9, "issue (blocking): The token is logged."),
		{Path: "a.go", Line: 10, Comments: []workflow.ReviewComment{{Author: "octocat", Body: "suggestion (non-blocking): Of another account."}}},
	}
	var lines []int
	for _, s := range workflow.UnfixedSuggestions(threads, "r[bot]", "i[bot]") {
		lines = append(lines, s.Line)
	}
	if want := []int{1, 2, 3, 4, 5, 8}; !slices.Equal(lines, want) {
		t.Errorf("the lines of the unfixed suggestions = %v, want %v", lines, want)
	}
}

// The notes that are already on GitHub have the old form: no IDs and the
// old headings. cumin still finds them by their marker line.
func TestFollowUpMarks_ReadsTheMarkerOfANoteInTheOldForm(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	old := "## Follow-up from #21 (Title)\n\n" +
		"### From the pull request description\n- The error text is not translated yet.\n\n" +
		"### Open non-blocking review comments\nNone\n\n" +
		"To do any of this work: write a new requirement issue that names the items. This list is only a record.\n\n" +
		"<!-- cumin:follow-up-note issue=10 pull-request=21 notes=21,22 -->\n"
	marks := workflow.FollowUpMarks([]workflow.Comment{{Author: "cumin[bot]", CreatedAt: at, Body: old}}, "cumin[bot]")
	if len(marks) != 1 || marks[0].Issue != 10 || marks[0].PullRequest != 21 || !marks[0].At.Equal(at) || !slices.Equal(marks[0].Notes, []int{21, 22}) {
		t.Errorf("the marks of a note in the old form: %+v", marks)
	}
	// The marker line of a new note is the same line.
	note := workflow.FollowUpNote(workflow.SubIssue{Number: 10, Title: "Title"}, workflow.MergedPullRequest{Number: 21, Body: followUpBody}, "r[bot]", "i[bot]", []int{21, 22})
	if !strings.HasSuffix(note, "\n<!-- cumin:follow-up-note issue=10 pull-request=21 notes=21,22 -->\n") {
		t.Errorf("the marker line of a new note:\n%s", note)
	}
}

func TestFollowUpSection(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, body, want string
	}{
		{"text up to the next heading", "## Follow-up\nOne.\nTwo.\n## Other\nNo.", "One.\nTwo."},
		{"text at the end", "## What\nX\n\n## Follow-up\n\n- One item.\n", "- One item."},
		{"None", "## Follow-up\nNone\n", ""},
		{"None with a period", "## Follow-up\nNone.\n", ""},
		{"None as the only bullet", "## Follow-up\n- None\n\n---\nSigned.\n", ""},
		{"a bullet that starts with None stays", "## Follow-up\n- None of the tests cover the timeout.\n", "- None of the tests cover the timeout."},
		{"only the hint of the template", "## Follow-up\n<!-- Work outside the scope. -->\n", ""},
		{"the hint and text", "## Follow-up\n<!-- hint -->\nOne.\n", "One."},
		{"no section", "## What\nX\n", ""},
		{"a deeper heading stays", "## Follow-up\n### Later\nOne.\n", "### Later\nOne."},
		{"Windows line ends", "## Follow-up\r\nOne.\r\n\r\n---\r\nSigned.\r\n", "One."},
		{"a rule ends the section", "## Follow-up\nOne.\n\n---\nSigned.\n", "One."},
		{"a rule directly under text ends the section", "## Follow-up\n- One.\n---\nSigned.\n", "- One."},
		{"None before a rule and a signature", "## Follow-up\nNone\n\n---\n\nSigned.\n", ""},
		{"a line with more than the three hyphens is no rule", "## Follow-up\n- One.\n--- Two.\n----\n", "- One.\n--- Two.\n----"},
		{"a signature without a rule is copied", "## Follow-up\nOne.\n\nSigned.\n", "One.\n\nSigned."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := workflow.FollowUpSection(tt.body); got != tt.want {
				t.Errorf("FollowUpSection = %q, want %q", got, tt.want)
			}
		})
	}
}

// A sub-issue that was opened again and closed after its note is read
// again; the note of the same pull request then stops a second note.
func TestFollowUpCandidates_ANoteBeforeTheLastCloseReadsAgain(t *testing.T) {
	t.Parallel()
	closed := time.Date(2026, 9, 30, 10, 0, 0, 0, time.UTC)
	requirement := workflow.RequirementIssue{Number: 6, SubIssues: []workflow.SubIssue{
		{Number: 10, Closed: true, ClosedAt: closed},
		{Number: 11, Closed: true, ClosedAt: closed},
		{Number: 12},
	}}
	marks := []workflow.FollowUpMark{
		{Issue: 10, PullRequest: 21, At: closed},
		{Issue: 11, PullRequest: 22, At: closed.Add(-time.Hour)},
	}
	got := workflow.FollowUpCandidates(requirement, marks)
	if len(got) != 1 || got[0].Number != 11 {
		t.Errorf("candidates = %v, want #11 only", got)
	}
	if !workflow.HasFollowUpNote(marks, 22) {
		t.Error("the note of #22 is not found")
	}
}

// A thread on code that has moved since has no line now; the note names the
// line that the comment was written on.
func TestAThreadOnMovedCodeNamesItsOriginalLine(t *testing.T) {
	threads := []githubtest.ReviewThread{
		{Path: "lib/login.dart", OriginalLine: 7, Comments: []githubtest.ReviewComment{
			reviewComment("todo (non-blocking): Add a test for the empty password.", "https://example.test/c1"),
		}},
	}
	sc := newFollowUpScene(t, "## Follow-up\nNone\n", threads)
	sc.pollAndWait(t, sc.service())

	notes := followUpNotes(sc)
	if len(notes) != 1 || !strings.Contains(notes[0].Body, "- F21-1: `lib/login.dart:7` — todo (non-blocking)") {
		t.Errorf("the notes: %v", notes)
	}
}

// One pull request that closes two sub-issues gets one note, also in the
// poll that writes it.
func TestOnePullRequestThatClosesTwoSubIssuesGetsOneNote(t *testing.T) {
	sc := newFollowUpScene(t, followUpBody, nil)
	sc.fake.AddIssue(sc.repo, &githubtest.Issue{
		Number: 11, Parent: 6, Title: "Add the logout button", Closed: true, ClosedAt: sceneNow.Add(-time.Hour),
		Labels: []string{"risk/low"},
	})
	sc.fake.AddPullRequest(sc.repo, &githubtest.PullRequest{
		Number: 21, Closed: true, Merged: true, Closes: []int{10, 11}, Body: followUpBody,
	})
	sc.pollAndWait(t, sc.service())

	if n := len(followUpNotes(sc)); n != 1 {
		t.Errorf("%d follow-up notes, want 1", n)
	}
}

// indexOf returns the index of the first request that matches, from the
// index from, or -1.
func indexOf(requests []githubtest.Request, from int, method, suffix string) int {
	for i := from; i < len(requests); i++ {
		if requests[i].Method == method && strings.HasSuffix(requests[i].Path, suffix) {
			return i
		}
	}
	return -1
}

// "request the acceptance check": when the last sub-issue closes, its follow-up note
// comes before the request for the acceptance check, in the same poll.
func TestTheNoteComesBeforeTheAcceptanceCheck(t *testing.T) {
	sc := newFollowUpScene(t, followUpBody, nil)
	sc.pollAndWait(t, sc.service())

	if n := len(followUpNotes(sc)); n != 1 {
		t.Fatalf("%d follow-up notes, want 1", n)
	}
	// The fake Planner leaves no comment, so the acceptance check runs a
	// second time.
	if n := sc.agentRuns(t); n != 2 {
		t.Fatalf("%d agent runs, want 2", n)
	}
	requests := sc.fake.Requests()
	note := indexOf(requests, 0, "POST", "/issues/6/comments")
	token := indexOf(requests, 0, "POST", "/access_tokens")
	if note < 0 || token < 0 || token < note {
		t.Errorf("the note (request %d) does not come before the token of the Planner (request %d)", note, token)
	}
}

// A note that cannot be written holds the acceptance check back. The next
// poll writes the note, then asks.
func TestAFailedNoteKeepsTheAcceptanceCheckWaiting(t *testing.T) {
	sc := newFollowUpScene(t, followUpBody, nil)
	sc.fake.FailNext("POST", "/repos/example-org/example-repo/issues/6/comments", 500)
	service := sc.service()
	sc.pollAndWait(t, service)
	if n := sc.agentRuns(t); n != 0 {
		t.Fatalf("%d agent runs with the note missing, want none", n)
	}
	if !strings.Contains(sc.logs.String(), "request the acceptance check: waits for the follow-up notes") {
		t.Error("the log does not say that the acceptance check waits")
	}

	sc.pollAndWait(t, service)
	if n := len(followUpNotes(sc)); n != 1 {
		t.Errorf("%d follow-up notes, want 1", n)
	}
	// The fake Planner leaves no comment, so the acceptance check runs a
	// second time.
	if n := sc.agentRuns(t); n != 2 {
		t.Errorf("%d agent runs, want 2", n)
	}
}

// "request the acceptance check" from cumin/status/awaiting-plan-review
// waits for the follow-up notes too: a note that cannot be written keeps
// the label. The next poll writes the note, then asks.
func TestAwaitingPlanReview_AFailedNoteKeepsTheAcceptanceCheckWaiting(t *testing.T) {
	sc := newFollowUpScene(t, followUpBody, nil)
	waiting := []string{githubtest.RequirementLabel, "cumin/status/awaiting-plan-review"}
	if err := sc.fake.SetLabels(sc.repo, 6, waiting); err != nil {
		t.Fatal(err)
	}
	sc.fake.FailNext("POST", "/repos/example-org/example-repo/issues/6/comments", 500)
	service := sc.service()
	sc.pollAndWait(t, service)
	if n := sc.agentRuns(t); n != 0 {
		t.Fatalf("%d agent runs with the note missing, want none", n)
	}
	if got := requirementLabels(t, sc); !slices.Equal(got, waiting) {
		t.Fatalf("labels of #6 = %v, want %v with the note missing", got, waiting)
	}
	if !strings.Contains(sc.logs.String(), "request the acceptance check: waits for the follow-up notes") {
		t.Error("the log does not say that the acceptance check waits")
	}

	sc.pollAndWait(t, service)
	if n := len(followUpNotes(sc)); n != 1 {
		t.Errorf("%d follow-up notes, want 1", n)
	}
	// The fake Planner leaves no comment, so the acceptance check runs a
	// second time.
	if n := sc.agentRuns(t); n != 2 {
		t.Errorf("%d agent runs, want 2", n)
	}
}

// A sub-issue closed without a merge needs no note, so "request the
// acceptance check" does not wait for one.
func TestNoNoteNeededDoesNotKeepTheAcceptanceCheckWaiting(t *testing.T) {
	tests := []struct {
		name  string
		scene followUpScene
	}{
		{"no linked pull request", followUpScene{notLinked: true}},
		{"a linked pull request that was not merged", followUpScene{notMerged: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sc := newFollowUpScene(t, followUpBody, nil, tt.scene)
			sc.pollAndWait(t, sc.service())

			// The fake Planner leaves no comment, so the acceptance
			// check runs a second time.
			if n := sc.agentRuns(t); n != 2 {
				t.Errorf("%d agent runs, want 2", n)
			}
		})
	}
}

// A failed read of the comments also holds "request the acceptance check"
// back, with the same log.
func TestAFailedReadOfTheCommentsKeepsTheAcceptanceCheckWaiting(t *testing.T) {
	sc := newFollowUpScene(t, followUpBody, nil)
	service := sc.service()
	// The poll queries GraphQL four times: the snapshot, the account of the
	// status label for "request the acceptance check", the comments for
	// "request the acceptance check" and "ask for the acceptance", then the
	// comments for "write the follow-up note". The fourth query fails.
	sc.fake.FailTimes("POST", "/graphql", 3, everyTry, 502)
	sc.pollAndWait(t, service)
	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs, want none", n)
	}
	if !strings.Contains(sc.logs.String(), "write the follow-up note: the comments were not read") {
		t.Fatal("the failed query was not the read of the follow-up note")
	}
	if !strings.Contains(sc.logs.String(), "request the acceptance check: waits for the follow-up notes") {
		t.Error("the log does not say that the acceptance check waits")
	}
}

// Two merged pull requests close the same sub-issue, and the second note
// fails. The first marker names both, so the next poll reads the sub-issue
// again and writes the second note; "request the acceptance check" waits until then.
func TestANoteThatFailsHalfwayIsWrittenAtTheNextPoll(t *testing.T) {
	sc := newFollowUpScene(t, followUpBody, nil)
	sc.fake.AddPullRequest(sc.repo, &githubtest.PullRequest{
		Number: 22, Closed: true, Merged: true, Closes: []int{10}, Body: followUpBody,
	})
	sc.fake.FailAfter("POST", "/repos/example-org/example-repo/issues/6/comments", 1, 500)
	service := sc.service()
	sc.pollAndWait(t, service)
	if n := len(followUpNotes(sc)); n != 1 {
		t.Fatalf("%d follow-up notes after the failure, want 1", n)
	}
	if n := sc.agentRuns(t); n != 0 {
		t.Errorf("%d agent runs with a note missing, want none", n)
	}

	sc.pollAndWait(t, service)
	sc.pollAndWait(t, service)
	notes := followUpNotes(sc)
	if len(notes) != 2 {
		t.Fatalf("%d follow-up notes, want 2", len(notes))
	}
	for i, pr := range []string{"#21", "#22"} {
		if !strings.HasPrefix(notes[i].Body, "## Follow-up from "+pr) || !strings.Contains(notes[i].Body, "notes=21,22 -->") {
			t.Errorf("note %d:\n%s", i, notes[i].Body)
		}
	}
}

// CWK-MERGE-016 and CWK-MERGE-018: two merged pull requests close the same
// sub-issue, and one leaves nothing. Each gets one note, and each marker
// names both, so a later poll reads no pull request again and adds no note.
func TestTwoPullRequestsOfWhichOneLeavesNothingGetOneNoteEach(t *testing.T) {
	sc := newFollowUpScene(t, followUpBody, nil)
	sc.fake.AddPullRequest(sc.repo, &githubtest.PullRequest{
		Number: 22, Closed: true, Merged: true, Closes: []int{10}, Body: "## Follow-up\nNone\n",
	})
	service := sc.service()
	for poll := 1; poll <= 2; poll++ {
		sc.pollAndWait(t, service)
		notes := followUpNotes(sc)
		if len(notes) != 2 {
			t.Fatalf("%d follow-up notes after poll %d, want 2", len(notes), poll)
		}
		for i, want := range []struct {
			pr      string
			nothing bool
		}{{"21", false}, {"22", true}} {
			body := notes[i].Body
			if !strings.HasPrefix(body, "## Follow-up from #"+want.pr+" ") || !strings.HasSuffix(body, " pull-request="+want.pr+" notes=21,22 -->\n") {
				t.Errorf("note %d after poll %d, want a note of #%s with notes=21,22:\n%s", i, poll, want.pr, body)
			}
			if got := strings.Contains(body, "\nNothing is left.\n"); got != want.nothing {
				t.Errorf("note %d after poll %d: \"Nothing is left.\" = %t, want %t:\n%s", i, poll, got, want.nothing, body)
			}
		}
		// One read of the linked pull requests, and one of each of #21
		// and #22, in the first poll.
		if n := closerReads(t, sc); n != 3 {
			t.Errorf("%d reads of pull requests after poll %d, want 3", n, poll)
		}
	}
}

// A marker names the pull requests that need a note; the sub-issue is done
// only when each has one. A marker without the list names its own pull
// request only.
func TestFollowUpCandidates_EveryNamedPullRequestNeedsItsNote(t *testing.T) {
	t.Parallel()
	closed := time.Date(2026, 9, 30, 10, 0, 0, 0, time.UTC)
	requirement := workflow.RequirementIssue{Number: 6, SubIssues: []workflow.SubIssue{
		{Number: 10, Closed: true, ClosedAt: closed},
		{Number: 11, Closed: true, ClosedAt: closed},
	}}
	comments := []workflow.Comment{
		{Author: "cumin[bot]", CreatedAt: closed, Body: "x\n" + workflow.FollowUpMarker(10, 21, []int{21, 22}) + "\n"},
		{Author: "cumin[bot]", CreatedAt: closed, Body: "x\n<!-- cumin:follow-up-note issue=11 pull-request=23 -->\n"},
	}
	marks := workflow.FollowUpMarks(comments, "cumin[bot]")
	got := workflow.FollowUpCandidates(requirement, marks)
	if len(got) != 1 || got[0].Number != 10 {
		t.Errorf("candidates = %v, want #10 only", got)
	}
}

// A linked pull request that is still open when the first note is written
// may be merged later. The marker names it, so the sub-issue is read again,
// and its note follows the merge.
func TestALinkedPullRequestMergedLaterGetsItsNote(t *testing.T) {
	sc := newFollowUpScene(t, followUpBody, nil)
	later := &githubtest.PullRequest{Number: 22, Closes: []int{10}, Body: followUpBody}
	sc.fake.AddPullRequest(sc.repo, later)
	service := sc.service()
	sc.pollAndWait(t, service)
	if n := len(followUpNotes(sc)); n != 1 {
		t.Fatalf("%d follow-up notes, want 1", n)
	}

	sc.fake.AddPullRequest(sc.repo, &githubtest.PullRequest{Number: 22, Closed: true, Merged: true, Closes: []int{10}, Body: followUpBody})
	sc.pollAndWait(t, service)
	notes := followUpNotes(sc)
	if len(notes) != 2 || !strings.HasPrefix(notes[1].Body, "## Follow-up from #22") {
		t.Errorf("the notes after the later merge: %v", notes)
	}
}
