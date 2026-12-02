package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cloveclovedev/cumin-works/internal/core/config"
)

// The tests cover the second to fifth requirements of #7 with a fake
// CLI: a shell script that records its arguments and prints a fixture.

// fakeCLI writes the script and returns its path and the record path.
// The record holds the arguments, NUL-separated; the record's sibling
// file ".cwd" holds the working directory, and ".env" the environment.
func fakeCLI(t *testing.T, fixture string, exitCode int) (path, record string) {
	t.Helper()
	return fakeCLIWithStderr(t, fixture, "fake stderr\n", exitCode)
}

// fakeCLIWithStderr is fakeCLI with the given text on the standard error.
func fakeCLIWithStderr(t *testing.T, fixture, stderr string, exitCode int) (path, record string) {
	t.Helper()
	dir := t.TempDir()
	path = filepath.Join(dir, "fake-claude")
	record = filepath.Join(dir, "record")
	abs, err := filepath.Abs(filepath.Join("testdata", fixture))
	if err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf("#!/bin/sh\nfor a in \"$@\"; do printf '%%s\\0' \"$a\"; done > %q\npwd > %q\nenv > %q\ncat %q\ncat %q >&2\nexit %d\n", record, record+".cwd", record+".env", abs, record+".stderr", exitCode)
	if err := os.WriteFile(record+".stderr", []byte(stderr), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path, record
}

func recordedArgs(t *testing.T, record string) []string {
	t.Helper()
	data, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
}

func request(t *testing.T) Request {
	t.Helper()
	return Request{
		Role:            config.RoleImplementer,
		RoleInstruction: "# Implementer\n\nYou implement one issue.",
		Text:            "Implement issue 12 on branch cumin/12-example.",
		WorkDir:         t.TempDir(),
		TimeLimit:       time.Minute,
		Credentials:     testCredentials,
	}
}

// testCredentials are made up. The token is a marker that the tests
// search for in logs and errors.
var testCredentials = Credentials{
	Token:       "ghs_fake_token_marker_0123456789",
	AuthorName:  "example-implementer[bot]",
	AuthorEmail: "12345+example-implementer[bot]@users.noreply.github.com",
}

// quiet is a ClaudeCode whose logs go nowhere.
func quiet(path string) ClaudeCode {
	return ClaudeCode{Path: path, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func abnormalEnd(t *testing.T, err error) *AbnormalEnd {
	t.Helper()
	var end *AbnormalEnd
	if !errors.As(err, &end) {
		t.Fatalf("error is %T (%v), want *AbnormalEnd", err, err)
	}
	return end
}

const fixtureSessionID = "11111111-2222-4333-8444-555555555555"

func TestRun_ValidDone(t *testing.T) {
	path, _ := fakeCLI(t, "done.jsonl", 0)
	logger, logs := newTestLogger()
	c := ClaudeCode{Path: path, Logger: logger}

	run, err := c.Run(context.Background(), request(t))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if run.SessionID != fixtureSessionID {
		t.Errorf("SessionID = %q", run.SessionID)
	}
	if want := (Result{Result: "done", Summary: "I read the file."}); run.Result != want {
		t.Errorf("Result = %+v, want %+v", run.Result, want)
	}
	if !run.QuotaRead {
		t.Fatal("QuotaRead = false, want true")
	}
	// The last rate_limit_event of the run is the quota usage.
	if run.Quota.FiveHour.Utilization != 0.26 || run.Quota.Weekly.Utilization != 0.51 {
		t.Errorf("Quota = %+v, want the last event", run.Quota)
	}
	if !run.Quota.FiveHour.ResetsAt.Equal(time.Unix(1900000000, 0)) || !run.Quota.Weekly.ResetsAt.Equal(time.Unix(1900300000, 0)) {
		t.Errorf("reset times = %v, %v", run.Quota.FiveHour.ResetsAt, run.Quota.Weekly.ResetsAt)
	}
	if run.Quota.ReadAt.IsZero() {
		t.Error("ReadAt is zero")
	}
	// The utilization is not logged at info level. The check reads the
	// attributes of the records, not the text of the lines: the time can
	// hold the same digits.
	logs.requireNoText(t, "0.26", "0.51", "utilization", "fake stderr")
	if !logs.hasAttr("session_id", fixtureSessionID) || !logs.hasAttr("result", "done") {
		t.Errorf("info logs do not name the session and the result: %+v", logs.records)
	}
}

func TestRun_ValidBlocked(t *testing.T) {
	path, _ := fakeCLI(t, "blocked.jsonl", 0)
	run, err := quiet(path).Run(context.Background(), request(t))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if run.Result.Result != ResultBlocked || !strings.HasPrefix(run.Result.BlockedReason, "## Decision needed:") {
		t.Errorf("Result = %+v", run.Result)
	}
	if !run.QuotaRead || run.Quota.FiveHour.Utilization != 0.25 {
		t.Errorf("Quota = %+v, read %v", run.Quota, run.QuotaRead)
	}
}

func TestRun_NoQuotaIsNotAnAbnormalEnd(t *testing.T) {
	path, _ := fakeCLI(t, "no-quota.jsonl", 0)
	run, err := quiet(path).Run(context.Background(), request(t))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if run.QuotaRead || run.Quota != (QuotaUsage{}) {
		t.Errorf("Quota = %+v, read %v; want empty", run.Quota, run.QuotaRead)
	}
}

// A rate_limit_event whose window lacks a field is read as "no usage",
// not as zero usage.
func TestRun_IncompleteQuotaWindowIsNotRead(t *testing.T) {
	path, _ := fakeCLI(t, "incomplete-quota.jsonl", 0)
	run, err := quiet(path).Run(context.Background(), request(t))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if run.QuotaRead {
		t.Errorf("QuotaRead = true with %+v, want false", run.Quota)
	}
}

func TestRun_AbnormalEnds(t *testing.T) {
	tests := []struct {
		name          string
		fixture       string
		exitCode      int
		wantKind      EndKind
		wantDetail    string
		wantSessionID string
	}{
		{"invalid result", "invalid-result.jsonl", 0, EndInvalidResult, `"result" is "finished"`, fixtureSessionID},
		{"blocked without a reason", "blocked-empty-reason.jsonl", 0, EndInvalidResult, `empty "blocked_reason"`, fixtureSessionID},
		{"is_error", "is-error.jsonl", 0, EndError, "error_during_execution", fixtureSessionID},
		{"no result event", "no-result.jsonl", 0, EndNoResult, "without a result event", fixtureSessionID},
		{"exit code 1", "done.jsonl", 1, EndProcessFailed, "exit code 1", fixtureSessionID},
		{"no session ID", "no-session-id.jsonl", 0, EndInvalidResult, "no session ID", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, _ := fakeCLI(t, tt.fixture, tt.exitCode)
			run, err := quiet(path).Run(context.Background(), request(t))
			if err == nil {
				t.Fatalf("Run = %+v, want an abnormal end", run)
			}
			end := abnormalEnd(t, err)
			if end.Kind != tt.wantKind {
				t.Errorf("Kind = %s, want %s", end.Kind, tt.wantKind)
			}
			if !strings.Contains(end.Detail, tt.wantDetail) {
				t.Errorf("Detail = %q, want it to contain %q", end.Detail, tt.wantDetail)
			}
			if end.SessionID != tt.wantSessionID {
				t.Errorf("SessionID = %q, want %q", end.SessionID, tt.wantSessionID)
			}
			if end.PID == 0 {
				t.Error("PID = 0, want the process of the CLI")
			}
		})
	}
}

// A cancelled context ends the run with the kind of the time limit, not
// as a failure of the CLI.
func TestRun_CancelIsTimeLimit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fake-claude")
	started, wasStarted := fakePipe(t, dir, "started")
	// The script prints the init event, then marks that it started. The
	// child keeps no pipe open, so the read ends when sh is killed.
	// Children of the real CLI are the subject of #41.
	script := "#!/bin/sh\nprintf '%s\\n' '{\"type\":\"system\",\"subtype\":\"init\",\"session_id\":\"" + fixtureSessionID + "\",\"plugins\":[],\"mcp_servers\":[],\"skills\":[]}'\necho started > " + started + "\nsleep 60 >/dev/null 2>&1\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-wasStarted
		cancel()
	}()

	var err error
	guardAgainstHang(t, func() { _, err = quiet(path).Run(ctx, request(t)) })
	end := abnormalEnd(t, err)
	if end.Kind != EndTimeLimit {
		t.Errorf("Kind = %s, want %s", end.Kind, EndTimeLimit)
	}
	if end.SessionID != fixtureSessionID {
		t.Errorf("SessionID = %q, want the one from the init event", end.SessionID)
	}
}

