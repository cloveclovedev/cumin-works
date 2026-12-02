package agent

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The tests cover the quota read before a start (#67) with the fake CLI.

func quotaNotRead(t *testing.T, err error) *QuotaNotRead {
	t.Helper()
	var q *QuotaNotRead
	if !errors.As(err, &q) {
		t.Fatalf("error is %T (%v), want *QuotaNotRead", err, err)
	}
	return q
}

func TestReadQuota_ReadsTheLastEvent(t *testing.T) {
	path, record := fakeCLI(t, "quota-run.jsonl", 0)
	logger, logs := newTestLogger()
	c := ClaudeCode{Path: path, Logger: logger}

	usage, err := c.ReadQuota(context.Background())
	if err != nil {
		t.Fatalf("ReadQuota: %v", err)
	}
	if usage.FiveHour.Utilization != 0.31 || usage.Weekly.Utilization != 0.61 {
		t.Errorf("usage = %+v, want the last event", usage)
	}
	if !usage.FiveHour.ResetsAt.Equal(time.Unix(1900000000, 0)) || !usage.Weekly.ResetsAt.Equal(time.Unix(1900300000, 0)) {
		t.Errorf("reset times = %v, %v", usage.FiveHour.ResetsAt, usage.Weekly.ResetsAt)
	}
	if usage.ReadAt.IsZero() {
		t.Error("ReadAt is zero")
	}

	args := recordedArgs(t, record)
	for flag, want := range map[string]string{
		"-p":                quotaPrompt,
		"--system-prompt":   quotaSystemPrompt,
		"--model":           "haiku",
		"--tools":           "",
		"--setting-sources": "project",
		"--output-format":   "stream-json",
	} {
		i := slices.Index(args, flag)
		if i < 0 || i+1 >= len(args) {
			t.Errorf("args have no %s: %q", flag, args)
			continue
		}
		if args[i+1] != want {
			t.Errorf("%s = %q, want %q", flag, args[i+1], want)
		}
	}
	for _, present := range []string{"--verbose", "--no-session-persistence"} {
		if !slices.Contains(args, present) {
			t.Errorf("args have no %s: %q", present, args)
		}
	}
	for _, absent := range []string{"--json-schema", "--permission-mode", "--append-system-prompt", "--resume", "--bare"} {
		if slices.Contains(args, absent) {
			t.Errorf("args have %s: %q", absent, args)
		}
	}

	env := recordedEnv(t, record)
	for _, absent := range []string{"GH_TOKEN", "GIT_CONFIG_COUNT", "GIT_CONFIG_VALUE_0", "GIT_AUTHOR_NAME", "GH_CONFIG_DIR"} {
		if _, ok := env[absent]; ok {
			t.Errorf("the environment of the minimal run has %s", absent)
		}
	}
	if env["CLAUDE_CODE_DISABLE_AUTO_MEMORY"] != "1" || env["ENABLE_CLAUDEAI_MCP_SERVERS"] != "false" {
		t.Error("the environment of the minimal run does not turn auto memory and the claude.ai MCP servers off")
	}

	// The utilization is not logged at info level. The check reads the
	// attributes of the records, not the text of the lines: the time can
	// hold the same digits.
	logs.requireNoText(t, "0.31", "0.61", "utilization", "fake stderr")
	if !logs.hasMessage("quota usage read") {
		t.Errorf("info logs do not say that the usage was read: %+v", logs.records)
	}
}

func TestReadQuota_RunsInAnEmptyDirectoryThatIsRemoved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fake-claude")
	listing := filepath.Join(dir, "listing")
	fixture, err := filepath.Abs(filepath.Join("testdata", "quota-run.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nls -A . > " + listing + " && pwd >> " + listing + "\ncat " + fixture + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := quiet(path).ReadQuota(context.Background()); err != nil {
		t.Fatalf("ReadQuota: %v", err)
	}
	data, err := os.ReadFile(listing)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("the working directory was not empty: %q", lines)
	}
	if _, err := os.Stat(lines[0]); !os.IsNotExist(err) {
		t.Errorf("the working directory %q still exists after the run (err %v)", lines[0], err)
	}
}

func TestReadQuota_NotRead(t *testing.T) {
	tests := []struct {
		name       string
		fixture    string
		exitCode   int
		wantReason string
	}{
		{"no rate_limit_event", "no-quota.jsonl", 0, "no usage"},
		{"incomplete window", "incomplete-quota.jsonl", 0, "no usage"},
		{"a complete event, then an unreadable one", "quota-last-unreadable.jsonl", 0, "no usage"},
		{"a complete event, then one with a changed type", "quota-last-wrong-type.jsonl", 0, "no usage"},
		{"exit code 1", "quota-run.jsonl", 1, "exit code 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, _ := fakeCLI(t, tt.fixture, tt.exitCode)
			var logs bytes.Buffer
			c := ClaudeCode{Path: path, Logger: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))}
			usage, err := c.ReadQuota(context.Background())
			if err == nil {
				t.Fatalf("ReadQuota = %+v, want an error", usage)
			}
			if q := quotaNotRead(t, err); !strings.Contains(q.Reason, tt.wantReason) {
				t.Errorf("Reason = %q, want it to contain %q", q.Reason, tt.wantReason)
			}
			if usage != (QuotaUsage{}) {
				t.Errorf("usage = %+v, want empty", usage)
			}
			if !strings.Contains(logs.String(), "quota usage not read") || strings.Contains(logs.String(), "utilization") {
				t.Errorf("info logs:\n%s", logs.String())
			}
		})
	}
}

