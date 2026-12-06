// Package cuminmaintainer holds the plugin of Claude Code for the session of
// a Maintainer or the Operator, and a test of the form of its files.
package cuminmaintainer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The names of the plugin and of the marketplace are part of the install
// command in docs/ja/operations/maintainer-skills.md.
const (
	pluginName      = "cumin-maintainer"
	marketplaceName = "cumin-works"
)

// descriptionLimit is the length after which Claude Code cuts the description
// of a skill in its listing ("Extend Claude with skills", read 2026-10-09).
const descriptionLimit = 1536

// organizationFacts match a fact of one Organization: the name of an
// Organization or of its product, a repository, an App, a person, or the
// number of an issue. A placeholder such as <owner>/<repository> or
// {owner}/{repo} matches none of them.
//
// A copy of a template of cumin holds the numbers of example issues, as its
// source does: inTemplates marks the facts that such a copy may hold.
var organizationFacts = []struct {
	what        string
	pattern     *regexp.Regexp
	inTemplates bool
}{
	{"the name of an Organization", regexp.MustCompile(`(?i)cloveclove|peppercheck`), false},
	{"a repository", regexp.MustCompile(`(?i)github\.com[/:][a-z0-9][a-z0-9-]*/[a-z0-9._-]+`), false},
	{"an issue of a repository", regexp.MustCompile(`(?i)\b[a-z0-9][a-z0-9-]*/[a-z0-9._-]+#[0-9]+`), false},
	{"the number of an issue", regexp.MustCompile(`(^|[\s(])#[0-9]+\b`), true},
	{"an App", regexp.MustCompile(`(?i)\[bot\]`), false},
	{"a person", regexp.MustCompile(`(^|[\s(])@[A-Za-z0-9][A-Za-z0-9-]*`), false},
}

// hostTexts name a command or a file of the account that runs cumin. A
// Maintainer works with another account, and the installed plugin holds no
// checkout of cumin.
var hostTexts = []string{"cumin status", "~/.config/cumin/", "~/.local/state/cumin/", "checkout of cumin"}

// templateRead matches a template that the text of a skill names. The skill
// reads it from its own directory, so the path is relative to that directory.
var templateRead = regexp.MustCompile(`\btemplates/([A-Za-z0-9._-]+\.md)`)

// checkTemplateReads returns one problem for each template that the text of
// a skill names and that the directory of the skill holds no copy of.
func checkTemplateReads(dir, name, text string) []string {
	var problems []string
	seen := map[string]bool{}
	for _, m := range templateRead.FindAllStringSubmatch(text, -1) {
		if seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		rel := filepath.Join("skills", name, "templates", m[1])
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			problems = append(problems, fmt.Sprintf("skills/%s/SKILL.md names templates/%s, but %s is missing: copy the template of the repository", name, m[1], rel))
		}
	}
	return problems
}

// section returns the text under the heading "## <title>" of a Markdown
// text, up to the next heading of the same level, and whether the heading
// exists. A "## " line inside a code block ends the section too: a skill
// keeps such lines out of these two sections.
func section(text, title string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != "## "+title {
			continue
		}
		end := len(lines)
		for j := i + 1; j < len(lines); j++ {
			if strings.HasPrefix(lines[j], "## ") {
				end = j
				break
			}
		}
		return strings.TrimSpace(strings.Join(lines[i+1:end], "\n")), true
	}
	return "", false
}

