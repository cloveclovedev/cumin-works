package workflow

// This file is the pure part of "write the follow-up note" (copy the work
// left after a merge into a follow-up note): which closed sub-issues still
// need a read, what the note copies from the pull request, and the text of
// the note. The text follows templates/follow-up-note.md; a test keeps the
// two equal. docs/ja/designs-old/poll.md, the topic on the follow-up notes, and
// docs/ja/designs/review-follow-up/index.md, the items and their IDs.

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// MergedPullRequest is the pull request that closed a sub-issue, as much as
// the follow-up note needs.
type MergedPullRequest struct {
	Number int
	Merged bool
	// Body is the description of the pull request.
	Body    string
	Threads []ReviewThread
	Reviews []ReviewBody
}

// ReviewBody is the body of one review of the pull request.
type ReviewBody struct {
	// Author is the login, "<slug>[bot]" for a GitHub App.
	Author string
	Body   string
}

// ReviewThread is one thread of review comments on a line, first comment
// first.
type ReviewThread struct {
	Path string
	// Line is 0 when GitHub gives no line.
	Line     int
	Comments []ReviewComment
}

// ReviewComment is one comment of a review thread.
type ReviewComment struct {
	// Author is the login, "<slug>[bot]" for a GitHub App.
	Author string
	Body   string
	URL    string
}

// FollowUpMark is the marker of one follow-up note that cumin wrote: the
// sub-issue, the pull request, when the comment was written, and the pull
// requests of the sub-issue that needed a note when cumin wrote it.
type FollowUpMark struct {
	Issue       int
	PullRequest int
	At          time.Time
	// Notes are the pull requests of the sub-issue that need a note: the
	// merged ones, this one included, and the linked ones that were still
	// open. The sub-issue is done when each of them has a note. A marker
	// without the list names its own pull request only.
	Notes []int
}

// followUpMarkerPattern matches the marker line that FollowUpNote writes.
var followUpMarkerPattern = regexp.MustCompile(`(?m)^<!-- cumin:follow-up-note issue=(\d+) pull-request=(\d+)(?: notes=(\d+(?:,\d+)*))? -->$`)

// FollowUpMarker is the hidden last line of a follow-up note. It lets cumin
// find its note after a restart, so that one pull request gets one note.
// notes are the pull requests of the sub-issue that need a note.
func FollowUpMarker(issue, pullRequest int, notes []int) string {
	list := make([]string, 0, len(notes))
	for _, n := range notes {
		list = append(list, strconv.Itoa(n))
	}
	return fmt.Sprintf("<!-- cumin:follow-up-note issue=%d pull-request=%d notes=%s -->", issue, pullRequest, strings.Join(list, ","))
}

// FollowUpMarks returns the markers in the comments that cumin wrote. The
// author must be cumin: the repository may be public, and a marker in the
// comment of anyone else must not stop a note.
func FollowUpMarks(comments []Comment, cumin string) []FollowUpMark {
	var marks []FollowUpMark
	for _, c := range comments {
		if cumin == "" || c.Author != cumin {
			continue
		}
		for _, m := range followUpMarkerPattern.FindAllStringSubmatch(c.Body, -1) {
			issue, err1 := strconv.Atoi(m[1])
			pr, err2 := strconv.Atoi(m[2])
			if err1 != nil || err2 != nil {
				continue
			}
			mark := FollowUpMark{Issue: issue, PullRequest: pr, At: c.CreatedAt, Notes: []int{pr}}
			if m[3] != "" {
				mark.Notes = nil
				for _, n := range strings.Split(m[3], ",") {
					if v, err := strconv.Atoi(n); err == nil {
						mark.Notes = append(mark.Notes, v)
					}
				}
			}
			marks = append(marks, mark)
		}
	}
	return marks
}

// FollowUpCandidates are the closed sub-issues of the requirement issue
// that "write the follow-up note" must read. A sub-issue is done when notes
// were written at or after its last close, and each pull request that those
// notes name as needing a note has its own. A write that failed halfway
// leaves a pull request without its note, so the sub-issue is read again. A
// sub-issue that was opened again and closed later is read again too;
// HasFollowUpNote then tells the pull requests apart.
func FollowUpCandidates(requirement RequirementIssue, marks []FollowUpMark) []SubIssue {
	var candidates []SubIssue
	for _, sub := range requirement.SubIssues {
		if !sub.Closed {
			continue
		}
		noted := map[int]bool{}
		var needed []int
		for _, m := range marks {
			// Times of GitHub have a resolution of one second, so a note
			// in the same second as the close counts.
			if m.Issue == sub.Number && !m.At.Before(sub.ClosedAt) {
				noted[m.PullRequest] = true
				needed = append(needed, m.Notes...)
			}
		}
		done := len(noted) > 0
		for _, n := range needed {
			if !noted[n] {
				done = false
			}
		}
		if !done {
			candidates = append(candidates, sub)
		}
	}
	return candidates
}

