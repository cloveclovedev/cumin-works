package cuminmaintainer

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The skill drafts every section of the requirement issue template, asks
// before each action that GitHub records, and adds the ready label only after
// its own question (CWK-REQUIRE-002, CWK-REQUIRE-006).
func TestRequirementIssueSkill_DraftsTheTemplateAndAsksForTheReadyLabel(t *testing.T) {
	dir := filepath.Join("skills", "requirement-issue")
	text := readText(dir, "SKILL.md")

	// The sections are the headings "## " in the code block of the copy.
	var sections []string
	var inBlock bool
	for _, line := range strings.Split(readText(filepath.Join(dir, "templates"), "requirement-issue.md"), "\n") {
		switch {
		case strings.HasPrefix(line, "```"):
			inBlock = !inBlock
		case inBlock && strings.HasPrefix(line, "## "):
			sections = append(sections, strings.TrimPrefix(line, "## "))
		}
	}
	if len(sections) != 6 {
		t.Fatalf("the template holds the sections %q, want six", sections)
	}
	draft, ok := section(text, "The draft")
	if !ok {
		t.Fatal("SKILL.md lacks the section \"## The draft\"")
	}
	last := -1
	for _, s := range sections {
		at := strings.Index(draft, "\n| "+s+" | ")
		if at <= last {
			t.Errorf("the section \"## The draft\" has no row for %q, or the order differs from the template", s)
		}
		last = max(last, at)
	}
	if !strings.Contains(draft, "Write \"None\" under a section that has no content.") {
		t.Error("the section \"## The draft\" does not say to write \"None\" under an empty section")
	}

	ready, ok := section(text, "The ready label")
	if !ok {
		t.Fatal("SKILL.md lacks the section \"## The ready label\"")
	}
	for _, want := range []string{"Ask this question on its own", "No earlier answer covers this label.", "`session-start`"} {
		if !strings.Contains(ready, want) {
			t.Errorf("the section \"## The ready label\" lacks %q", want)
		}
	}

	commands, _ := section(text, "Commands")
	read, recorded, ok := strings.Cut(commands, "Recorded by GitHub, so ask first:")
	if !ok {
		t.Fatal("the section \"## Commands\" does not mark the commands that GitHub records")
	}
	for _, command := range []string{
		"`gh issue create --title <title> --label cumin/type/requirement --body-file <file>`",
		"`gh issue edit <number> --title <title>`",
		"`gh issue edit <number> --body-file <file>`",
		"`gh issue edit <number> --add-label cumin/status/ready`",
	} {
		if strings.Contains(read, command) || !strings.Contains(recorded, command) {
			t.Errorf("%s must stand only under the commands that GitHub records", command)
		}
	}
	for _, c := range skillCommands("requirement-issue", text) {
		if c.askedFirst {
			continue
		}
		reads := false
		for _, prefix := range []string{"cat ", "gh issue view ", "gh issue list ", "gh pr view ", "gh api repos/", "gh api --paginate repos/"} {
			reads = reads || strings.HasPrefix(c.text, prefix)
		}
		if !reads || regexp.MustCompile(` (-X|-f|-F)| (--method|--raw-field|--field|--input)\b`).MatchString(c.text) {
			t.Errorf("the command `%s` reads more than GitHub and the files of the plugin", c.text)
		}
	}
}

