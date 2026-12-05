package cuminmaintainer

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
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
		"each rule under \"Requirements\" of the requirement issue that no sub-issue meets",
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

// The skill reads the risk criteria of the repository on GitHub, then the
// copy of the built-in criteria in the plugin (CWK-DECIDE-004, CWK-AGENT-009).
// A Maintainer has no Host settings file and no checkout of cumin, so the
// skill names neither. The first path is the one that cumin reads, the
// constant CuminRiskCriteriaPath of internal/platform/github.
func TestPlanReviewSkill_ReadsTheRiskCriteriaFromGitHubThenFromThePlugin(t *testing.T) {
	text := readText(filepath.Join("skills", "plan-review"), "SKILL.md")
	criteria, ok := section(text, "The risk criteria")
	if !ok {
		t.Fatal("SKILL.md lacks the section \"## The risk criteria\"")
	}
	repository := strings.Index(criteria, "1. `.cumin/risk-criteria.md` on the default branch of the repository")
	plugin := strings.Index(criteria, "2. `${CLAUDE_SKILL_DIR}/risk-criteria.md`")
	if repository < 0 || plugin < 0 || repository > plugin {
		t.Error("the section \"## The risk criteria\" does not name `.cumin/risk-criteria.md` first and `${CLAUDE_SKILL_DIR}/risk-criteria.md` second")
	}
	if strings.Count(criteria, "\n3. ") > 0 {
		t.Error("the section \"## The risk criteria\" names more than two sources")
	}
	for _, want := range []string{
		"A \"Not Found\" answer of GitHub (HTTP 404) means that the repository has no criteria.",
		"After any other failed read of the first source, say so with the error, and check no risk label.",
		"A first source that holds only white space, or that is not text, is an error of the settings of the repository. Write it under \"Concerns\"",
		"When the first source answered \"Not Found\" and the session cannot read the second source, ask the Maintainer for the criteria.",
	} {
		if !strings.Contains(criteria, want) {
			t.Errorf("the section \"## The risk criteria\" lacks %q", want)
		}
	}
	for _, unwanted := range []string{"Host settings file", "settings file", "~/.config/cumin/", "config.toml", "checkout of cumin"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("SKILL.md names %q: a Maintainer has no file of the Host and no checkout of cumin", unwanted)
		}
	}

	// Both reads stand under the commands that the session runs without
	// asking.
	commands, _ := section(text, "Commands")
	read, _, _ := strings.Cut(commands, "Recorded by GitHub, so ask first:")
	for _, command := range []string{
		"- `gh api repos/{owner}/{repo}/contents/.cumin/risk-criteria.md -H \"Accept: application/vnd.github.raw\"`",
		"- `cat ${CLAUDE_SKILL_DIR}/risk-criteria.md`",
	} {
		if !strings.Contains(read, command) {
			t.Errorf("the commands under \"Read, without asking\" lack %q", command)
		}
	}
}

// CWK-DECIDE-004 asks for no check of the time limit of an agent run, so the
// skill holds no step, no section, no kind of finding, and no command for it.
func TestPlanReviewSkill_HoldsNoCheckOfTheTimeLimit(t *testing.T) {
	text := readText(filepath.Join("skills", "plan-review"), "SKILL.md")
	if _, ok := section(text, "The time limit"); ok {
		t.Error("SKILL.md holds the section \"## The time limit\"")
	}
	for _, unwanted := range []string{"time limit", "time_limit", "| Time limit |", "grep -n -E '^\\[roles\\."} {
		if strings.Contains(strings.ToLower(text), strings.ToLower(unwanted)) {
			t.Errorf("SKILL.md holds %q: the skill checks no time limit", unwanted)
		}
	}
	if !strings.Contains(text, "This skill checks the plan in six fixed checks") {
		t.Error("SKILL.md does not name the six checks")
	}
	// The steps are numbered without a gap: a removed step leaves none.
	steps, _ := section(text, "Steps")
	numbers := map[string]int{}
	for i, line := range regexp.MustCompile(`(?m)^([0-9]+)\. (.*)$`).FindAllStringSubmatch(steps, -1) {
		if line[1] != strconv.Itoa(i+1) {
			t.Errorf("step %d has the number %s", i+1, line[1])
		}
		for _, start := range []string{"Check each rule", "Check the rows of the requirement documents"} {
			if strings.HasPrefix(line[2], start) {
				numbers[start] = i + 1
			}
		}
	}
	// Every reference to a step points to the step that it means.
	for _, want := range []string{
		fmt.Sprintf("| The rows that step %d read |", numbers["Check the rows of the requirement documents"]),
		fmt.Sprintf("names the checks of steps %d to %d that found nothing", numbers["Check each rule"], numbers["Check the rows of the requirement documents"]),
	} {
		if !strings.Contains(text, want) {
			t.Errorf("SKILL.md lacks %q: a reference to a step points to another step", want)
		}
	}
}
