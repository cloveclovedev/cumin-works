package agent

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/cloveclovedev/cumin-works/disciplines"
	"github.com/cloveclovedev/cumin-works/internal/core/config"
	"github.com/cloveclovedev/cumin-works/roles"
	"github.com/cloveclovedev/cumin-works/templates"
)

// disciplineFile is the file of the role in the discipline that ships with
// cumin, and whether that discipline has one.
func disciplineFile(t *testing.T, role config.Role) (string, bool) {
	t.Helper()
	text, ok, err := disciplines.Role(disciplines.Default, string(role))
	if err != nil {
		t.Fatal(err)
	}
	return text, ok
}

func writingRules(t *testing.T) string {
	t.Helper()
	rules, err := templates.WritingRules()
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func TestInstructionExistsForEveryRole(t *testing.T) {
	for _, role := range config.AllRoles() {
		text, err := instruction(role, "")
		if err != nil {
			t.Errorf("instruction(%s): %v", role, err)
			continue
		}
		if !strings.HasPrefix(text, "# ") || strings.Contains(text, "**") {
			t.Errorf("instruction(%s) must start with a heading and must not use bold text:\n%s", role, text)
		}
	}
}

func TestInstructionRejectsUnknownRole(t *testing.T) {
	if _, err := instruction("tester", ""); err == nil {
		t.Error("instruction(tester) succeeded, want an error")
	}
	// A role name must not escape the embedded directory.
	if _, err := instruction("../roles/implementer", ""); err == nil {
		t.Error("instruction with a path succeeded, want an error")
	}
	// A file name that is not a role is not an instruction either.
	if _, err := instruction(config.Role(strings.TrimSuffix(config.RiskCriteriaFile, ".md")), ""); err == nil {
		t.Error("instruction(risk-criteria) succeeded, want an error")
	}
}

// The Implementer instruction holds the writing rules, read from
// templates/, names its three skills, and says what the requirement of
// the Implementer asks for.
func TestInstruction_ImplementerHoldsTheWritingRulesAndNamesItsSkills(t *testing.T) {
	text, err := instruction(config.RoleImplementer, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, writingRules(t)) {
		t.Error("the Implementer instruction does not hold the writing rules as they are")
	}
	for _, skill := range SkillsOf(config.RoleImplementer) {
		if !strings.Contains(text, "`"+skill.Name+"`") {
			t.Errorf("the Implementer instruction does not name the skill %s", skill.Name)
		}
	}
	for _, want := range []string{
		"under \"Follow-up\" in the pull request description, and nowhere else",
		"needs a change to a protected path or to `.github/workflows`, stop and return `blocked`",
		"only useful, not needed, write it under \"Follow-up\"",
		"`done` only means that cumin may start to check",
		"`Closes #<issue number>`",
		"Never open a second pull request",
		"Do not wait for checks or for reviews",
		"When the request is `review fix`: reply to every blocking comment and every suggestion",
		"every suggestion of the Reviewer on the pull request that has no reply of yours yet, the suggestions of the earlier reviews of the Reviewer included",
		"\"Follow-up\" is a bulleted list, with one bullet for each item",
		"When the request is `owner review fix`",
		"answer the body in one comment on the pull request",
		"Address every comment of that review, and reply to each one with the skill `cumin-review-reply`",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the Implementer instruction does not say: %s", want)
		}
	}
	if strings.Contains(text, "# Template:") {
		t.Error("the Implementer instruction holds a template of one action; those are skills")
	}
}

// Without the risk criteria, the instruction of every role ends with the
// writing rules, whether or not the discipline of the role has a file.
func TestInstruction_EveryRoleEndsWithTheWritingRules(t *testing.T) {
	rules := writingRules(t)
	for _, role := range config.AllRoles() {
		text, err := instruction(role, "")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(text, instructionSeparator+rules) {
			t.Errorf("instruction(%s) does not end with the writing rules", role)
		}
	}
}