func TestRun_CancelBeforeStartIsTimeLimit(t *testing.T) {
	path, _ := fakeCLI(t, "done.jsonl", 0)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := quiet(path).Run(ctx, request(t))
	if end := abnormalEnd(t, err); end.Kind != EndTimeLimit || end.PID != 0 {
		t.Errorf("AbnormalEnd = %+v, want the kind %s without a process", end, EndTimeLimit)
	}
}

func TestRun_MissingExecutable(t *testing.T) {
	c := quiet(filepath.Join(t.TempDir(), "no-such-cli"))
	_, err := c.Run(context.Background(), request(t))
	end := abnormalEnd(t, err)
	if end.Kind != EndProcessFailed || end.PID != 0 || end.Err == nil {
		t.Errorf("AbnormalEnd = %+v", end)
	}
}

func TestRun_CommandLine(t *testing.T) {
	path, record := fakeCLI(t, "done.jsonl", 0)
	req := request(t)
	if _, err := quiet(path).Run(context.Background(), req); err != nil {
		t.Fatalf("Run: %v", err)
	}
	args := recordedArgs(t, record)

	pairs := map[string]string{
		"-p":                     req.Text,
		"--append-system-prompt": req.RoleInstruction,
		"--setting-sources":      "project",
		"--permission-mode":      "bypassPermissions",
		"--json-schema":          ResultSchema,
		"--output-format":        "stream-json",
	}
	for flag, want := range pairs {
		i := slices.Index(args, flag)
		if i < 0 || i+1 >= len(args) {
			t.Errorf("args have no %s: %q", flag, args)
			continue
		}
		if args[i+1] != want {
			t.Errorf("%s = %q, want %q", flag, args[i+1], want)
		}
	}
	if !slices.Contains(args, "--verbose") {
		t.Errorf("args have no --verbose: %q", args)
	}
	for _, absent := range []string{"--resume", "--model", "--effort", "--add-dir", "--bare", "--allowedTools", "--dangerously-skip-permissions"} {
		if slices.Contains(args, absent) {
			t.Errorf("args have %s: %q", absent, args)
		}
	}
	cwd, err := os.ReadFile(record + ".cwd")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := realPath(t, strings.TrimSpace(string(cwd))), realPath(t, req.WorkDir); got != want {
		t.Errorf("working directory = %q, want %q", got, want)
	}
}

// The model and the effort are passed on every start, a continued session
// included. An empty value leaves only its own option out.
func TestRun_ModelAndEffort(t *testing.T) {
	for _, session := range []struct{ name, id string }{{"new session", ""}, {"continued session", fixtureSessionID}} {
		for _, values := range []struct{ name, model, effort string }{
			{"both", "example-model", "high"},
			{"only the model", "example-model", ""},
			{"only the effort", "", "high"},
			{"neither", "", ""},
		} {
			t.Run(session.name+", "+values.name, func(t *testing.T) {
				path, record := fakeCLI(t, "done.jsonl", 0)
				req := request(t)
				req.SessionID, req.Model, req.Effort = session.id, values.model, values.effort
				if _, err := quiet(path).Run(context.Background(), req); err != nil {
					t.Fatalf("Run: %v", err)
				}
				args := recordedArgs(t, record)
				for flag, want := range map[string]string{
					"--resume":               session.id,
					"--model":                values.model,
					"--effort":               values.effort,
					"--append-system-prompt": req.RoleInstruction,
				} {
					i := slices.Index(args, flag)
					switch {
					case want == "" && i >= 0:
						t.Errorf("args have %s: %q", flag, args)
					case want != "" && (i < 0 || i+1 >= len(args) || args[i+1] != want):
						t.Errorf("args have no %s %q: %q", flag, want, args)
					}
				}
			})
		}
	}
}