// frontMatter returns the keys of the front matter of a skill: the lines
// "key: value" between the first line "---" and the next one. Claude Code
// reads the front matter only when "---" is the first line of the file.
func frontMatter(text string) (map[string]string, bool) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if lines[0] != "---" {
		return nil, false
	}
	keys := map[string]string{}
	for _, line := range lines[1:] {
		if line == "---" {
			return keys, true
		}
		if key, value, ok := strings.Cut(line, ":"); ok {
			keys[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	return nil, false
}

// The skills that prepare a decision of a Maintainer copy report.md under one
// section, as every skill copies rules.md.
const reportSection = "The report for a decision"

var reportSkills = map[string]bool{
	"plan-review":          true,
	"merge-decision":       true,
	"decision-request":     true,
	"acceptance-leftovers": true,
}

// reportParts returns the parts of the report, in their order: the lines
// "### <part>" in the code blocks of report.md.
func reportParts(report string) []string {
	var parts []string
	var inBlock bool
	for _, line := range strings.Split(report, "\n") {
		switch {
		case strings.HasPrefix(line, "```"):
			inBlock = !inBlock
		case inBlock && strings.HasPrefix(line, "### "):
			parts = append(parts, strings.TrimPrefix(line, "### "))
		}
	}
	return parts
}

// checkReport returns the problems of the report for a decision in one
// SKILL.md. A skill of reportSkills holds the section with the text of
// report.md, and one row of a table for each part outside that section: what
// its kind writes under the part. Another skill may hold the section too, with
// the same text.
func checkReport(rel, name, text, report string, parts []string) []string {
	// section returns LF line ends, so the copy is removed only from a text
	// with LF line ends.
	text = strings.ReplaceAll(text, "\r\n", "\n")
	got, ok := section(text, reportSection)
	switch {
	case !ok && reportSkills[name]:
		return []string{fmt.Sprintf("%s: the section \"## %s\" is missing", rel, reportSection)}
	case !ok:
		return nil
	case got != report:
		return []string{fmt.Sprintf("%s: the section \"## %s\" differs from report.md: copy the text below the title of report.md", rel, reportSection)}
	case !reportSkills[name]:
		return nil
	}
	rest := strings.Replace(text, got, "", 1)
	last := -1
	for _, part := range parts {
		at := strings.Index(rest, "\n| "+part+" | ")
		if at <= last {
			return []string{fmt.Sprintf("%s: no row of a table says what the skill writes under the part %q of the report, or the order of the rows differs from report.md", rel, part)}
		}
		last = at
	}
	return nil
}

// checkSkill returns the problems of one SKILL.md. rules is the text that the
// section "Rules of the session" must hold, and report the text of the report
// for a decision with its parts.
func checkSkill(rel, name, text, rules, report string, parts []string) []string {
	var problems []string
	keys, ok := frontMatter(text)
	switch {
	case !ok:
		problems = append(problems, fmt.Sprintf("%s: the file must start with a front matter between two lines \"---\"", rel))
	default:
		if keys["name"] != name {
			problems = append(problems, fmt.Sprintf("%s: the front matter must hold \"name: %s\", the name of the directory", rel, name))
		}
		// ">" and "|" start a text of several lines in YAML, which this check
		// cannot measure.
		if d := keys["description"]; d == "" || len(d) > descriptionLimit || strings.HasPrefix(d, ">") || strings.HasPrefix(d, "|") {
			problems = append(problems, fmt.Sprintf("%s: the front matter must hold a description of 1 to %d characters on one line", rel, descriptionLimit))
		}
	}
	got, ok := section(text, "Rules of the session")
	switch {
	case !ok:
		problems = append(problems, fmt.Sprintf("%s: the section \"## Rules of the session\" is missing", rel))
	case got != rules:
		problems = append(problems, fmt.Sprintf("%s: the section \"## Rules of the session\" differs from rules.md: copy the text below the title of rules.md", rel))
	}
	commands, ok := section(text, "Commands")
	switch {
	case !ok:
		problems = append(problems, fmt.Sprintf("%s: the section \"## Commands\" is missing", rel))
	case !strings.Contains(commands, "`"):
		problems = append(problems, fmt.Sprintf("%s: the section \"## Commands\" names no command in backticks", rel))
	}
	return append(problems, checkReport(rel, name, text, report, parts)...)
}

// startSkill is the skill that lists the waiting decisions at the start of
// a session.
const startSkill = "session-start"

// checkPlugin returns one problem for each broken rule of the plugin under
// root/plugins/cumin-maintainer and of the marketplace file of root:
//   - the marketplace lists the plugin under its name, with a relative source;
//   - every skill has a front matter, the rules of the session as rules.md
//     has them, and the commands that it runs;
//   - the skills of a decision hold the report for a decision as report.md
//     has it, and say what they write under each of its parts;
//   - every template that a skill names has a copy in the directory of the
//     skill;
//   - no file of the plugin holds a fact of one Organization, or names a
//     command or a file of the account that runs cumin.
func checkPlugin(root string) ([]string, error) {
	var problems []string
	dir := filepath.Join(root, "plugins", pluginName)

	var manifest struct {
		Name string `json:"name"`
	}
	if err := readJSON(filepath.Join(dir, ".claude-plugin", "plugin.json"), &manifest); err != nil {
		return nil, err
	}
	if manifest.Name != pluginName {
		problems = append(problems, fmt.Sprintf("plugin.json: name = %q, want %q", manifest.Name, pluginName))
	}
	var marketplace struct {
		Name    string `json:"name"`
		Plugins []struct {
			Name   string `json:"name"`
			Source any    `json:"source"`
		} `json:"plugins"`
	}
	if err := readJSON(filepath.Join(root, ".claude-plugin", "marketplace.json"), &marketplace); err != nil {
		return nil, err
	}
	if marketplace.Name != marketplaceName {
		problems = append(problems, fmt.Sprintf("marketplace.json: name = %q, want %q", marketplace.Name, marketplaceName))
	}
	// A relative source is a path from the root of the marketplace, the
	// directory that holds .claude-plugin/ ("Create a marketplace").
	source := "./plugins/" + pluginName
	if len(marketplace.Plugins) != 1 || marketplace.Plugins[0].Name != pluginName || marketplace.Plugins[0].Source != source {
		problems = append(problems, fmt.Sprintf("marketplace.json: plugins must hold one entry with the name %q and the source %q", pluginName, source))
	}

	title, rules, ok := strings.Cut(strings.ReplaceAll(readText(dir, "rules.md"), "\r\n", "\n"), "\n")
	if !ok || title != "# Rules of the session" {
		return nil, errors.New("rules.md must start with the line \"# Rules of the session\"")
	}
	rules = strings.TrimSpace(rules)
	if strings.Contains(rules, "\n## ") {
		problems = append(problems, "rules.md: a heading \"## \" would end the section of a skill: use \"### \"")
	}
	title, report, ok := strings.Cut(strings.ReplaceAll(readText(dir, "report.md"), "\r\n", "\n"), "\n")
	if !ok || title != "# "+reportSection {
		return nil, errors.New("report.md must start with the line \"# " + reportSection + "\"")
	}
	report = strings.TrimSpace(report)
	if strings.Contains(report, "\n## ") {
		problems = append(problems, "report.md: a heading \"## \" would end the section of a skill: use \"### \"")
	}
	parts := reportParts(report)
	if len(parts) == 0 {
		problems = append(problems, "report.md: no code block lists a part \"### <part>\" of the report")
	}

	skills, err := os.ReadDir(filepath.Join(dir, "skills"))
	if err != nil {
		return nil, err
	}
	var count int
	for _, skill := range skills {
		if !skill.IsDir() {
			continue
		}
		count++
		rel := filepath.Join("skills", skill.Name(), "SKILL.md")
		text, err := os.ReadFile(filepath.Join(dir, rel))
		if errors.Is(err, fs.ErrNotExist) {
			problems = append(problems, fmt.Sprintf("%s is missing", rel))
			continue
		}
		if err != nil {
			return nil, err
		}
		problems = append(problems, checkSkill(rel, skill.Name(), string(text), rules, report, parts)...)
		problems = append(problems, checkTemplateReads(dir, skill.Name(), string(text))...)
	}
	if count == 0 {
		return nil, errors.New("found no skill under skills/")
	}

	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		// This file names the facts that it looks for, and it is not a file
		// that a session reads.
		if err != nil || d.IsDir() || strings.HasSuffix(path, "_test.go") {
			return err
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		template := isTemplateCopy(rel)
		for n, line := range strings.Split(string(text), "\n") {
			for _, host := range hostTexts {
				switch {
				case !strings.Contains(line, host):
				case template:
					// The copy equals its source, so only a change of the
					// template of the repository removes the text.
					problems = append(problems, fmt.Sprintf("%s:%d names %q: a template that the plugin copies names no command or file of the account that runs cumin: change templates/%s, then copy it again", rel, n+1, host, filepath.Base(rel)))
				default:
					problems = append(problems, fmt.Sprintf("%s:%d names %q: a file of the plugin names no command or file of the account that runs cumin", rel, n+1, host))
				}
			}
			for _, fact := range organizationFacts {
				if template && fact.inTemplates {
					continue
				}
				if found := fact.pattern.FindString(line); found != "" {
					problems = append(problems, fmt.Sprintf("%s:%d holds %s (%q): a file of the plugin holds no fact of one Organization", rel, n+1, fact.what, strings.TrimSpace(found)))
				}
			}
		}
		return nil
	})
	return problems, err
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// readText returns the text of a file of the plugin, or "" when it cannot be
// read: the caller reports the missing first line.
func readText(dir, name string) string {
	data, _ := os.ReadFile(filepath.Join(dir, name))
	return string(data)
}

// TestPlugin_EverySkillFollowsTheForm checks the committed plugin.
func TestPlugin_EverySkillFollowsTheForm(t *testing.T) {
	problems, err := checkPlugin(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Error(p)
	}
}

// pluginCopies maps a file of the plugin to the file of the repository that
// it copies, both from the top of the repository. A skill reads the copy:
// the installed plugin holds only its own directory.
var pluginCopies = map[string]string{
	filepath.Join("plugins", pluginName, "skills", "plan-review", "risk-criteria.md"):                  filepath.Join("disciplines", "software-engineering", "risk-criteria.md"),
	filepath.Join("plugins", pluginName, "skills", "requirement-issue", "requirement-issue-sizing.md"): filepath.Join("criteria", "requirement-issue-sizing.md"),
}

// isTemplateCopy reports whether a path from the directory of the plugin is
// a copy of a template: skills/<skill>/templates/<file>, where the name of
// the file does not start with ".". A file that starts with "." is a file of
// the system, such as .DS_Store of macOS.
func isTemplateCopy(rel string) bool {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	return len(parts) == 4 && parts[0] == "skills" && parts[2] == "templates" && !strings.HasPrefix(parts[3], ".")
}

// templateCopies returns the copies of the templates of cumin under root:
// each regular file that isTemplateCopy takes, mapped to the template of the
// same name under templates/ of the repository.
func templateCopies(root string) (map[string]string, error) {
	dir := filepath.Join("plugins", pluginName)
	paths, err := filepath.Glob(filepath.Join(root, dir, "skills", "*", "templates", "*"))
	if err != nil {
		return nil, err
	}
	copies := map[string]string{}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(filepath.Join(root, dir), path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || !isTemplateCopy(rel) {
			continue
		}
		copies[filepath.Join(dir, rel)] = filepath.Join("templates", filepath.Base(path))
	}
	return copies, nil
}

// checkCopies returns one problem for each copy of copies under root that
// differs from its source by one byte or more.
func checkCopies(root string, copies map[string]string) ([]string, error) {
	var problems []string
	for _, copyPath := range slices.Sorted(maps.Keys(copies)) {
		source := copies[copyPath]
		want, err := os.ReadFile(filepath.Join(root, source))
		if err != nil {
			return nil, err
		}
		got, err := os.ReadFile(filepath.Join(root, copyPath))
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(got, want) {
			problems = append(problems, fmt.Sprintf("%s differs from %s: copy the file again", copyPath, source))
		}
	}
	return problems, nil
}

// TestPlugin_CopiesAreTheSameAsTheirSources checks the committed copies:
// the copies in pluginCopies, and every copy of a template.
func TestPlugin_CopiesAreTheSameAsTheirSources(t *testing.T) {
	root := filepath.Join("..", "..")
	copies, err := templateCopies(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(copies) == 0 {
		t.Fatal("found no copy of a template under a directory templates/ of a skill")
	}
	maps.Copy(copies, pluginCopies)
	problems, err := checkCopies(root, copies)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Error(p)
	}
}

// TestCheckCopies_FindsADifferenceOfOneByte proves that the check fails when
// a copy differs from its source by one byte, also by a line end only.
func TestCheckCopies_FindsADifferenceOfOneByte(t *testing.T) {
	const source = "# Risk criteria\n\n| Risk | Criteria |\n"
	tests := []struct {
		name, copy  string
		wantProblem bool
	}{
		{"the same text", source, false},
		{"one changed byte", strings.Replace(source, "Risk |", "Risk!|", 1), true},
		{"one more byte", source + "\n", true},
		{"one byte less", strings.TrimSuffix(source, "\n"), true},
		{"a CRLF line end", strings.Replace(source, "\n", "\r\n", 1), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for path, text := range map[string]string{"source.md": source, filepath.Join("plugin", "copy.md"): tt.copy} {
				full := filepath.Join(root, path)
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			problems, err := checkCopies(root, map[string]string{filepath.Join("plugin", "copy.md"): "source.md"})
			if err != nil {
				t.Fatal(err)
			}
			if got := len(problems) > 0; got != tt.wantProblem {
				t.Errorf("problems = %q, want a problem: %v", problems, tt.wantProblem)
			}
		})
	}
}

// TestTemplateCopies_FindsADifferenceOfOneByte proves that every file under
// a directory templates/ of a skill is compared with the template of the
// repository, and that a difference of one byte fails. A file that starts
// with "." and a directory are not copies.
func TestTemplateCopies_FindsADifferenceOfOneByte(t *testing.T) {
	const source = "## Decision needed: <question>\n\nWork stopped: #42\n"
	tests := []struct {
		name, copy  string
		wantProblem bool
	}{
		{"the same text", source, false},
		{"one changed byte", strings.Replace(source, "#42", "#43", 1), true},
		{"one more byte", source + "\n", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			copyPath := filepath.Join("plugins", pluginName, "skills", "good", "templates", "decision-request.md")
			// A file of the system and a directory are not copies.
			skillTemplates := filepath.Join("plugins", pluginName, "skills", "good", "templates")
			for path, text := range map[string]string{
				filepath.Join("templates", "decision-request.md"): source,
				copyPath: tt.copy,
				filepath.Join(skillTemplates, ".DS_Store"):       "\x00\x01",
				filepath.Join(skillTemplates, "old", "notes.md"): "Notes.\n",
			} {
				full := filepath.Join(root, path)
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			copies, err := templateCopies(root)
			if err != nil {
				t.Fatal(err)
			}
			if want := filepath.Join("templates", "decision-request.md"); len(copies) != 1 || copies[copyPath] != want {
				t.Fatalf("copies = %q, want %q mapped to %q", copies, copyPath, want)
			}
			problems, err := checkCopies(root, copies)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(problems) > 0; got != tt.wantProblem {
				t.Errorf("problems = %q, want a problem: %v", problems, tt.wantProblem)
			}
		})
	}
}

// pluginSkills are the skills of the plugin. Each of them traces to a
// requirement of the areas DECIDE, PLUGIN, and REQUIRE.
var pluginSkills = []string{"acceptance-leftovers", "decision-request", "merge-decision", "plan-review", "requirement-issue", "session-start", "watch"}

// removedSkills trace to no requirement. No file of the plugin names them.
var removedSkills = []string{"hand-over", "host", "requirement-change"}

// checkSkillNames returns one problem for each skill directory under
// root/plugins/cumin-maintainer/skills that pluginSkills lacks, for each
// skill of pluginSkills that has no directory, and for each file of the
// plugin that names a removed skill or the hand-over note.
func checkSkillNames(root string) ([]string, error) {
	dir := filepath.Join(root, "plugins", pluginName)
	entries, err := os.ReadDir(filepath.Join(dir, "skills"))
	if err != nil {
		return nil, err
	}
	var problems []string
	found := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		found[e.Name()] = true
		if !slices.Contains(pluginSkills, e.Name()) {
			problems = append(problems, fmt.Sprintf("skills/%s: the plugin holds a skill that traces to no requirement", e.Name()))
		}
	}
	for _, name := range pluginSkills {
		if !found[name] {
			problems = append(problems, fmt.Sprintf("skills/%s is missing", name))
		}
	}
	// A bare `host` may name the origin of a setting, so only the forms
	// that name a skill count. The forms are in lower case: the check
	// compares them with the text in lower case.
	var forms []string
	for _, name := range removedSkills {
		named := "`" + name + "`"
		if name == "host" {
			named = "skill " + named
		}
		forms = append(forms, named, "skill "+name, "skills/"+name+"/", pluginName+":"+name)
	}
	forms = append(forms, "hand-over note", "hand-over.md")
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(path, "_test.go") {
			return err
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		lower := strings.ToLower(string(text))
		for _, form := range forms {
			if strings.Contains(lower, form) {
				problems = append(problems, fmt.Sprintf("%s names %q, which the plugin no longer has", rel, form))
			}
		}
		return nil
	})
	return problems, err
}

