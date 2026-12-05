package cuminmaintainer

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// This file tests the skill session-start: it lists the waiting decisions
// from GitHub only, through its script, at the start and on request
// (CWK-DECIDE-001).

// The skill names only the script and `date -u` under "Read, without
// asking", names neither the command nor the files of the account that runs
// cumin, and asks first for no command.
func TestSessionStartSkill_ListsTheWaitingDecisionsFromGitHubOnly(t *testing.T) {
	text := readText(filepath.Join("skills", startSkill), "SKILL.md")
	for _, banned := range []string{"cumin status", "monitor.json", ".local/state/cumin/"} {
		if strings.Contains(text, banned) {
			t.Errorf("SKILL.md names %q, which belongs to the account that runs cumin", banned)
		}
	}
	// The skills hand-over and host are removed: no note and no health
	// of the Host.
	for _, banned := range []string{"hand-over", "skill `host`"} {
		if strings.Contains(text, banned) {
			t.Errorf("SKILL.md names %q, which the plugin no longer has", banned)
		}
	}
	commands := skillCommands(startSkill, text)
	want := []string{pluginDirectory + "/skills/" + startSkill + "/list-waiting.sh", "date -u"}
	var got []string
	for _, c := range commands {
		got = append(got, c.text)
		// A command that the skill asks first is a command that GitHub
		// records or that changes the Host.
		if c.askedFirst {
			t.Errorf("the section \"Commands\" asks before `%s`: the skill runs no command that GitHub records", c.text)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("the section \"Commands\" names %q, want only %q under \"Read, without asking\"", got, want)
	}
	list, _ := section(text, "Commands")
	if strings.Contains(list, "Recorded by GitHub") {
		t.Errorf("the section \"Commands\" holds a group of commands that GitHub records:\n%s", list)
	}
}

// The skill shows the tree with the meaning, the state, and the waiting time
// of each entry, at the start and on request.
func TestSessionStartSkill_ShowsTheTreeAtTheStartAndOnRequest(t *testing.T) {
	text := readText(filepath.Join("skills", startSkill), "SKILL.md")
	for _, want := range []string{
		"1. Run `${CLAUDE_SKILL_DIR}/list-waiting.sh` once",
		"Show the tree at the start, and again each time that the Maintainer asks for the list.",
		"On request, run the script and `date -u`, and show the tree only: skip the question at the start.",
		"| A short meaning |",
		"| The state |",
		"| The waiting time | Only for an entry with `<- waits: <kind>`: the time now minus its `waiting since`",
		"Empty output never means \"nothing waits\".",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("SKILL.md lacks %q", want)
		}
	}
	keys, _ := frontMatter(text)
	if !strings.Contains(keys["description"], "on request") {
		t.Errorf("the description of the skill does not say that the skill lists on request: %q", keys["description"])
	}
	if _, ok := section(text, "The list of the waiting decisions"); !ok {
		t.Error("SKILL.md lacks the section \"## The list of the waiting decisions\"")
	}
}
