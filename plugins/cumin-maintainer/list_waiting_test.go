package cuminmaintainer

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// This file tests the script list-waiting.sh of the skill session-start
// with a fake gh on PATH.

// fakeGhList answers each read of the script from a file of $FAKE_GH_DIR,
// named for what the script reads: "repo", "login", "issues",
// "events-<number>", "parent-<number>", and "tree-<number>". The file holds
// the text after the jq filter, because the fake runs no jq. A file
// <name>.fail makes that read fail with its text. A missing file gives an
// empty read with the exit code 0. The fake records its arguments in the
// file "calls", one line for each call.
const fakeGhList = `#!/bin/sh
printf "%s\n" "$*" >>"$FAKE_GH_DIR/calls"
name=unknown
number=
for arg in "$@"; do
	case $arg in
	number=*) number=${arg#number=} ;;
	esac
done
case "$*" in
"repo view"*) name=repo ;;
"api user"*) name=login ;;
*"parent {"*) name=parent-$number ;;
*"subIssues("*) name=tree-$number ;;
*) for arg in "$@"; do
	case $arg in
	repos/*/issues/*/events*) n=${arg%/events*}; name=events-${n##*/} ;;
	repos/*/issues\?*) name=issues ;;
	esac
done ;;
esac
if [ -f "$FAKE_GH_DIR/sleep" ]; then
	sleep "$(cat "$FAKE_GH_DIR/sleep")"
fi
if [ -f "$FAKE_GH_DIR/$name.fail" ]; then
	cat "$FAKE_GH_DIR/$name.fail" >&2
	exit 1
fi
if [ -f "$FAKE_GH_DIR/$name" ]; then
	cat "$FAKE_GH_DIR/$name"
fi
exit 0
`

// waitingIssues returns the answers of gh for the account the-maintainer.
// Four issues wait, one of each kind. Issue 20 is a requirement issue with
// the sub-issues 21 and 22. Issue 30 has no parent and no sub-issue. Issue
// 40 is a sub-issue of requirement issue 41. Issue 50 waits too, under
// requirement issue 20. Issue 60 holds no waiting label, issue 61 has
// another assignee, and issue 62 is closed.
func waitingIssues() map[string]string {
	return map[string]string{
		"repo":  "some-owner/some-repo\n",
		"login": "the-maintainer\n",
		"issues": "page\n" +
			"20\topen\tthe-maintainer\tcumin/status/awaiting-plan-review\thttps://github.com/some-owner/some-repo/issues/20\tAdd the report\n" +
			"21\topen\tthe-maintainer\tcumin/status/awaiting-merge-decision,risk/medium\thttps://github.com/some-owner/some-repo/issues/21\tWrite the report\n" +
			"30\topen\tsomeone-else,the-maintainer\tcumin/status/awaiting-decision\thttps://github.com/some-owner/some-repo/issues/30\tAsk a question\n" +
			"40\topen\tthe-maintainer\tcumin/status/awaiting-acceptance\thttps://github.com/some-owner/some-repo/issues/40\tAccept the work\n" +
			"60\topen\tthe-maintainer\tcumin/status/implementing\thttps://github.com/some-owner/some-repo/issues/60\tNot waiting\n" +
			"61\topen\tsomeone-else\tcumin/status/awaiting-decision\thttps://github.com/some-owner/some-repo/issues/61\tAnother person\n" +
			"62\tclosed\tthe-maintainer\tcumin/status/awaiting-decision\thttps://github.com/some-owner/some-repo/issues/62\tClosed\n",
		// GitHub does not state the order of the events: the newest time is not
		// the last row.
		"events-20": "page\ncumin/status/awaiting-plan-review\t2026-12-01T10:00:00Z\ncumin/status/planning\t2026-12-01T09:30:00Z\ncumin/status/awaiting-plan-review\t2026-12-01T09:00:00Z\n",
		"events-21": "page\ncumin/status/awaiting-merge-decision\t2026-12-01T11:00:00Z\n",
		"events-30": "page\nrisk/low\t2026-12-01T12:00:00Z\n",
		"events-40": "page\ncumin/status/awaiting-acceptance\t2026-12-01T13:00:00Z\n",
		"parent-20": "page\n",
		"parent-21": "page\nparent\t20\tsome-owner/some-repo\n",
		"parent-30": "page\n",
		"parent-40": "page\nparent\t41\tSome-Owner/Some-Repo\n",
		"tree-20": "page\n" +
			"issue\t20\tOPEN\tcumin/status/awaiting-plan-review\thttps://github.com/some-owner/some-repo/issues/20\tAdd the report\n" +
			"sub\t21\tOPEN\trisk/medium,cumin/status/awaiting-merge-decision\thttps://github.com/some-owner/some-repo/issues/21\tWrite the report\n" +
			"pull\t21\t70\tOPEN\thttps://github.com/some-owner/some-repo/pull/70\tfeat: write the report\n" +
			"pull\t21\t69\tCLOSED\thttps://github.com/some-owner/some-repo/pull/69\tfeat: an old try\n" +
			"sub\t22\tCLOSED\t\thttps://github.com/some-owner/some-repo/issues/22\tTest the report\n",
		"tree-30": "page\nissue\t30\tOPEN\tcumin/status/awaiting-decision\thttps://github.com/some-owner/some-repo/issues/30\tAsk a question\n",
		"tree-41": "page\n" +
			"issue\t41\tOPEN\tcumin/status/implementing\thttps://github.com/some-owner/some-repo/issues/41\tThe requirement\n" +
			"sub\t40\tOPEN\tcumin/status/awaiting-acceptance\thttps://github.com/some-owner/some-repo/issues/40\tAccept the work\n",
	}
}