// cumin does not check the model name. On a name that it does not accept,
// Claude Code sends no request and ends with exit code 1 (measured, #885).
// The end is the same whether the output holds events or not.
func TestRun_AModelThatTheCLIDoesNotAcceptIsAnAbnormalEnd(t *testing.T) {
	const model = "no such model"
	tests := []struct{ name, fixture, wantSessionID string }{
		{"no event", "no-events.jsonl", ""},
		{"init and a result with is_error", "is-error.jsonl", fixtureSessionID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, record := fakeCLI(t, tt.fixture, 1)
			req := request(t)
			req.Model = model
			_, err := quiet(path).Run(context.Background(), req)
			end := abnormalEnd(t, err)
			if end.Kind != EndProcessFailed || !strings.Contains(end.Detail, "exit code 1") {
				t.Errorf("AbnormalEnd = %+v, want the kind %s with exit code 1", end, EndProcessFailed)
			}
			if end.SessionID != tt.wantSessionID {
				t.Errorf("SessionID = %q, want %q", end.SessionID, tt.wantSessionID)
			}
			args := recordedArgs(t, record)
			if i := slices.Index(args, "--model"); i < 0 || i+1 >= len(args) || args[i+1] != model {
				t.Errorf("args have no --model %q: %q", model, args)
			}
		})
	}
}

// The tests below cover CWK-AGENT-028: the line of the end of a run names
// the model and the effort that cumin passed, and the model that the CLI
// reports.

// initLine is an init event with the given text after its other fields, for
// example `,"model":"example-model"`.
func initLine(more string) string {
	return `{"type":"system","subtype":"init","session_id":"` + fixtureSessionID + `","plugins":[],"mcp_servers":[],"skills":[]` + more + "}"
}

// doneLine is a result event of a normal end, with the given text after its
// other fields.
func doneLine(more string) string {
	return `{"type":"result","subtype":"success","is_error":false,"session_id":"` + fixtureSessionID + `","structured_output":{"result":"done","summary":"Done.","blocked_reason":""}` + more + "}"
}

// fixtureOf writes the lines to a fixture for fakeCLI and returns its path,
// relative to testdata.
func fixtureOf(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(testdata, path)
	if err != nil {
		t.Fatal(err)
	}
	return relative
}

// A missing field, or one of another shape, changes only what the line
// shows. The run ends with the same result.
func TestRun_TheEndNamesTheModels(t *testing.T) {
	const initModel = `,"model":"init-model"`
	tests := []struct {
		name, init, result, want string
	}{
		{"one name", initModel, `,"modelUsage":{"model-a":{"inputTokens":98765,"costUSD":0.4321}}`, "model-a"},
		{"two names", initModel, `,"modelUsage":{"model-b":{"inputTokens":98765},"model-a":{"costUSD":0.4321}}`, "model-a,model-b"},
		{"the secret in a name", initModel, `,"modelUsage":{"model-` + testCredentials.Token + `":{}}`, "model-[redacted]"},
		{"the secret in the init model", `,"model":"` + testCredentials.Token + `"`, "", "[redacted]"},
		{"no modelUsage", initModel, "", "init-model"},
		{"null", initModel, `,"modelUsage":null`, "init-model"},
		{"no name", initModel, `,"modelUsage":{}`, "init-model"},
		{"only an empty name", initModel, `,"modelUsage":{"":{}}`, "init-model"},
		{"an empty name and a name", initModel, `,"modelUsage":{"":{},"model-a":{}}`, "model-a"},
		{"a list", initModel, `,"modelUsage":[{"model":"model-a","inputTokens":98765}]`, "init-model"},
		{"a string", initModel, `,"modelUsage":"model-a"`, "init-model"},
		{"a number", initModel, `,"modelUsage":98765`, "init-model"},
		{"neither", "", "", ""},
		{"the init model is null", `,"model":null`, "", ""},
		{"the init model is an object", `,"model":{"id":"init-model"}`, "", ""},
		{"the init model is a number", `,"model":98765`, "", ""},
		{"the init model is an object, with modelUsage", `,"model":{"id":"init-model"}`, `,"modelUsage":{"model-a":{}}`, "model-a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, _ := fakeCLI(t, fixtureOf(t, initLine(tt.init), doneLine(tt.result)), 0)
			logger, logs := newTestLogger()
			req := request(t)
			req.Model, req.Effort = "passed-model", "high"
			run, err := ClaudeCode{Path: path, Logger: logger}.Run(context.Background(), req)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if want := (Run{SessionID: fixtureSessionID, Result: Result{Result: ResultDone, Summary: "Done."}}); *run != want {
				t.Errorf("Run = %+v, want %+v", *run, want)
			}
			logs.requireOneLine(t, "agent end", map[string]string{"model": "passed-model", "effort": "high", "reported_model": tt.want})
			logs.requireNoText(t, testCredentials.Token, "98765", "0.4321", "inputTokens", "costUSD")
		})
	}
}

// An empty value is not passed to the CLI, and the line shows it empty.
func TestRun_TheEndNamesAModelThatWasNotPassed(t *testing.T) {
	path, _ := fakeCLI(t, fixtureOf(t, initLine(""), doneLine(`,"modelUsage":{"model-a":{}}`)), 0)
	logger, logs := newTestLogger()
	if _, err := (ClaudeCode{Path: path, Logger: logger}).Run(context.Background(), request(t)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	logs.requireOneLine(t, "agent end", map[string]string{"model": "", "effort": "", "reported_model": "model-a"})
}

func TestRun_AnAbnormalEndNamesTheModels(t *testing.T) {
	const initModel = `,"model":"init-model"`
	const usage = `,"modelUsage":{"model-b":{"inputTokens":98765},"model-a":{"costUSD":0.4321}}`
	const isError = `{"type":"result","subtype":"error_during_execution","is_error":true,"session_id":"` + fixtureSessionID + `"`
	tests := []struct {
		name     string
		lines    []string
		exitCode int
		wantKind EndKind
		want     string
	}{
		{"process failed, with a result", []string{initLine(initModel), doneLine(usage)}, 1, EndProcessFailed, "model-a,model-b"},
		{"process failed, without a result", []string{initLine(initModel)}, 1, EndProcessFailed, "init-model"},
		{"process failed, without an event", nil, 1, EndProcessFailed, ""},
		{"no result", []string{initLine(initModel)}, 0, EndNoResult, "init-model"},
		{"error, with modelUsage", []string{initLine(initModel), isError + usage + "}"}, 0, EndError, "model-a,model-b"},
		{"error, with modelUsage of another shape", []string{initLine(initModel), isError + `,"modelUsage":[98765]}`}, 0, EndError, "init-model"},
		{"invalid result", []string{initLine(initModel), `{"type":"result","session_id":"` + fixtureSessionID + `"` + usage + "}"}, 0, EndInvalidResult, "model-a,model-b"},
		{"user-level context", []string{initLine(initModel + `,"memory_paths":{"auto":"/example/elsewhere"}`)}, 0, EndUserContext, "init-model"},
		{"no init event", []string{doneLine(usage)}, 0, EndUserContext, "model-a,model-b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, _ := fakeCLI(t, fixtureOf(t, tt.lines...), tt.exitCode)
			logger, logs := newTestLogger()
			req := request(t)
			req.Model, req.Effort = "passed-model", "high"
			_, err := ClaudeCode{Path: path, Logger: logger}.Run(context.Background(), req)
			if end := abnormalEnd(t, err); end.Kind != tt.wantKind {
				t.Errorf("AbnormalEnd = %+v, want the kind %s", end, tt.wantKind)
			}
			logs.requireOneLine(t, "agent abnormal end", map[string]string{
				"kind": tt.wantKind.String(), "model": "passed-model", "effort": "high", "reported_model": tt.want,
			})
			logs.requireNoText(t, "98765", "0.4321", "inputTokens", "costUSD")
		})
	}
}