// A role whose discipline has no file gets the role file and the writing
// rules, and no error. The instruction is those two parts and nothing
// else.
func TestInstruction_ARoleWithoutADisciplineFileIsTheRoleAndTheRules(t *testing.T) {
	rules := writingRules(t)
	for _, role := range config.AllRoles() {
		if _, ok := disciplineFile(t, role); ok {
			continue // A discipline file of this role is tested below.
		}
		text, err := instruction(role, "")
		if err != nil {
			t.Fatalf("instruction(%s): %v", role, err)
		}
		file, err := roles.File(role)
		if err != nil {
			t.Fatal(err)
		}
		if want := file + instructionSeparator + rules; text != want {
			t.Errorf("instruction(%s) is not the role file and the writing rules", role)
		}
	}
}

// A role whose discipline has a file gets the role file, then that file,
// then the writing rules, in that order.
func TestInstruction_ADisciplineFileStandsBetweenTheRoleAndTheRules(t *testing.T) {
	rules := writingRules(t)
	var tested int
	for _, role := range config.AllRoles() {
		discipline, ok := disciplineFile(t, role)
		if !ok {
			continue
		}
		tested++
		text, err := instruction(role, "")
		if err != nil {
			t.Fatalf("instruction(%s): %v", role, err)
		}
		file, err := roles.File(role)
		if err != nil {
			t.Fatal(err)
		}
		if want := file + instructionSeparator + discipline + instructionSeparator + rules; text != want {
			t.Errorf("instruction(%s) is not the role file, the discipline file, and the writing rules", role)
		}
	}
	t.Logf("%d of the three roles have a discipline file", tested)
}

// The risk criteria of the repository is the last part of the instruction,
// as it is, and only when there is one.
func TestInstruction_TheRiskCriteriaOfTheRepositoryStandsLast(t *testing.T) {
	const criteria = "# Risk criteria of this repository\n\nEverything is risk/high.\n"
	for _, role := range config.AllRoles() {
		withOut, err := instruction(role, "")
		if err != nil {
			t.Fatal(err)
		}
		with, err := instruction(role, criteria)
		if err != nil {
			t.Fatal(err)
		}
		if want := withOut + instructionSeparator + criteria; with != want {
			t.Errorf("instruction(%s) with the risk criteria is not the instruction plus the text", role)
		}
		blank, err := instruction(role, " \n\t\n")
		if err != nil {
			t.Fatal(err)
		}
		if blank != withOut {
			t.Errorf("instruction(%s) with a blank risk criteria is not the instruction without one", role)
		}
	}
}

// The craft of software engineering reaches the Implementer through the
// file of its discipline. These sentences stood in roles/implementer.md
// before the split, and the composed instruction still holds them.
func TestInstruction_ImplementerHoldsTheCraftOfItsDiscipline(t *testing.T) {
	text, err := instruction(config.RoleImplementer, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"The tests, the build, and the lint of the repository pass in the work directory",
		`Run the commands under "How to verify" in the issue`,
		"Write commit messages in the Conventional Commits form",
		"Write the title of the pull request in the Conventional Commits form",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the Implementer instruction does not say: %s", want)
		}
	}
}

// Every role file says that a discipline only adds to it, so that a
// discipline cannot weaken a rule of the contract with cumin.
func TestRoleFiles_SayThatTheRoleWinsOverItsDiscipline(t *testing.T) {
	for _, role := range config.AllRoles() {
		file, err := roles.File(role)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"A discipline adds to this file and never weakens a rule of it",
			"If the two disagree, this file wins",
		} {
			if !strings.Contains(file, want) {
				t.Errorf("%s.md does not say: %s", role, want)
			}
		}
	}
}