// Before the issue exists, the skill checks the draft against the copy of the
// sizing criteria in the plugin, looks for an open issue with the same
// content, and proposes the blocked-by issues, the milestone, and the
// assignee (CWK-REQUIRE-003, CWK-REQUIRE-004).
func TestRequirementIssueSkill_ChecksTheDraftBeforeItOpensTheIssue(t *testing.T) {
	text := readText(filepath.Join("skills", "requirement-issue"), "SKILL.md")

	// The skill reads the criteria only from the copy in the plugin.
	size, ok := section(text, "The size")
	if !ok {
		t.Fatal("SKILL.md lacks the section \"## The size\"")
	}
	const copyPath = "${CLAUDE_SKILL_DIR}/requirement-issue-sizing.md"
	if n := strings.Count(text, "requirement-issue-sizing.md"); n == 0 || n != strings.Count(text, copyPath) {
		t.Errorf("SKILL.md names the sizing criteria at a path other than %s", copyPath)
	}
	for _, unwanted := range []string{"criteria/", "requirement-sizing.md"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("SKILL.md names %q: the skill reads the criteria only from the copy in the plugin", unwanted)
		}
	}
	for _, want := range []string{
		"Read the criteria with `cat " + copyPath + "`.",
		"Read the criteria only from this copy.",
		"Check the draft against each criterion.",
		"When the answer to one of the criteria 1 to 7 is \"no\", the draft is over the criteria. Show the draft, and propose a split under it",
		"Open no issue before the Maintainer decides the split.",
	} {
		if !strings.Contains(size, want) {
			t.Errorf("the section \"## The size\" lacks %q", want)
		}
	}

	same, ok := section(text, "The same content")
	if !ok {
		t.Fatal("SKILL.md lacks the section \"## The same content\"")
	}
	for _, want := range []string{
		"`gh issue list --search <text> --state open --limit 100`",
		"Show each issue that the search found with its meaning",
	} {
		if !strings.Contains(same, want) {
			t.Errorf("the section \"## The same content\" lacks %q", want)
		}
	}

	proposals, ok := section(text, "The proposals")
	if !ok {
		t.Fatal("SKILL.md lacks the section \"## The proposals\"")
	}
	for _, want := range []string{"| Blocked by | ", "| Milestone | ", "| Assignee | ", "The Maintainer decides each one."} {
		if !strings.Contains(proposals, want) {
			t.Errorf("the section \"## The proposals\" lacks %q", want)
		}
	}

	// The steps check the size, then search for the same content, then
	// prepare the proposals, all before the step that opens the issue.
	steps, _ := section(text, "Steps")
	order := []string{"Check the size of the draft", "Look for an open issue with the same content", "Prepare the proposals", "Open the issue with `gh issue create`"}
	last := -1
	for _, want := range order {
		at := strings.Index(steps, want)
		if at <= last {
			t.Errorf("the steps lack %q, or it stands out of the order %q", want, order)
		}
		last = max(last, at)
	}
	if !strings.Contains(steps, "show the draft with the proposed split, and open no issue before the Maintainer decides") {
		t.Error("the step of the size does not stop before the issue when the draft is over the criteria")
	}

	// Each option that records a proposal stands only under the commands
	// that GitHub records, and every command of the text stands under
	// "## Commands".
	commands, _ := section(text, "Commands")
	read, recorded, _ := strings.Cut(commands, "Recorded by GitHub, so ask first:")
	for _, option := range []string{"`--blocked-by <numbers>`", "`--milestone <name>`", "`--assignee <login>`"} {
		if strings.Contains(read, option) || !strings.Contains(recorded, option) {
			t.Errorf("the option %s must stand only under the commands that GitHub records", option)
		}
	}
	for _, command := range []string{
		"- `cat " + copyPath + "`",
		"- `gh issue list --search <text> --state open --limit 100`",
		"- `gh issue list --label cumin/type/requirement --state open --limit 100`",
		"- `gh api --paginate repos/{owner}/{repo}/milestones`",
		"- `gh api --paginate repos/{owner}/{repo}/assignees`",
	} {
		if !strings.Contains(read, command) {
			t.Errorf("the commands under \"Read, without asking\" lack %q", command)
		}
	}
	for _, command := range regexp.MustCompile("`((?:gh|cat) [^`]+)`").FindAllStringSubmatch(text, -1) {
		if !strings.Contains(commands, "`"+command[1]) {
			t.Errorf("the section \"## Commands\" lacks %q", command[1])
		}
	}
}
