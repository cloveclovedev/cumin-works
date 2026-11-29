package workflow

// This file is the pure part of "write the follow-up note" (copy the work
// left after a merge into a follow-up note): which closed sub-issues still
// need a read, what the note copies from the pull request, and the text of
// the note. The text follows templates/follow-up-note.md; a test keeps the
// two equal. docs/ja/designs/poll.md, the topic on the follow-up notes, and
// docs/ja/designs/review-follow-up/index.md, the items and their IDs.

import (
	"fmt"
	"regexp"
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
	// merged ones that leave work, this one included, and the linked ones
	// that were still open. The sub-issue is done when each of them has a
	// note. A marker without the list names its own pull request only.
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
// request description, as it is, up to the next heading or horizontal
// rule, without the HTML comments of the template. A line of hyphens directly
// under a paragraph line is a Setext heading, and it stays in the text. It is
// empty when the section is missing, empty, or "None".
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
	// The section ends at the next heading or at the next horizontal rule.
	// "Follow-up" is the last section of the template, so the rule is the
	// only mark between its text and what a CLI adds at the end of the
	// description, such as a signature. A rule inside a fenced code block is
	// part of the text. A line of hyphens directly under a paragraph line is
	// no rule: Markdown reads the two lines as a Setext heading (CommonMark,
	// "Setext headings"). The template puts a blank line before its rule.
	end := len(lines)
	fence := ""        // the marker that opened the code block, or empty outside one
	paragraph := false // the line before is a paragraph line
	container := false // the lines are in a list item, a block quote, a table, or an HTML block
	blank := false     // the line before is empty
	comment := false   // an HTML comment is open
	for i := start; i < len(lines); i++ {
		// Markdown allows up to three spaces before a fence; with four, the
		// line is indented code.
		line := strings.TrimRight(lines[i], " \t")
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if strings.HasPrefix(line[indent:], "\t") {
			indent = 4 // a tab indents like four spaces
		}
		if indent <= 3 {
			line = line[indent:]
		}
		code := fenceLine(&fence, lines[i]) // the line is in a fenced code block, or is its fence
		// A line that starts with "# " in a fenced code block is code, such
		// as a comment of a shell script. It is no heading.
		if !code && (strings.HasPrefix(lines[i], "# ") || strings.HasPrefix(lines[i], "## ")) {
			end = i
			break
		}
		if !code && horizontalRule.MatchString(lines[i]) {
			if !paragraph {
				end = i
				break
			}
			// The underline of a Setext heading. The heading ends the
			// paragraph, so a second line of hyphens is a rule.
			paragraph = false
			continue
		}
		// An empty line does not end a list item: an indented line after it
		// is a next paragraph of the item. A line with no indent ends it.
		if container && blank && indent == 0 && line != "" && !code {
			container = false
		}
		blank = line == ""
		switch {
		case code:
			paragraph = false
		case comment:
			comment = !strings.Contains(line, "-->")
			paragraph = false
		case line == "":
			paragraph = false
		case strings.HasPrefix(line, "<!--"):
			comment = !strings.Contains(line, "-->")
			paragraph = false
		case container:
			// A line of hyphens is no Setext underline after a line that
			// only continues a list item or a block quote.
			paragraph = false
		case indent > 3:
			// An indented line continues a paragraph; without one, it is
			// indented code.
		case containerStart.MatchString(line), tableDelimiter.MatchString(line):
			paragraph, container = false, true
		default:
			paragraph = !otherBlock.MatchString(line)
		}
	}
	text := strings.TrimSpace(htmlComment.ReplaceAllString(strings.Join(lines[start:end], "\n"), ""))
	// "None" as the only list item is "None" too.
	none := strings.TrimSpace(listMarkers.ReplaceAllString(text, ""))
	if strings.EqualFold(strings.TrimSuffix(none, "."), "None") {
		return ""
	}
	return text
}

// fenceLine reads one line for the fenced code blocks: fence is the marker
// that opened the block, or empty outside one, and fenceLine keeps it
// current. It reports whether the line is in a fenced code block, or is its
// fence. A fence may open on the first line of a list item or of a block
// quote ("- ```sh"). A line with four or more spaces of indent opens no
// block: it is indented code. Only a fence of the same character, at least
// as long, with nothing after it, closes the block; its indent does not
// matter, because the fence of a list item is indented.
func fenceLine(fence *string, line string) bool {
	text := strings.TrimSpace(line)
	if *fence != "" {
		if marker := codeFence.FindString(text); marker != "" && marker == text && marker[0] == (*fence)[0] && len(marker) >= len(*fence) {
			*fence = ""
		}
		return true
	}
	if indent := strings.TrimLeft(line, " "); len(line)-len(indent) > 3 || strings.HasPrefix(indent, "\t") {
		return false
	}
	text = listMarkers.ReplaceAllString(text, "")
	marker := codeFence.FindString(text)
	// The text after an opening fence of backticks holds no backtick
	// (CommonMark, "Fenced code blocks"); with one, the line is inline code.
	if marker == "" || (marker[0] == '`' && strings.Contains(text[len(marker):], "`")) {
		return false
	}
	*fence = marker
	return true
}

