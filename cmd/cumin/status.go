package main

// This file is `cumin status` and `cumin --version`. `cumin status` shows
// the Operator what cumin does now: the issues with an agent at work and the
// issues that wait for a Maintainer, read from the labels on GitHub, the
// issues that cumin cannot read in full with the limit, and the
// latest quota usage with the limits of now, the records of the current
// week and of the weeks before it, and whether cumin stops after its runs.
// It makes no minimal run and writes no file
// (docs/ja/designs/usage-limits/status.md). It also shows whether cumin
// polls: the last poll with its errors, the failed tool checks, and the
// agents that cumin run holds, read from the monitor file
// (docs/ja/designs-old/status-menu-bar.md, the topic on cumin status).
// The usage numbers go to the terminal only, never to a log.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/cloveclovedev/cumin-works/internal/core/config"
	"github.com/cloveclovedev/cumin-works/internal/core/state"
	"github.com/cloveclovedev/cumin-works/internal/platform/github"
	"github.com/cloveclovedev/cumin-works/internal/platform/keychain"
	"github.com/cloveclovedev/cumin-works/internal/quota"
	"github.com/cloveclovedev/cumin-works/internal/workflow"
)

// runStatus is `cumin status`.
func runStatus(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cumin status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configPath := fs.String("config", "", "path of the Host settings file (default ~/.config/cumin/config.toml)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitBadUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "cumin status: unexpected argument %q\nusage: cumin status [--config <path>]\n", fs.Arg(0))
		return exitBadUsage
	}
	path := *configPath
	if path == "" {
		var err error
		if path, err = config.DefaultPath(); err != nil {
			fmt.Fprintf(stderr, "cumin status: %v\n", err)
			return exitFailure
		}
	}
	settings, err := config.Load(path)
	if err != nil {
		fmt.Fprintf(stderr, "cumin status: %v\n", err)
		return exitFailure
	}
	dir, err := config.DefaultStateDir()
	if err != nil {
		fmt.Fprintf(stderr, "cumin status: %v\n", err)
		return exitFailure
	}
	ctx := context.Background()
	// The labels are read as cumin-core, the identity of cumin run. Only
	// its key is read, for each repository, so that a key that cannot be
	// read costs the lines of its owner only; the quota and the other
	// repositories are still shown.
	store, storeErr := keychain.Default(ctx)
	client := github.NewAppClient(github.DefaultBaseURL, nil)
	read := func(ctx context.Context, repo config.Repository) (github.RepositorySnapshot, error) {
		if storeErr != nil {
			return github.RepositorySnapshot{}, storeErr
		}
		owner := strings.ToLower(repo.Owner)
		clientID, err := coreClientID(settings, repo.Owner)
		if err != nil {
			return github.RepositorySnapshot{}, err
		}
		cred, err := readAppCredential(ctx, store, owner, config.AppCuminCore, clientID)
		if err != nil {
			return github.RepositorySnapshot{}, err
		}
		token, err := github.NewTokenSource(client, cred, config.AppCuminCore, repo.Owner, repo.Name).Token(ctx)
		if err != nil {
			return github.RepositorySnapshot{}, err
		}
		return client.ReadSnapshot(ctx, token, repo.Owner, repo.Name)
	}
	if err := writeStatus(ctx, stdout, settings, dir, now(), time.Local, read); err != nil {
		fmt.Fprintf(stderr, "cumin status: %v\n", err)
		return exitFailure
	}
	return exitOK
}

// coreClientID returns the Client ID of the cumin-core App of an owner.
// cumin status needs no other App, so a missing role App of the settings
// does not stop the report. Owner names ignore case, as in appClientIDs.
func coreClientID(settings *config.Settings, owner string) (string, error) {
	var found []string
	var id string
	for org, table := range settings.GitHubApps {
		if strings.EqualFold(org, owner) {
			found = append(found, org)
			id = table[config.AppCuminCore]
		}
	}
	switch {
	case len(found) > 1:
		slices.Sort(found)
		return "", fmt.Errorf("the settings have github_apps for %s more than once: %s", owner, strings.Join(found, ", "))
	case id == "":
		return "", fmt.Errorf("github_apps.%s.%s: no Client ID", owner, config.AppCuminCore)
	}
	return id, nil
}

