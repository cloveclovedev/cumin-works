package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// required has only the keys that have no default.
const required = `
repositories = ["example-org/example-repo"]
work_dir = "/tmp/cumin-work"
`

// defaultModels are the default models of the settings table.
var defaultModels = map[Role]string{RolePlanner: "fable", RoleImplementer: "opus", RoleReviewer: "opus"}

// defaultRoleSettings are the default settings of a role whose default
// model is model.
func defaultRoleSettings(model string) RoleSettings {
	return RoleSettings{TimeLimit: 50 * time.Minute, CLI: CLIClaudeCode, CLIPath: "claude", Model: model, Effort: "high"}
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadAppliesDefaults(t *testing.T) {
	s, err := Load(writeFile(t, required))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if len(s.Repositories) != 1 || s.Repositories[0].String() != "example-org/example-repo" {
		t.Errorf("Repositories = %v", s.Repositories)
	}
	if s.WorkDir != "/tmp/cumin-work" {
		t.Errorf("WorkDir = %q", s.WorkDir)
	}
	if s.PollInterval != 60*time.Second {
		t.Errorf("PollInterval = %v, want 60s", s.PollInterval)
	}
	if s.IdlePollInterval != 5*time.Minute {
		t.Errorf("IdlePollInterval = %v, want 5m", s.IdlePollInterval)
	}
	if s.MaxIssuesInProgress != 1 {
		t.Errorf("MaxIssuesInProgress = %d, want 1", s.MaxIssuesInProgress)
	}
	if s.MaxReviewRounds != 5 {
		t.Errorf("MaxReviewRounds = %d, want 5", s.MaxReviewRounds)
	}
	if s.MaxCheckFixRequests != 3 {
		t.Errorf("MaxCheckFixRequests = %d, want 3", s.MaxCheckFixRequests)
	}
	if s.ChecksWaitTime != 60*time.Minute {
		t.Errorf("ChecksWaitTime = %v, want 60m", s.ChecksWaitTime)
	}
	if s.MergeMethod != MergeSquash {
		t.Errorf("MergeMethod = %q, want squash", s.MergeMethod)
	}
	for role, model := range defaultModels {
		want := defaultRoleSettings(model)
		if got := s.Roles[role]; got != want {
			t.Errorf("Roles[%s] = %+v, want %+v", role, got, want)
		}
	}
	if !s.Notify.DiscordEnabled {
		t.Error("Notify.DiscordEnabled = false, want true by default")
	}
	if len(s.GitHubApps) != 0 {
		t.Errorf("GitHubApps = %v, want empty", s.GitHubApps)
	}
	if s.Status.Weeks != 4 {
		t.Errorf("Status.Weeks = %d, want 4", s.Status.Weeks)
	}
}

// status.weeks may be 0, so that cumin status shows the current week only.
// A negative value fails and names the key.
func TestLoadReadsTheStatusWeeks(t *testing.T) {
	s, err := Load(writeFile(t, required+"\n[status]\nweeks = 0\n"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.Status.Weeks != 0 {
		t.Errorf("Status.Weeks = %d, want 0", s.Status.Weeks)
	}

	_, err = Load(writeFile(t, required+"\n[status]\nweeks = -1\n"))
	if err == nil || !strings.Contains(err.Error(), "status.weeks: must be 0 or more") {
		t.Errorf("weeks = -1 gave %v, want an error that names status.weeks", err)
	}
}

// The Host turns the notifications off with one key. A repository may turn
// them on again (repository_test.go).
func TestLoadReadsTheNotifySetting(t *testing.T) {
	s, err := Load(writeFile(t, required+"\n[notify.discord]\nenabled = false\n"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.Notify.DiscordEnabled {
		t.Error("Notify.DiscordEnabled = true, want false")
	}

	_, err = Load(writeFile(t, required+"\n[notify.discord]\nenabled = false\nchannel = \"general\"\n"))
	if err == nil || !strings.Contains(err.Error(), "notify.discord.channel: unknown key") {
		t.Errorf("an unknown key under notify gave %v, want an error that names it", err)
	}
}

func TestLoadReadsEveryKey(t *testing.T) {
	s, err := Load(writeFile(t, `
repositories = ["example-org/first", "example-org/second"]
work_dir = "/tmp/cumin-work"
poll_interval = "30s"
idle_poll_interval = "10m"
max_issues_in_progress = 2
max_review_rounds = 4
max_check_fix_requests = 4
checks_wait_time = "90m"
merge_method = "rebase"

[roles.implementer]
time_limit = "55m"
cli_path = "/opt/example/bin/claude"
model = "example-model"
effort = "xhigh"

[github_apps.example-org]
cumin-core = "client-id-core"
planner = "client-id-planner"
implementer = "client-id-implementer"
reviewer = "client-id-reviewer"
`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if len(s.Repositories) != 2 || s.Repositories[1] != (Repository{"example-org", "second"}) {
		t.Errorf("Repositories = %v", s.Repositories)
	}
	if s.PollInterval != 30*time.Second || s.IdlePollInterval != 10*time.Minute || s.MaxIssuesInProgress != 2 ||
		s.MaxReviewRounds != 4 || s.MaxCheckFixRequests != 4 || s.ChecksWaitTime != 90*time.Minute ||
		s.MergeMethod != MergeRebase {
		t.Errorf("top-level settings = %+v", s)
	}
	want := RoleSettings{TimeLimit: 55 * time.Minute, CLI: CLIClaudeCode, CLIPath: "/opt/example/bin/claude", Model: "example-model", Effort: "xhigh"}
	if got := s.Roles[RoleImplementer]; got != want {
		t.Errorf("Roles[implementer] = %+v, want %+v", got, want)
	}
	// A role that is not in the file keeps the defaults.
	if got := s.Roles[RoleReviewer].TimeLimit; got != 50*time.Minute {
		t.Errorf("Roles[reviewer].TimeLimit = %v, want 50m", got)
	}
	if got := s.GitHubApps["example-org"][AppCuminCore]; got != "client-id-core" {
		t.Errorf("GitHubApps[example-org][cumin-core] = %q", got)
	}
}

func TestLoadExpandsHomeInWorkDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	s, err := Load(writeFile(t, `
repositories = ["example-org/example-repo"]
work_dir = "~/cumin-work"
`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if want := filepath.Join(home, "cumin-work"); s.WorkDir != want {
		t.Errorf("WorkDir = %q, want %q", s.WorkDir, want)
	}
}

// Each case breaks one limit of the settings table. The error must name the
// full key.
func TestLoadRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantKey string
	}{
		{"no repositories", `work_dir = "/w"`, "repositories:"},
		{"empty repositories", `repositories = []` + "\n" + `work_dir = "/w"`, "repositories:"},
		{"repository without owner", `repositories = ["example-repo"]` + "\n" + `work_dir = "/w"`, "repositories[0]:"},
		{"repository with three parts", `repositories = ["a/b/c"]` + "\n" + `work_dir = "/w"`, "repositories[0]:"},
		{"duplicate repository", `repositories = ["example-org/a", "Example-Org/A"]` + "\n" + `work_dir = "/w"`, "repositories[1]:"},
		{"no work_dir", `repositories = ["example-org/a"]`, "work_dir:"},
		{"empty work_dir", `repositories = ["example-org/a"]` + "\n" + `work_dir = ""`, "work_dir:"},
		{"poll_interval zero", required + `poll_interval = "0s"`, "poll_interval:"},
		{"poll_interval negative", required + `poll_interval = "-1s"`, "poll_interval:"},
		{"poll_interval without unit", required + `poll_interval = 60`, `"poll_interval"`},
		{"idle_poll_interval less than poll_interval", required + `idle_poll_interval = "59s"`, "idle_poll_interval:"},
		{"poll_interval more than the default idle_poll_interval", required + `poll_interval = "6m"`, "idle_poll_interval:"},
		{"max_issues_in_progress zero", required + `max_issues_in_progress = 0`, "max_issues_in_progress:"},
		{"max_review_rounds zero", required + `max_review_rounds = 0`, "max_review_rounds:"},
		{"max_check_fix_requests zero", required + `max_check_fix_requests = 0`, "max_check_fix_requests:"},
		{"checks_wait_time zero", required + `checks_wait_time = "0s"`, "checks_wait_time:"},
		{"checks_wait_time negative", required + `checks_wait_time = "-1m"`, "checks_wait_time:"},
		{"checks_wait_time without unit", required + `checks_wait_time = 60`, `"checks_wait_time"`},
		{"checks_wait_time wrong format", required + `checks_wait_time = "one hour"`, `"checks_wait_time"`},
		{"merge_method unknown", required + `merge_method = "fast-forward"`, "merge_method:"},
		{"time_limit over 55 minutes", required + "[roles.implementer]\n" + `time_limit = "56m"`, "roles.implementer.time_limit:"},
		{"time_limit zero", required + "[roles.reviewer]\n" + `time_limit = "0s"`, "roles.reviewer.time_limit:"},
		{"cli not supported", required + "[roles.planner]\n" + `cli = "codex"`, "roles.planner.cli:"},
		{"effort unknown", required + "[roles.implementer]\n" + `effort = "bogus"`, "roles.implementer.effort:"},
		{"effort in upper case", required + "[roles.planner]\n" + `effort = "High"`, "roles.planner.effort:"},
		{"empty cli_path", required + "[roles.implementer]\n" + `cli_path = ""`, "roles.implementer.cli_path:"},
		{"empty client ID", required + "[github_apps.example-org]\n" + `implementer = ""`, "github_apps.example-org.implementer:"},
		{"unknown GitHub App", required + "[github_apps.example-org]\n" + `tester = "client-id"`, "github_apps.example-org.tester:"},
		{"wrong type", required + `max_review_rounds = "three"`, `"max_review_rounds"`},
		{"wrong type in a table", required + "[roles.implementer]\n" + `model = 5`, `"roles.implementer.model"`},
		{"unknown key", required + `pol_interval = "60s"`, "pol_interval: unknown key"},
		{"unknown role", required + "[roles.tester]\n" + `cli = "claude-code"`, "roles.tester: unknown key"},
		// request_command was the temporary setting of the poll before the
		// agent start was connected to it. A file that still has it fails.
		{"setting that was removed", required + `request_command = "/bin/echo"`, "request_command: unknown key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(writeFile(t, tt.content))
			if err == nil {
				t.Fatal("Load succeeded, want an error")
			}
			if !strings.Contains(err.Error(), tt.wantKey) {
				t.Errorf("error does not name %s:\n%v", tt.wantKey, err)
			}
		})
	}
}

func TestLoadAcceptsTimeLimitOf55Minutes(t *testing.T) {
	s, err := Load(writeFile(t, required+"[roles.implementer]\n"+`time_limit = "55m"`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := s.Roles[RoleImplementer].TimeLimit; got != 55*time.Minute {
		t.Errorf("TimeLimit = %v, want 55m", got)
	}
}

// Each value that the settings table allows loads for every role.
func TestLoadAcceptsEveryEffortOfEveryRole(t *testing.T) {
	for _, role := range allRoles {
		for _, effort := range []string{"", "low", "medium", "high", "xhigh", "max"} {
			s, err := Load(writeFile(t, fmt.Sprintf("%s[roles.%s]\neffort = %q\n", required, role, effort)))
			if err != nil {
				t.Errorf("Load with the effort %q of the %s: %v", effort, role, err)
				continue
			}
			if got := s.Roles[role].Effort; got != effort {
				t.Errorf("Roles[%s].Effort = %q, want %q", role, got, effort)
			}
		}
	}
}

// A role table that sets one key keeps the default of the others.
func TestLoadKeepsTheDefaultsOfTheOtherKeysOfARole(t *testing.T) {
	for role, model := range defaultModels {
		defaults := defaultRoleSettings(model)
		tests := []struct {
			line string
			set  func(*RoleSettings)
		}{
			{`time_limit = "40m"`, func(s *RoleSettings) { s.TimeLimit = 40 * time.Minute }},
			{`model = "example-model"`, func(s *RoleSettings) { s.Model = "example-model" }},
			{`effort = "low"`, func(s *RoleSettings) { s.Effort = "low" }},
			// An empty value is a value: the default of the CLI applies.
			{`model = ""`, func(s *RoleSettings) { s.Model = "" }},
			{`effort = ""`, func(s *RoleSettings) { s.Effort = "" }},
		}
		for _, tt := range tests {
			s, err := Load(writeFile(t, fmt.Sprintf("%s[roles.%s]\n%s\n", required, role, tt.line)))
			if err != nil {
				t.Errorf("Load with %s of the %s: %v", tt.line, role, err)
				continue
			}
			want := defaults
			tt.set(&want)
			if got := s.Roles[role]; got != want {
				t.Errorf("Roles[%s] with %s = %+v, want %+v", role, tt.line, got, want)
			}
		}
	}
}

func TestLoadReportsEveryProblem(t *testing.T) {
	_, err := Load(writeFile(t, required+`
poll_interval = "0s"
merge_method = "fast-forward"
pol_interval = "60s"
`))
	if err == nil {
		t.Fatal("Load succeeded, want an error")
	}
	for _, key := range []string{"poll_interval:", "merge_method:", "pol_interval: unknown key"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error does not name %s:\n%v", key, err)
		}
	}
}

func TestLoadMissingFileNamesThePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.toml")
	_, err := Load(path)
	if err == nil {
		t.Fatal("Load succeeded, want an error")
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("error does not name the path %s:\n%v", path, err)
	}
}

// The example in the settings reference must stay loadable.
func TestLoadAcceptsTheDocumentedExample(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "ja", "development", "configuration.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, found := strings.Cut(string(doc), "```toml\n")
	if !found {
		t.Fatal("configuration.md has no toml example")
	}
	example, _, _ := strings.Cut(rest, "```")

	t.Setenv("HOME", t.TempDir())
	if _, err := Load(writeFile(t, example)); err != nil {
		t.Errorf("the documented example does not load: %v", err)
	}
}
