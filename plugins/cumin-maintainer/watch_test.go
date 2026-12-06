package cuminmaintainer

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// This file tests the skill watch: its script with the fake gh of
// list_waiting_test.go on PATH, and the fixed texts of its SKILL.md.

// exitTimeLimit is the exit code of the script when the time limit ended
// with no new entry.
const exitTimeLimit = 124

// exitSeenOutOfDate is the exit code of the script when no entry is new and
// the seen file cannot be written.
const exitSeenOutOfDate = 4

// The four waiting issues of waitingIssues, as the script prints them.
const (
	entry20 = "plan-review\tsome-owner/some-repo\t20\tAdd the report\thttps://github.com/some-owner/some-repo/issues/20\n"
	entry21 = "merge-decision\tsome-owner/some-repo\t21\tWrite the report\thttps://github.com/some-owner/some-repo/issues/21\n"
	entry30 = "decision\tsome-owner/some-repo\t30\tAsk a question\thttps://github.com/some-owner/some-repo/issues/30\n"
	entry40 = "acceptance\tsome-owner/some-repo\t40\tAccept the work\thttps://github.com/some-owner/some-repo/issues/40\n"
)

// issue30 is the row of the issue list of waitingIssues for issue 30.
const issue30 = "30\topen\tsomeone-else,the-maintainer\tcumin/status/awaiting-decision\thttps://github.com/some-owner/some-repo/issues/30\tAsk a question\n"

// watch is one directory with the answers of the fake gh and an empty home
// directory. The script runs with the environment variables of env too.
type watch struct {
	t    *testing.T
	bin  string
	data string
	home string
	env  []string
}

// newWatch returns a watch whose fake gh gives the answers of
// waitingIssues.
func newWatch(t *testing.T) *watch {
	t.Helper()
	dir := t.TempDir()
	w := &watch{t: t, bin: filepath.Join(dir, "bin"), data: filepath.Join(dir, "data"), home: filepath.Join(dir, "home")}
	for _, d := range []string{w.bin, w.data, w.home} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(w.bin, "gh"), []byte(fakeGhList), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range waitingIssues() {
		w.answer(name, text)
	}
	return w
}

// answer replaces the answer of the fake gh for name in one step. The text
// "-" removes the answer, so that the read is empty.
func (w *watch) answer(name, text string) {
	w.t.Helper()
	path := filepath.Join(w.data, name)
	if text == "-" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			w.t.Fatal(err)
		}
		return
	}
	if err := os.WriteFile(path+".tmp", []byte(text), 0o644); err != nil {
		w.t.Fatal(err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		w.t.Fatal(err)
	}
}

// seen is the default seen file in the home directory of w.
func (w *watch) seen() string {
	return filepath.Join(w.home, ".local", "state", "cumin-maintainer", "watch-seen", "some-owner", "some-repo")
}

// forRepository makes the fake gh of w answer with the waiting issues of
// waitingIssues in the repository repo, and returns the four entries.
func (w *watch) forRepository(repo string) string {
	w.t.Helper()
	for name, text := range waitingIssues() {
		w.answer(name, strings.ReplaceAll(text, "some-owner/some-repo", repo))
	}
	return strings.ReplaceAll(entry20+entry21+entry30+entry40, "some-owner/some-repo", repo)
}

// command returns the script with an interval of one second, the arguments
// of args, the fake gh first on PATH, and the empty home directory of w.
func (w *watch) command(args ...string) (*exec.Cmd, *bytes.Buffer, *bytes.Buffer) {
	args = append([]string{"--interval", "1"}, args...)
	cmd := exec.Command(filepath.Join("skills", "watch", "wait-for-waiting.sh"), args...)
	cmd.Env = append(os.Environ(),
		"PATH="+w.bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"FAKE_GH_DIR="+w.data,
		"HOME="+w.home,
		"XDG_STATE_HOME=",
		"CUMIN_LIST_TIME_LIMIT=")
	cmd.Env = append(cmd.Env, w.env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	return cmd, &stdout, &stderr
}

// exitCode returns the exit code of a command that ended with err.
func (w *watch) exitCode(err error) int {
	w.t.Helper()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.ExitCode()
	}
	w.t.Fatalf("the script did not run: %v", err)
	return 0
}

// run runs the script to its end, and returns the entries that it printed,
// its messages, and its exit code.
func (w *watch) run(args ...string) (string, string, int) {
	w.t.Helper()
	cmd, stdout, stderr := w.command(args...)
	code := w.exitCode(cmd.Run())
	return stdout.String(), stderr.String(), code
}