// runList runs list-waiting.sh with args and a fake gh that gives the
// answers of waitingIssues, changed by changed. An answer "-" removes the
// file, so that the read is empty. It returns the output, the exit code,
// and the calls of gh.
func runList(t *testing.T, changed map[string]string, args []string, env ...string) (string, int, string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	data := filepath.Join(dir, "data")
	for _, d := range []string{bin, data} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(fakeGhList), 0o755); err != nil {
		t.Fatal(err)
	}
	answers := waitingIssues()
	for name, text := range changed {
		answers[name] = text
	}
	for name, text := range answers {
		if text == "-" {
			continue
		}
		if err := os.WriteFile(filepath.Join(data, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(filepath.Join("skills", "session-start", "list-waiting.sh"), args...)
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "FAKE_GH_DIR="+data)
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	calls, _ := os.ReadFile(filepath.Join(data, "calls"))
	var exit *exec.ExitError
	switch {
	case err == nil:
		return string(out), 0, string(calls)
	case errors.As(err, &exit):
		return string(out), exit.ExitCode(), string(calls)
	}
	t.Fatalf("the script did not run: %v\n%s", err, out)
	return "", 0, ""
}

func TestListWaiting_ListsTheWaitingIssuesOfTheAccountWithTheirTree(t *testing.T) {
	out, code, calls := runList(t, nil, []string{"some-owner/some-repo"})
	if code != 0 {
		t.Fatalf("exit code = %d, want 0\n%s", code, out)
	}
	want := `Issues of some-owner/some-repo that wait for a decision of the-maintainer: 4
- plan-review #20 Add the report
  https://github.com/some-owner/some-repo/issues/20
  waiting since 2026-12-01T10:00:00Z
- merge-decision #21 Write the report
  https://github.com/some-owner/some-repo/issues/21
  waiting since 2026-12-01T11:00:00Z
- decision #30 Ask a question
  https://github.com/some-owner/some-repo/issues/30
  waiting since unknown
- acceptance #40 Accept the work
  https://github.com/some-owner/some-repo/issues/40
  waiting since 2026-12-01T13:00:00Z

#20 Add the report (open, cumin/status/awaiting-plan-review) <- waits: plan-review
  https://github.com/some-owner/some-repo/issues/20
  - #21 Write the report (open, cumin/status/awaiting-merge-decision) <- waits: merge-decision
    pull request #70 feat: write the report https://github.com/some-owner/some-repo/pull/70
  - #22 Test the report (closed, no status label)

#30 Ask a question (open, cumin/status/awaiting-decision) <- waits: decision
  https://github.com/some-owner/some-repo/issues/30
  - no sub-issue

#41 The requirement (open, cumin/status/implementing)
  https://github.com/some-owner/some-repo/issues/41
  - #40 Accept the work (open, cumin/status/awaiting-acceptance) <- waits: acceptance
`
	if out != want {
		t.Errorf("the output differs\ngot:\n%s\nwant:\n%s", out, want)
	}
	// Each requirement issue is read once, though two of its issues wait.
	if n := strings.Count(calls, "number=20 "); n != 2 {
		t.Errorf("gh read issue 20 in GraphQL %d times, want the parent and the tree\n%s", n, calls)
	}
	for _, want := range []string{
		"api user --jq .login",
		"api --paginate repos/some-owner/some-repo/issues?state=open&assignee=the-maintainer&per_page=100 ",
		"api --paginate repos/some-owner/some-repo/issues/20/events?per_page=100 ",
	} {
		if !strings.Contains(calls, want) {
			t.Errorf("gh did not run %q\n%s", want, calls)
		}
	}
	if strings.Contains(calls, "repo view") {
		t.Errorf("gh read the repository of the current directory, though the argument names one\n%s", calls)
	}
	// The script only reads: "gh api" without a method and without a field
	// that makes a body, or "gh api graphql" with a query and no mutation.
	for _, line := range strings.Split(strings.TrimSpace(calls), "\n") {
		words := strings.Fields(line)
		if words[0] != "api" {
			t.Errorf("gh ran %q, want only gh api", line)
			continue
		}
		graphql := len(words) > 1 && words[1] == "graphql"
		if graphql && (!strings.Contains(line, " owner=some-owner ") || !strings.Contains(line, " name=some-repo ")) {
			t.Errorf("gh ran %q, want the variables owner=some-owner and name=some-repo", line)
		}
		if graphql && (strings.Contains(line, "mutation") || !strings.Contains(line, "query=query(")) {
			t.Errorf("gh ran %q, which is not a GraphQL query", line)
		}
		for _, word := range words {
			switch word {
			case "-X", "--method", "--input", "--raw-field", "--field":
				t.Errorf("gh ran %q, which can write", line)
			case "-f", "-F":
				if !graphql {
					t.Errorf("gh ran %q, which sends a body", line)
				}
			}
		}
	}
}

func TestListWaiting_NoTreeReadsNoParentNoSubIssueAndNoPullRequest(t *testing.T) {
	out, code, calls := runList(t, nil, []string{"--no-tree", "some-owner/some-repo"})
	if code != 0 {
		t.Fatalf("exit code = %d, want 0\n%s", code, out)
	}
	if !strings.HasSuffix(out, "- acceptance #40 Accept the work\n  https://github.com/some-owner/some-repo/issues/40\n  waiting since 2026-12-01T13:00:00Z\n") {
		t.Errorf("the output does not end with the last waiting issue\n%s", out)
	}
	for _, not := range []string{"graphql", "parent", "subIssues", "closedByPullRequestsReferences", "pulls"} {
		if strings.Contains(calls, not) {
			t.Errorf("gh ran a read with %q\n%s", not, calls)
		}
	}
	if n := len(strings.Split(strings.TrimSpace(calls), "\n")); n != 6 {
		t.Errorf("gh ran %d times, want the account, the issues, and 4 reads of events\n%s", n, calls)
	}
}

func TestListWaiting_TakesTheRepositoryOfTheCurrentDirectory(t *testing.T) {
	out, code, calls := runList(t, nil, []string{"--no-tree"})
	if code != 0 || !strings.Contains(out, "Issues of some-owner/some-repo that wait") {
		t.Fatalf("exit code = %d, want 0 and the repository of gh repo view\n%s", code, out)
	}
	if !strings.Contains(calls, "repo view --json nameWithOwner --jq .nameWithOwner") {
		t.Errorf("gh did not read the repository of the current directory\n%s", calls)
	}
}

// A title from GitHub is printed as it is: a backslash is no escape, and
// "\c" does not cut the output.
func TestListWaiting_PrintsATitleWithBackslashesAsItIs(t *testing.T) {
	title := `Fix C:\new\cache \c and \033[2J`
	out, code, _ := runList(t, map[string]string{
		"issues":  "page\n30\topen\tthe-maintainer\tcumin/status/awaiting-decision\thttps://github.com/some-owner/some-repo/issues/30\t" + title + "\n",
		"tree-30": "page\nissue\t30\tOPEN\tcumin/status/awaiting-decision\thttps://github.com/some-owner/some-repo/issues/30\t" + title + "\n",
	}, []string{"some-owner/some-repo"})
	if code != 0 {
		t.Fatalf("exit code = %d, want 0\n%s", code, out)
	}
	for _, want := range []string{
		"- decision #30 " + title + "\n  https://github.com/some-owner/some-repo/issues/30\n  waiting since unknown\n",
		"#30 " + title + " (open, cumin/status/awaiting-decision) <- waits: decision\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the output lacks %q\n%s", want, out)
		}
	}
}