// readRepository reads the snapshot of one target repository. cumin status
// reads the labels only, so it sends the poll query and not the second query
// of a poll, which reads the pull requests.
type readRepository func(ctx context.Context, repo config.Repository) (github.RepositorySnapshot, error)

// agentLabels are the status labels of an issue whose agent works: the
// Planner on a requirement issue (planning and accepting), the Implementer
// and the Reviewer on an implementation issue. A requirement issue with
// cumin/status/implementing has no agent of its own ("mark the requirement
// as in work").
var agentLabels = map[bool][]string{
	true:  {workflow.LabelPlanning, workflow.LabelAccepting},
	false: {workflow.LabelImplementing, workflow.LabelReviewing},
}

// agentsAtWorkNote is the line under the heading of the agents at work. The
// labels do not say whether the agent of an issue runs: an issue keeps its
// label and waits for the next start at a quota limit, and while cumin stops
// after the current runs.
const agentsAtWorkNote = "(an issue here can wait with no agent, only while agent starts are stopped or a stop after the current runs is requested)"

var maintainerLabels = []string{workflow.LabelAwaitingPlanReview, workflow.LabelAwaitingMergeDecision, workflow.LabelAwaitingAcceptance, workflow.LabelAwaitingDecision}

// writeStatus writes the whole report. A repository that cannot be read
// is named with the reason, and the report goes on; the error then says
// that the report is not complete. The times of the report use loc;
// cumin status passes the time zone of the Host.
func writeStatus(ctx context.Context, w io.Writer, settings *config.Settings, stateDir string, at time.Time, loc *time.Location, read readRepository) error {
	writeQuota(w, settings, stateDir, at, loc)
	writeWeeks(w, settings.Status.Weeks, stateDir, at, loc)
	writeStopRequest(w, stateDir, loc)
	held, monitorRead := writeLastPoll(w, settings, stateDir, at, loc)

	var working, waiting, unread, failed []string
	for _, repo := range settings.Repositories {
		snapshot, err := read(ctx, repo)
		if err != nil {
			failed = append(failed, fmt.Sprintf("  %s: not read: %v", repo, err))
			continue
		}
		// The snapshot holds no requirement issue of an unread issue, so
		// such an issue is in no other list.
		for _, issue := range snapshot.Unread {
			unread = append(unread, fmt.Sprintf("  %s #%d %s", repo, issue.Issue, issue.Limit))
		}
		visit := func(issue github.Issue, requirement bool) {
			for _, label := range issue.Labels {
				line := fmt.Sprintf("  %s #%d %s", repo, issue.Number, label)
				switch {
				case slices.Contains(agentLabels[requirement], label):
					working = append(working, line)
				case slices.Contains(maintainerLabels, label):
					waiting = append(waiting, line)
				}
			}
		}
		for _, requirement := range snapshot.RequirementIssues {
			visit(requirement, true)
			for _, sub := range requirement.SubIssues {
				if !sub.Closed {
					visit(sub, false)
				}
			}
		}
	}
	if monitorRead {
		writeList(w, "Agents at work (as cumin run holds them, from the monitor file):", held)
	}
	writeList(w, "Agents at work (from the labels on GitHub):\n"+agentsAtWorkNote, working)
	writeList(w, "Waiting for a Maintainer:", waiting)
	if len(unread) > 0 {
		writeList(w, "Issues that cumin cannot read in full:", unread)
	}
	if len(failed) > 0 {
		writeList(w, "Repositories not read:", failed)
		return fmt.Errorf("%d of %d repositories were not read", len(failed), len(settings.Repositories))
	}
	return nil
}