// readFile returns the text of a file, or "" when it is missing.
func readFile(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}

func TestWaitForWaiting_PrintsAloneAnIssueThatStartsToWaitDuringTheWait(t *testing.T) {
	t.Parallel()
	w := newWatch(t)

	// The first call needs no --seen argument, and the home directory is
	// empty: the script creates the seen file of the repository.
	entries, messages, code := w.run("--timeout", "10")
	if code != 0 || entries != entry20+entry21+entry30+entry40 {
		t.Fatalf("the first call: exit code = %d, entries = %q, want 0 and the four waiting issues\n%s", code, entries, messages)
	}
	if seen := readFile(w.seen()); strings.Count(seen, "\n") != 4 {
		t.Fatalf("the seen file %s holds %q, want the four waiting issues", w.seen(), seen)
	}

	cmd, stdout, stderr := w.command("--timeout", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// The script reads GitHub at its start and then every second, so it
	// waits when issue 50 starts to wait.
	time.Sleep(1500 * time.Millisecond)
	w.answer("events-50", "page\ncumin/status/awaiting-plan-review\t2026-12-01T14:00:00Z\n")
	w.answer("issues", waitingIssues()["issues"]+"50\topen\tthe-maintainer\tcumin/status/awaiting-plan-review\thttps://github.com/some-owner/some-repo/issues/50\tPlan the export\n")
	code = w.exitCode(cmd.Wait())
	want := "plan-review\tsome-owner/some-repo\t50\tPlan the export\thttps://github.com/some-owner/some-repo/issues/50\n"
	if code != 0 || stdout.String() != want {
		t.Errorf("exit code = %d, entries = %q, want 0 and only issue 50 %q\n%s", code, stdout.String(), want, stderr.String())
	}

	// The script reads GitHub only through list-waiting.sh --no-tree.
	calls := readFile(filepath.Join(w.data, "calls"))
	if strings.Contains(calls, "graphql") {
		t.Errorf("the script read the tree of an issue:\n%s", calls)
	}
}

func TestWaitForWaiting_ReportsAgainAnIssueThatLeftAndCameBack(t *testing.T) {
	t.Parallel()
	w := newWatch(t)
	if _, messages, code := w.run("--timeout", "10"); code != 0 {
		t.Fatalf("the first call: exit code = %d\n%s", code, messages)
	}

	entries, messages, code := w.run("--timeout", "1")
	if entries != "" || code != exitTimeLimit || !strings.Contains(messages, "time limit") {
		t.Errorf("the second call with the same seen file: exit code = %d, entries = %q, messages = %q, want %d, no entry, and \"time limit\"", code, entries, messages, exitTimeLimit)
	}
	if strings.Contains(messages, "failed") {
		t.Errorf("the message at the limit names a failed read, though every read was good:\n%s", messages)
	}

	// Issue 30 leaves the list: a good read removes it from the seen file.
	w.answer("issues", strings.Replace(waitingIssues()["issues"], issue30, "", 1))
	if entries, messages, code := w.run("--timeout", "1"); entries != "" || code != exitTimeLimit {
		t.Fatalf("exit code = %d, entries = %q, want %d and no entry\n%s", code, entries, exitTimeLimit, messages)
	}
	if seen := readFile(w.seen()); strings.Contains(seen, "\t30\n") || strings.Count(seen, "\n") != 3 {
		t.Fatalf("the seen file holds %q, want the three issues that still wait", seen)
	}

	w.answer("issues", waitingIssues()["issues"])
	if entries, messages, code := w.run("--timeout", "10"); code != 0 || entries != entry30 {
		t.Errorf("exit code = %d, entries = %q, want 0 and only issue 30 %q\n%s", code, entries, entry30, messages)
	}
}

func TestWaitForWaiting_SkipsAReadOfGitHubThatFailsAndKeepsTheSeenFile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		answer string
		text   string
		reason string
	}{
		{"a failed read of the issues", "issues.fail", "HTTP 502: Bad Gateway\n", "gh could not read the open issues of the-maintainer: HTTP 502"},
		{"an empty read of the issues", "issues", "-", "gh returned nothing for the open issues of the-maintainer"},
		{"a failed read of the account", "login.fail", "HTTP 401: Bad credentials\n", "gh could not read the account of gh: HTTP 401"},
		// echo would change "\t" to a tab.
		{"a reason with a backslash", "issues.fail", `HTTP 502: back\tslash` + "\n", `HTTP 502: back\tslash`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := newWatch(t)
			good := waitingIssues()[tt.answer]
			if good == "" {
				good = "-"
			}
			if _, messages, code := w.run("--timeout", "10"); code != 0 {
				t.Fatalf("the first call: exit code = %d\n%s", code, messages)
			}
			seen := readFile(w.seen())
			if strings.Count(seen, "\n") != 4 {
				t.Fatalf("the seen file holds %q, want the four waiting issues", seen)
			}

			// GitHub answers again during the wait, with the same issues: a
			// failed read in between made none of them new.
			w.answer(tt.answer, tt.text)
			cmd, stdout, stderr := w.command("--timeout", "4")
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			time.Sleep(1500 * time.Millisecond)
			if got := readFile(w.seen()); got != seen {
				t.Errorf("the seen file changed to %q during the failed reads, want %q", got, seen)
			}
			w.answer(tt.answer, good)
			code := w.exitCode(cmd.Wait())
			if stdout.String() != "" || code != exitTimeLimit {
				t.Errorf("exit code = %d, entries = %q, want %d and no entry\n%s", code, stdout.String(), exitTimeLimit, stderr.String())
			}
			if !strings.Contains(stderr.String(), "Reads of GitHub that failed") || !strings.Contains(stderr.String(), tt.reason) {
				t.Errorf("the message at the limit does not name the failed reads and %q:\n%s", tt.reason, stderr.String())
			}
			if got := readFile(w.seen()); got != seen {
				t.Errorf("the seen file holds %q after the wait, want %q", got, seen)
			}

			// With only failed reads, the message at the limit says why.
			w.answer(tt.answer, tt.text)
			entries, messages, code := w.run("--timeout", "1")
			if entries != "" || code != exitTimeLimit {
				t.Errorf("exit code = %d, entries = %q, want %d and no entry", code, entries, exitTimeLimit)
			}
			for _, want := range []string{"time limit", tt.reason, "nothing is known about the issues that wait"} {
				if !strings.Contains(messages, want) {
					t.Errorf("the message at the limit lacks %q:\n%s", want, messages)
				}
			}
			if got := readFile(w.seen()); got != seen {
				t.Errorf("the seen file holds %q after only failed reads, want %q", got, seen)
			}
		})
	}
}