func TestListWaiting_SaysSoInOneLineWhenNoIssueWaits(t *testing.T) {
	out, code, calls := runList(t, map[string]string{"issues": "page\n"}, []string{"some-owner/some-repo"})
	if code != 0 {
		t.Fatalf("exit code = %d, want 0\n%s", code, out)
	}
	if out != "No issue of some-owner/some-repo waits for a decision of the-maintainer.\n" {
		t.Errorf("the output is not the one line\n%s", out)
	}
	if strings.Contains(calls, "events") || strings.Contains(calls, "graphql") {
		t.Errorf("gh read more than the list\n%s", calls)
	}
}

// A failed read and an empty read list nothing: the exit code is 2, and the
// output holds no list.
func TestListWaiting_TakesAFailedOrEmptyReadForAnError(t *testing.T) {
	tests := []struct {
		name    string
		changed map[string]string
		want    string
	}{
		{"gh fails for the repository", map[string]string{"repo.fail": "no git remotes found\n"}, "gh could not read the repository of the current directory: no git remotes found"},
		{"gh returns no repository", map[string]string{"repo": "-"}, "the repository must be <owner>/<repo>"},
		{"gh fails for the account", map[string]string{"login.fail": "gh: Bad credentials (HTTP 401)\n"}, "gh could not read the account of gh: gh: Bad credentials (HTTP 401)"},
		{"gh returns no account", map[string]string{"login": "-"}, "gh returned no login"},
		{"gh fails for the issues", map[string]string{"issues.fail": "gh: Server Error (HTTP 502)\n"}, "gh could not read the open issues of the-maintainer"},
		{"gh returns nothing for the issues", map[string]string{"issues": "-"}, "gh returned nothing for the open issues of the-maintainer"},
		{"gh fails for the events", map[string]string{"events-21.fail": "gh: Server Error (HTTP 502)\n"}, "gh could not read the events of issue 21"},
		{"gh returns nothing for the events", map[string]string{"events-21": "-"}, "gh returned nothing for the events of issue 21"},
		{"gh fails for a parent", map[string]string{"parent-40.fail": "gh: Server Error (HTTP 502)\n"}, "gh could not read the parent of issue 40"},
		{"gh returns nothing for a parent", map[string]string{"parent-40": "-"}, "gh returned nothing for the parent of issue 40"},
		{"gh fails for the sub-issues", map[string]string{"tree-41.fail": "gh: Server Error (HTTP 502)\n"}, "gh could not read the sub-issues of issue 41"},
		{"gh returns nothing for the sub-issues", map[string]string{"tree-41": "-"}, "gh returned nothing for the sub-issues of issue 41"},
		{"gh returns no requirement issue", map[string]string{"tree-41": "page\n"}, "gh returned no issue 41"},
		{"more sub-issues than one page", map[string]string{"tree-41": "page\nissue\t41\tOPEN\t\turl\tThe requirement\nmore\tsub-issues\n"}, "the tree of issue 41 has more sub-issues than the script reads"},
		{"more labels than one page", map[string]string{"tree-41": "page\nissue\t41\tOPEN\t\turl\tThe requirement\nsub\t40\tOPEN\t\turl\tAccept the work\nmore\tlabels of issue 40\n"}, "the tree of issue 41 has more labels of issue 40 than the script reads"},
		{"a parent in another repository", map[string]string{"parent-40": "page\nparent\t41\tother-owner/other-repo\n"}, "the parent of issue 40 is in another repository (other-owner/other-repo)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			args := []string{"some-owner/some-repo"}
			if strings.HasPrefix(tt.name, "gh fails for the repository") || strings.HasPrefix(tt.name, "gh returns no repository") {
				args = nil
			}
			out, code, _ := runList(t, tt.changed, args)
			if code != 2 {
				t.Fatalf("exit code = %d, want 2\n%s", code, out)
			}
			if !strings.Contains(out, "error: ") || !strings.Contains(out, tt.want) {
				t.Errorf("the output lacks the error %q\n%s", tt.want, out)
			}
			if strings.Contains(out, "wait for a decision") || strings.Contains(out, "waits for a decision") {
				t.Errorf("the output holds a list after an error\n%s", out)
			}
		})
	}
}