// writeStopRequest says that cumin stops after its runs, when the Operator
// asked for it with `cumin stop --after-current-runs`. cumin run removes the
// request when it exits, so the lines are there only while that stop is asked
// for or going on. The runs that it waits for are the agents at work below.
func writeStopRequest(w io.Writer, stateDir string, loc *time.Location) {
	request, found, err := state.ReadStopRequest(filepath.Join(stateDir, state.StopRequestFileName))
	switch {
	case err != nil:
		fmt.Fprintln(w)
		fmt.Fprintf(w, "Stop:\n  the stop request file was not read: %v\n", err)
	case found:
		fmt.Fprintln(w)
		fmt.Fprintf(w, "Stop:\n  stopping after the current runs, requested at %s: cumin starts no new work and exits when the agents at work have ended\n", stamp(request.RequestedAt, loc))
	}
}

// lastPollOldAfter is how many times poll_interval the last poll may be old.
// cumin run ends a poll every poll_interval, so one late poll is not old.
const lastPollOldAfter = 3

// writeLastPoll says whether cumin polls, from the monitor file that cumin
// run writes: the time of the last poll with its age, each error of that
// poll, and the failed tool checks. It returns the lines of the agents that cumin run holds, and whether
// the file was read. A file that is missing or unreadable costs these lines
// only: the rest of the report is still shown, and the exit code does not
// change.
func writeLastPoll(w io.Writer, settings *config.Settings, stateDir string, at time.Time, loc *time.Location) (held []string, read bool) {
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Last poll:")
	path := filepath.Join(stateDir, state.MonitorFileName)
	monitor, found, err := state.ReadMonitorFile(path)
	switch {
	case err != nil:
		fmt.Fprintf(w, "  the monitor file was not read: %s\n", printable(err.Error()))
		return nil, false
	case !found:
		fmt.Fprintf(w, "  no monitor file (%s): cumin run writes it after its first poll, so cumin did not run on this Host\n", path)
		return nil, false
	}
	age := at.Sub(monitor.LastPoll.At).Round(time.Second)
	fmt.Fprintf(w, "  at %s (%s ago)\n", stamp(monitor.LastPoll.At, loc), age)
	if limit := lastPollOldAfter * settings.PollInterval; age > limit {
		fmt.Fprintf(w, "  the last poll is old: over the limit of %s (%d times poll_interval). cumin stopped, or the Host slept\n", limit, lastPollOldAfter)
	}
	fmt.Fprintf(w, "  errors of the last poll: %d\n", len(monitor.LastPoll.Errors))
	for _, failure := range monitor.LastPoll.Errors {
		fmt.Fprintf(w, "    %s: %s\n", printable(failure.Repository), printable(failure.Message))
	}
	writeFailedToolChecks(w, monitor.FailedToolChecks)
	for _, agent := range monitor.Agents {
		held = append(held, fmt.Sprintf("  %s #%d %s (%s): %s", printable(agent.Repository), agent.Issue, printable(agent.Role), printable(agent.Request), printable(agent.Title)))
	}
	return held, true
}

// writeFailedToolChecks lists each tool check that failed at the last poll
// of its repository, under the repository, from the monitor file. While a
// check fails, cumin starts no agent for that repository ("stop agent
// starts"), so the line of the repository says that its agent starts wait.
func writeFailedToolChecks(w io.Writer, failed []state.MonitorFailedToolChecks) {
	if len(failed) == 0 {
		fmt.Fprintln(w, "  failed tool checks: none at the last poll")
		return
	}
	fmt.Fprintln(w, "  failed tool checks:")
	for _, repository := range failed {
		fmt.Fprintf(w, "    %s: agent starts of this repository wait until every tool check passes\n", printable(repository.Repository))
		for _, command := range repository.Commands {
			fmt.Fprintf(w, "      %s\n", printable(command))
		}
	}
}

// printable is a text of the monitor file (a title, a message) without its
// control characters, so that none of them reaches the terminal.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