func TestWaitForWaiting_CountsNoFailedReadWhenOnlyTheTimeLimitEndsARead(t *testing.T) {
	t.Parallel()
	w := newWatch(t)
	if _, messages, code := w.run("--timeout", "10"); code != 0 {
		t.Fatalf("the first call: exit code = %d\n%s", code, messages)
	}

	// One waiting issue and a gh that answers in half a second: one read
	// makes four calls and takes about 2 seconds. The read at the start has
	// the whole time limit of one read. The read after the first interval
	// has less than one second, so only the time limit of the script ends
	// it, and GitHub did not fail.
	w.answer("issues", "page\n"+issue30)
	w.answer("sleep", "0.5")
	entries, messages, code := w.run("--timeout", "5", "--interval", "2")
	if entries != "" || code != exitTimeLimit || !strings.Contains(messages, "time limit") {
		t.Fatalf("exit code = %d, entries = %q, messages = %q, want %d, no entry, and \"time limit\"", code, entries, messages, exitTimeLimit)
	}
	for _, unwanted := range []string{"failed", "nothing is known"} {
		if strings.Contains(messages, unwanted) {
			t.Errorf("the message at the limit holds %q, though every read of GitHub that ended was good:\n%s", unwanted, messages)
		}
	}
	if seen := readFile(w.seen()); seen != "decision\tsome-owner/some-repo\t30\n" {
		t.Errorf("the seen file holds %q, want only issue 30 from the slow good read", seen)
	}
}

func TestWaitForWaiting_WritesTheSeenFileOfTheArgument(t *testing.T) {
	t.Parallel()
	w := newWatch(t)
	seen := filepath.Join(t.TempDir(), "seen")
	if entries, messages, code := w.run("--seen", seen, "--timeout", "10"); code != 0 || entries != entry20+entry21+entry30+entry40 {
		t.Fatalf("exit code = %d, entries = %q, want 0 and the four waiting issues\n%s", code, entries, messages)
	}
	if got := readFile(seen); strings.Count(got, "\n") != 4 {
		t.Errorf("the seen file of --seen holds %q, want the four waiting issues", got)
	}
	if _, err := os.Stat(filepath.Join(w.home, ".local")); err == nil {
		t.Errorf("the script wrote to the home directory, though --seen names the seen file")
	}
}

