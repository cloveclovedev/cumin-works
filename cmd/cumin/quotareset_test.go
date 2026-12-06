package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cloveclovedev/cumin-works/internal/core/state"
)

// resetHome makes a home directory for the test, fixes the clock and the
// time zone of the Host, and returns the path of the limit reset file.
func resetHome(t *testing.T, at time.Time) string {
	t.Helper()
	dir := quotaHome(t, time.Time{})
	fixedNow(t, at)
	saved := hostZone
	hostZone = time.FixedZone("host", 9*60*60)
	t.Cleanup(func() { hostZone = saved })
	return filepath.Join(dir, state.LimitResetFileName)
}

func readReset(t *testing.T, path string) state.LimitReset {
	t.Helper()
	got, err := state.ReadLimitReset(path)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// CWK-LIMIT-013: add writes the expiry, in either form of --expires.
func TestQuotaResetAddRegistersTheExpiry(t *testing.T) {
	at := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		expires string
		want    time.Time
	}{
		"RFC 3339":             {"2026-12-20T09:00:00Z", time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)},
		"the zone of the Host": {"2026-12-20 18:00", time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)},
	} {
		t.Run(name, func(t *testing.T) {
			path := resetHome(t, at)
			var stdout, stderr bytes.Buffer
			if code := runCLI([]string{"quota", "reset", "add", "--expires", tc.expires}, &stdout, &stderr); code != exitOK {
				t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
			}
			if got := readReset(t, path); !got.ExpiresAt.Equal(tc.want) {
				t.Errorf("expiry = %v, want %v", got.ExpiresAt, tc.want)
			}
			if !strings.Contains(stdout.String(), "cumin quota reset remove") {
				t.Errorf("stdout = %q", stdout.String())
			}
		})
	}
}

// CWK-LIMIT-013: a second add replaces the expiry and keeps the time of the
// last removal.
func TestQuotaResetAddReplacesTheExpiryAndKeepsTheRemoval(t *testing.T) {
	at := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	path := resetHome(t, at)
	removed := at.Add(-time.Hour)
	if err := state.WriteLimitReset(path, state.LimitReset{
		ExpiresAt: at.Add(24 * time.Hour),
		RemovedAt: removed,
	}); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"quota", "reset", "add", "--expires", "2026-12-20T09:00:00Z"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	got := readReset(t, path)
	if want := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC); !got.ExpiresAt.Equal(want) {
		t.Errorf("expiry = %v, want %v", got.ExpiresAt, want)
	}
	if !got.RemovedAt.Equal(removed) {
		t.Errorf("removal = %v, want %v", got.RemovedAt, removed)
	}
}

// CWK-LIMIT-013: an expiry at or before now registers nothing and fails.
func TestQuotaResetAddWithAPastExpiryRegistersNothing(t *testing.T) {
	at := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	for name, expires := range map[string]string{
		"now":    "2026-12-05T00:00:00Z",
		"before": "2026-12-04 08:59",
	} {
		t.Run(name, func(t *testing.T) {
			path := resetHome(t, at)
			var stdout, stderr bytes.Buffer
			if code := runCLI([]string{"quota", "reset", "add", "--expires", expires}, &stdout, &stderr); code != exitFailure {
				t.Errorf("exit code = %d, want %d", code, exitFailure)
			}
			if !strings.Contains(stderr.String(), "Nothing was registered") {
				t.Errorf("stderr = %q", stderr.String())
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("a file was written: %v", err)
			}
		})
	}
}

// A missing --expires, a time that does not parse, or an extra argument is
// a bad usage, and writes nothing.
func TestQuotaResetAddWithABadUsageWritesNothing(t *testing.T) {
	at := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	for name, args := range map[string][]string{
		"no --expires":     {},
		"an empty time":    {"--expires", ""},
		"not a time":       {"--expires", "tomorrow"},
		"seconds in local": {"--expires", "2026-12-20 18:00:00"},
		"an extra arg":     {"--expires", "2026-12-20T09:00:00Z", "now"},
		"an unknown flag":  {"--until", "2026-12-20T09:00:00Z"},
	} {
		t.Run(name, func(t *testing.T) {
			path := resetHome(t, at)
			var stdout, stderr bytes.Buffer
			if code := runCLI(append([]string{"quota", "reset", "add"}, args...), &stdout, &stderr); code != exitBadUsage {
				t.Errorf("exit code = %d, want %d, stderr = %s", code, exitBadUsage, stderr.String())
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("a file was written: %v", err)
			}
		})
	}
}

// A broken file stops add with an error that names the path, and add keeps
// the file as it is.
func TestQuotaResetAddWithABrokenFileFails(t *testing.T) {
	at := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	path := resetHome(t, at)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"quota", "reset", "add", "--expires", "2026-12-20T09:00:00Z"}, &stdout, &stderr); code != exitFailure {
		t.Errorf("exit code = %d, want %d", code, exitFailure)
	}
	if !strings.Contains(stderr.String(), path) {
		t.Errorf("stderr = %q, want the path %s", stderr.String(), path)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "{" {
		t.Errorf("file = %q, want it unchanged", raw)
	}
}

// CWK-LIMIT-013: remove removes the expiry and writes the time of the
// removal. It succeeds with a registration, with no registration, with no
// file, and with a broken file.
func TestQuotaResetRemoveRemovesTheExpiryAndWritesTheRemoval(t *testing.T) {
	at := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	for name, content := range map[string]string{
		"a registration":  `{"version":1,"expires_at":"2026-12-20T09:00:00Z","removed_at":"2026-12-01T00:00:00Z"}`,
		"no registration": `{"version":1,"removed_at":"2026-12-01T00:00:00Z"}`,
		"no file":         "",
		"a broken file":   "{",
	} {
		t.Run(name, func(t *testing.T) {
			path := resetHome(t, at)
			if content != "" {
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var stdout, stderr bytes.Buffer
			if code := runCLI([]string{"quota", "reset", "remove"}, &stdout, &stderr); code != exitOK {
				t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
			}
			got := readReset(t, path)
			if !got.ExpiresAt.IsZero() {
				t.Errorf("expiry = %v, want none", got.ExpiresAt)
			}
			if !got.RemovedAt.Equal(at) {
				t.Errorf("removal = %v, want %v", got.RemovedAt, at)
			}
		})
	}
}

func TestQuotaResetRemoveRejectsAnExtraArgument(t *testing.T) {
	path := resetHome(t, time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC))
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"quota", "reset", "remove", "now"}, &stdout, &stderr); code != exitBadUsage {
		t.Errorf("exit code = %d, want %d", code, exitBadUsage)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a file was written: %v", err)
	}
}