func writeList(w io.Writer, heading string, lines []string) {
	fmt.Fprintln(w)
	fmt.Fprintln(w, heading)
	if len(lines) == 0 {
		fmt.Fprintln(w, "  none")
		return
	}
	for _, line := range lines {
		fmt.Fprintln(w, line)
	}
}

// readAgainLine is the line on the agent starts when the stored usage was
// read before the last removal of the limit reset (CWK-LIMIT-013, "read
// after the removal").
const readAgainLine = "agent starts: cumin reads the usage again before the next start (the limit reset was removed after this read)"

// writeQuota writes the latest usage that cumin run kept, the limits at
// the time of the report, the allowance, and the limit reset
// (CWK-HOST-004). A usage read before the last removal of the limit reset
// decides no line "agent starts" and no next try time: cumin run reads the
// usage again before the next start.
func writeQuota(w io.Writer, settings *config.Settings, stateDir string, at time.Time, loc *time.Location) {
	fmt.Fprintln(w, "Quota:")
	// The limit reset file does not depend on the usage, so its line is
	// also there before the first read.
	var allowance quota.Allowance
	limitReset, err := state.ReadLimitReset(filepath.Join(stateDir, state.LimitResetFileName))
	if err != nil {
		fmt.Fprintf(w, "  the limit reset file was not read: %v\n", err)
	}
	allowance.WeeklyUntil = limitReset.ExpiresAt
	stored, ok := state.Open(filepath.Join(stateDir, stateFileName), nil).Quota()
	if !ok {
		fmt.Fprintln(w, "  not read yet: cumin run reads the usage before its first start")
		writeLimitReset(w, allowance.WeeklyUntil, at, loc)
		return
	}
	if read, err := state.ReadAllowance(filepath.Join(stateDir, state.AllowanceFileName)); err != nil {
		fmt.Fprintf(w, "  the allowance file was not read: %v\n", err)
	} else {
		allowance.FiveHourUntil = read.FiveHourUntil
	}
	usage := quota.StoredUsage(stored)
	decision := quota.Decide(usage, settings.Quota, allowance, at)
	fmt.Fprintf(w, "  read at %s\n", stamp(stored.ReadAt, loc))
	fmt.Fprintf(w, "  5h window:     %s used, limit %s, resets at %s\n",
		percent(stored.FiveHour.Utilization), percentOf(decision.FiveHourLimit), stamp(stored.FiveHour.ResetsAt, loc))
	fmt.Fprintf(w, "  weekly window: %s used, limit %s, resets at %s\n",
		percent(stored.Weekly.Utilization), percentOf(decision.WeeklyLimit), stamp(stored.Weekly.ResetsAt, loc))
	if at.Before(allowance.FiveHourUntil) {
		fmt.Fprintf(w, "  allowance: the 5h limit is 100%% until %s\n", stamp(allowance.FiveHourUntil, loc))
	}
	writeLimitReset(w, allowance.WeeklyUntil, at, loc)
	if quota.ReadBeforeRemoval(stored.ReadAt, limitReset.RemovedAt, at) {
		// cumin run decides no start from this usage ("read after the
		// removal"), so the report shows no decision from it either.
		fmt.Fprintln(w, "  "+readAgainLine)
		return
	}
	if decision.Allows() {
		fmt.Fprintln(w, "  agent starts: go on")
		return
	}
	names := make([]string, len(decision.Stopped))
	for i, name := range decision.Stopped {
		names[i] = string(name)
	}
	line := "  agent starts: stopped by the " + strings.Join(names, " and the ") + " window"
	if next, ok := quota.NextTry(usage, settings.Quota, allowance, at); ok {
		line += ", next try at " + stamp(next, loc)
	}
	fmt.Fprintln(w, line)
}