func TestWaitForWaiting_KeepsOneSeenFileForEachRepository(t *testing.T) {
	t.Parallel()
	// The names of the two repositories differ only in where "-" stands.
	first, second := newWatch(t), newWatch(t)
	second.home = first.home
	firstEntries, secondEntries := first.forRepository("a-b/c"), second.forRepository("a/b-c")
	for _, call := range []struct {
		w    *watch
		want string
	}{{first, firstEntries}, {second, secondEntries}} {
		if entries, messages, code := call.w.run("--timeout", "10"); code != 0 || entries != call.want {
			t.Fatalf("exit code = %d, entries = %q, want 0 and %q\n%s", code, entries, call.want, messages)
		}
	}
	state := filepath.Join(first.home, ".local", "state", "cumin-maintainer", "watch-seen")
	for _, repo := range []string{"a-b/c", "a/b-c"} {
		if seen := readFile(filepath.Join(state, repo)); strings.Count(seen, "\t"+repo+"\t") != 4 {
			t.Errorf("the seen file of %s holds %q, want the four waiting issues of %s", repo, seen, repo)
		}
	}

	// The run for a/b-c left the seen file of a-b/c as it was.
	if entries, messages, code := first.run("--timeout", "1"); entries != "" || code != exitTimeLimit {
		t.Errorf("the second run for a-b/c: exit code = %d, entries = %q, want %d and no entry\n%s", code, entries, exitTimeLimit, messages)
	}
}

func TestWaitForWaiting_PrintsTheNewEntriesWhenTheSeenFileCannotBeWritten(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// args returns the arguments and the environment variables of the
		// script, with a seen file under the regular file blocker.
		args func(w *watch, blocker string) ([]string, []string)
		// reason is in the message, after "cannot be written".
		reason string
	}{
		{"the seen file of --seen", func(w *watch, blocker string) ([]string, []string) {
			return []string{"--seen", filepath.Join(blocker, "seen")}, nil
		}, ""},
		{"the default seen file", func(w *watch, blocker string) ([]string, []string) {
			return nil, []string{"XDG_STATE_HOME=" + blocker}
		}, " because the directory '"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := newWatch(t)
			blocker := filepath.Join(t.TempDir(), "state")
			if err := os.WriteFile(blocker, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			args, env := tt.args(w, blocker)
			w.env = env
			args = append(args, "--timeout", "10")

			want := "cannot be written" + tt.reason
			entries, messages, code := w.run(args...)
			if code != 3 || entries != entry20+entry21+entry30+entry40 || !strings.Contains(messages, want) {
				t.Fatalf("exit code = %d, entries = %q, messages = %q, want 3, the four waiting issues, and %q", code, entries, messages, want)
			}

			// With no waiting issue, no entry is new: the failed write ends
			// with 4. No seen file exists, so none is out of date.
			w.answer("issues", "page\n")
			cannotTell := "so the watch cannot tell which entries are new"
			if entries, messages, code := w.run(args...); code != exitSeenOutOfDate || entries != "" || !strings.Contains(messages, want) || !strings.Contains(messages, cannotTell) || strings.Contains(messages, "out of date") {
				t.Errorf("no waiting issue: exit code = %d, entries = %q, messages = %q, want %d, no entry, %q, and %q without \"out of date\"", code, entries, messages, exitSeenOutOfDate, want, cannotTell)
			}
			w.answer("issues", waitingIssues()["issues"])

			// The same path, now a directory that the script can write to.
			if err := os.Remove(blocker); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(blocker, 0o755); err != nil {
				t.Fatal(err)
			}
			if entries, messages, code := w.run(args...); code != 0 || entries != entry20+entry21+entry30+entry40 {
				t.Errorf("the next run: exit code = %d, entries = %q, want 0 and the same four entries\n%s", code, entries, messages)
			}
		})
	}
}

