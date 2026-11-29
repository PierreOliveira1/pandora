package update_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/PierreOliveira1/pandora/internal/update"
)

type stateFile struct {
	CheckedAt  time.Time `json:"checked_at"`
	Latest     string    `json:"latest"`
	RemindedAt time.Time `json:"reminded_at"`
}

func fixedNow() time.Time {
	return time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
}

func writeState(t *testing.T, path string, state stateFile) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("creating state directory: %v", err)
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("encoding state: %v", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("writing state: %v", err)
	}
}

func readState(t *testing.T, path string) stateFile {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading state: %v", err)
	}
	var state stateFile
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatalf("decoding state: %v", err)
	}
	return state
}

func TestTheUpdateCheckHappensAtMostOncePerDay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache", "update.json")
	now := fixedNow()
	calls := 0
	checker := update.Checker{
		Path:    path,
		Current: "1.0.0",
		Latest: func(ctx context.Context) (string, error) {
			calls++
			return "1.1.0", nil
		},
		Now: func() time.Time { return now },
	}

	if err := checker.Refresh(context.Background()); err != nil {
		t.Fatalf("first Refresh() error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("Latest calls = %d, want 1", calls)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat update state: %v", err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf("update state mode = %o, want 600", got)
		}
		dir, err := os.Stat(filepath.Dir(path))
		if err != nil {
			t.Fatalf("stat update cache directory: %v", err)
		}
		if got := dir.Mode().Perm(); got != 0o700 {
			t.Fatalf("update cache directory mode = %o, want 700", got)
		}
	}

	now = now.Add(23 * time.Hour)
	if err := checker.Refresh(context.Background()); err != nil {
		t.Fatalf("second Refresh() error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("Latest calls after 23h = %d, want 1", calls)
	}

	now = now.Add(2 * time.Hour)
	if err := checker.Refresh(context.Background()); err != nil {
		t.Fatalf("third Refresh() error = %v", err)
	}
	if calls != 2 {
		t.Fatalf("Latest calls after 25h = %d, want 2", calls)
	}
	if got := readState(t, path).CheckedAt; !got.Equal(now) {
		t.Fatalf("checked_at = %v, want %v", got, now)
	}
}

func TestTheUpdateCheckerOnlyOffersANewerVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "update.json")
	writeState(t, path, stateFile{CheckedAt: fixedNow(), Latest: "1.1.0"})
	tests := []struct {
		current string
		want    bool
	}{
		{current: "1.0.0", want: true},
		{current: "1.1.0", want: false},
		{current: "1.2.0", want: false},
		{current: "1.1.0-rc1", want: true},
	}
	for _, test := range tests {
		checker := update.Checker{Path: path, Current: test.current, Now: fixedNow}
		latest, available := checker.Available()
		if available != test.want {
			t.Errorf("Available() with current %q = %v, want %v", test.current, available, test.want)
		}
		if available && latest != "1.1.0" {
			t.Errorf("Available() version = %q, want 1.1.0", latest)
		}
	}
}

func TestTheReminderIsShownAtMostOncePerDay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "update.json")
	now := fixedNow()
	writeState(t, path, stateFile{CheckedAt: now, Latest: "9.9.9"})
	checker := update.Checker{Path: path, Current: "0.3.4", Now: func() time.Time { return now }}

	latest, remind := checker.Remind()
	if !remind || latest != "9.9.9" {
		t.Fatalf("first Remind() = %q, %v; want 9.9.9, true", latest, remind)
	}
	if got := readState(t, path).RemindedAt; !got.Equal(now) {
		t.Fatalf("reminded_at = %v, want %v", got, now)
	}
	if _, remind := checker.Remind(); remind {
		t.Fatal("second Remind() at the same time = true, want false")
	}

	now = now.Add(23 * time.Hour)
	if _, remind := checker.Remind(); remind {
		t.Fatal("Remind() after 23h = true, want false")
	}

	now = now.Add(2 * time.Hour)
	if _, remind := checker.Remind(); !remind {
		t.Fatal("Remind() after 25h = false, want true")
	}
	if _, available := checker.Available(); !available {
		t.Fatal("Available() = false after the reminder, want true")
	}
}

func TestUpdateChecksAreDisabledForLocalBuildsAndTheEnvironment(t *testing.T) {
	tests := []struct {
		name    string
		getenv  func(string) string
		current string
		want    bool
	}{
		{
			name:    "disabled by environment",
			getenv:  func(key string) string { return "1" },
			current: "0.3.4",
			want:    false,
		},
		{
			name:    "disabled for source builds",
			getenv:  func(string) string { return "" },
			current: "dev",
			want:    false,
		},
		{
			name:    "disabled for local builds",
			getenv:  func(string) string { return "" },
			current: "0.3.4+local",
			want:    false,
		},
		{
			name:    "enabled for release builds",
			getenv:  func(string) string { return "" },
			current: "0.3.4",
			want:    true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := update.Enabled(test.getenv, test.current); got != test.want {
				t.Errorf("Enabled() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestCorruptUpdateStateDoesNotBreakTheChecker(t *testing.T) {
	path := filepath.Join(t.TempDir(), "update.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatalf("writing corrupt state: %v", err)
	}
	calls := 0
	checker := update.Checker{
		Path:    path,
		Current: "0.3.4",
		Latest: func(ctx context.Context) (string, error) {
			calls++
			return "9.9.9", nil
		},
		Now: fixedNow,
	}
	if _, available := checker.Available(); available {
		t.Fatal("Available() = true with corrupt state")
	}
	if _, remind := checker.Remind(); remind {
		t.Fatal("Remind() = true with corrupt state")
	}
	if err := checker.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh() with corrupt state error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("Latest calls = %d, want 1", calls)
	}
	if latest, available := checker.Available(); !available || latest != "9.9.9" {
		t.Fatalf("Available() = %q, %v; want 9.9.9, true", latest, available)
	}
}

func TestAFailedUpdateCheckIsRememberedForTheDay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "update.json")
	now := fixedNow()
	calls := 0
	checker := update.Checker{
		Path:    path,
		Current: "0.3.4",
		Latest: func(ctx context.Context) (string, error) {
			calls++
			return "", errors.New("github unavailable")
		},
		Now: func() time.Time { return now },
	}
	if err := checker.Refresh(context.Background()); err == nil {
		t.Fatal("Refresh() succeeded after a failed update check")
	}
	if calls != 1 {
		t.Fatalf("Latest calls = %d, want 1", calls)
	}
	if got := readState(t, path).CheckedAt; !got.Equal(now) {
		t.Fatalf("checked_at = %v, want %v", got, now)
	}
	now = now.Add(time.Hour)
	if err := checker.Refresh(context.Background()); err != nil {
		t.Fatalf("second Refresh() error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("Latest calls after one hour = %d, want 1", calls)
	}
}

func TestRefreshPreservesTheReminderTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "update.json")
	now := fixedNow()
	remindedAt := now.Add(-48 * time.Hour)
	writeState(t, path, stateFile{
		CheckedAt:  now.Add(-25 * time.Hour),
		Latest:     "1.0.0",
		RemindedAt: remindedAt,
	})
	checker := update.Checker{
		Path:    path,
		Current: "1.0.0",
		Latest: func(ctx context.Context) (string, error) {
			return "1.1.0", nil
		},
		Now: func() time.Time { return now },
	}
	if err := checker.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	state := readState(t, path)
	if state.Latest != "1.1.0" || !state.RemindedAt.Equal(remindedAt) {
		t.Fatalf("state = %+v, want latest 1.1.0 and reminded_at %v", state, remindedAt)
	}
}