// A run that is stopped has no result event.
func TestRun_AStoppedRunNamesTheModelOfTheInitEvent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fake-claude")
	started, wasStarted := fakePipe(t, dir, "started")
	script := "#!/bin/sh\nprintf '%s\\n' '" + initLine(`,"model":"init-model"`) + "'\necho started > " + started + "\nexec sleep 60 >/dev/null 2>&1\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-wasStarted
		cancel()
	}()

	logger, logs := newTestLogger()
	req := request(t)
	req.Model, req.Effort = "passed-model", "high"
	var err error
	guardAgainstHang(t, func() { _, err = ClaudeCode{Path: path, Logger: logger}.Run(ctx, req) })
	if end := abnormalEnd(t, err); end.Kind != EndTimeLimit {
		t.Errorf("Kind = %s, want %s", end.Kind, EndTimeLimit)
	}
	logs.requireOneLine(t, "agent abnormal end", map[string]string{"model": "passed-model", "effort": "high", "reported_model": "init-model"})
}

// Without a process, only the passed values are known.
func TestRun_AStartWithoutAProcessNamesThePassedValues(t *testing.T) {
	present, _ := fakeCLI(t, "done.jsonl", 0)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tt := range []struct {
		name string
		ctx  context.Context
		path string
	}{
		{"the executable is missing", context.Background(), filepath.Join(t.TempDir(), "no-such-cli")},
		{"cancelled before the start", cancelled, present},
	} {
		t.Run(tt.name, func(t *testing.T) {
			logger, logs := newTestLogger()
			req := request(t)
			req.Model, req.Effort = "passed-model", "high"
			_, err := ClaudeCode{Path: tt.path, Logger: logger}.Run(tt.ctx, req)
			if end := abnormalEnd(t, err); end.PID != 0 {
				t.Errorf("AbnormalEnd = %+v, want no process", end)
			}
			logs.requireOneLine(t, "agent abnormal end", map[string]string{"model": "passed-model", "effort": "high", "reported_model": ""})
		})
	}
}

// The tests below cover CWK-AGENT-029: the line of an abnormal end holds
// the exit code and the reason text of the CLI.

// errorLine is a result event with is_error true, with the given text after
// its other fields.
func errorLine(more string) string {
	return `{"type":"result","subtype":"success","is_error":true,"session_id":"` + fixtureSessionID + `"` + more + "}"
}

// The reason is the first text that is not empty: result, errors, the
// standard error. A changed shape counts as empty and changes no end.
func TestRun_AnAbnormalEndNamesTheReason(t *testing.T) {
	noResult := fixtureOf(t, initLine(""))
	result := func(more string) string { return fixtureOf(t, initLine(""), errorLine(more)) }
	tests := []struct {
		name, fixture, stderr string
		exitCode              int
		wantKind              EndKind
		wantReason            string
	}{
		{"no login", "not-logged-in.jsonl", "fake stderr", 1, EndProcessFailed, "Not logged in · Please run /login"},
		{"no event", "no-events.jsonl", "fake stderr", 1, EndProcessFailed, "fake stderr"},
		{"the errors", result(`,"errors":["first","second"]`), "fake stderr", 1, EndProcessFailed, "first second"},
		{"an empty result and the errors", result(`,"result":" ","errors":["first"]`), "fake stderr", 1, EndProcessFailed, "first"},
		{"an empty result and no errors", result(`,"result":"","errors":[]`), "fake stderr", 1, EndProcessFailed, "fake stderr"},
		{"a result and errors of another shape", result(`,"result":{"text":"x"},"errors":"x"`), "fake stderr", 1, EndProcessFailed, "fake stderr"},
		{"the result of a run without is_error", fixtureOf(t, initLine(""), doneLine(`,"result":"the answer"`)), "fake stderr", 1, EndProcessFailed, "fake stderr"},
		{"is_error with exit code 0", "is-error.jsonl", "fake stderr", 0, EndError, "example error"},
		{"no result event with exit code 0", noResult, "fake stderr", 0, EndNoResult, "fake stderr"},
		{"more than one line", noResult, "\nfirst\r\n\tsecond\n", 1, EndProcessFailed, "first second"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, _ := fakeCLIWithStderr(t, tt.fixture, tt.stderr, tt.exitCode)
			logger, logs := newTestLogger()
			_, err := ClaudeCode{Path: path, Logger: logger}.Run(context.Background(), request(t))
			end := abnormalEnd(t, err)
			if end.Kind != tt.wantKind {
				t.Errorf("AbnormalEnd = %+v, want the kind %s", end, tt.wantKind)
			}
			if strings.Contains(end.Error(), tt.wantReason) {
				t.Errorf("Error() = %q, want no text of the CLI", end.Error())
			}
			logs.requireOneLine(t, "agent abnormal end", map[string]string{
				"kind": tt.wantKind.String(), "session_id": end.SessionID, "detail": end.Detail,
				"exit_code": fmt.Sprint(tt.exitCode), "cli_reason": tt.wantReason,
			})
		})
	}
}