// writeLimitReset writes the one line on the limit reset (CWK-HOST-004):
// none, a limit reset with its expiry, or an expired registration with its
// expiry. A zero expiry is no registration.
func writeLimitReset(w io.Writer, expiry, at time.Time, loc *time.Location) {
	switch {
	case expiry.IsZero():
		fmt.Fprintln(w, "  limit reset: none")
	case at.Before(expiry):
		fmt.Fprintf(w, "  limit reset: the weekly limit is 100%% until %s\n", stamp(expiry, loc))
	default:
		fmt.Fprintf(w, "  limit reset: expired at %s\n", stamp(expiry, loc))
	}
}

// stoppedCauses are the causes of the stopped time in the week record file,
// in the order of a line of the block "Weeks:". They are the names that
// cumin run writes.
var stoppedCauses = []string{string(quota.FiveHour), string(quota.Weekly), state.CauseUnread}

// writeWeeks writes the records of the week record file that cumin run
// keeps (CWK-LIMIT-009, CWK-LIMIT-011): one line for the current week, and
// one line for each record of the last past weeks, newest first. A record
// of the last past weeks resets in the 7*past days before at. A week
// without a record has no line, but it counts as one of the past weeks.
// The current week is the record whose reset time is after at. A file
// that is missing or unreadable costs these lines only: the exit code does
// not change.
func writeWeeks(w io.Writer, past int, stateDir string, at time.Time, loc *time.Location) {
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Weeks:")
	path := filepath.Join(stateDir, state.WeeksFileName)
	weeks, err := state.ReadWeeks(path)
	switch {
	case err != nil:
		fmt.Fprintf(w, "  the week record file was not read: %s\n", printable(err.Error()))
		return
	case len(weeks) == 0:
		fmt.Fprintf(w, "  no week record (%s): cumin run keeps one at each read of the usage\n", path)
		return
	}
	since := at.Add(-time.Duration(past) * 7 * 24 * time.Hour)
	var lines []string
	for i := len(weeks) - 1; i >= 0; i-- {
		week := weeks[i]
		current := week.ResetsAt.After(at)
		if !current && !week.ResetsAt.After(since) {
			break
		}
		lines = append(lines, weekLine(week, current, loc))
	}
	if len(lines) == 0 {
		fmt.Fprintln(w, "  none")
	}
	for _, line := range lines {
		fmt.Fprintln(w, line)
	}
}

// weekLine is the line of one week record: the reset time, the weekly
// usage with the target of the record, whether a limit reset was
// registered at a read of the week, and the stopped time for each cause.
// A record that the stopped time created holds no read (HasRead).
func weekLine(week state.WeekRecord, current bool, loc *time.Location) string {
	line := "  resets at " + stamp(week.ResetsAt, loc)
	if current {
		line += " (current week)"
	}
	if week.HasRead() {
		line += fmt.Sprintf(": %s used, target %d%%", percent(week.Utilization), week.Target)
	} else {
		line += ": usage not read"
	}
	if week.LimitReset {
		line += ", limit reset: registered"
	} else {
		line += ", limit reset: none"
	}
	line += ", agent starts stopped for"
	for i, cause := range stoppedCauses {
		if i > 0 {
			line += ","
		}
		seconds := time.Duration(week.StoppedSeconds[cause] * float64(time.Second))
		line += fmt.Sprintf(" %s %s", cause, seconds.Round(time.Second))
	}
	return line
}

func percent(utilization float64) string { return percentOf(utilization * 100) }

func percentOf(p float64) string { return fmt.Sprintf("%.1f%%", p) }

func stamp(t time.Time, loc *time.Location) string { return t.In(loc).Format(time.DateTime) }

// version returns the version of the binary from the build information of
// Go: the version of the main module, and the commit when the build ran in
// a git checkout (runtime/debug, BuildInfo and BuildSetting).
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	v := info.Main.Version
	if v == "" {
		v = "(devel)"
	}
	var revision, modified string
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value
		}
	}
	if revision != "" {
		v += " " + revision
		if modified == "true" {
			v += " (modified)"
		}
	}
	return v
}