// The four steps of the acceptance check of #972: an issue leaves the list
// while the seen file cannot be written, and waits again.
func TestWaitForWaiting_EndsWith4WhenTheSeenFileCannotBeWrittenAndNoEntryIsNew(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root writes to a directory with no write permission")
	}
	w := newWatch(t)
	dir := t.TempDir()
	seen := filepath.Join(dir, "seen")
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	args := []string{"--seen", seen, "--timeout", "10"}
	only30 := "page\n" + issue30
	outOfDate := "the seen file '" + seen + "' cannot be written, so it is out of date"

	// Step 1: issue 30 waits, and the directory can be written.
	w.answer("issues", only30)
	if entries, messages, code := w.run(args...); code != 0 || entries != entry30 {
		t.Fatalf("step 1: exit code = %d, entries = %q, want 0 and %q\n%s", code, entries, entry30, messages)
	}

	// Step 2: issue 30 leaves the list, and the directory cannot be written.
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	w.answer("issues", "page\n")
	entries, messages, code := w.run(args...)
	if code != exitSeenOutOfDate || entries != "" || !strings.Contains(messages, outOfDate) {
		t.Errorf("step 2: exit code = %d, entries = %q, messages = %q, want %d, no entry, and %q", code, entries, messages, exitSeenOutOfDate, outOfDate)
	}
	if strings.Contains(messages, "reports the same entries again") {
		t.Errorf("step 2: the message says that the next call reports the same entries again, but no entry is new:\n%s", messages)
	}

	// Step 3: issue 30 waits again, and the directory still cannot be
	// written. The seen file still holds issue 30, so the script ends with
	// 4 again, and the session shows the list of session-start.
	w.answer("issues", only30)
	if entries, messages, code := w.run(args...); code != exitSeenOutOfDate || entries != "" || !strings.Contains(messages, outOfDate) {
		t.Errorf("step 3: exit code = %d, entries = %q, messages = %q, want %d, no entry, and %q", code, entries, messages, exitSeenOutOfDate, outOfDate)
	}

	// Step 4: the directory can be written again. The seen file holds the
	// entries of the read, and the next change shows as new.
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if entries, messages, code := w.run("--seen", seen, "--timeout", "1"); code != exitTimeLimit || entries != "" {
		t.Errorf("step 4: exit code = %d, entries = %q, want %d and no entry\n%s", code, entries, exitTimeLimit, messages)
	}
	if got, want := readFile(seen), "decision\tsome-owner/some-repo\t30\n"; got != want {
		t.Errorf("step 4: the seen file holds %q, want %q", got, want)
	}
	// No temporary seen file is left in the directory.
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Errorf("step 4: the directory of the seen file holds %v (%v), want only the seen file", files, err)
	}
	w.answer("issues", waitingIssues()["issues"])
	if entries, messages, code := w.run(args...); code != 0 || entries != entry20+entry21+entry40 {
		t.Errorf("after step 4: exit code = %d, entries = %q, want 0 and the three other waiting issues\n%s", code, entries, messages)
	}
}

func TestWaitForWaiting_KeepsABackslashInThePathOfTheSeenFile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// args returns the arguments and the environment variables of the
		// script, and the seen file, for a directory dir with a backslash.
		args func(dir string) ([]string, []string, string)
	}{
		{"--seen", func(dir string) ([]string, []string, string) {
			return []string{"--seen", filepath.Join(dir, "seen")}, nil, filepath.Join(dir, "seen")
		}},
		{"XDG_STATE_HOME", func(dir string) ([]string, []string, string) {
			return nil, []string{"XDG_STATE_HOME=" + dir}, filepath.Join(dir, "cumin-maintainer", "watch-seen", "some-owner", "some-repo")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := newWatch(t)
			// awk -v reads "\t" as a tab.
			dir := filepath.Join(t.TempDir(), `back\tslash`)
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			args, env, seen := tt.args(dir)
			w.env = env

			if entries, messages, code := w.run(append(args, "--timeout", "10")...); code != 0 || entries != entry20+entry21+entry30+entry40 {
				t.Fatalf("exit code = %d, entries = %q, want 0 and the four waiting issues\n%s", code, entries, messages)
			}
			if got := readFile(seen); strings.Count(got, "\n") != 4 {
				t.Fatalf("the seen file %s holds %q, want the four waiting issues", seen, got)
			}
			if entries, messages, code := w.run(append(args, "--timeout", "1")...); entries != "" || code != exitTimeLimit {
				t.Errorf("the second run: exit code = %d, entries = %q, want %d and no entry\n%s", code, entries, exitTimeLimit, messages)
			}
		})
	}
}