// The instruction of every role takes the Maintainer and the protected paths
// from the facts of the start request, and holds no rule that derives them:
// cumin knows these facts, so an agent must not work them out.
func TestInstruction_EveryRoleUsesTheFactsOfTheStartRequest(t *testing.T) {
	for _, role := range config.AllRoles() {
		text, err := instruction(role, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			// The three facts.
			"the issue of the run, the Issue Owner login, and the protected paths with their rules of matching",
			"Do not derive them",
			"The Issue Owner is the account that the fact \"Issue Owner login\" names",
			"there is no Issue Owner login, no comment is an answer of the Issue Owner",
			"The fact \"Protected paths\"",
			"the rules of matching that follow the list",
		} {
			if !strings.Contains(strings.ToLower(text), strings.ToLower(want)) {
				t.Errorf("the instruction of %s does not say: %s", role, want)
			}
		}
		for _, old := range []string{
			// The rule that derived the Maintainer from the timelines.
			"newest event",
			"timelines of the sub-issues",
			// The place and the default of the list of protected paths.
			"`protected_paths`",
			"`.cumin/config.toml`",
			"`.cumin/`, `CLAUDE.md`, `AGENTS.md`, and `.claude/`",
			// The rules of matching.
			"at any depth",
			"wildcard",
		} {
			if strings.Contains(strings.ToLower(text), strings.ToLower(old)) {
				t.Errorf("the instruction of %s still holds a rule that derives a fact: %s", role, old)
			}
		}
	}
}

// The templates that cumin writes itself (the follow-up note and the stop
// note) must reach no agent: they are the form of a comment of cumin, not
// of an agent, and an agent that read them could imitate them on GitHub.
func TestTemplatesOfCumin_ReachNoAgent(t *testing.T) {
	cuminOnly := []string{"follow-up-note.md", "stop-note.md"}
	for _, name := range cuminOnly {
		text, err := templates.Read(name)
		if err != nil {
			t.Fatalf("Read(%s): %v", name, err)
		}
		for _, skill := range Skills() {
			if skill.Template == name {
				t.Errorf("the skill %s carries %s", skill.Name, name)
			}
		}
		for _, role := range config.AllRoles() {
			composed, err := instruction(role, "")
			if err != nil {
				t.Fatalf("instruction(%s): %v", role, err)
			}
			if strings.Contains(composed, text) {
				t.Errorf("the instruction of %s holds %s", role, name)
			}
		}
	}
}

// The Planner instruction names its own skills and says what the
// requirement of the Planner asks for. It holds no skill of another role:
// a skill in the context of a role invites the action of that skill.
func TestInstruction_PlannerNamesItsSkillsAndHoldsItsContract(t *testing.T) {
	text, err := instruction(config.RolePlanner, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, skill := range SkillsOf(config.RolePlanner) {
		if !strings.Contains(text, "`"+skill.Name+"`") {
			t.Errorf("the Planner instruction does not name the skill %s", skill.Name)
		}
	}
	for _, skill := range Skills() {
		if slices.Contains(skill.Roles, config.RolePlanner) {
			continue
		}
		if strings.Contains(text, "`"+skill.Name+"`") {
			t.Errorf("the Planner instruction names the skill %s of another role", skill.Name)
		}
	}
	for _, want := range []string{
		"from the split to the acceptance check",
		"Exactly one `risk/*` label on each implementation issue",
		"The milestone of the requirement issue on each implementation issue",
		"only between sub-issues of the same requirement issue",
		"`cumin/type/owner-task`",
		"`## Acceptance check`",
		"Do not write code",
		"Do not change the body of any issue",
		"read the sub-issues that the requirement issue already has",
		// A retry must leave one comment, not two.
		"edit it only when it was written after the last sub-issue closed",
		// The acceptance check reads the pull requests, the follow-up
		// notes of cumin, and the earlier plan summary of the Planner.
		"the pull requests that closed the sub-issues, with their descriptions",
		"the follow-up notes that cumin wrote on the requirement issue",
		"your own earlier plan summary",
		// The App of the Planner cannot read the pull requests API.
		"Read a pull request through the issues API",
		// Only these three write a source; anyone may comment otherwise.
		"is not a source",
		// The Planner must be able to tell who the Maintainer is.
		"The Issue Owner is the account that the fact \"Issue Owner login\" names",
		// The Planner must know which files the Implementer cannot change.
		"the fact \"Protected paths\" holds the list",
		"`.github/workflows/`",
		// A short answer of the Maintainer replies to the question in the
		// decision request, which cumin posted.
		"the decision request that cumin posted for you",
		// A blocked run is not run again, so nothing may exist yet.
		"Work out the whole split before you create anything on GitHub",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the Planner instruction does not say: %s", want)
		}
	}
	if strings.Contains(text, "# Template:") {
		t.Error("the Planner instruction holds a template of one action; those are skills")
	}
}