// FollowUpSince is the oldest close among the closed sub-issues: every note
// of cumin that counts was written after it. The poll reads the comments of
// the requirement issue from there. It is zero when no sub-issue is closed.
func FollowUpSince(requirement RequirementIssue) time.Time {
	var since time.Time
	for _, sub := range requirement.SubIssues {
		if sub.Closed && (since.IsZero() || sub.ClosedAt.Before(since)) {
			since = sub.ClosedAt
		}
	}
	return since
}

// HasFollowUpNote reports whether a note for the pull request exists.
func HasFollowUpNote(marks []FollowUpMark, pullRequest int) bool {
	for _, m := range marks {
		if m.PullRequest == pullRequest {
			return true
		}
	}
	return false
}

// FollowUpSection returns the text of the "## Follow-up" section of a pull
// request description, as it is, without the HTML comments of the template.
// The section ends at a line that is only "---", or that starts with "## ".
// It is empty when the section is missing, empty, or "None" ("- None" too).
func FollowUpSection(body string) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	start := -1
	for i, line := range lines {
		if strings.TrimRight(line, " \t") == "## Follow-up" {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return ""
	}
	// "Follow-up" is the last section of the template, so the line "---" is
	// the only mark between its text and what a CLI adds at the end of the
	// description, such as a signature.
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if strings.TrimRight(lines[i], " \t") == "---" || strings.HasPrefix(lines[i], "## ") {
			end = i
			break
		}
	}
	text := strings.TrimSpace(htmlComment.ReplaceAllString(strings.Join(lines[start:end], "\n"), ""))
	none := strings.TrimSuffix(strings.TrimPrefix(text, "- "), ".")
	if strings.EqualFold(none, "None") {
		return ""
	}
	return text
}

// htmlComment matches an HTML comment, such as the hints of the template.
var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// commentLabel matches the first line of a review comment in the format of
// templates/review.md: "<label> (<blocking|non-blocking>): ...".
var commentLabel = regexp.MustCompile(`^([a-z]+) \((blocking|non-blocking)\):`)

// FollowUpItems splits the text of "Follow-up" (FollowUpSection) into the
// items of the note, each copied as it is
// (docs/ja/designs/review-follow-up/index.md). A line that starts with "- "
// starts an item, and every other line belongs to the item above. Text
// before the first such line is one item.
func FollowUpItems(section string) []string {
	var items, current []string
	flush := func() {
		if text := strings.TrimRight(strings.Join(current, "\n"), " \t\n"); text != "" {
			items = append(items, text)
		}
		current = nil
	}
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "- ") {
			flush()
		}
		current = append(current, line)
	}
	flush()
	return items
}

// UnfixedSuggestion is one suggestion of the Reviewer that the Implementer
// did not fix.
type UnfixedSuggestion struct {
	Path      string
	Line      int
	FirstLine string
	URL       string
}

// UnfixedSuggestions returns the threads whose first comment is a
// non-blocking comment of the Reviewer App (reviewer, "<slug>[bot]"),
// whatever its label, and that the Implementer did not fix. A suggestion is
// fixed when a reply of the Implementer App (implementer, "<slug>[bot]")
// starts with "Fixed" (templates/review-reply.md). A reply of anyone else
// does not count, and neither does a reply that starts with "Answer",
// "Deferred", or "Not changed".
func UnfixedSuggestions(threads []ReviewThread, reviewer, implementer string) []UnfixedSuggestion {
	var unfixed []UnfixedSuggestion
	for _, thread := range threads {
		if len(thread.Comments) == 0 || reviewer == "" {
			continue
		}
		first := thread.Comments[0]
		if first.Author != reviewer {
			continue
		}
		line := strings.TrimSpace(firstLine(strings.TrimSpace(first.Body)))
		m := commentLabel.FindStringSubmatch(line)
		if m == nil || m[2] != "non-blocking" {
			continue
		}
		fixed := false
		for _, reply := range thread.Comments[1:] {
			if implementer != "" && reply.Author == implementer && strings.HasPrefix(strings.TrimSpace(reply.Body), "Fixed") {
				fixed = true
				break
			}
		}
		if !fixed {
			unfixed = append(unfixed, UnfixedSuggestion{Path: thread.Path, Line: thread.Line, FirstLine: line, URL: first.URL})
		}
	}
	return unfixed
}