func TestWaitForWaiting_ReadsNoMonitorFile(t *testing.T) {
	script := readText(filepath.Join("skills", "watch"), "wait-for-waiting.sh")
	for _, name := range []string{"monitor", ".local/state/cumin/", "last_poll"} {
		if strings.Contains(script, name) {
			t.Errorf("the script names %q, a file of the account that runs cumin", name)
		}
	}
	code := regexp.MustCompile(`(?m)^\s*#.*$`).ReplaceAllString(script, "")
	if found := regexp.MustCompile(`\b(gh|curl|wget|nc|ssh|jq|perl|python3?)\b`).FindString(code); found != "" {
		t.Errorf("the script names %q: it reads GitHub only through list-waiting.sh, with standard tools", found)
	}
}

func TestWaitForWaiting_RefusesAWrongArgument(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"a time limit that is not a number", []string{"--timeout", "soon"}, "--timeout must be a number of seconds"},
		{"an interval of zero", []string{"--interval", "0"}, "--interval must be a number of seconds"},
		{"an unknown argument", []string{"--forever"}, "unknown argument '--forever'"},
		{"an argument with no value", []string{"--timeout"}, "--timeout needs a value"},
		{"the removed monitor file", []string{"--file", "monitor.json"}, "unknown argument '--file'"},
		{"the removed limit of an old poll", []string{"--stale", "180"}, "unknown argument '--stale'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := newWatch(t)
			entries, messages, code := w.run(tt.args...)
			if code != 2 || entries != "" || !strings.Contains(messages, tt.want) {
				t.Errorf("exit code = %d, entries = %q, messages = %q, want 2, no entry, and %q", code, entries, messages, tt.want)
			}
			if readFile(filepath.Join(w.data, "calls")) != "" || readFile(w.seen()) != "" {
				t.Errorf("the script read GitHub or wrote the seen file after a wrong argument")
			}
		})
	}

	// A wrong time limit of one read shows at the start, not after the
	// whole time limit of the script.
	w := newWatch(t)
	cmd, stdout, stderr := w.command("--timeout", "30")
	cmd.Env = append(cmd.Env, "CUMIN_LIST_TIME_LIMIT=2m")
	code := w.exitCode(cmd.Run())
	if want := "CUMIN_LIST_TIME_LIMIT must be a number of seconds, got '2m'"; code != 2 || stdout.String() != "" || !strings.Contains(stderr.String(), want) {
		t.Errorf("exit code = %d, entries = %q, messages = %q, want 2, no entry, and %q", code, stdout.String(), stderr.String(), want)
	}
	if readFile(filepath.Join(w.data, "calls")) != "" {
		t.Errorf("the script read GitHub with a wrong CUMIN_LIST_TIME_LIMIT")
	}
}

// The default time limit is 8 hours, so a long session restarts the script
// seldom. The script, its SKILL.md, and the guide name the same default.
func TestWaitForWaiting_WaitsEightHoursByDefault(t *testing.T) {
	t.Parallel()
	script := readText(filepath.Join("skills", "watch"), "wait-for-waiting.sh")
	if !regexp.MustCompile(`(?m)^timeout=28800$`).MatchString(script) {
		t.Errorf("wait-for-waiting.sh does not set the default time limit to 28800 seconds")
	}
	if !strings.Contains(script, "# Defaults: --timeout 28800 (8 hours)") {
		t.Errorf("the comment of wait-for-waiting.sh does not name the default time limit of 28800 seconds")
	}
	text := readText(filepath.Join("skills", "watch"), "SKILL.md")
	if want := "The default time limit is 28800 seconds (8 hours)."; !strings.Contains(text, want) {
		t.Errorf("SKILL.md lacks %q", want)
	}
	guide := readText(filepath.Join("..", "..", "docs", "ja", "operations"), "maintainer-skills.md")
	if want := "| `--timeout <seconds>` | 28800 (8時間) |"; !strings.Contains(guide, want) {
		t.Errorf("the guide maintainer-skills.md lacks %q", want)
	}
}