// At an acceptance check, the Planner sorts the remaining items and creates
// the fix issues (CWK-ACCEPT-011 to CWK-ACCEPT-016). The instruction says
// each rule, so that one sentence stands for each requirement.
func TestInstruction_PlannerSortsTheRemainingItemsAndCreatesTheFixIssues(t *testing.T) {
	text, err := instruction(config.RolePlanner, "")
	if err != nil {
		t.Fatal(err)
	}
	for requirement, want := range map[string]string{
		// The three groups, in the order of their questions.
		"CWK-ACCEPT-011":   "sorts every remaining item into one of three groups: \"Fix in this requirement\", \"Needs a decision\", or \"No action\"",
		"CWK-ACCEPT-011.1": "Ask these three questions of every remaining item, in this order. Put the item in the group of the first question whose answer is yes. When you are unsure, choose \"Needs a decision\".",
		// A fix issue is an implementation issue of a plan with the ID line.
		"CWK-ACCEPT-012":           "Write the line `Remaining item: <ID>` under \"Context\", with the ID of the item: always `R<n>`, `C<n>`, or `F<pull request>-<n>`, never the requirement ID.",
		"CWK-ACCEPT-012 (labels)":  "Give each fix issue exactly one `risk/*` label, no status label, and the milestone of the requirement issue when it has one.",
		"CWK-ACCEPT-012 (comment)": "Create every fix issue before the comment, and name the numbers of the fix issues in the comment.",
		// Fix issues at the first check only.
		"CWK-ACCEPT-013": "When an acceptance check comment of your own App is older than the last close of a sub-issue, this check is a later one: create no fix issue. Put the items to fix under \"Needs a decision\", with the reason.",
		// The recommended place, and the Planner writes neither.
		"CWK-ACCEPT-014": "name the recommended place in a few words: a new requirement issue, or the backlog. A Maintainer writes it there; you write neither.",
		// The Planner fixes nothing.
		"CWK-ACCEPT-015":            "Do not fix code, and do not change the body or the labels of the requirement issue. The fix issues are the only issues that you create.",
		"CWK-ACCEPT-015 (must not)": "Write nothing in a requirement issue or in the backlog",
		// A protected path needs a Maintainer, and the Planner creates no
		// owner-task at an acceptance check.
		"CWK-ACCEPT-015 (protected)": "Put it under \"Needs a decision\", with the reason \"a protected path\".",
		// A blocked run is not run again, so no fix issue may exist yet.
		"blocked": "Settle every reason to return `blocked` before you create the first fix issue. Once the first fix issue exists, finish the check.",
		// No duplicate on a rerun.
		"CWK-ACCEPT-016": "create only the fix issues whose ID is missing, that is, no sub-issue holds the line `Remaining item: <ID>` yet. When a fix issue has not exactly one `risk/*` label, repair its risk label.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the Planner instruction does not say for %s: %s", requirement, want)
		}
	}
	// The old rule of no issue at an acceptance check is gone.
	if strings.Contains(text, "Do not create an issue, do not change an issue, and do not change a label, whatever the result is") {
		t.Error("the Planner instruction still forbids every issue at an acceptance check")
	}
}

// The craft of software engineering reaches the Planner through the file of
// its discipline: the sizing questions, the limit on the number of issues,
// and where the risk criteria stands.
func TestInstruction_PlannerHoldsTheCraftOfItsDiscipline(t *testing.T) {
	text, err := instruction(config.RolePlanner, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"One purpose. You can describe the change in one sentence without \"and\"",
		"Do not go over 400 lines or 10 files",
		"A change that the risk criteria makes `risk/high` stands alone",
		"Twelve is the limit",
		"The risk criteria of the repository stands at the end of this instruction",
		"take the higher one",
		"What good work looks like",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the Planner instruction does not say: %s", want)
		}
	}
}

