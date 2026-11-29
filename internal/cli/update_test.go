package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type updateStateFile struct {
	CheckedAt  time.Time `json:"checked_at"`
	Latest     string    `json:"latest"`
	RemindedAt time.Time `json:"reminded_at"`
}

func writeUpdateState(t *testing.T, path string, state updateStateFile) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("creating update state directory: %v", err)
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("encoding update state: %v", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("writing update state: %v", err)
	}
}

func TestACommonCommandShowsTheUpdateWarningOnStderrOnlyOncePerDay(t *testing.T) {
	home := newCLIHome(t)
	t.Setenv("PANDORA_NO_UPDATE_CHECK", "")
	previousVersion := version
	version = "0.3.4"
	t.Cleanup(func() {
		version = previousVersion
	})
	writeUpdateState(t, filepath.Join(home, "cache", "update.json"), updateStateFile{
		CheckedAt: time.Now().UTC(),
		Latest:    "9.9.9",
	})

	code, stdout, stderr := executePandora(t, "", "list", "--json")
	if code != 0 {
		t.Fatalf("first list exited with %d: stdout=%s stderr=%s", code, stdout, stderr)
	}
	want := "A new version of Pandora is available: 9.9.9 (you have 0.3.4). Run: pandora upgrade\n"
	if !strings.Contains(stderr, want) {
		t.Fatalf("stderr = %q, want the update warning", stderr)
	}
	if strings.Contains(stdout, "A new version of Pandora") {
		t.Fatalf("stdout = %q, want no warning on stdout", stdout)
	}
	var decoded any
	if err := json.Unmarshal([]byte(stdout), &decoded); err != nil {
		t.Fatalf("stdout is not JSON: %v", err)
	}

	code, stdout, stderr = executePandora(t, "", "list", "--json")
	if code != 0 {
		t.Fatalf("second list exited with %d: stdout=%s stderr=%s", code, stdout, stderr)
	}
	if strings.Contains(stderr, "A new version of Pandora") {
		t.Fatalf("second stderr = %q, want no warning", stderr)
	}
	if strings.Contains(stdout, "A new version of Pandora") {
		t.Fatalf("second stdout = %q, want no warning", stdout)
	}
}