func TestReadQuota_MissingExecutable(t *testing.T) {
	c := quiet(filepath.Join(t.TempDir(), "no-such-cli"))
	_, err := c.ReadQuota(context.Background())
	if q := quotaNotRead(t, err); !strings.Contains(q.Reason, "start") || q.Err == nil {
		t.Errorf("QuotaNotRead = %+v", q)
	}
}

func TestReadQuota_TimeLimitLeavesNoChild(t *testing.T) {
	var err error
	path, child := untilReadyBeforeTheLimit(t, exitOnTerm, func(path string, limit time.Duration) {
		c := quiet(path)
		// The grace period cannot pass, so SIGTERM alone ends the run.
		c.Grace = farAboveHangGuard
		c.QuotaTimeLimit = limit
		_, err = c.ReadQuota(context.Background())
	})

	if q := quotaNotRead(t, err); !strings.Contains(q.Reason, "time limit") {
		t.Errorf("Reason = %q, want the time limit", q.Reason)
	}
	if got := recordedSignals(t, path); got != "TERM\n" {
		t.Errorf("the fake CLI recorded the signals %q, want one SIGTERM", got)
	}
	if !processGone(t, child) {
		t.Error("the child of the fake CLI is still alive")
	}
}

func TestReadQuota_CancelIsReported(t *testing.T) {
	path, _ := fakeCLI(t, "quota-run.jsonl", 0)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := quiet(path).ReadQuota(ctx)
	if q := quotaNotRead(t, err); !strings.Contains(q.Reason, "stopped") && !strings.Contains(q.Reason, "start") {
		t.Errorf("Reason = %q", q.Reason)
	}
}

