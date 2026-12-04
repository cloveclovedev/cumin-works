// Package config loads the Host settings of cumin from a TOML file.
//
// The settings, defaults, and limits come from the settings table in
// docs/ja/requirements/cumin-core.md. docs/ja/development/configuration.md
// lists the keys.
package config

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Defaults and limits from the settings table.
const (
	defaultPollInterval        = 60 * time.Second
	defaultIdlePollInterval    = 5 * time.Minute
	defaultMaxIssuesInProgress = 1
	defaultMaxReviewRounds     = 5
	defaultMaxCheckFixRequests = 3
	defaultChecksWaitTime      = 60 * time.Minute
	defaultAgentTimeLimit      = 50 * time.Minute
	// The models are aliases, which follow the updates of Claude Code.
	defaultPlannerModel     = "fable"
	defaultImplementerModel = "opus"
	defaultReviewerModel    = "opus"
	defaultEffort           = "high"
	// A GitHub App installation token expires one hour after it is issued.
	maxAgentTimeLimit = 55 * time.Minute
	// A tool check must not hold the poll of a repository for long.
	defaultToolCheckTimeLimit = 10 * time.Second
	maxToolCheckTimeLimit     = 60 * time.Second
	// Notifications are on unless a Host or a repository turns them off.
	// A forgotten setting must not hide an issue that stopped.
	defaultNotifyDiscordEnabled = true
	// cumin status shows the current week and the 4 weeks before it.
	defaultStatusWeeks = 4
)

// Role is an agent role.
type Role string

const (
	RolePlanner     Role = "planner"
	RoleImplementer Role = "implementer"
	RoleReviewer    Role = "reviewer"
)

// allRoles are the agent roles, in the order of the settings file.
var allRoles = []Role{RolePlanner, RoleImplementer, RoleReviewer}

// AllRoles returns the agent roles, in the order of the settings file.
func AllRoles() []Role { return slices.Clone(allRoles) }

// AllApps returns the names of the GitHub Apps that cumin needs for one
// owner: cumin-core and the three agent roles. cumin run reads a Client ID
// and a private key for each of them.
func AllApps() []string {
	apps := []string{AppCuminCore}
	for _, role := range allRoles {
		apps = append(apps, string(role))
	}
	return apps
}

// Messages of the limits that both the Host settings file and the file of a
// target repository check, so that the same value gives the same error.
const (
	limitAtLeastOne   = "must be 1 or more"
	limitMoreThanZero = "must be more than 0"
	limitIdleInterval = "must not be less than poll_interval"
	limitMergeMethod  = "%q must be one of squash, merge, rebase"
	limitCLI          = "%q is not supported: use %q"
	limitEffort       = "%q must be empty or one of low, medium, high, xhigh, max"
)

// AppCuminCore is the name of the GitHub App of cumin itself in the
// github_apps table. The other names are the agent roles.
const AppCuminCore = "cumin-core"

// CLIClaudeCode is the only agent CLI that v0.1 supports.
const CLIClaudeCode = "claude-code"

// claudeCodeEfforts are the values of the setting effort with Claude Code
// (CWK-HOST-011). Empty means the default of the CLI. Claude Code runs at
// its default effort on an unknown value, so cumin checks the value.
var claudeCodeEfforts = []string{"", "low", "medium", "high", "xhigh", "max"}

// defaultCLIPath is the executable of the CLI, found on PATH.
const defaultCLIPath = "claude"

// MergeMethod is how cumin merges a pull request.
type MergeMethod string

const (
	MergeSquash MergeMethod = "squash"
	MergeMerge  MergeMethod = "merge"
	MergeRebase MergeMethod = "rebase"
)

