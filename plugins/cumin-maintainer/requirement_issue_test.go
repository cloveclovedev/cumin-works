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
		// The skill also reads the default branch and the state of the
		// clone before it writes a change of the requirement documents.
		for _, prefix := range []string{"cat ", "gh issue view ", "gh issue list ", "gh pr view ", "gh repo view ", "gh api repos/", "gh api --paginate repos/", "git status "} {
			reads = reads || strings.HasPrefix(c.text, prefix)
		}
		if !reads || regexp.MustCompile(` (-X|-f|-F)| (--method|--raw-field|--field|--input)\b`).MatchString(c.text) {
			t.Errorf("the command `%s` reads more than GitHub, the clone, and the files of the plugin", c.text)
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

// When the need changes a requirement, the skill opens the pull request of
// the requirement documents before the issue, with the content that the
// Maintainer agreed to. The issue links to that pull request with the changed
// IDs, and the ready label waits for its merge (CWK-REQUIRE-001,
// CWK-REQUIRE-002, CWK-REQUIRE-006).
func TestRequirementIssueSkill_ChangesTheRequirementDocumentsBeforeTheIssue(t *testing.T) {
	text := readText(filepath.Join("skills", "requirement-issue"), "SKILL.md")

	steps, _ := section(text, "Steps")
	order := []string{"Find the requirement documents", "open the pull request of the documents before the draft of the issue, one for each topic", "Draft the title and every section", "Open the issue with `gh issue create`"}
	last := -1
	for _, want := range order {
		at := strings.Index(steps, want)
		if at <= last {
			t.Errorf("the steps lack %q, or it stands out of the order %q", want, order)
		}
		last = max(last, at)
	}

	documents, ok := section(text, "The requirement documents")
	if !ok {
		t.Fatal("SKILL.md lacks the section \"## The requirement documents\"")
	}
	for _, want := range []string{
		"When the repository has no requirement documents, say so, and go to the draft.",
		"When the need changes no requirement, say so",
		"Commit nothing before the Maintainer agrees to the content.",
		"When the Maintainer rejects the change, ask before you restore the changed files with `git restore <files>`",
		"Keep one topic in one pull request.",
		"propose one pull request for each topic, and repeat these steps for each one",
		"One answer allows one action.",
		"as the instructions of the repository and its pull request template say",
		"write one line for each pull request: the link to the pull request, and the IDs of the changed requirements",
		"When the requirements have no ID, write only the links, and name no ID.",
	} {
		if !strings.Contains(documents, want) {
			t.Errorf("the section \"## The requirement documents\" lacks %q", want)
		}
	}

	// The session checks the clone and starts the branch from the updated
	// default branch before it writes the change, and asks before each
	// action that GitHub records, in this order.
	order = []string{"`git status --short`", "`git fetch origin`", "`git switch -c <branch> origin/<default branch>`", "Write the change on that branch", "Show the changed text to the Maintainer.", "the commit, the push, the pull request"}
	last = -1
	for _, want := range order {
		at := strings.Index(documents, want)
		if at <= last {
			t.Errorf("the section \"## The requirement documents\" lacks %q, or it stands out of the order %q", want, order)
		}
		last = max(last, at)
	}

	// The skill reads the state of the pull request before the question of
	// the ready label, and asks only after the merge.
	ready, _ := section(text, "The ready label")
	order = []string{"read the state of each one with `gh pr view <number> --json state,mergedAt`", "Ask the question only when the state of every linked pull request is `MERGED`.", "say that the issue waits for the merge of that pull request, and ask nothing", "Ask this question on its own"}
	last = -1
	for _, want := range order {
		at := strings.Index(ready, want)
		if at <= last {
			t.Errorf("the section \"## The ready label\" lacks %q, or it stands out of the order %q", want, order)
		}
		last = max(last, at)
	}

	// The branch, the commit, the push, and the pull request each stand on
	// their own line, only under the commands that GitHub records.
	commands, _ := section(text, "Commands")
	read, recorded, _ := strings.Cut(commands, "Recorded by GitHub, so ask first:")
	lines := map[int]string{}
	for _, command := range []string{"`git fetch origin`", "`git switch -c <branch> origin/<default branch>`", "`git restore <files>`", "`git commit -m <message>`", "`git push -u origin <branch>`", "`gh pr create --title <title> --body-file <file>`"} {
		if strings.Contains(read, command) || !strings.Contains(recorded, command) {
			t.Errorf("%s must stand only under the commands that GitHub records", command)
			continue
		}
		for n, line := range strings.Split(recorded, "\n") {
			if strings.HasPrefix(line, "- ") && strings.Contains(line, command) {
				if other, ok := lines[n]; ok {
					t.Errorf("%s and %s stand on one line: one answer allows one action", other, command)
				}
				lines[n] = command
			}
		}
	}
	for _, command := range []string{"- `gh pr view <number> --json state,mergedAt`", "- `gh repo view --json defaultBranchRef`", "- `git status --short`"} {
		if !strings.Contains(read, command) {
			t.Errorf("the commands under \"Read, without asking\" lack %q", command)
		}
	}

	// The guide lists the skill for the rule of each of these commands.
	guide := readText(filepath.Join("..", ".."), guidePath)
	for _, rule := range []string{"`Bash(gh repo view *)`", "`Bash(git status *)`", "`Bash(git fetch origin)`", "`Bash(git switch -c *)`", "`Bash(git restore *)`", "`Bash(git add *)`", "`Bash(git commit *)`", "`Bash(git push -u origin *)`", "`Bash(gh pr create *)`"} {
		var rows []string
		for _, line := range strings.Split(guide, "\n") {
			if strings.HasPrefix(line, "| "+rule+" | ") {
				rows = append(rows, line)
			}
		}
		if len(rows) != 1 || !strings.Contains(rows[0], "`requirement-issue`") {
			t.Errorf("the guide holds %d rows for the rule %s, want one row that names `requirement-issue`", len(rows), rule)
		}
	}
}

// A section outside "## Steps" names a step by its text, never by its
// number: a new step changes the numbers of the steps after it.
func TestRequirementIssueSkill_NamesNoStepByItsNumber(t *testing.T) {
	text := readText(filepath.Join("skills", "requirement-issue"), "SKILL.md")
	steps, _ := section(text, "Steps")
	rest := strings.Replace(text, steps, "", 1)
	if found := regexp.MustCompile(`(?i)\bsteps? [0-9]+`).FindAllString(rest, -1); len(found) > 0 {
		t.Errorf("SKILL.md names steps by their numbers outside \"## Steps\": %q", found)
	}
}