// The discipline file of the Implementer holds the two sections that #125
// left open: what good work is, and the reasons of the craft for blocked.
func TestInstruction_ImplementerHoldsGoodWorkAndTheCraftReasonsForBlocked(t *testing.T) {
	text, err := instruction(config.RoleImplementer, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"The change is the smallest one that meets every acceptance criterion",
		"A test fails without your change and passes with it",
		"No command can show that the work is done",
		"already fail on the commit that your branch starts from",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the Implementer instruction does not say: %s", want)
		}
	}
}

// The Reviewer instruction names its own skills and says what the
// requirement of the Reviewer asks for. It holds no skill of another role.
func TestInstruction_ReviewerNamesItsSkillsAndHoldsItsContract(t *testing.T) {
	text, err := instruction(config.RoleReviewer, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, skill := range SkillsOf(config.RoleReviewer) {
		if !strings.Contains(text, "`"+skill.Name+"`") {
			t.Errorf("the Reviewer instruction does not name the skill %s", skill.Name)
		}
	}
	for _, skill := range Skills() {
		if slices.Contains(skill.Roles, config.RoleReviewer) {
			continue
		}
		if strings.Contains(text, "`"+skill.Name+"`") {
			t.Errorf("the Reviewer instruction names the skill %s of another role", skill.Name)
		}
	}
	for _, want := range []string{
		// The two request kinds of the requirement.
		"`review`", "`explain the cause`",
		// One review on the head commit, which cumin checks.
		"Exactly one review for each request, with the pull request review API",
		"Set `commit_id` to that commit",
		"Never submit a review with `COMMENT` only",
		// A retry after an abnormal end must not submit a second review.
		"its summary line names the same round, and its state is still `APPROVED` or `CHANGES_REQUESTED`, you already reviewed for this request",
		"A review that someone dismissed does not count; submit a new one",
		"When a decision request of yours is newer than your last review",
		// The work directory is read-only for the Reviewer.
		"Do not commit, and do not push",
		"Do not resolve review threads",
		"Do not merge, close, or reopen the pull request",
		// The three reasons for blocked of the requirement.
		"The `risk/*` label of the implementation issue does not match the change",
		"The pull request has almost nothing to do with the implementation issue",
		"An acceptance criterion of the issue is so vague",
		"Do not put the result of the review in the JSON",
		"and that the change does not newly reach or make worse",
		"`event` is `APPROVE` only when no blocking comment is left and every suggestion has a reply of the Implementer",
		"Pre-existing problems do not count for `event`",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the Reviewer instruction does not say: %s", want)
		}
	}
	if strings.Contains(text, "# Template:") {
		t.Error("the Reviewer instruction holds a template of one action; those are skills")
	}
}

// The craft of the Reviewer: round 1 finds as much as it can with the
// review skills of the CLI, and later rounds check only the fixes, so that
// the review ends (the rules that the Maintainer approved on #157).
func TestInstruction_ReviewerHoldsTheCraftOfItsDiscipline(t *testing.T) {
	text, err := instruction(config.RoleReviewer, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Round 1: find as much as you can",
		"start the agent type `general-purpose` with the Agent tool, in the foreground. Its only task: invoke the skill `code-review` with the arguments `high origin/HEAD...HEAD`",
		"return exactly what the skill returned when the skill fails or gives no findings text, not to review the diff itself",
		"Run the skill `code-review` in the same way, through an agent, with the arguments `high <approved commit>..HEAD`",
		"Write \"no finding\" only when the skill itself reported that it found nothing",
		"invoke the skill `security-review`",
		"no `--comment`, no `--fix`, no `ultra`",
		"read the code and confirm the problem yourself",
		"When your CLI has no such skill, or a skill fails or returns no findings text, check the same points yourself",
		"Round 2 and later: check the fixes",
		"`git diff <last reviewed commit>..HEAD`",
		"A new comment, blocking or a suggestion, is allowed only for one of these",
		"Never repeat a comment",
		"A bug fix that only hides the symptom",
		"Before a candidate becomes any comment or a pre-existing problem",
		"the change newly reaches or makes worse is a problem of the pull request",
		"A pre-existing problem never stops `APPROVE`",
		"Write a comment for that problem, on the changed line that reaches it",
		"What meets none of these reasons but is better fixed is a suggestion",
		"Every candidate that you confirmed becomes a comment or a pre-existing problem",
		"Drop only a candidate that is wrong",
		"Write one comment for the same kind of mistake in several places",
		"Do not run the review skills again",
		"An acceptance criterion of the issue that is not met",
		"Does the change touch authentication, cryptography, or sessions?",
		"Format and naming rules: do not review them",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the Reviewer instruction does not say: %s", want)
		}
	}
	if unwanted := "only a preference, wording, or cleanup"; strings.Contains(text, unwanted) {
		t.Errorf("the Reviewer instruction still holds %q", unwanted)
	}
	// The craft stays out of the contract, and the contract out of the
	// craft.
	role, err := roles.File(config.RoleReviewer)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(role, "security-review") || strings.Contains(role, "The six security questions") {
		t.Error("the Reviewer role file holds the craft of its discipline")
	}
	discipline, ok := disciplineFile(t, config.RoleReviewer)
	if !ok {
		t.Fatal("the Reviewer has no discipline file")
	}
	if strings.Contains(discipline, "commit_id") || strings.Contains(discipline, "`cumin-") {
		t.Error("the Reviewer discipline file holds the contract with cumin")
	}
}

