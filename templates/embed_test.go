package templates

import (
	"os"
	"strings"
	"testing"
)

// Every Markdown file of the directory is embedded, as it is.
func TestRead_ReturnsEveryTemplateFile(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		n++
		want, err := os.ReadFile(entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		got, err := Read(entry.Name())
		if err != nil {
			t.Errorf("Read(%s): %v", entry.Name(), err)
			continue
		}
		if got != string(want) {
			t.Errorf("Read(%s) differs from the file", entry.Name())
		}
	}
	if n == 0 {
		t.Fatal("no template file found")
	}
}

func TestRead_RejectsAnUnknownName(t *testing.T) {
	for _, name := range []string{"missing.md", "../roles/implementer.md", ""} {
		if _, err := Read(name); err == nil {
			t.Errorf("Read(%q) succeeded, want an error", name)
		}
	}
}

// The decision request names the stopped issue, with no role and no kind
// of issue, so that the same lines are right for every role. The template
// and its example hold the same "Next step" lines, and the three headings
// that the Maintainer reads stay.
func TestDecisionRequest_NextStepNamesTheStoppedIssue(t *testing.T) {
	text, err := Read("decision-request.md")
	if err != nil {
		t.Fatal(err)
	}
	const nextStep = "To continue: write your decision as a comment, or edit the stopped issue. " +
		"Then add the label `cumin/status/ready` to the stopped issue.\n" +
		"Until then: the stopped issue waits. Other issues continue.\n"
	parts := strings.Split(text, "### Next step\n")
	if len(parts) != 3 {
		t.Fatalf("the template holds %d \"Next step\" sections, want 2: the template and its example", len(parts)-1)
	}
	for _, part := range parts[1:] {
		if !strings.HasPrefix(part, nextStep) {
			t.Errorf("a \"Next step\" section does not start with:\n%s\ngot:\n%s", nextStep, part)
		}
	}
	for _, heading := range []string{"### Situation\n", "### Options\n", "### Next step\n"} {
		if strings.Count(text, heading) != 2 {
			t.Errorf("the template and its example must each hold the heading %q", heading)
		}
	}
	if strings.Count(text, "\n### ") != 6 {
		t.Error("the template and its example must hold three `###` headings each, and no other")
	}
	if want := "The stopped issue is the issue of the run: the line \"Issue of the run\" in the facts of the start request."; !strings.Contains(text, want) {
		t.Errorf("the rules of the template do not say: %s", want)
	}
}

// The review holds the four headings of its summary and the form of a
// pre-existing problem, which is a line of the summary and not a comment.
// A suggestion without a reply keeps the review from an approval.
func TestReview_HoldsTheHeadingsAndTheRuleOfTheResult(t *testing.T) {
	text, err := Read("review.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\n### Blocking comments\n",
		"\n### Suggestions without a reply\n1. `<path>:<line>` — <the suggestion in one sentence>\n",
		"\n### Acceptance criteria\n",
		"\n### Pre-existing problems\n- <label> (pre-existing): `<path>:<line>` <problem>\n",
		"submit `APPROVE` only when no `(blocking)` comment is left and every suggestion has a reply of the Implementer",
		"and that the change does not newly reach or make worse",
		"Write one for what meets none of the reasons above but is better fixed",
		"it does not count for the result",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the template does not hold %q", want)
		}
	}
	for _, unwanted := range []string{"Preferences are non-blocking", "only a preference, wording, or cleanup"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("the template still holds %q", unwanted)
		}
	}
}

// The acceptance check keeps the heading that cumin reads, gives each row
// its ID (CWK-ACCEPT-009), holds one section for each of the three groups
// (CWK-ACCEPT-011), and tells the Assignee what to do (CWK-ACCEPT-007,
// CWK-ACCEPT-008).
func TestAcceptanceCheck_HoldsTheRowIDsTheGroupsAndTheAcceptance(t *testing.T) {
	text, err := Read("acceptance-check.md")
	if err != nil {
		t.Fatal(err)
	}
	_, block, ok := strings.Cut(text, "```markdown\n")
	// The comment does not say that every sub-issue is closed: at a rerun,
	// a fix issue of the first run may be open.
	if !ok || !strings.HasPrefix(block, "## Acceptance check\n\nI checked each requirement and each constraint on `main` at <commit SHA>.\n") {
		t.Fatalf("the template does not start with the heading `## Acceptance check`:\n%s", block)
	}
	for _, want := range []string{
		"\n| ID | Result | Evidence | Pull requests |\n",
		"\n| R1 `CWK-<AREA>-<number>` <the rule, shortened> | Pass |",
		"\n| C1 <the constraint, shortened> | Pass |",
		"\n### Fix in this requirement\n",
		"\n- R2: #110 — <the reason in one line>\n",
		"\n### Needs a decision\n",
		"\n- F103-2: a new requirement issue — <the reason in one line>\n",
		"\n### No action\n",
		"\n- F102-1: <the reason in one line>\n",
		"\n### To accept\n",
		"write each item under \"Needs a decision\" into a new requirement issue or into the backlog",
		"write the line `Remaining item: <ID>` under \"Context\" when it fixes a remaining item",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("the template does not hold %q", want)
		}
	}
	for _, want := range []string{
		"Line n of \"Requirements\" is `R<n>`. Line n of \"Constraints\" is `C<n>`.",
		"Sort every remaining item into exactly one of the three groups",
		"Create every fix issue before you write the comment.",
		"At a later acceptance check of the same requirement issue, create no fix issue",
		"name the recommended place of each item in a few words: a new requirement issue, or the backlog",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the rules of the template do not say: %s", want)
		}
	}
	for _, unwanted := range []string{"### Proposed fixes", "### Left after this requirement", "### Constraints", "Do not create or change issues", "sub-issues are closed"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("the template still holds %q", unwanted)
		}
	}
}