// The skill starts the script, names the skill of each kind, and reports
// each new entry in the form of report.md.
func TestWatchSkill_StartsTheScriptAndNamesTheSkillOfEachKind(t *testing.T) {
	text := readText(filepath.Join("skills", "watch"), "SKILL.md")
	for _, want := range []string{
		"Start `${CLAUDE_SKILL_DIR}/wait-for-waiting.sh` in the background",
		"Empty output never means \"nothing waits\".",
		"in the form of `report.md`",
		"| `plan-review` | A plan of the Planner waits for the review | `plan-review` |",
		"| `merge-decision` | A pull request waits for the merge decision | `merge-decision` |",
		"| `decision` | A stopped issue waits for an answer | `decision-request` |",
		"| `acceptance` | A requirement issue waits for the acceptance | `acceptance-leftovers`",
		"| 124 | The time limit ended with no new entry.",
		"| 3 | At least one new entry is printed, and the seen file cannot be written | Say the message. Report each entry as step 4 says, but start no new script until the Maintainer says so",
		"| 4 | No entry is new, and the seen file cannot be written, so it is out of date | Show the list of the skill `session-start` once. Say that the watch stopped because the seen file cannot be written, with the message. Start no new script until the Maintainer says so",
		"When the seen file does not exist, the call prints every entry that waits.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("SKILL.md lacks %q", want)
		}
	}
	// Each skill that the table names is a skill of the plugin, and each of
	// the four kinds has one.
	table, _ := section(text, "The skill of each kind")
	rows := regexp.MustCompile("(?m)^\\| `([a-z-]+)` \\|[^|]+\\|[^`|]*`([a-z-]+)`").FindAllStringSubmatch(table, -1)
	kinds := map[string]bool{}
	for _, m := range rows {
		kinds[m[1]] = true
		if readText(filepath.Join("skills", m[2]), "SKILL.md") == "" {
			t.Errorf("SKILL.md names the skill %q, which the plugin does not hold", m[2])
		}
	}
	for _, kind := range []string{"plan-review", "merge-decision", "decision", "acceptance"} {
		if !kinds[kind] {
			t.Errorf("the table \"The skill of each kind\" names no skill for the kind %q", kind)
		}
	}
	if strings.Contains(text, "monitor.json") {
		t.Errorf("SKILL.md names monitor.json, a file of the account that runs cumin")
	}
	// At its start, the session says only that the watch runs.
	steps, _ := section(text, "Steps")
	step2 := regexp.MustCompile(`(?m)^2\. .*$`).FindString(steps)
	for _, want := range []string{"only that the watch runs", "Say nothing about entries that may be reported as new."} {
		if !strings.Contains(step2, want) {
			t.Errorf("step 2 of SKILL.md is %q, want %q", step2, want)
		}
	}
	// After a time limit with no new entry and no failed read, the session
	// starts the script again in silence. A failed read is still told.
	step5 := regexp.MustCompile(`(?m)^5\. .*$`).FindString(steps)
	for _, want := range []string{
		"After the exit code 124",
		"When the message names no failed read, start the script again as in step 1, and write no text to the Maintainer.",
		"When the message names failed reads, start the script again as in step 1, then tell the Maintainer.",
	} {
		if !strings.Contains(step5, want) {
			t.Errorf("step 5 of SKILL.md is %q, want %q", step5, want)
		}
	}
	for _, want := range []string{
		"| 124 | The time limit ended with no new entry. The message holds \"time limit\" | Go on with step 5 |",
		"After a time limit with no new entry and no failed read, the session starts the script again and writes no text to the Maintainer",
		"At the exit code 124, the message names the reads of GitHub that failed, with the last reason. Tell the Maintainer",
		"After the call of the shell tool returns, write no text about the restart: no line and no summary.",
		"| 129, 130, 143 | The script was stopped from outside: HUP, INT, or TERM | After a stop of step 7, say nothing. Otherwise say that the watch stopped, with the exit code. Start no new script until the Maintainer says so |",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("SKILL.md lacks %q", want)
		}
	}
	if strings.Contains(text, "without a word") {
		t.Errorf("SKILL.md says \"without a word\", which the session read as one line at each restart")
	}
	if strings.Contains(text, "may appear as new") || strings.Contains(text, "first call with a new seen file") {
		t.Errorf("SKILL.md says that entries of the seen file may appear as new")
	}
	for _, c := range skillCommands("watch", text) {
		if c.askedFirst || strings.HasPrefix(c.text, "gh ") || strings.HasPrefix(c.text, "git ") {
			t.Errorf("the section \"Commands\" of watch holds `%s`, a command that GitHub records", c.text)
		}
	}
}