// reviewHeading matches a Markdown heading of any level in a review body.
var reviewHeading = regexp.MustCompile(`^#{1,6}([ \t]|$)`)

// PreExistingProblems returns the pre-existing problems that the Reviewer
// App (reviewer, "<slug>[bot]") wrote in the bodies of its reviews, under
// "### Pre-existing problems" (templates/review.md), in the order of the
// reviews and without the "- " of the bullet. A line that starts with "- "
// starts a problem, and the indented lines that follow belong to it. The
// section ends at the next heading of any level, or at a line that is only
// "---". The same text in two reviews is one problem.
func PreExistingProblems(reviews []ReviewBody, reviewer string) []string {
	var problems []string
	for _, review := range reviews {
		if reviewer == "" || review.Author != reviewer {
			continue
		}
		var current []string
		flush := func() {
			problem := strings.TrimSpace(strings.Join(current, "\n"))
			current = nil
			if problem == "" || strings.EqualFold(strings.TrimSuffix(problem, "."), "None") || slices.Contains(problems, problem) {
				return
			}
			problems = append(problems, problem)
		}
		in := false
		for _, line := range strings.Split(review.Body, "\n") {
			line = strings.TrimRight(line, " \t\r")
			if line == "---" || reviewHeading.MatchString(line) {
				flush()
				in = line == "### Pre-existing problems"
				continue
			}
			if !in || line == "" {
				continue
			}
			bullet, starts := strings.CutPrefix(line, "- ")
			switch {
			case starts:
				flush()
				current = []string{bullet}
			case strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t"):
				if current != nil {
					current = append(current, line)
				}
			default:
				flush()
			}
		}
		flush()
	}
	return problems
}

// FollowUpNote returns the follow-up note of a merged pull request that is
// linked to close the sub-issue, in the form of
// templates/follow-up-note.md. With nothing to list, the note says so in
// one line. Each item has the ID "F<pull request>-<n>": n counts from 1
// through the items of "Follow-up", then through the suggestions, and then
// through the pre-existing problems, so the same facts on GitHub always give
// the same IDs. notes are the pull requests of the sub-issue that need a
// note, for the marker; nil means this one only.
func FollowUpNote(sub SubIssue, pr MergedPullRequest, reviewer, implementer string, notes []int) string {
	if notes == nil {
		notes = []int{pr.Number}
	}
	items := FollowUpItems(FollowUpSection(pr.Body))
	suggestions := UnfixedSuggestions(pr.Threads, reviewer, implementer)
	problems := PreExistingProblems(pr.Reviews, reviewer)
	if len(items) == 0 && len(suggestions) == 0 && len(problems) == 0 {
		return fmt.Sprintf(`## Follow-up from #%d (%s)

Nothing is left.

%s
`, pr.Number, sub.Title, FollowUpMarker(sub.Number, pr.Number, notes))
	}
	n := 0
	id := func() string {
		n++
		return fmt.Sprintf("F%d-%d", pr.Number, n)
	}
	var followUp strings.Builder
	if len(items) == 0 {
		followUp.WriteString("None\n")
	}
	for i, item := range items {
		if i > 0 {
			followUp.WriteString("\n")
		}
		fmt.Fprintf(&followUp, "#### %s\n%s\n", id(), item)
	}
	var list strings.Builder
	if len(suggestions) == 0 {
		list.WriteString("None\n")
	}
	for _, c := range suggestions {
		place := c.Path
		if c.Line > 0 {
			place = fmt.Sprintf("%s:%d", c.Path, c.Line)
		}
		fmt.Fprintf(&list, "- %s: `%s` — %s (%s)\n", id(), place, c.FirstLine, c.URL)
	}
	var preExisting strings.Builder
	if len(problems) == 0 {
		preExisting.WriteString("None\n")
	}
	for _, p := range problems {
		fmt.Fprintf(&preExisting, "- %s: %s\n", id(), p)
	}
	return fmt.Sprintf(`## Follow-up from #%d (%s)

### From the pull request description
%s
### Suggestions that are not fixed
%s
### Pre-existing problems
%s
To do any of this work: write a new requirement issue that names the items. This list is only a record.

%s
`, pr.Number, sub.Title, followUp.String(), list.String(), preExisting.String(), FollowUpMarker(sub.Number, pr.Number, notes))
}