// Settings holds the Host settings after defaults and limit checks.
type Settings struct {
	Repositories []Repository
	PollInterval time.Duration
	// IdlePollInterval is how often cumin polls a repository with no issue
	// in work. It is never less than PollInterval.
	IdlePollInterval    time.Duration
	MaxIssuesInProgress int // for each repository
	WorkDir             string
	MaxReviewRounds     int
	MaxCheckFixRequests int
	// ChecksWaitTime is how long cumin waits for every required check to
	// report on the head commit, before it stops the issue for a Maintainer.
	ChecksWaitTime time.Duration
	MergeMethod    MergeMethod
	// PriorityLabels are the labels that order the starts, highest
	// priority first. Only the .cumin/config.toml of a repository sets
	// them (WithRepository): the labels live in the repository, and
	// scripts/setup-repo.sh reads that file to offer the missing ones. Nil
	// means that the repository names none: the labels are then
	// DefaultPriorityLabels, and cumin creates them (PriorityLabelNames).
	// A list of the file names labels of the organization, which cumin
	// never creates or changes.
	PriorityLabels []string
	// ProtectedPaths are the paths that agents keep unchanged. Only the
	// .cumin/config.toml of a repository sets them (WithRepository): the
	// check of GitHub Actions, which enforces them, reads that file. Nil
	// means that the repository names none: the list is then
	// DefaultProtectedPaths. A list of the file replaces the default list,
	// so an empty list protects nothing.
	ProtectedPaths []string
	// ToolChecks are the commands that prove that the tools of the agents
	// work on the Host, in the order of the file. Only the
	// .cumin/config.toml of a repository sets them (WithRepository): cumin
	// runs them on the Host, so a Maintainer approves each one through the
	// protected path .cumin/. Empty means that the repository checks no
	// tool.
	ToolChecks []ToolCheck
	Roles      map[Role]RoleSettings
	Quota      QuotaSettings
	Notify     NotifySettings
	Status     StatusSettings
	// GitHubApps maps an organization to the Client ID of each GitHub App.
	// The inner key is AppCuminCore or a Role. `cumin setup` writes the
	// table, so it can be empty.
	GitHubApps map[string]map[string]string
}

// DefaultPriorityLabels are the priority labels of a repository whose
// settings name none, highest priority first. cumin creates them when they
// are missing, as it creates its other labels.
func DefaultPriorityLabels() []string {
	return []string{"cumin/priority/P0", "cumin/priority/P1", "cumin/priority/P2", "cumin/priority/P3"}
}

// PriorityLabelNames returns the priority labels that apply, highest
// priority first: the list of the settings, or the default labels.
func (s *Settings) PriorityLabelNames() []string {
	if s.PriorityLabels == nil {
		return DefaultPriorityLabels()
	}
	return s.PriorityLabels
}

// DefaultProtectedPaths are the protected paths of a repository whose
// settings name none. The check of GitHub Actions holds the same list
// (scripts/setup-repo/protected-paths.yml).
func DefaultProtectedPaths() []string {
	return []string{".cumin/", "CLAUDE.md", "AGENTS.md", ".claude/"}
}

// ProtectedPathEntries returns the protected paths that apply: the list of
// the settings, or the default list. cumin does not check the entries: the
// check of GitHub Actions is the only judge.
func (s *Settings) ProtectedPathEntries() []string {
	if s.ProtectedPaths == nil {
		return DefaultProtectedPaths()
	}
	return s.ProtectedPaths
}

// checkPriorityLabels returns what is wrong with a list of priority labels
// of a repository file, or an empty string. GitHub label names ignore case,
// so two names that differ only in case are the same label.
func checkPriorityLabels(labels []string) string {
	if len(labels) == 0 {
		return "must name one label or more, highest priority first. Remove the key to use the default labels"
	}
	seen := map[string]bool{}
	for _, label := range labels {
		lower := strings.ToLower(label)
		switch {
		case label == "" || strings.TrimSpace(label) != label:
			return fmt.Sprintf("%q is not a label name: it is empty, or it starts or ends with a space", label)
		case seen[lower]:
			return fmt.Sprintf("%q is listed more than once", label)
		}
		seen[lower] = true
	}
	return ""
}

// ToolCheck is one tool check of a repository: a command that passes when
// its exit code is 0 inside the time limit.
type ToolCheck struct {
	// Command is the program and its arguments. No shell reads it.
	Command   []string
	TimeLimit time.Duration
}

// Repository is a target repository.
type Repository struct {
	Owner string
	Name  string
}

func (r Repository) String() string { return r.Owner + "/" + r.Name }

// RoleSettings holds the settings of one agent role.
type RoleSettings struct {
	TimeLimit time.Duration
	CLI       string
	// CLIPath is the executable of the CLI. A relative name is found on
	// PATH. Tests point it at a fake CLI.
	CLIPath string
	// Model is the model of the CLI. The order of strength is the default
	// of the role, the Host file, then the repository file. Empty means
	// the default model of the CLI.
	Model string
	// Effort is the effort of the CLI, in the same order of strength.
	// Empty means the default effort of the CLI.
	Effort string
}

// NotifySettings holds how cumin notifies that it needs attention.
// A target repository may change these keys in its .cumin/config.toml.
type NotifySettings struct {
	// DiscordEnabled is the setting notify.discord.enabled. When it is
	// false, cumin changes labels and writes comments as usual and sends
	// no message.
	DiscordEnabled bool
}

// StatusSettings holds what `cumin status` shows. Only the Host settings
// file sets them.
type StatusSettings struct {
	// Weeks is the setting status.weeks: how many weeks before the current
	// week cumin status shows from the week record file.
	Weeks int
}