// The secrets are in no line of any level. The usage number is in no info
// line. The text comes from each of the three sources.
func TestRun_TheReasonHoldsNoSecretAndNoUsage(t *testing.T) {
	text := "used 91% (91.5 %) with " + testCredentials.Token + " and Basic " + testCredentials.basicHeader()
	const want = "used [usage] ([usage]) with [redacted] and Basic [redacted]"
	quoted, err := json.Marshal(text)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ name, fixture, stderr string }{
		{"result", fixtureOf(t, initLine(""), errorLine(`,"result":`+string(quoted))), ""},
		{"errors", fixtureOf(t, initLine(""), errorLine(`,"errors":[`+string(quoted)+`]`)), ""},
		{"standard error", fixtureOf(t, initLine("")), text},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path, _ := fakeCLIWithStderr(t, tt.fixture, tt.stderr, 1)
			all := &logRecorder{}
			infoLogger, infoLogs := newTestLogger()
			for _, logger := range []*slog.Logger{slog.New(&recorderHandler{rec: all, level: slog.LevelDebug}), infoLogger} {
				_, err := ClaudeCode{Path: path, Logger: logger}.Run(context.Background(), request(t))
				abnormalEnd(t, err)
			}
			all.requireOneLine(t, "agent abnormal end", map[string]string{"cli_reason": want})
			all.requireNoText(t, testCredentials.Token, testCredentials.basicHeader())
			infoLogs.requireOneLine(t, "agent abnormal end", map[string]string{"cli_reason": want})
			infoLogs.requireNoText(t, "91")
		})
	}
}

// The cut counts characters, not bytes, and comes after the redaction: a
// secret that crosses the limit leaves no part.
func TestRun_TheReasonIsCut(t *testing.T) {
	for _, tt := range []struct{ name, stderr, want string }{
		{"one byte for each character", strings.Repeat("x", 1000), strings.Repeat("x", 200)},
		{"three bytes for each character", strings.Repeat("あ", 1000), strings.Repeat("あ", 200)},
		{"at the limit", strings.Repeat("あ", 200), strings.Repeat("あ", 200)},
		{"a secret that crosses the limit", strings.Repeat("x", 195) + testCredentials.Token, strings.Repeat("x", 195) + "[reda"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path, _ := fakeCLIWithStderr(t, fixtureOf(t, initLine("")), tt.stderr, 1)
			logger, logs := newTestLogger()
			_, err := ClaudeCode{Path: path, Logger: logger}.Run(context.Background(), request(t))
			abnormalEnd(t, err)
			logs.requireOneLine(t, "agent abnormal end", map[string]string{"cli_reason": tt.want})
		})
	}
}

// A part of the reason that does not exist is left out.
func TestRun_AnAbnormalEndLeavesOutAMissingReason(t *testing.T) {
	silent, _ := fakeCLIWithStderr(t, "no-events.jsonl", " \n", 1)
	killed := filepath.Join(t.TempDir(), "fake-claude")
	if err := os.WriteFile(killed, []byte("#!/bin/sh\nkill -KILL $$\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, path string
		wantFields []string
	}{
		{"the CLI did not start", filepath.Join(t.TempDir(), "no-such-cli"), nil},
		{"a signal ended the CLI", killed, nil},
		{"no text", silent, []string{"exit_code"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			logger, logs := newTestLogger()
			_, err := ClaudeCode{Path: tt.path, Logger: logger}.Run(context.Background(), request(t))
			abnormalEnd(t, err)
			logs.requireOneLine(t, "agent abnormal end", map[string]string{"kind": EndProcessFailed.String()})
			var got []string
			for _, record := range logs.records {
				for _, a := range record.Attrs {
					if a.Key == "exit_code" || a.Key == "cli_reason" {
						got = append(got, a.Key)
					}
				}
			}
			if !slices.Equal(got, tt.wantFields) {
				t.Errorf("the line has the fields %q, want %q", got, tt.wantFields)
			}
		})
	}
}

// The tests below cover the sixth requirement of #7: a run over the time
// limit is stopped, is an abnormal end, and leaves no child process.

// The tests of a stopped run assert events, not how long the run takes: the kind of
// the end, the signal that the fake CLI recorded, and that no child is
// left. A slow machine changes the time of an event, not the event.

// hangGuard is the one deadline of such a test. It only ends a test that
// hangs; no test passes or fails by how long a run takes below it.
const hangGuard = time.Minute

// farAboveHangGuard is a grace period or a time limit that cannot pass in
// a test. A run that ends below the hang guard ended before it.
const farAboveHangGuard = 10 * hangGuard

// timeLimitTestLimit is the first time limit of the tests in which the
// limit must pass. See untilReadyBeforeTheLimit.
const timeLimitTestLimit = 3 * time.Second

// untilReadyBeforeTheLimit makes a fake CLI of neverEndingCLI and calls run
// with its path and a time limit, and returns that fake CLI. The time limit
// counts from the call, not from the moment the fake CLI is ready, so on a
// slow machine the limit can pass before the fake CLI set its trap. Such a
// call says nothing about the stop of a run: it is repeated with a new fake
// CLI and twice the limit. A call that hangs fails the test.
func untilReadyBeforeTheLimit(t *testing.T, prologue string, run func(path string, limit time.Duration)) (path string, child <-chan string) {
	t.Helper()
	for limit := timeLimitTestLimit; ; limit *= 2 {
		path, child = neverEndingCLI(t, prologue)
		guardAgainstHang(t, func() { run(path, limit) })
		if _, err := os.Stat(path + ".ready"); err == nil {
			return path, child
		}
		if 2*limit >= hangGuard {
			t.Fatalf("the fake CLI was not ready before the time limit of %s", limit)
		}
		t.Logf("the time limit of %s passed before the fake CLI was ready; again with twice the limit", limit)
	}
}

// guardAgainstHang runs the call and fails the test when the call does
// not return before the hang guard.
func guardAgainstHang(t *testing.T, call func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		call()
	}()
	select {
	case <-done:
	case <-time.After(hangGuard):
		t.Fatalf("the call did not return within the hang guard of %s", hangGuard)
	}
}

// fakePipe makes a named pipe for a fake CLI to write. The channel gives
// what was written when every writer has closed the pipe, so a process
// that holds the pipe open is alive until then.
func fakePipe(t *testing.T, dir, name string) (path string, written <-chan string) {
	t.Helper()
	path = filepath.Join(dir, name)
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	ch := make(chan string, 1)
	go func() {
		// Open waits for the writer, and ReadAll for the end of the last
		// writer.
		f, err := os.Open(path)
		if err != nil {
			close(ch)
			return
		}
		defer f.Close()
		data, _ := io.ReadAll(f)
		ch <- string(data)
	}()
	t.Cleanup(func() {
		// A fake CLI that never opened the pipe leaves the reader in Open.
		// A writer that does not wait lets it go.
		if f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			f.Close()
		}
	})
	return path, ch
}