// The decision request names the stopped issue for every role, so no role
// instruction corrects the template, and the roles that stop an
// implementation issue use the same term.
func TestRoleFiles_DoNotCorrectTheDecisionRequest(t *testing.T) {
	for _, role := range config.AllRoles() {
		text, err := instruction(role, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, phrase := range []string{
			"lines of that template",
			"of the template stays as it is",
			"there instead",
		} {
			if strings.Contains(text, phrase) {
				t.Errorf("the %s instruction corrects the decision request: %s", role, phrase)
			}
		}
	}
	for _, role := range []config.Role{config.RoleImplementer, config.RoleReviewer} {
		text, err := instruction(role, "")
		if err != nil {
			t.Fatal(err)
		}
		if want := "adds `cumin/status/ready` to the stopped issue"; !strings.Contains(text, want) {
			t.Errorf("the %s instruction does not say: %s", role, want)
		}
	}
}

// The two forms of the address of a diagram image, as the design of the
// private repository decides (docs/ja/designs-old/cumin-core.md): the address
// at raw.githubusercontent.com on a public repository, and the relative
// link on a private repository.
var (
	publicImageAddress  = regexp.MustCompile(`^https://raw\.githubusercontent\.com/<owner>/<repo>/<commit>/[\w<>./-]+\.svg$`)
	privateImageAddress = regexp.MustCompile(`^\.\./blob/<commit>/[\w<>./-]+\.svg\?raw=true$`)
	// anyImageAddress finds every address that could show a file of a
	// repository as an image, in one of the two forms or in another.
	anyImageAddress = regexp.MustCompile("[^\\s()`\"]*(?:githubusercontent\\.com|/blob/|/raw/|raw=true)[^\\s()`\"]*")
)

// imageAddressErrors returns what is wrong with the image addresses of a
// text: an address in another form than the two, or one form without the
// other, which would leave an agent without the form of its repository.
func imageAddressErrors(text string) []string {
	var errs []string
	public, private := 0, 0
	for _, address := range anyImageAddress.FindAllString(text, -1) {
		switch {
		case publicImageAddress.MatchString(address):
			public++
		case privateImageAddress.MatchString(address):
			private++
		default:
			errs = append(errs, "another form of the image address: "+address)
		}
	}
	if (public == 0) != (private == 0) {
		errs = append(errs, fmt.Sprintf("%d addresses of a public repository and %d of a private repository, want both forms or none", public, private))
	}
	return errs
}

// Every text that an agent receives names the image address in the two
// forms of the design only: the instruction of every role (the role file,
// the file of the discipline, the writing rules, the risk criteria) and
// every skill. A text that names one form names the other too. The writing
// rules name the measured row that proves the form of a private repository.
func TestImageAddress_EveryInstructionAndSkillUsesTheFormsOfTheDesign(t *testing.T) {
	criteria, err := disciplines.RiskCriteria(disciplines.Default)
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range imageAddressErrors(criteria) {
		t.Errorf("the risk criteria: %s", problem)
	}
	for _, role := range config.AllRoles() {
		text, err := instruction(role, criteria)
		if err != nil {
			t.Fatalf("instruction(%s): %v", role, err)
		}
		for _, problem := range imageAddressErrors(text) {
			t.Errorf("the instruction of %s: %s", role, problem)
		}
		file, err := roles.File(role)
		if err != nil {
			t.Fatal(err)
		}
		for _, problem := range imageAddressErrors(file) {
			t.Errorf("the role file of %s: %s", role, problem)
		}
		if discipline, ok := disciplineFile(t, role); ok {
			for _, problem := range imageAddressErrors(discipline) {
				t.Errorf("the discipline file of %s: %s", role, problem)
			}
		}
	}
	for _, skill := range Skills() {
		text, err := templates.Read(skill.Template)
		if err != nil {
			t.Fatalf("Read(%s): %v", skill.Template, err)
		}
		for _, problem := range imageAddressErrors(text) {
			t.Errorf("the skill %s: %s", skill.Name, problem)
		}
	}
	// The templates that cumin writes itself reach no agent as a skill, and
	// a Maintainer reads them on GitHub, so every file of the directory is
	// checked.
	const templatesDir = "../../templates"
	entries, err := os.ReadDir(templatesDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		text, err := templates.Read(entry.Name())
		if err != nil {
			t.Fatalf("Read(%s): %v", entry.Name(), err)
		}
		// The rules and the example are checked apart, so that the address
		// of the example cannot stand in for a form that the rules lost, and
		// the example says which kind of repository it shows.
		rules, example, _ := strings.Cut(text, "\n## Example\n")
		for _, problem := range imageAddressErrors(rules) {
			t.Errorf("the rules of the template %s: %s", entry.Name(), problem)
		}
		for _, problem := range imageAddressErrors(example) {
			t.Errorf("the example of the template %s: %s", entry.Name(), problem)
		}
	}
	rules := writingRules(t)
	if len(anyImageAddress.FindAllString(rules, -1)) != 2 {
		t.Error("the writing rules must name the image address of a public and of a private repository, once each")
	}
	for _, want := range []string{
		"gh api repos/<owner>/<repo> --jq .private",
		"row 153 (image addresses on a private repository) of its `docs/ja/evidence/measured-constraints.md`",
	} {
		if !strings.Contains(rules, want) {
			t.Errorf("the writing rules do not say: %s", want)
		}
	}
}

// The check of the image address fails on every other form: the forms that
// the design did not take, a moving ref, and one form without the other.
func TestImageAddress_AnotherFormFails(t *testing.T) {
	const both = "![a](https://raw.githubusercontent.com/<owner>/<repo>/<commit>/issue-1/a.svg) ![a](../blob/<commit>/issue-1/a.svg?raw=true)"
	if problems := imageAddressErrors(both); len(problems) != 0 {
		t.Errorf("the two forms of the design fail: %v", problems)
	}
	if problems := imageAddressErrors("A text without an image.\n"); len(problems) != 0 {
		t.Errorf("a text without an image fails: %v", problems)
	}
	for _, text := range []string{
		both + " ![a](https://github.com/<owner>/<repo>/blob/<commit>/issue-1/a.svg?raw=true)",
		both + " ![a](https://github.com/<owner>/<repo>/raw/<commit>/issue-1/a.svg)",
		both + " ![a](https://raw.githubusercontent.com/<owner>/<repo>/main/issue-1/a.svg)",
		both + " ![a](../blob/main/issue-1/a.svg?raw=true)",
		both + " ![a](../blob/<commit>/issue-1/a.svg)",
		both + " `raw.githubusercontent.com`",
		"![a](https://raw.githubusercontent.com/<owner>/<repo>/<commit>/issue-1/a.svg)",
		"![a](../blob/<commit>/issue-1/a.svg?raw=true)",
	} {
		if len(imageAddressErrors(text)) == 0 {
			t.Errorf("no failure for: %s", text)
		}
	}
}
