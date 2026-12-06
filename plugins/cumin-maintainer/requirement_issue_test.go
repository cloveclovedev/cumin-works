package cuminmaintainer

import (
	"path/filepath"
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
		if !c.askedFirst && !strings.HasPrefix(c.text, "cat ") && !strings.HasPrefix(c.text, "gh issue view ") && !strings.HasPrefix(c.text, "gh pr view ") {
			t.Errorf("the command `%s` reads more than GitHub and the files of the plugin", c.text)
		}
	}
}