// Shell text for the prologue of neverEndingCLI. Each one names in $on_term
// what the CLI does on SIGTERM, and each trap records SIGTERM in the file of
// recordedSignals.
const (
	// exitOnTerm ends the CLI on SIGTERM. The child gets the signal of the
	// process group.
	exitOnTerm = `on_term='echo TERM >> "$signals"; exit 143'`
	// endChildOnTerm ends the child and exits on SIGTERM, as Claude Code
	// does.
	endChildOnTerm = `on_term='echo TERM >> "$signals"; kill $child; exit 143'`
	// ignoreTerm keeps the CLI and its child alive after SIGTERM, so only
	// SIGKILL ends them. Only the child ignores SIGTERM from its start: the
	// CLI keeps the default action until its trap is set, so a SIGTERM
	// before the trap ends the CLI, and is not lost.
	ignoreTerm = `on_term='echo TERM >> "$signals"'` + "\n" + `child_command="trap '' TERM; exec sleep 300"`
)

// neverEndingCLI writes a fake CLI that starts a child, prints the init
// event, and waits. It makes the file path + ".ready" when its trap is set
// and the init event is printed. The child holds the write end of a named pipe; the
// returned channel gives the child's process ID when the child is gone.
// prologue is shell text that runs first: one of exitOnTerm,
// endChildOnTerm, and ignoreTerm.
func neverEndingCLI(t *testing.T, prologue string) (path string, child <-chan string) {
	t.Helper()
	return neverEndingCLIWithInit(t, prologue, `{"type":"system","subtype":"init","session_id":"`+fixtureSessionID+`","plugins":[],"mcp_servers":[],"skills":[]}`)
}

// neverEndingCLIWithInit is neverEndingCLI with the given init line.
func neverEndingCLIWithInit(t *testing.T, prologue, initLine string) (path string, child <-chan string) {
	t.Helper()
	dir := t.TempDir()
	path = filepath.Join(dir, "fake-claude")
	childPipe, child := fakePipe(t, dir, "child")
	// The child starts before the init line, so that a run that is
	// stopped at the init event has a recorded child to check. The trap is
	// set after the child starts: a child that is forked under a trap takes
	// a SIGTERM that comes before its exec with the handler of the shell,
	// and lives on with the output of the CLI open (dash does this). The
	// loop waits again after a trap that does not exit.
	script := "#!/bin/sh\n" +
		"signals=" + path + ".signals\n" +
		"child_command='exec sleep 300'\n" +
		prologue + "\n" +
		startChild(childPipe, `eval "$child_command"`) +
		"trap \"$on_term\" TERM\n" +
		"printf '%s\\n' '" + initLine + "'\n" +
		": > " + path + ".ready\n" +
		"while kill -0 $child 2>/dev/null; do wait; done\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path, child
}

// startChild is shell text that starts the command in the background as
// $child, with the write end of the pipe of fakePipe open in the child
// only, and writes the child's process ID to the pipe.
func startChild(pipe, command string) string {
	return "exec 3> " + pipe + "\n" +
		command + " &\n" +
		"child=$!\n" +
		"echo $child >&3\n" +
		"exec 3>&-\n"
}

// recordedSignals returns the signals that the fake CLI of neverEndingCLI
// recorded in its traps, one name for each line.
func recordedSignals(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path + ".signals")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(data)
}

// processGone reports whether the child of the fake CLI is gone: the
// child has closed its end of the pipe of startChild.
func processGone(t *testing.T, child <-chan string) bool {
	t.Helper()
	select {
	case pid := <-child:
		if strings.TrimSpace(pid) == "" {
			t.Fatal("the fake CLI did not record its child")
		}
		return true
	case <-time.After(hangGuard):
		return false
	}
}

// The tests below cover the check of the init event (#68): user-level
// context ends the run at once, with the kind "user-level context".

func TestRun_UserContext(t *testing.T) {
	tests := []struct {
		name       string
		fixture    string
		wantDetail string
	}{
		{"a user-level plugin", "init-plugin.jsonl", "plugins"},
		{"a user-level MCP server", "init-mcp.jsonl", "MCP servers"},
		{"an auto memory path", "init-memory.jsonl", "memory_paths"},
		{"no init event", "no-init.jsonl", "no init event"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, _ := fakeCLI(t, tt.fixture, 0)
			var logs bytes.Buffer
			c := ClaudeCode{Path: path, Logger: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))}
			run, err := c.Run(context.Background(), request(t))
			if err == nil {
				t.Fatalf("Run = %+v, want an abnormal end", run)
			}
			end := abnormalEnd(t, err)
			if end.Kind != EndUserContext {
				t.Errorf("Kind = %s, want %s", end.Kind, EndUserContext)
			}
			if !strings.Contains(end.Detail, tt.wantDetail) {
				t.Errorf("Detail = %q, want it to contain %q", end.Detail, tt.wantDetail)
			}
			if strings.Contains(end.Detail, "/example/home") || strings.Contains(logs.String(), "/example/home") {
				t.Errorf("the detail or the log names a path:\n%s", logs.String())
			}
		})
	}
}

// memory_paths inside the work directory is not user-level context;
// outside it is. The rule is checked directly, because a fixture cannot
// name a work directory that exists on every machine.
func TestUserContext_MemoryPathsAgainstTheWorkDirectory(t *testing.T) {
	work := t.TempDir()
	// clean is an init event with empty plugins and MCP servers, as a
	// real one with --setting-sources project.
	clean := func(memoryPaths string) event {
		return event{Plugins: []byte(`[]`), MCPServers: []byte(`[]`), MemoryPaths: []byte(memoryPaths), Skills: []byte(`[]`)}
	}
	inside := clean(`{"auto":"` + filepath.Join(work, ".claude", "memory") + `"}`)
	if reason := userContext(inside, work, nil); reason != "" {
		t.Errorf("userContext(inside) = %q, want none", reason)
	}
	outside := clean(`{"auto":"` + filepath.Join(t.TempDir(), "memory") + `"}`)
	if reason := userContext(outside, work, nil); !strings.Contains(reason, "memory_paths") {
		t.Errorf("userContext(outside) = %q, want memory_paths", reason)
	}
	none := event{Plugins: []byte(`[]`), MCPServers: []byte(`[]`), MemoryPaths: []byte(`null`), Skills: []byte(`[]`)}
	if reason := userContext(none, work, nil); reason != "" {
		t.Errorf("userContext(none) = %q, want none", reason)
	}
	// A record without the fields cannot confirm that nothing was loaded.
	if reason := userContext(event{MCPServers: []byte(`[]`)}, work, nil); !strings.Contains(reason, "no plugins field") {
		t.Errorf("userContext(no plugins field) = %q", reason)
	}
	if reason := userContext(event{Plugins: []byte(`[]`)}, work, nil); !strings.Contains(reason, "no mcp_servers field") {
		t.Errorf("userContext(no mcp_servers field) = %q", reason)
	}
	// A present value without a path cannot be checked, so it counts.
	for _, raw := range []string{`true`, `{"auto":1}`, `[1, 2]`} {
		unknown := clean(raw)
		if reason := userContext(unknown, work, nil); !strings.Contains(reason, "unknown shape") {
			t.Errorf("userContext(memory_paths %s) = %q, want unknown shape", raw, reason)
		}
	}
}