// listMarkers matches the markers of list items and of block quotes at the
// start of a line without its indent.
var listMarkers = regexp.MustCompile(`^(([-+*]|\d{1,9}[.)])[ \t]+|>[ \t]*)+`)

// horizontalRule matches a line of three or more hyphens, the rule that
// templates/pull-request.md puts after the "Follow-up" section. Markdown
// allows up to three spaces before it; with four, the line is code.
var horizontalRule = regexp.MustCompile(`^ {0,3}-{3,}[ \t]*$`)

// containerStart matches the start of a list item, of a block quote, or of an
// HTML block, on a line without its indent. A line of hyphens under such a
// line, or under a line that continues it, is a rule.
var containerStart = regexp.MustCompile(`^(>|<|[-+*]([ \t]|$)|\d{1,9}[.)]([ \t]|$))`)

// tableDelimiter matches the delimiter row of a table, with or without the
// outer pipes. The lines under it are rows of the table.
var tableDelimiter = regexp.MustCompile(`^\|?[ \t]*:?-+:?[ \t]*(\|[ \t]*:?-+:?[ \t]*)+\|?$|^\|[ \t]*:?-+:?[ \t]*\|$`)

// otherBlock matches a line without its indent that is no paragraph line and
// opens no container: an ATX heading ("#" to "######"), a table row, the
// underline of a Setext heading with "=", and a rule of "*" or "_".
var otherBlock = regexp.MustCompile(`^(#{1,6}([ \t]|$)|\||=+$|(\*[ \t]*){3,}$|(_[ \t]*){3,}$)`)

// codeFence matches the marker of a fenced code block at the start of a
// line: three or more backticks or tildes.
var codeFence = regexp.MustCompile("^(`{3,}|~{3,})")

// htmlComment matches an HTML comment, such as the hints of the template.
var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// commentLabel matches the first line of a review comment in the format of
// templates/review.md: "<label> (<blocking|non-blocking>): ...".
var commentLabel = regexp.MustCompile(`^([a-z]+) \((blocking|non-blocking)\):`)

// listItem matches the first line of a list item without indent: a bullet
// or a number.
var listItem = regexp.MustCompile(`^([-+*]|\d{1,9}[.)])([ \t]|$)`)

// FollowUpItems splits the text of "Follow-up" (FollowUpSection) into the
// items of the note, each copied as it is
// (docs/ja/designs/review-follow-up/index.md). A list item without indent
// is one item, with its indented lines and with the lines that follow it
// without an empty line. Text that is no list item is one item for each run
// before, between, and after the list items; an empty line does not split
// it. A line in a fenced code block starts no item.
func FollowUpItems(section string) []string {
	var items, current []string
	flush := func() {
		if text := strings.TrimRight(strings.Join(current, "\n"), " \t\n"); text != "" {
			items = append(items, text)
		}
		current = nil
	}
	bullet := false // the current item is a list item
	blank := false  // the line before is empty
	fence := ""     // the marker that opened the code block, or empty outside one
	for _, line := range strings.Split(section, "\n") {
		trimmed := strings.TrimSpace(line)
		// A line in a fenced code block starts no item. The line that
		// opens the block is read like any other line: it starts the item
		// on the line of a list item, and after an empty line without
		// indent it is text.
		code := fence != ""
		fenceLine(&fence, line)
		indented := strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
		switch {
		case code:
		case !indented && listItem.MatchString(line):
			flush()
			bullet = true
		case bullet && blank && !indented && trimmed != "":
			// Text without indent after an empty line is no part of the
			// list item above.
			flush()
			bullet = false
		}
		current = append(current, line)
		blank = trimmed == ""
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

// FollowUpNote returns the follow-up note of a merged pull request that is
// linked to close the sub-issue, in the form of
// templates/follow-up-note.md, and whether there is anything to list. With
// nothing to list, cumin writes no note ("write the follow-up note"). Each
// item has the ID "F<pull request>-<n>": n counts from 1 through the items
// of "Follow-up" and then through the suggestions, so the same facts on
// GitHub always give the same IDs. notes are the pull requests of the
// sub-issue that need a note, for the marker; nil means this one only.
func FollowUpNote(sub SubIssue, pr MergedPullRequest, reviewer, implementer string, notes []int) (string, bool) {
	if notes == nil {
		notes = []int{pr.Number}
	}
	items := FollowUpItems(FollowUpSection(pr.Body))
	suggestions := UnfixedSuggestions(pr.Threads, reviewer, implementer)
	if len(items) == 0 && len(suggestions) == 0 {
		return "", false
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
	return fmt.Sprintf(`## Follow-up from #%d (%s)

### From the pull request description
%s
### Suggestions that are not fixed
%s
To do any of this work: write a new requirement issue that names the items. This list is only a record.

%s
`, pr.Number, sub.Title, followUp.String(), list.String(), FollowUpMarker(sub.Number, pr.Number, notes)), true
}
