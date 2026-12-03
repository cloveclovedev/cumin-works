package cuminmaintainer

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The skill compares every sub-issue with the requirement issue: the rules
// that it meets, its risk label, and its "blocked by". It names each rule
// that no sub-issue meets (CWK-DECIDE-004). The report states the approach of
// the plan, lists only the sub-issues with a finding, and links to the plan
// for the rest, so that the whole report fits in 30 lines (CWK-DECIDE-003).
func TestPlanReviewSkill_ComparesEverySubIssueWithTheRequirementIssue(t *testing.T) {
	text := readText(filepath.Join("skills", "plan-review"), "SKILL.md")
	report, ok := section(text, "The report")
	if !ok {
		t.Fatal("SKILL.md lacks the section \"## The report\"")
	}
	for _, want := range []string{
		"The whole report keeps to the limit of 30 lines.",
		"1. The approach of the plan, in one or two sentences: how the work is split and ordered, and its main design choice.",
		"2. Each sub-issue with a finding, one item each: the issue with its meaning, and the finding with its source.",
		"3. One line for the rest: the numbers of the sub-issues with no finding, with a link to the comment `## Plan for approval`.",
		"| Rules | The rule of the requirement that the issue should meet and does not |",
		"| Risk | The label, and the row of the criteria that asks for another label |",
		"| Blocked by | The case of the check of the order, and the other issues |",
		"For each item of a sub-issue under \"What was checked\", what the Maintainer decides, in one line.",
		"That line also covers the finding of the order and the correction of the same sub-issues.",
		"When the items do not fit, group the findings of one kind in one item, and name the issues of the group.",
		"Do not drop a finding to fit the limit.",
		"Every sub-issue with the label `cumin/type/owner-task` gets an item",
		"Each rule under \"Requirements\" of the requirement issue that no sub-issue meets.",
		"Each finding of the check of the order.",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("the section \"## The report\" lacks %q", want)
		}
	}
	for _, unwanted := range []string{"one row for each sub-issue", "does not count for the limit of 30 lines"} {
		if strings.Contains(report, unwanted) {
			t.Errorf("the section \"## The report\" still holds %q: the report lists only the sub-issues with a finding", unwanted)
		}
	}
	if !strings.Contains(text, "Note each rule under \"Requirements\" that no sub-issue meets") {
		t.Error("the steps do not name each rule that no sub-issue meets")
	}
}

// The check of the order names the three cases of a wrong "blocked by".
func TestPlanReviewSkill_ChecksTheOrderForTheThreeCases(t *testing.T) {
	text := readText(filepath.Join("skills", "plan-review"), "SKILL.md")
	if !strings.Contains(text, "Check the order of the sub-issues, as \"The check of the order\" says.") {
		t.Error("no step runs the check of the order")
	}
	order, ok := section(text, "The check of the order")
	if !ok {
		t.Fatal("SKILL.md lacks the section \"## The check of the order\"")
	}
	for _, want := range []string{
		"| A missing \"blocked by\" | A sub-issue that needs the work of another sub-issue, with no \"blocked by\" on it",
		"| A circle | Sub-issues that block each other",
		"| An unneeded \"blocked by\" | A \"blocked by\" that the work does not need.",
		"It goes into the instruction to the Planner.",
	} {
		if !strings.Contains(order, want) {
			t.Errorf("the section \"## The check of the order\" lacks %q", want)
		}
	}
}

// When the plan should change, the skill shows an English draft of the
// instruction to the Planner, and asks before the comment and again before
// the label on the requirement issue.
func TestPlanReviewSkill_ShowsTheDraftOfTheInstructionAndAsksTwice(t *testing.T) {
	text := readText(filepath.Join("skills", "plan-review"), "SKILL.md")
	draft, ok := section(text, "The instruction to the Planner")
	if !ok {
		t.Fatal("SKILL.md lacks the section \"## The instruction to the Planner\"")
	}
	for _, want := range []string{
		"The draft is an English comment for the requirement issue.",
		"one list item for each change: the change, with the issue number and its meaning, and the reason in one line",
		"Show the draft after the report, before any question.",
		"Ask before the comment",
		"`gh issue comment <number> --body-file <file>` on the requirement issue",
		"ask again before `gh issue edit <number> --add-label cumin/status/ready` on the requirement issue",
		"the answer for the comment does not cover it",
		"When the account of the session is not the Issue Owner, offer neither the comment nor the label.",
		"Option C excludes the corrections and the labels of the sub-issues.",
		"| A removed issue, a split of an issue, or a removed \"blocked by\" (an unneeded one, or one that breaks a circle) | The Maintainer, by hand.",
		"`roles/planner.md`, \"What you read\"",
	} {
		if !strings.Contains(draft, want) {
			t.Errorf("the section \"## The instruction to the Planner\" lacks %q", want)
		}
	}
	drafts := strings.Index(text, "Draft the instruction to the Planner when a check found that the plan itself should change")
	reports := strings.Index(text, "Report in the form under \"The report for a decision\"")
	if drafts < 0 || reports < 0 || drafts > reports {
		t.Error("no step drafts the instruction to the Planner before the step of the report")
	}

	// The comment stands only under the commands that GitHub records.
	commands, _ := section(text, "Commands")
	read, recorded, ok := strings.Cut(commands, "Recorded by GitHub, so ask first:")
	if !ok {
		t.Fatal("the section \"## Commands\" does not mark the commands that GitHub records")
	}
	for _, command := range []string{"gh issue comment", "gh issue edit"} {
		if strings.Contains(read, command) || !strings.Contains(recorded, command) {
			t.Errorf("%q must stand only under the commands that GitHub records", command)
		}
	}
	if !strings.Contains(recorded, "- `gh issue comment <number> --body-file <file>`") {
		t.Error("the commands that GitHub records lack the comment of the instruction")
	}
	// Every command in the text of the skill stands under "## Commands".
	for _, command := range regexp.MustCompile("`(gh [^`]+)`").FindAllStringSubmatch(text, -1) {
		if !strings.Contains(commands, "- `"+command[1]+"`") {
			t.Errorf("the section \"## Commands\" lacks %q", command[1])
		}
	}

	// The guide names the skill in the rule of the comment.
	guide := readText(filepath.Join("..", ".."), guidePath)
	if !regexp.MustCompile("(?m)^\\| `Bash\\(gh issue comment \\*\\)` \\| GitHub \\| .*`plan-review`").MatchString(guide) {
		t.Error("the rule `Bash(gh issue comment *)` of the guide does not name the skill `plan-review`")
	}
}