// The error and the line of a failed read hold the exit code and the safe
// text of the CLI. Error() and Reason hold no text of the CLI.
func TestReadQuota_NotReadNamesTheReasonOfTheCLI(t *testing.T) {
	const text = "Not logged in · Please run /login"
	path, _ := fakeCLI(t, "not-logged-in.jsonl", 1)
	logger, logs := newTestLogger()
	_, err := ClaudeCode{Path: path, Logger: logger}.ReadQuota(context.Background())

	q := quotaNotRead(t, err)
	if !q.HasExitCode || q.ExitCode != 1 || q.CLIReason != text || q.Reason != "exit code 1" {
		t.Errorf("QuotaNotRead = %+v, want exit code 1 and the text of the CLI", q)
	}
	if strings.Contains(q.Error(), "Not logged in") {
		t.Errorf("Error() = %q, want no text of the CLI", q.Error())
	}
	logs.requireOneLine(t, "quota usage not read", map[string]string{"reason": "exit code 1", "exit_code": "1", "cli_reason": text})
}

// The text holds no usage number in any info line, and is cut at 200
// characters.
func TestReadQuota_TheReasonHoldsNoUsageAndIsCut(t *testing.T) {
	text := "used 91% (91.5 %) " + strings.Repeat("x", 1000)
	path, _ := fakeCLIWithStderr(t, "no-events.jsonl", text, 1)
	logger, logs := newTestLogger()
	_, err := ClaudeCode{Path: path, Logger: logger}.ReadQuota(context.Background())

	want := "used [usage] ([usage]) " + strings.Repeat("x", 200-len("used [usage] ([usage]) "))
	if q := quotaNotRead(t, err); q.CLIReason != want {
		t.Errorf("CLIReason = %q, want %q", q.CLIReason, want)
	}
	logs.requireOneLine(t, "quota usage not read", map[string]string{"cli_reason": want})
	logs.requireNoText(t, "91")
}

// A part that does not exist is left out of the error and of the line.
func TestReadQuota_NotReadLeavesOutAMissingReason(t *testing.T) {
	noUsage, _ := fakeCLIWithStderr(t, "no-quota.jsonl", "", 0)
	for _, tt := range []struct {
		name, path string
		wantFields []string
	}{
		{"the CLI did not start", filepath.Join(t.TempDir(), "no-such-cli"), nil},
		{"no rate_limit_event and no text", noUsage, []string{"exit_code"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			logger, logs := newTestLogger()
			_, err := ClaudeCode{Path: tt.path, Logger: logger}.ReadQuota(context.Background())
			q := quotaNotRead(t, err)
			if q.CLIReason != "" || q.HasExitCode != (tt.wantFields != nil) {
				t.Errorf("QuotaNotRead = %+v, want the fields %q", q, tt.wantFields)
			}
			requireReasonFields(t, logs, "quota usage not read", tt.wantFields)
		})
	}
}

// A signal at the time limit leaves no exit code, and the CLI gave no text.
func TestReadQuota_TimeLimitLeavesOutTheExitCode(t *testing.T) {
	var err error
	var logs *logRecorder
	untilReadyBeforeTheLimit(t, ignoreTerm, func(path string, limit time.Duration) {
		// A new logger for each try, so that only the last try counts.
		var logger *slog.Logger
		logger, logs = newTestLogger()
		c := ClaudeCode{Path: path, Logger: logger, Grace: time.Second, QuotaTimeLimit: limit}
		_, err = c.ReadQuota(context.Background())
	})
	q := quotaNotRead(t, err)
	if !strings.Contains(q.Reason, "time limit") || q.HasExitCode || q.CLIReason != "" {
		t.Errorf("QuotaNotRead = %+v, want the time limit with no exit code and no text", q)
	}
	requireReasonFields(t, logs, "quota usage not read", nil)
}

// requireReasonFields fails the test when the one line with this message
// does not hold exactly these of the fields exit_code and cli_reason.
func requireReasonFields(t *testing.T, logs *logRecorder, message string, want []string) {
	t.Helper()
	logs.requireOneLine(t, message, nil)
	var got []string
	for _, record := range logs.records {
		if record.Message != message {
			continue
		}
		for _, a := range record.Attrs {
			if a.Key == "exit_code" || a.Key == "cli_reason" {
				got = append(got, a.Key)
			}
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("the line %q has the fields %q, want %q", message, got, want)
	}
}