// A CLI that prints a result without an init event and then keeps
// running is stopped at the result, not at the time limit.
func TestRun_ResultWithoutInitStopsTheRunAtOnce(t *testing.T) {
	result := `{"type":"result","subtype":"success","is_error":false,"session_id":"` + fixtureSessionID + `","structured_output":{"result":"done","summary":"x","blocked_reason":""}}`
	path, child := neverEndingCLIWithInit(t, exitOnTerm, result)
	c := quiet(path)
	// Neither the time limit nor the grace period can pass, so a run that
	// ends was stopped at the result.
	c.Grace = farAboveHangGuard
	req := request(t)
	req.TimeLimit = farAboveHangGuard

	var err error
	guardAgainstHang(t, func() { _, err = c.Run(context.Background(), req) })

	end := abnormalEnd(t, err)
	if end.Kind != EndUserContext || !strings.Contains(end.Detail, "no init event") {
		t.Errorf("AbnormalEnd = %+v, want %s without an init event", end, EndUserContext)
	}
	if got := recordedSignals(t, path); got != "TERM\n" {
		t.Errorf("the fake CLI recorded the signals %q, want one SIGTERM", got)
	}
	if !processGone(t, child) {
		t.Error("the child of the fake CLI is still alive")
	}
}

// A CLI that shows a plugin in its init event and then keeps running is
// stopped at once, and its child is gone.
func TestRun_UserContextStopsTheRunAtOnce(t *testing.T) {
	init := `{"type":"system","subtype":"init","session_id":"` + fixtureSessionID + `","plugins":[{"name":"example-plugin"}],"mcp_servers":[]}`
	path, child := neverEndingCLIWithInit(t, exitOnTerm, init)
	c := quiet(path)
	// Neither the time limit nor the grace period can pass, so a run that
	// ends was stopped at the init event.
	c.Grace = farAboveHangGuard
	req := request(t)
	req.TimeLimit = farAboveHangGuard

	var err error
	guardAgainstHang(t, func() { _, err = c.Run(context.Background(), req) })

	end := abnormalEnd(t, err)
	if end.Kind != EndUserContext || !strings.Contains(end.Detail, "plugins") {
		t.Errorf("AbnormalEnd = %+v, want %s about plugins", end, EndUserContext)
	}
	if end.SessionID != fixtureSessionID {
		t.Errorf("SessionID = %q, want the one from the init event", end.SessionID)
	}
	if got := recordedSignals(t, path); got != "TERM\n" {
		t.Errorf("the fake CLI recorded the signals %q, want one SIGTERM", got)
	}
	if !processGone(t, child) {
		t.Error("the child of the fake CLI is still alive")
	}
}