func TestListWaiting_RefusesWrongArguments(t *testing.T) {
	script := filepath.Join("skills", "session-start", "list-waiting.sh")
	for _, args := range [][]string{{"some-repo"}, {"--tree"}, {"some-owner/some-repo", "other-owner/other-repo"}, {"some-owner/some-repo/x"}} {
		cmd := exec.Command(script, args...)
		// No gh on PATH: a wrong argument ends the script before any read.
		cmd.Env = append(os.Environ(), "PATH=/usr/bin:/bin")
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 2 {
			t.Errorf("arguments %q: err = %v, want the exit code 2\n%s", args, err, out)
		}
	}
}

// A TERM from another process stops the script, and the script does not
// say that the time limit ended.
func TestListWaiting_TellsATermFromTheTimeLimit(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	data := filepath.Join(dir, "data")
	for _, d := range []string{bin, data} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(fakeGhList), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "sleep"), []byte("60"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(filepath.Join("skills", "session-start", "list-waiting.sh"), "some-owner/some-repo")
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "FAKE_GH_DIR="+data)
	var out strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// Wait until the script calls gh, so that its traps are set.
	deadline := time.Now().Add(20 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(data, "calls")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the script did not call gh")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	err := cmd.Wait()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() == 0 || exit.ExitCode() == 124 {
		t.Errorf("err = %v, want an exit code other than 0 and 124\n%s", err, out.String())
	}
	if strings.Contains(out.String(), "time limit") {
		t.Errorf("the output names the time limit after a TERM\n%s", out.String())
	}
}

// The script ends at its time limit when gh hangs, and it says so.
func TestListWaiting_EndsAtTheTimeLimit(t *testing.T) {
	start := time.Now()
	out, code, _ := runList(t, map[string]string{"sleep": "60"}, []string{"some-owner/some-repo"}, "CUMIN_LIST_TIME_LIMIT=1")
	if code != 124 || !strings.Contains(out, "the time limit of 1 seconds ended") {
		t.Errorf("exit code = %d, want 124 and the time limit\n%s", code, out)
	}
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("the script took %s with a time limit of 1 second", took)
	}
}