// After the exit code 3 or 4, the seen file may still hold an entry that
// left the list and waits again. So the session shows the list of
// session-start once, directly before the next script starts.
func TestWatchSkill_ShowsTheListBeforeTheScriptStartsAgainAfter3Or4(t *testing.T) {
	text := readText(filepath.Join("skills", "watch"), "SKILL.md")
	steps, _ := section(text, "Steps")
	step6 := regexp.MustCompile(`(?m)^6\. .*$`).FindString(steps)
	for _, want := range []string{
		"After the exit code 3 or 4, start no new script until the Maintainer says to watch again.",
		"Then show the list of the skill `session-start` once, directly before you start the script as in step 1.",
	} {
		if !strings.Contains(step6, want) {
			t.Errorf("step 6 of SKILL.md is %q, want %q", step6, want)
		}
	}
	for _, code := range []string{"3", "4"} {
		row := regexp.MustCompile(`(?m)^\| ` + code + ` \|.*$`).FindString(text)
		if !strings.Contains(row, "Then go on with step 6 |") {
			t.Errorf("the row of the exit code %s of SKILL.md is %q, want it to end with %q", code, row, "Then go on with step 6 |")
		}
	}
}

// The exit code 2 has two causes. Only a wrong argument is corrected by the
// session: a seen file that the script cannot read waits for the Maintainer.
func TestWatchSkill_CorrectsOnlyAWrongArgumentAfterTheExitCode2(t *testing.T) {
	text := readText(filepath.Join("skills", "watch"), "SKILL.md")
	row := regexp.MustCompile(`(?m)^\| 2 \|.*$`).FindString(text)
	for _, want := range []string{
		"After a wrong argument, correct the argument, and start again once.",
		"After a seen file that the script cannot read, start no new script until the Maintainer says so",
	} {
		if !strings.Contains(row, want) {
			t.Errorf("the row of the exit code 2 of SKILL.md is %q, want %q", row, want)
		}
	}
	if strings.Contains(row, "Correct the argument") {
		t.Errorf("the row of the exit code 2 of SKILL.md is %q: it tells the session to correct an argument also for a seen file that cannot be read", row)
	}
}

// The comment of the script and the guide list the same tools, and every
// standard tool that the script calls is in the list.
func TestWaitForWaiting_NamesEveryToolThatItCalls(t *testing.T) {
	script := readText(filepath.Join("skills", "watch"), "wait-for-waiting.sh")
	var commentLines []string
	for _, line := range strings.Split(script, "\n") {
		if strings.HasPrefix(line, "#") {
			commentLines = append(commentLines, strings.TrimSpace(strings.TrimPrefix(line, "#")))
		}
	}
	m := regexp.MustCompile(`standard tools: ([a-z, ]+)\.`).FindStringSubmatch(strings.Join(commentLines, " "))
	if m == nil {
		t.Fatal("the comment of wait-for-waiting.sh lists no standard tools")
	}
	listed := strings.Split(m[1], ", ")

	guide := readText(filepath.Join("..", "..", "docs", "ja", "operations"), "maintainer-skills.md")
	start := strings.Index(guide, "### `watch` のスクリプト")
	g := regexp.MustCompile("要るものは、`gh` と標準の道具 \\(([^)]*)\\) だけである。").FindStringSubmatch(guide[max(start, 0):])
	if start < 0 || g == nil {
		t.Fatal("the part \"`watch` のスクリプト\" of the guide lists no standard tools")
	}
	var inGuide []string
	for _, name := range strings.Split(g[1], "、") {
		inGuide = append(inGuide, strings.Trim(name, "`"))
	}
	if strings.Join(inGuide, ", ") != strings.Join(listed, ", ") {
		t.Errorf("the guide lists the tools %q, but the comment of wait-for-waiting.sh lists %q", inGuide, listed)
	}

	code := regexp.MustCompile(`(?m)^\s*#.*$`).ReplaceAllString(script, "")
	for _, tool := range []string{"awk", "basename", "cat", "chmod", "cp", "cut", "date", "dirname", "env", "expr", "find", "grep", "head", "ls", "mkdir", "mktemp", "mv", "rm", "sed", "sleep", "sort", "tail", "tee", "touch", "tr", "uniq", "wc", "xargs"} {
		if regexp.MustCompile(`\b`+tool+`\b`).MatchString(code) && !slices.Contains(listed, tool) {
			t.Errorf("wait-for-waiting.sh calls %s, but its comment lists only %q", tool, listed)
		}
	}
	for _, tool := range []string{"grep", "dirname"} {
		if !slices.Contains(listed, tool) {
			t.Errorf("the comment of wait-for-waiting.sh lists %q, without %s", listed, tool)
		}
	}
}