// DefaultPath returns the default path of the Host settings file.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the home directory: %w", err)
	}
	return filepath.Join(home, ".config", "cumin", "config.toml"), nil
}

// DefaultStateDir returns the directory of the files that cumin run
// writes on the Host: ~/.local/state/cumin (docs/ja/designs-old/cumin-core.md,
// the topic on the files of the Host).
func DefaultStateDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the home directory: %w", err)
	}
	return filepath.Join(home, ".local", "state", "cumin"), nil
}

// duration accepts only a string such as "60s". A bare TOML integer is an
// error, because it has no unit.
type duration time.Duration

func (d *duration) UnmarshalText(text []byte) error {
	v, err := time.ParseDuration(string(text))
	if err != nil {
		return err
	}
	*d = duration(v)
	return nil
}

// file mirrors the TOML file. Load fills it with the defaults before it
// decodes, so a key that is not in the file keeps its default.
type file struct {
	Repositories        []string `toml:"repositories"`
	PollInterval        duration `toml:"poll_interval"`
	IdlePollInterval    duration `toml:"idle_poll_interval"`
	MaxIssuesInProgress int      `toml:"max_issues_in_progress"`
	WorkDir             string   `toml:"work_dir"`
	MaxReviewRounds     int      `toml:"max_review_rounds"`
	MaxCheckFixRequests int      `toml:"max_check_fix_requests"`
	ChecksWaitTime      duration `toml:"checks_wait_time"`
	MergeMethod         string   `toml:"merge_method"`
	Roles               struct {
		Planner     fileRole `toml:"planner"`
		Implementer fileRole `toml:"implementer"`
		Reviewer    fileRole `toml:"reviewer"`
	} `toml:"roles"`
	Quota      fileQuota                    `toml:"quota"`
	Notify     fileNotify                   `toml:"notify"`
	Status     fileStatus                   `toml:"status"`
	GitHubApps map[string]map[string]string `toml:"github_apps"`
}

type fileStatus struct {
	Weeks int `toml:"weeks"`
}

type fileNotify struct {
	Discord fileNotifyDiscord `toml:"discord"`
}

type fileNotifyDiscord struct {
	Enabled bool `toml:"enabled"`
}

type fileRole struct {
	TimeLimit duration `toml:"time_limit"`
	CLI       string   `toml:"cli"`
	CLIPath   string   `toml:"cli_path"`
	Model     string   `toml:"model"`
	Effort    string   `toml:"effort"`
}

func defaults() file {
	role := fileRole{TimeLimit: duration(defaultAgentTimeLimit), CLI: CLIClaudeCode, CLIPath: defaultCLIPath, Effort: defaultEffort}
	f := file{
		PollInterval:        duration(defaultPollInterval),
		IdlePollInterval:    duration(defaultIdlePollInterval),
		MaxIssuesInProgress: defaultMaxIssuesInProgress,
		MaxReviewRounds:     defaultMaxReviewRounds,
		MaxCheckFixRequests: defaultMaxCheckFixRequests,
		ChecksWaitTime:      duration(defaultChecksWaitTime),
		MergeMethod:         string(MergeSquash),
		Quota:               defaultQuota(),
		Notify:              fileNotify{Discord: fileNotifyDiscord{Enabled: defaultNotifyDiscordEnabled}},
		Status:              fileStatus{Weeks: defaultStatusWeeks},
	}
	f.Roles.Planner, f.Roles.Implementer, f.Roles.Reviewer = role, role, role
	f.Roles.Planner.Model = defaultPlannerModel
	f.Roles.Implementer.Model = defaultImplementerModel
	f.Roles.Reviewer.Model = defaultReviewerModel
	return f
}

// Load reads the settings file at path. Each error names the key, or the
// path when the file cannot be read.
func Load(path string) (*Settings, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read the settings file: %w", err)
	}

	f := defaults()
	md, err := toml.Decode(string(data), &f)
	if err != nil {
		// The parser stops at the first syntax or type error. Its message
		// has the line and the full key.
		return nil, fmt.Errorf("settings file %s: %w", path, err)
	}
	// Report unknown keys and invalid values together.
	var errs []error
	for _, key := range md.Undecoded() {
		errs = append(errs, fmt.Errorf("%s: unknown key", key))
	}
	s, err := f.settings()
	if err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("settings file %s:\n%w", path, errors.Join(errs...))
	}
	return s, nil
}

var repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// settings checks the limits and converts the file to Settings. It reports
// every problem, not only the first.
func (f file) settings() (*Settings, error) {
	var errs []error
	fail := func(key, format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s: %s", key, fmt.Sprintf(format, args...)))
	}

	s := &Settings{
		PollInterval:        time.Duration(f.PollInterval),
		IdlePollInterval:    time.Duration(f.IdlePollInterval),
		MaxIssuesInProgress: f.MaxIssuesInProgress,
		MaxReviewRounds:     f.MaxReviewRounds,
		MaxCheckFixRequests: f.MaxCheckFixRequests,
		ChecksWaitTime:      time.Duration(f.ChecksWaitTime),
		MergeMethod:         MergeMethod(f.MergeMethod),
		Roles:               map[Role]RoleSettings{},
		Notify:              NotifySettings{DiscordEnabled: f.Notify.Discord.Enabled},
		Status:              StatusSettings{Weeks: f.Status.Weeks},
		GitHubApps:          f.GitHubApps,
	}

	if len(f.Repositories) == 0 {
		fail("repositories", "is required: list one target repository or more")
	}
	seen := map[string]bool{}
	for i, name := range f.Repositories {
		key := fmt.Sprintf("repositories[%d]", i)
		if !repositoryPattern.MatchString(name) {
			fail(key, "%q must have the form <owner>/<repo>", name)
			continue
		}
		// GitHub does not distinguish upper case and lower case in names.
		lower := strings.ToLower(name)
		if seen[lower] {
			fail(key, "%q is listed more than once", name)
			continue
		}
		seen[lower] = true
		owner, repo, _ := strings.Cut(name, "/")
		s.Repositories = append(s.Repositories, Repository{Owner: owner, Name: repo})
	}

	if s.PollInterval <= 0 {
		fail("poll_interval", limitMoreThanZero)
	}
	if s.IdlePollInterval < s.PollInterval {
		fail("idle_poll_interval", limitIdleInterval)
	}
	if s.MaxIssuesInProgress < 1 {
		fail("max_issues_in_progress", limitAtLeastOne)
	}
	if s.MaxReviewRounds < 1 {
		fail("max_review_rounds", limitAtLeastOne)
	}
	if s.MaxCheckFixRequests < 1 {
		fail("max_check_fix_requests", limitAtLeastOne)
	}
	if s.ChecksWaitTime <= 0 {
		fail("checks_wait_time", limitMoreThanZero)
	}
	switch s.MergeMethod {
	case MergeSquash, MergeMerge, MergeRebase:
	default:
		fail("merge_method", limitMergeMethod, f.MergeMethod)
	}

	workDir, err := expandHome(f.WorkDir)
	switch {
	case f.WorkDir == "":
		fail("work_dir", "is required")
	case err != nil:
		fail("work_dir", "%v", err)
	}
	s.WorkDir = workDir

	roles := []struct {
		role Role
		file fileRole
	}{
		{RolePlanner, f.Roles.Planner},
		{RoleImplementer, f.Roles.Implementer},
		{RoleReviewer, f.Roles.Reviewer},
	}
	for _, r := range roles {
		key := "roles." + string(r.role)
		limit := time.Duration(r.file.TimeLimit)
		if limit <= 0 || limit > maxAgentTimeLimit {
			fail(key+".time_limit", "must be more than 0, and %d minutes or less", int(maxAgentTimeLimit.Minutes()))
		}
		if r.file.CLI != CLIClaudeCode {
			fail(key+".cli", limitCLI, r.file.CLI, CLIClaudeCode)
		}
		if r.file.CLIPath == "" {
			fail(key+".cli_path", "must not be empty")
		}
		if !slices.Contains(claudeCodeEfforts, r.file.Effort) {
			fail(key+".effort", limitEffort, r.file.Effort)
		}
		s.Roles[r.role] = RoleSettings{TimeLimit: limit, CLI: r.file.CLI, CLIPath: r.file.CLIPath, Model: r.file.Model, Effort: r.file.Effort}
	}

	s.Quota = f.Quota.settings(fail)
	if s.Status.Weeks < 0 {
		fail("status.weeks", "must be 0 or more")
	}

	// Sorted, so that the same file always gives the same error text.
	for _, org := range slices.Sorted(maps.Keys(f.GitHubApps)) {
		apps := f.GitHubApps[org]
		for _, app := range slices.Sorted(maps.Keys(apps)) {
			clientID := apps[app]
			key := "github_apps." + org + "." + app
			switch app {
			case AppCuminCore, string(RolePlanner), string(RoleImplementer), string(RoleReviewer):
			default:
				fail(key, "unknown GitHub App name")
				continue
			}
			if clientID == "" {
				fail(key, "must not be empty")
			}
		}
	}

	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return s, nil
}

// expandHome replaces a leading "~/" with the home directory.
func expandHome(path string) (string, error) {
	rest, ok := strings.CutPrefix(path, "~/")
	if !ok {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the home directory: %w", err)
	}
	return filepath.Join(home, rest), nil
}