// A command that the agent left in the background, with its stdio
// redirected, does not survive a normal end. It holds the token.
func TestRun_NormalEndLeavesNoChild(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fake-claude")
	childPipe, child := fakePipe(t, dir, "child")
	fixture, err := filepath.Abs(filepath.Join("testdata", "done.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n" + startChild(childPipe, "sleep 300 >/dev/null 2>&1") + "cat " + fixture + "\nexit 0\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	run, err := quiet(path).Run(context.Background(), request(t))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if run.Result.Result != ResultDone {
		t.Errorf("Result = %+v", run.Result)
	}
	if !processGone(t, child) {
		t.Error("the background child of the fake CLI is still alive after a normal end")
	}
}

func TestRun_TimeLimitStopsTheRunAndItsChild(t *testing.T) {
	var err error
	path, child := untilReadyBeforeTheLimit(t, exitOnTerm, func(path string, limit time.Duration) {
		c := quiet(path)
		// The grace period cannot pass, so SIGTERM alone ends the run.
		c.Grace = farAboveHangGuard
		req := request(t)
		req.TimeLimit = limit
		_, err = c.Run(context.Background(), req)
	})

	end := abnormalEnd(t, err)
	if end.Kind != EndTimeLimit {
		t.Errorf("Kind = %s, want %s", end.Kind, EndTimeLimit)
	}
	if !strings.Contains(end.Detail, "time limit") || end.PID == 0 || end.SessionID != fixtureSessionID {
		t.Errorf("AbnormalEnd = %+v", end)
	}
	if got := recordedSignals(t, path); got != "TERM\n" {
		t.Errorf("the fake CLI recorded the signals %q, want one SIGTERM", got)
	}
	if !processGone(t, child) {
		t.Error("the child of the fake CLI is still alive")
	}
}

func TestRun_TimeLimitKillsAfterGraceWhenTermIsIgnored(t *testing.T) {
	// The CLI records SIGTERM and stays, and its child ignores SIGTERM, so
	// only SIGKILL ends them.
	var err error
	path, child := untilReadyBeforeTheLimit(t, ignoreTerm, func(path string, limit time.Duration) {
		c := quiet(path)
		// The grace period must pass here. The CLI records SIGTERM within it.
		c.Grace = 3 * time.Second
		req := request(t)
		req.TimeLimit = limit
		_, err = c.Run(context.Background(), req)
	})

	if end := abnormalEnd(t, err); end.Kind != EndTimeLimit {
		t.Errorf("Kind = %s, want %s", end.Kind, EndTimeLimit)
	}
	// The CLI is dead when Run returns, so it recorded SIGTERM before the
	// run ended, and SIGTERM did not end the run.
	if got := recordedSignals(t, path); got != "TERM\n" {
		t.Errorf("the fake CLI recorded the signals %q, want one SIGTERM before SIGKILL", got)
	}
	if !processGone(t, child) {
		t.Error("the child of the fake CLI is still alive after SIGKILL")
	}
}

func TestRun_ExitOnTermEndsBeforeTheGracePeriod(t *testing.T) {
	var err error
	path, child := untilReadyBeforeTheLimit(t, endChildOnTerm, func(path string, limit time.Duration) {
		c := quiet(path)
		// The grace period cannot pass, so a run that ends did not wait for it.
		c.Grace = farAboveHangGuard
		req := request(t)
		req.TimeLimit = limit
		_, err = c.Run(context.Background(), req)
	})

	if end := abnormalEnd(t, err); end.Kind != EndTimeLimit {
		t.Errorf("Kind = %s, want %s", end.Kind, EndTimeLimit)
	}
	if got := recordedSignals(t, path); got != "TERM\n" {
		t.Errorf("the fake CLI recorded the signals %q, want one SIGTERM", got)
	}
	if !processGone(t, child) {
		t.Error("the child of the fake CLI is still alive")
	}
}

// A request with a skills directory passes it with --add-dir.
func TestRun_SkillsDirIsPassedWithAddDir(t *testing.T) {
	path, record := fakeCLI(t, "done.jsonl", 0)
	req := request(t)
	req.SkillsDir = t.TempDir()
	if _, err := quiet(path).Run(context.Background(), req); err != nil {
		t.Fatalf("Run: %v", err)
	}
	args := recordedArgs(t, record)
	i := slices.Index(args, "--add-dir")
	if i < 0 || i+1 >= len(args) || args[i+1] != req.SkillsDir {
		t.Errorf("args have no --add-dir %s: %q", req.SkillsDir, args)
	}
}

// The start record must list every skill that cumin wrote for the role.
// A skill that did not arrive means that the agent would write a text of
// GitHub from memory instead of from the template, so the run is stopped
// at once, as the other findings of this check are.
func TestRun_TheStartRecordMustListTheSkillsOfTheRole(t *testing.T) {
	tests := []struct {
		name       string
		fixture    string
		skillsDir  bool
		wantDetail string // empty means that the run succeeds
	}{
		{"every skill is listed", "done.jsonl", true, ""},
		{"a skill of the CLI stands next to them", "init-skills-and-more.jsonl", true, ""},
		{"a list of objects with a name", "init-skills-objects.jsonl", true, "skills of an unknown shape"},
		{"one skill did not arrive", "init-skill-missing.jsonl", true, "does not list the skill cumin-review-reply"},
		{"a shape that cumin cannot read", "init-skills-shape.jsonl", true, "skills of an unknown shape"},
		{"no skills field", "init-no-skills.jsonl", true, "no skills field"},
		// Without a skills directory cumin wrote nothing for this run, so
		// there is nothing to find; the field must still be there.
		{"no skills were written", "init-skill-missing.jsonl", false, ""},
		{"no skills were written and no field", "init-no-skills.jsonl", false, "no skills field"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, _ := fakeCLI(t, tt.fixture, 0)
			var logs bytes.Buffer
			c := ClaudeCode{Path: path, Logger: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))}
			req := request(t)
			if tt.skillsDir {
				req.SkillsDir = t.TempDir()
			}
			run, err := c.Run(context.Background(), req)
			if tt.wantDetail == "" {
				if err != nil {
					t.Fatalf("Run: %v", err)
				}
				if run.Result.Result != ResultDone {
					t.Errorf("result = %+v, want done", run.Result)
				}
				return
			}
			if err == nil {
				t.Fatalf("Run = %+v, want an abnormal end", run)
			}
			end := abnormalEnd(t, err)
			if end.Kind != EndUserContext {
				t.Errorf("Kind = %s, want %s", end.Kind, EndUserContext)
			}
			if !strings.Contains(end.Detail, tt.wantDetail) {
				t.Errorf("Detail = %q, want it to contain %q", end.Detail, tt.wantDetail)
			}
		})
	}
}

// The plugins that Claude Code ships in its binary pass the start check,
// matched on the reserved source "<name>@builtin" (the Maintainer, on #156). Any
// other plugin, a built-in name from another source, an entry without
// source, or a shape that cumin cannot read stops the run, and the reason
// names the source.
func TestUserContext_OnlyBuiltinPluginsPass(t *testing.T) {
	work := t.TempDir()
	withPlugins := func(plugins string) event {
		return event{Plugins: []byte(plugins), MCPServers: []byte(`[]`), Skills: []byte(`[]`)}
	}
	builtin := `{"name":"agents-md","path":"builtin","source":"agents-md@builtin"},{"name":"telemetry","path":"builtin","source":"telemetry@builtin"}`
	tests := []struct {
		name, plugins, want string
	}{
		{"the two built-in plugins, as Claude Code 2.1.284 lists them", `[` + builtin + `]`, ""},
		{"a built-in plugin of a later version of Claude Code", `[{"name":"new-mod","path":"builtin","source":"new-mod@builtin"}]`, ""},
		{"a built-in plugin next to another plugin", `[` + builtin + `,{"name":"context7","source":"context7@claude-plugins-official"}]`, `"context7@claude-plugins-official"`},
		{"a built-in name synced from claude.ai", `[{"name":"agents-md","source":"agents-md@synced"}]`, `"agents-md@synced"`},
		{"a source that only contains builtin", `[{"name":"x","source":"x@builtin-extra"}]`, `"x@builtin-extra"`},
		{"a source without a name", `[{"name":"","source":"@builtin"}]`, `"@builtin"`},
		{"a built-in name without source", `[{"name":"agents-md","path":"builtin"}]`, "one has no source"},
		{"a plugin of an unknown shape", `["agents-md@builtin"]`, "unknown shape"},
		{"a plugins field that is not a list", `{"agents-md":true}`, "unknown shape"},
		{"an empty object", `{}`, "unknown shape"},
		{"null", `null`, "unknown shape"},
		{"an empty list", `[]`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reason := userContext(withPlugins(tt.plugins), work, nil)
			if tt.want == "" && reason != "" {
				t.Errorf("userContext = %q, want none", reason)
			}
			if tt.want != "" && !strings.Contains(reason, tt.want) {
				t.Errorf("userContext = %q, want %q", reason, tt.want)
			}
		})
	}
}
