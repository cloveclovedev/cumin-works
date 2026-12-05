package state_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cloveclovedev/cumin-works/internal/core/state"
)

func TestLimitReset_WrittenAndReadBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", state.LimitResetFileName)
	want := state.LimitReset{
		ExpiresAt: time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC),
		RemovedAt: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC),
	}
	if err := state.WriteLimitReset(path, want); err != nil {
		t.Fatalf("WriteLimitReset: %v", err)
	}
	got, err := state.ReadLimitReset(path)
	if err != nil || !got.ExpiresAt.Equal(want.ExpiresAt) || !got.RemovedAt.Equal(want.RemovedAt) {
		t.Errorf("ReadLimitReset = %+v, %v, want %+v", got, err, want)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, %v, want 0600", info.Mode().Perm(), err)
	}
}

// No registration and no removal write only the version.
func TestLimitReset_ZeroTimesAreLeftOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), state.LimitResetFileName)
	if err := state.WriteLimitReset(path, state.LimitReset{}); err != nil {
		t.Fatalf("WriteLimitReset: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "expires_at") || strings.Contains(string(raw), "removed_at") {
		t.Errorf("file = %s, want no zero times", raw)
	}
	got, err := state.ReadLimitReset(path)
	if err != nil || !got.ExpiresAt.IsZero() || !got.RemovedAt.IsZero() {
		t.Errorf("ReadLimitReset = %+v, %v, want zero times", got, err)
	}
}

func TestLimitReset_AMissingFileIsNoRegistration(t *testing.T) {
	got, err := state.ReadLimitReset(filepath.Join(t.TempDir(), state.LimitResetFileName))
	if err != nil || !got.ExpiresAt.IsZero() || !got.RemovedAt.IsZero() {
		t.Errorf("ReadLimitReset = %+v, %v, want no registration and no error", got, err)
	}
}

func TestLimitReset_ABrokenFileIsAnErrorThatNamesThePath(t *testing.T) {
	for name, content := range map[string]string{
		"not JSON":      "{",
		"other version": `{"version":99,"expires_at":"2026-12-20T09:00:00Z"}`,
		"no version":    `{"expires_at":"2026-12-20T09:00:00Z"}`,
		"bad expiry":    `{"version":1,"expires_at":"tomorrow"}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), state.LimitResetFileName)
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := state.ReadLimitReset(path)
			if err == nil || !strings.Contains(err.Error(), path) {
				t.Errorf("err = %v, want an error that names %s", err, path)
			}
		})
	}
}