// TestPlugin_HoldsOnlyTheSkillsOfTheRequirements checks the committed plugin:
// it holds exactly the skills of pluginSkills, and no file names a removed
// skill. The skill decision-request keeps its section "The hand-over", which
// is the report to the Maintainer and not the removed skill.
func TestPlugin_HoldsOnlyTheSkillsOfTheRequirements(t *testing.T) {
	problems, err := checkSkillNames(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Error(p)
	}
	if _, ok := section(readText(filepath.Join("skills", "decision-request"), "SKILL.md"), "The hand-over"); !ok {
		t.Error("skills/decision-request/SKILL.md lacks the section \"## The hand-over\"")
	}
}

func TestCheckSkillNames_FindsEachProblem(t *testing.T) {
	skill := func(name string) string { return filepath.Join("skills", name, "SKILL.md") }
	all := map[string]string{}
	for _, name := range pluginSkills {
		all[skill(name)] = testSkill(name, "Follow \"The hand-over\".\n")
	}
	with := func(changed map[string]string) map[string]string {
		files := map[string]string{}
		for k, v := range all {
			files[k] = v
		}
		for k, v := range changed {
			files[k] = v
		}
		return files
	}
	tests := []struct {
		name    string
		changed map[string]string
		want    []string
	}{
		{"the plugin holds the seven skills", nil, nil},
		{"another skill", map[string]string{skill("host"): testSkill("host", "Run the tools.\n")},
			[]string{"skills/host: the plugin holds a skill that traces to no requirement"}},
		{"a skill names a removed skill", map[string]string{skill("watch"): testSkill("watch", "Then run the skill `hand-over`.\n")},
			[]string{"skills/watch/SKILL.md names \"`hand-over`\""}},
		{"a bare `host` names the origin of a setting", map[string]string{skill("plan-review"): testSkill("plan-review", "The criteria come from `host` or `repository`.\n")},
			nil},
		{"a sentence starts with the hand-over note", map[string]string{skill("watch"): testSkill("watch", "Hand-over note: read it.\n")},
			[]string{"skills/watch/SKILL.md names \"hand-over note\""}},
		{"a skill names the skill host", map[string]string{skill("watch"): testSkill("watch", "Then run the skill `host`.\n")},
			[]string{"skills/watch/SKILL.md names \"skill `host`\""}},
		{"a script names the hand-over note", map[string]string{filepath.Join("skills", "session-start", "list-waiting.sh"): "cat ~/.local/state/cumin/hand-over.md\n"},
			[]string{"skills/session-start/list-waiting.sh names \"hand-over.md\""}},
		{"a file names the invocation of a removed skill", map[string]string{"rules.md": "# Rules of the session\n\nRun /cumin-maintainer:requirement-change.\n"},
			[]string{"rules.md names \"cumin-maintainer:requirement-change\""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := writePlugin(t, with(tt.changed))
			// writePlugin writes the skill "good", which this check does not
			// know.
			if err := os.RemoveAll(filepath.Join(root, "plugins", pluginName, "skills", "good")); err != nil {
				t.Fatal(err)
			}
			problems, err := checkSkillNames(root)
			if err != nil {
				t.Fatal(err)
			}
			if len(problems) != len(tt.want) {
				t.Fatalf("problems = %q, want one for each of %q", problems, tt.want)
			}
			for i, w := range tt.want {
				if !strings.Contains(problems[i], w) {
					t.Errorf("problem %d = %q, want %q", i, problems[i], w)
				}
			}
		})
	}
	t.Run("a skill of the list is missing", func(t *testing.T) {
		root := writePlugin(t, all)
		dir := filepath.Join(root, "plugins", pluginName, "skills")
		for _, name := range []string{"good", "watch"} {
			if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
		problems, err := checkSkillNames(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(problems) != 1 || problems[0] != "skills/watch is missing" {
			t.Errorf("problems = %q, want only that skills/watch is missing", problems)
		}
	})
}

const testRules = "### One part\n\n- Ask before an action."

// testReport holds a table with a row for each part, as report.md does: the
// check of the rows of a skill must not count the rows of its copy.
const testReport = "### The parts\n\n```text\n### What to decide\n### Options\n```\n\n| Part | Content |\n|---|---|\n| What to decide | The question. |\n| Options | The ways. |\n\n- At most 30 lines."

// writePlugin writes a plugin with one good skill under a new root, then the
// files of changed, and returns the root.
func writePlugin(t *testing.T, changed map[string]string) string {
	t.Helper()
	root := t.TempDir()
	plugin := filepath.Join("plugins", pluginName)
	files := map[string]string{
		filepath.Join(".claude-plugin", "marketplace.json"):        `{"name":"cumin-works","owner":{"name":"x"},"plugins":[{"name":"cumin-maintainer","source":"./plugins/cumin-maintainer"}]}`,
		filepath.Join(plugin, ".claude-plugin", "plugin.json"):     `{"name":"cumin-maintainer"}`,
		filepath.Join(plugin, "rules.md"):                          "# Rules of the session\n\n" + testRules + "\n",
		filepath.Join(plugin, "report.md"):                         "# The report for a decision\n\n" + testReport + "\n",
		filepath.Join(plugin, "skills", "good", "SKILL.md"):        testSkill("good", "## Rules of the session\n\n"+testRules+"\n\n## Commands\n\n- `gh issue view <number>`\n"),
		filepath.Join(plugin, "skills", "good", "scripts", "x.sh"): "#!/bin/sh\ngh api repos/{owner}/{repo}/issues/\"$1\"\necho \"<plugin>@<marketplace>\"\n",
		filepath.Join(plugin, "skills", "README.md"):               "A file next to the skills is not a skill.\n",
		filepath.Join(plugin, "skills", "good", "reference.md"):    "Install from <owner>/<repository>. See https://github.com/<owner>/<repository>.\n",
		filepath.Join(plugin, "skills", "good", "colors.md"):       "Take step 1. The color is #1D76DB.\n",
	}
	for name, text := range changed {
		files[filepath.Join(plugin, name)] = text
	}
	for name, text := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func testSkill(name, body string) string {
	return "---\nname: " + name + "\ndescription: Use when a test needs a skill.\n---\n\n# A skill\n\n" + body
}

func TestCheckPlugin_FindsEachProblem(t *testing.T) {
	rulesSection := "## Rules of the session\n\n" + testRules + "\n\n"
	commands := "## Commands\n\n- `gh issue view <number>`\n"
	reportSection := "## The report for a decision\n\n" + testReport + "\n\n"
	reportRows := "## The report\n\n| Part | What this skill writes |\n|---|---|\n| What to decide | The question. |\n| Options | A and B. |\n\n"
	skill := func(name string) string { return filepath.Join("skills", name, "SKILL.md") }
	tests := []struct {
		name    string
		changed map[string]string
		want    []string
	}{
		{"a good plugin has no problem", nil, nil},
		{"a skill lacks the rules section",
			map[string]string{skill("bad"): testSkill("bad", commands)},
			[]string{`the section "## Rules of the session" is missing`}},
		{"a skill holds other rules than rules.md",
			map[string]string{skill("bad"): testSkill("bad", "## Rules of the session\n\n### One part\n\n- Act without asking.\n\n"+commands)},
			[]string{`the section "## Rules of the session" differs from rules.md`}},
		{"a skill lacks the commands section",
			map[string]string{skill("bad"): testSkill("bad", rulesSection)},
			[]string{`the section "## Commands" is missing`}},
		{"a skill names no command",
			map[string]string{skill("bad"): testSkill("bad", rulesSection+"## Commands\n\nNone.\n")},
			[]string{`the section "## Commands" names no command`}},
		{"a skill has no front matter",
			map[string]string{skill("bad"): "# A skill\n\n" + rulesSection + commands},
			[]string{"must start with a front matter"}},
		{"the name of a skill differs from its directory",
			map[string]string{skill("bad"): testSkill("other", rulesSection+commands)},
			[]string{`must hold "name: bad"`}},
		{"a skill has no description",
			map[string]string{skill("bad"): "---\nname: bad\n---\n\n" + rulesSection + commands},
			[]string{"must hold a description"}},
		{"the description of a skill covers several lines",
			map[string]string{skill("bad"): "---\nname: bad\ndescription: >-\n  Use when a test needs a skill.\n---\n\n" + rulesSection + commands},
			[]string{"must hold a description"}},
		{"a skill directory has no SKILL.md",
			map[string]string{filepath.Join("skills", "bad", "notes.md"): "Notes.\n"},
			[]string{"SKILL.md is missing"}},
		{"a skill holds an organization name",
			map[string]string{skill("bad"): testSkill("bad", "Ask the team of cloveclovedev.\n\n"+rulesSection+commands)},
			[]string{"holds the name of an Organization"}},
		{"a script holds a repository",
			map[string]string{filepath.Join("skills", "good", "scripts", "y.sh"): "git clone https://github.com/some-org/some-repo\n"},
			[]string{"holds a repository"}},
		{"a file holds an issue of a repository",
			map[string]string{"notes.md": "See some-org/some-repo#12.\n"},
			[]string{"holds an issue of a repository"}},
		{"a file holds the number of an issue",
			map[string]string{"notes.md": "This follows #385.\n"},
			[]string{"holds the number of an issue"}},
		{"a file holds an App",
			map[string]string{"notes.md": "The author is some-app[bot].\n"},
			[]string{"holds an App"}},
		{"a file holds a person",
			map[string]string{"notes.md": "Ask @someone first.\n"},
			[]string{"holds a person"}},
		{"the rules hold a heading of the level of a section",
			map[string]string{"rules.md": "# Rules of the session\n\n" + testRules + "\n\n## More\n\n- A rule.\n"},
			[]string{`rules.md: a heading "## "`, `differs from rules.md`}},
		{"a skill of a decision lacks the report section",
			map[string]string{skill("merge-decision"): testSkill("merge-decision", rulesSection+reportRows+commands)},
			[]string{`merge-decision/SKILL.md: the section "## The report for a decision" is missing`}},
		{"a skill of a decision holds another report than report.md",
			map[string]string{skill("plan-review"): testSkill("plan-review", rulesSection+"## The report for a decision\n\n### The parts\n\n- At most 50 lines.\n\n"+reportRows+commands)},
			[]string{`plan-review/SKILL.md: the section "## The report for a decision" differs from report.md`}},
		{"a skill of a decision says nothing for one part",
			map[string]string{skill("decision-request"): testSkill("decision-request", rulesSection+reportSection+"## The report\n\n| What to decide | The question. |\n\n"+commands)},
			[]string{`decision-request/SKILL.md: no row of a table says what the skill writes under the part "Options"`}},
		{"a skill of a decision says what it writes in another order",
			map[string]string{skill("acceptance-leftovers"): testSkill("acceptance-leftovers", rulesSection+reportSection+"## The report\n\n| Options | A and B. |\n| What to decide | The question. |\n\n"+commands)},
			[]string{`acceptance-leftovers/SKILL.md: no row of a table says what the skill writes under the part "Options"`}},
		{"another skill holds another report than report.md",
			map[string]string{skill("bad"): testSkill("bad", rulesSection+"## The report for a decision\n\n- Any form.\n\n"+commands)},
			[]string{`bad/SKILL.md: the section "## The report for a decision" differs from report.md`}},
		{"a good skill of a decision has no problem",
			map[string]string{skill("merge-decision"): testSkill("merge-decision", rulesSection+reportSection+reportRows+commands)},
			nil},
		{"a skill of a decision with CRLF line ends says nothing for any part",
			map[string]string{skill("merge-decision"): strings.ReplaceAll(testSkill("merge-decision", rulesSection+reportSection+commands), "\n", "\r\n")},
			[]string{`merge-decision/SKILL.md: no row of a table says what the skill writes under the part "What to decide"`}},
		{"a skill names a template that it holds no copy of",
			map[string]string{skill("bad"): testSkill("bad", "Read `cat ${CLAUDE_SKILL_DIR}/templates/stop-note.md`.\n\n"+rulesSection+commands)},
			[]string{"skills/bad/SKILL.md names templates/stop-note.md, but skills/bad/templates/stop-note.md is missing"}},
		{"a skill names a template that it holds a copy of",
			map[string]string{
				skill("good"): testSkill("good", "Read `cat ${CLAUDE_SKILL_DIR}/templates/stop-note.md`.\n\n"+rulesSection+commands),
				filepath.Join("skills", "good", "templates", "stop-note.md"): "## Stopped for a Maintainer\n",
			},
			nil},
		{"a copy of a template holds the number of an example issue",
			map[string]string{filepath.Join("skills", "good", "templates", "implementation-issue.md"): "Part of #156\n"},
			nil},
		{"a file of another directory templates/ holds the number of an issue",
			map[string]string{filepath.Join("templates", "notes.md"): "This follows #385.\n"},
			[]string{"holds the number of an issue"}},
		{"a file under the directory templates/ of a script holds the number of an issue",
			map[string]string{filepath.Join("skills", "good", "scripts", "templates", "y.md"): "This follows #385.\n"},
			[]string{"holds the number of an issue"}},
		{"a copy of a template names the status command of the Host",
			map[string]string{filepath.Join("skills", "good", "templates", "stop-note.md"): "To continue: run cumin status.\n"},
			[]string{`names "cumin status": a template that the plugin copies names no command or file of the account that runs cumin: change templates/stop-note.md`}},
		{"a copy of a template holds a person",
			map[string]string{filepath.Join("skills", "good", "templates", "implementation-issue.md"): "Ask @someone first.\n"},
			[]string{"holds a person"}},
		{"a skill lists the status command of the Host",
			map[string]string{skill("bad"): testSkill("bad", rulesSection+commands+"- `cumin status`\n")},
			[]string{`skills/bad/SKILL.md:17 names "cumin status"`}},
		{"a file names the settings of the Host",
			map[string]string{"notes.md": "Read ~/.config/cumin/config.toml.\n"},
			[]string{`notes.md:1 names "~/.config/cumin/"`}},
		{"a script names the state of the Host",
			map[string]string{filepath.Join("skills", "good", "scripts", "y.sh"): "#!/bin/sh\ncat ~/.local/state/cumin/monitor.json\n"},
			[]string{`y.sh:2 names "~/.local/state/cumin/"`}},
		{"a file names the checkout of cumin",
			map[string]string{"notes.md": "Read the templates of the checkout of cumin.\n"},
			[]string{`notes.md:1 names "checkout of cumin"`}},
		{"a test file names the status command of the Host",
			map[string]string{"notes_test.go": "package x // no cumin status here\n"},
			nil},
		{"the report holds a heading of the level of a section",
			map[string]string{"report.md": "# The report for a decision\n\n" + testReport + "\n\n## More\n\n- A rule.\n"},
			[]string{`report.md: a heading "## "`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			problems, err := checkPlugin(writePlugin(t, tt.changed))
			if err != nil {
				t.Fatal(err)
			}
			if len(problems) != len(tt.want) {
				t.Fatalf("problems = %q, want one for each of %q", problems, tt.want)
			}
			for i, w := range tt.want {
				if !strings.Contains(problems[i], w) {
					t.Errorf("problem %d = %q, want %q", i, problems[i], w)
				}
			}
		})
	}
}

// TestReport_HoldsTheFivePartsAndTheRules checks the committed form of the
// report for a decision: the five parts in their order, the limit of its
// length, and the rules on a fact and on a guess.
func TestReport_HoldsTheFivePartsAndTheRules(t *testing.T) {
	text := readText(".", "report.md")
	want := []string{"What to decide", "What was checked", "Concerns", "Recommendation", "Options"}
	if got := reportParts(text); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the parts of report.md = %q, want %q", got, want)
	}
	for _, rule := range []string{
		"The report has at most 30 lines.",
		"Each line under \"What was checked\" is a fact with its source: a command, a file and line, or an address.",
		"A guess of the session starts with `Guess:`. A guess stands only under \"Concerns\" or \"Recommendation\".",
	} {
		if !strings.Contains(text, rule) {
			t.Errorf("report.md lacks the rule %q", rule)
		}
	}
}

func TestCheckPlugin_ChecksTheMarketplaceFile(t *testing.T) {
	root := writePlugin(t, nil)
	path := filepath.Join(root, ".claude-plugin", "marketplace.json")
	if err := os.WriteFile(path, []byte(`{"name":"other","plugins":[{"name":"cumin-maintainer","source":"../plugins/cumin-maintainer"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := checkPlugin(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 2 || !strings.Contains(problems[0], `name = "other"`) || !strings.Contains(problems[1], "plugins must hold one entry") {
		t.Errorf("problems = %q, want the name and the source of the marketplace", problems)
	}
}

// guidePath is the guide that holds the table of the skills and the list of
// the permission rules of Claude Code.
var guidePath = filepath.Join("docs", "ja", "operations", "maintainer-skills.md")

// designPath is the design document of the plugin. checkGuide follows its
// relative links as it follows the links of the guide.
var designPath = filepath.Join("docs", "ja", "designs", "maintainer-plugin", "index.md")

// markdownLink matches the target of a Markdown link or image: the text
// between "](" and ")".
var markdownLink = regexp.MustCompile(`\]\(([^()\s]+)\)`)

// skillInvocation matches a name /cumin-maintainer:<skill> that names one
// skill. The placeholder "<skill>" does not match.
var skillInvocation = regexp.MustCompile("/" + pluginName + ":([a-z0-9-]+)")

// checkLinks returns one problem for each relative link of the document rel
// under root that points to no file. A link with a scheme, such as an
// address on the web, and a link to a heading of the same document are not
// relative links. The part after "#" names a heading, not a file.
func checkLinks(root, rel, text string) []string {
	var problems []string
	for _, m := range markdownLink.FindAllStringSubmatch(text, -1) {
		target := m[1]
		if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") {
			continue
		}
		file, _, _ := strings.Cut(target, "#")
		path := filepath.Join(root, filepath.Dir(rel), filepath.FromSlash(file))
		if _, err := os.Stat(path); err != nil {
			problems = append(problems, fmt.Sprintf("%s: the link `%s` points to no file", filepath.ToSlash(rel), target))
		}
	}
	return problems
}

// The marks of a rule in the list of the guide: GitHub records the command,
// or the command changes the Host. The Operator may leave such a rule out.
var ruleMarks = map[string]bool{"GitHub": true, "Host": true}

// guideRule is one row of the list of the permission rules: the tool, the
// text between the parentheses, and whether the row has a mark.
type guideRule struct {
	tool, pattern string
	marked        bool
}

// ruleRow matches a row of a table whose first cell is a permission rule
// ("Configure permissions", read 2026-10-09: a rule is "Tool(specifier)").
// It also takes the second cell, the mark.
var ruleRow = regexp.MustCompile("^\\| `(Bash|Edit)\\((.+)\\)` \\| ([^|]*) \\|")

// guideRules returns the rules of the list of the guide.
func guideRules(guide string) []guideRule {
	var rules []guideRule
	for _, line := range strings.Split(guide, "\n") {
		if m := ruleRow.FindStringSubmatch(line); m != nil {
			rules = append(rules, guideRule{m[1], m[2], ruleMarks[strings.TrimSpace(m[3])]})
		}
	}
	return rules
}

// matches reports whether a rule covers a text, as the page "Configure
// permissions" says: "*" stands for any text, a rule without "*" matches one
// exact text, the suffix ":*" is the same as " *", and a rule whose only "*"
// is at the end after a space also matches the text without that part.
func (r guideRule) matches(text string) bool {
	pattern := r.pattern
	if strings.HasSuffix(pattern, ":*") {
		pattern = strings.TrimSuffix(pattern, ":*") + " *"
	}
	if strings.Count(pattern, "*") == 1 && strings.HasSuffix(pattern, " *") && text == strings.TrimSuffix(pattern, " *") {
		return true
	}
	parts := strings.Split(pattern, "*")
	for i, p := range parts {
		parts[i] = regexp.QuoteMeta(p)
	}
	return regexp.MustCompile("(?s)^" + strings.Join(parts, ".*") + "$").MatchString(text)
}

// skillCommand is one command that a skill names under "## Commands". A file
// is a path that the session writes with its own tool, not a shell command.
type skillCommand struct {
	text       string
	file       bool
	askedFirst bool
}

// pluginDirectory stands in the rules of the guide for the directory where
// Claude Code installed the plugin.
const pluginDirectory = "<plugin directory>"

var backticks = regexp.MustCompile("`([^`]+)`")

// skillCommands returns the commands of the list items under "## Commands"
// of a skill. The line before a list names its group: only the group "Read,
// without asking" is not asked first. A text in backticks that starts with
// "--" is an option of the command before it. Claude Code replaces
// ${CLAUDE_SKILL_DIR} in the text of a skill with the directory of the skill
// ("Extend Claude with skills", read 2026-10-09), so the rule sees that path.
// The guide writes the part of the path before "/skills/" as the placeholder
// pluginDirectory, which the Operator fills.
func skillCommands(name, text string) []skillCommand {
	list, _ := section(text, "Commands")
	var commands []skillCommand
	var askedFirst bool
	for _, line := range strings.Split(list, "\n") {
		if !strings.HasPrefix(line, "- ") {
			if strings.HasSuffix(strings.TrimSpace(line), ":") {
				askedFirst = !strings.HasPrefix(line, "Read, without asking")
			}
			continue
		}
		for _, m := range backticks.FindAllStringSubmatch(line, -1) {
			c := m[1]
			if strings.HasPrefix(c, "--") {
				continue
			}
			c = strings.ReplaceAll(c, "${CLAUDE_SKILL_DIR}", pluginDirectory+"/skills/"+name)
			commands = append(commands, skillCommand{c, strings.HasPrefix(c, "~/"), askedFirst})
		}
	}
	return commands
}

// checkGuide returns one problem for each broken rule of the guide of root:
//   - the guide holds a row of a table for each skill directory;
//   - every command under "## Commands" of a skill has a rule in the list;
//   - a command that a skill asks first has a rule with a mark, and no rule
//     without a mark: the Operator who leaves the marked rules out is asked;
//   - no rule starts with "*": such a rule matches any program ("Configure
//     permissions": in Bash(* --version), "the * stands in for the program");
//   - every relative link of the guide and of the design document of the
//     plugin points to a file of root;
//   - every name /cumin-maintainer:<skill> of the guide is a skill directory.
func checkGuide(root string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(root, guidePath))
	if err != nil {
		return nil, err
	}
	guide := strings.ReplaceAll(string(data), "\r\n", "\n")
	design, err := os.ReadFile(filepath.Join(root, designPath))
	if err != nil {
		return nil, err
	}
	rules := guideRules(guide)
	dir := filepath.Join(root, "plugins", pluginName, "skills")
	skills, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var problems []string
	problems = append(problems, checkLinks(root, guidePath, guide)...)
	problems = append(problems, checkLinks(root, designPath, string(design))...)
	for _, m := range skillInvocation.FindAllStringSubmatch(guide, -1) {
		if info, err := os.Stat(filepath.Join(dir, m[1])); err != nil || !info.IsDir() {
			problems = append(problems, fmt.Sprintf("the guide names `/%s:%s`, which is no skill of the plugin", pluginName, m[1]))
		}
	}
	for _, r := range rules {
		if strings.HasPrefix(r.pattern, "*") {
			problems = append(problems, fmt.Sprintf("the rule `%s(%s)` of the guide starts with \"*\": it matches any program", r.tool, r.pattern))
		}
	}
	for _, skill := range skills {
		if !skill.IsDir() {
			continue
		}
		name := skill.Name()
		if !strings.Contains(guide, "\n| `"+name+"` | ") {
			problems = append(problems, fmt.Sprintf("the guide holds no row of a table for the skill `%s`", name))
		}
		text, err := os.ReadFile(filepath.Join(dir, name, "SKILL.md"))
		if err != nil {
			return nil, err
		}
		for _, c := range skillCommands(name, string(text)) {
			tool := "Bash"
			if c.file {
				tool = "Edit"
			}
			var marked, unmarked []string
			for _, r := range rules {
				if r.tool != tool || !r.matches(c.text) {
					continue
				}
				rule := r.tool + "(" + r.pattern + ")"
				if r.marked {
					marked = append(marked, rule)
				} else {
					unmarked = append(unmarked, rule)
				}
			}
			switch {
			case len(marked)+len(unmarked) == 0:
				problems = append(problems, fmt.Sprintf("skills/%s/SKILL.md: the command `%s` has no rule %s(...) in the list of the guide", name, c.text, tool))
			case c.askedFirst && len(unmarked) > 0:
				problems = append(problems, fmt.Sprintf("skills/%s/SKILL.md: the skill asks before `%s`, but the rule `%s` of the guide has no mark", name, c.text, unmarked[0]))
			case c.askedFirst && len(marked) == 0:
				problems = append(problems, fmt.Sprintf("skills/%s/SKILL.md: the skill asks before `%s`, but no rule with a mark covers it", name, c.text))
			}
		}
	}
	return problems, nil
}

// TestGuide_HoldsEverySkillAndARuleForEveryCommand checks the committed
// guide against the committed skills.
func TestGuide_HoldsEverySkillAndARuleForEveryCommand(t *testing.T) {
	problems, err := checkGuide(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Error(p)
	}
}

func TestGuideRule_MatchesAsClaudeCodeDoes(t *testing.T) {
	tests := []struct {
		pattern, text string
		want          bool
	}{
		{"npm run build", "npm run build", true},
		{"npm run build", "npm run build --watch", false},
		{"npm run *", "npm run test --watch", true},
		{"npm run *", "npm run", true},
		{"npm run *", "npm install", false},
		{"ls *", "lsof", false},
		{"ls*", "lsof", true},
		{"ls:*", "ls -la", true},
		{"git log * main", "git log main", false},
		{"* --help *", "npm --help", false},
		{"<plugin directory>/skills/watch/wait.sh *", "<plugin directory>/skills/watch/wait.sh --seen x", true},
		{"*/skills/watch/wait.sh *", "rm -rf x/skills/watch/wait.sh y", true},
		{"gh api repos/*", "gh api --method POST repos/o/r/issues", false},
	}
	for _, tt := range tests {
		if got := (guideRule{tool: "Bash", pattern: tt.pattern}).matches(tt.text); got != tt.want {
			t.Errorf("the rule Bash(%s) matches %q = %v, want %v", tt.pattern, tt.text, got, tt.want)
		}
	}
}

// TestCheckGuide_FindsEachProblem proves that the check fails when the guide
// lacks a skill, lacks the rule of a command, holds a rule without a mark
// for a command that a skill asks first, holds a relative link to no file,
// or names a skill that the plugin lacks. A relative link of the design
// document to no file also fails the check.
func TestCheckGuide_FindsEachProblem(t *testing.T) {
	skill := "## Commands\n\nRead, without asking:\n\n- `gh issue view <number> --comments`\n- `${CLAUDE_SKILL_DIR}/check.sh <number>`\n\n" +
		"Recorded by GitHub, so ask first:\n\n- `gh pr merge <number>`, with `--merge` or `--squash`\n\n" +
		"Changes the Host, so ask first:\n\n- The write of the draft to `~/note.tmp`\n\nThe text below names `no command`.\n"
	row := "| `good` | When a test needs a skill. |\n"
	read := "| `Bash(gh issue view *)` | - | `good` |\n| `Bash(<plugin directory>/skills/good/check.sh *)` | - | `good` |\n"
	merge := "| `Bash(gh pr merge *)` | GitHub | `good` |\n"
	write := "| `Edit(~/note.tmp)` | Host | `good` |\n"
	// links holds a good link of each kind: a relative link with a heading,
	// an image, an address on the web, and a heading of the same document.
	links := "See [the design](../designs/maintainer-plugin/index.md#part), ![a diagram](a.svg), [the docs](https://example.com/x), and [below](#below).\n" +
		"Call `/cumin-maintainer:good`, or any `/cumin-maintainer:<skill>`.\n\n"
	goodDesign := "# A design\n\n[The guide](../../operations/maintainer-skills.md#install).\n"
	tests := []struct {
		name   string
		guide  string
		design string
		want   []string
	}{
		{"a good guide has no problem", row + read + merge + write, "", nil},
		{"a link of the guide points to no file",
			"Read [the old design](../designs/agent-run.md#x).\n\n" + row + read + merge + write, "",
			[]string{"docs/ja/operations/maintainer-skills.md: the link `../designs/agent-run.md#x` points to no file"}},
		{"an image of the guide points to no file",
			"![a diagram](missing.svg)\n\n" + row + read + merge + write, "",
			[]string{"docs/ja/operations/maintainer-skills.md: the link `missing.svg` points to no file"}},
		{"a link of the design document points to no file",
			row + read + merge + write, goodDesign + "[The app](../../operations/no-such-guide.md).\n",
			[]string{"docs/ja/designs/maintainer-plugin/index.md: the link `../../operations/no-such-guide.md` points to no file"}},
		{"the guide names a skill that the plugin lacks",
			"Run `/cumin-maintainer:hand-over`.\n\n" + row + read + merge + write, "",
			[]string{"the guide names `/cumin-maintainer:hand-over`, which is no skill of the plugin"}},
		{"the guide lacks the row of a skill", read + merge + write, "", []string{"no row of a table for the skill `good`"}},
		{"the guide lacks the rule of a command",
			row + "| `Bash(gh issue view *)` | - | `good` |\n" + merge + write, "",
			[]string{"the command `<plugin directory>/skills/good/check.sh <number>` has no rule Bash(...)"}},
		{"a rule starts with a wildcard",
			row + "| `Bash(gh issue view *)` | - | `good` |\n| `Bash(*/skills/good/check.sh *)` | - | `good` |\n" + merge + write, "",
			[]string{"the rule `Bash(*/skills/good/check.sh *)` of the guide starts with \"*\""}},
		{"the guide lacks the rule of a written file",
			row + read + merge, "",
			[]string{"the command `~/note.tmp` has no rule Edit(...)"}},
		{"a rule of another tool does not cover a command",
			row + read + "| `Edit(gh pr merge *)` | GitHub | `good` |\n" + write, "",
			[]string{"the command `gh pr merge <number>` has no rule Bash(...)"}},
		{"the rule of a command that is asked first has no mark",
			row + read + "| `Bash(gh pr merge *)` | - | `good` |\n" + write, "",
			[]string{"the skill asks before `gh pr merge <number>`, but the rule `Bash(gh pr merge *)` of the guide has no mark"}},
		{"a wide rule without a mark covers a command that is asked first",
			row + read + merge + "| `Bash(gh *)` | - | `good` |\n" + write, "",
			[]string{"the rule `Bash(gh *)` of the guide has no mark"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := writePlugin(t, map[string]string{filepath.Join("skills", "good", "SKILL.md"): testSkill("good", skill)})
			path := filepath.Join(root, guidePath)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("# A guide\n\n"+links+"| skill | Use |\n|---|---|\n"+tt.guide), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(filepath.Dir(path), "a.svg"), []byte("<svg/>"), 0o644); err != nil {
				t.Fatal(err)
			}
			design := tt.design
			if design == "" {
				design = goodDesign
			}
			path = filepath.Join(root, designPath)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(design), 0o644); err != nil {
				t.Fatal(err)
			}
			problems, err := checkGuide(root)
			if err != nil {
				t.Fatal(err)
			}
			if len(problems) != len(tt.want) {
				t.Fatalf("problems = %q, want one for each of %q", problems, tt.want)
			}
			for i, w := range tt.want {
				if !strings.Contains(problems[i], w) {
					t.Errorf("problem %d = %q, want %q", i, problems[i], w)
				}
			}
		})
	}
}
