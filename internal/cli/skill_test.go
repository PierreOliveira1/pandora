package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PierreOliveira1/pandora/internal/library"
)

func TestInstallingASkillFromAScriptNeedsTheUser(t *testing.T) {
	home := newCLIHome(t)
	source := filepath.Join(t.TempDir(), "source")
	lib := library.Library{Dir: source}
	if _, err := lib.Create(context.Background(), "review-pr", "Review pull requests."); err != nil {
		t.Fatalf("creating source skill: %v", err)
	}

	code, _, stderr := executePandora(t, "", "skill", "add", source)
	if code == 0 {
		t.Fatal("skill add succeeded without a terminal")
	}
	if !strings.Contains(stderr, "installing skills needs the user's confirmation") {
		t.Fatalf("stderr = %q, want the confirmation error", stderr)
	}
	if _, err := os.Stat(filepath.Join(home, "data", "skills", "review-pr")); !os.IsNotExist(err) {
		t.Fatalf("the skill was installed without confirmation: %v", err)
	}
}

func TestRemovingASkillFromAScriptNeedsYes(t *testing.T) {
	home := newCLIHome(t)
	runPandora(t, "", "skill", "new", "review-pr", "--description", "Review pull requests.")

	code, _, stderr := executePandora(t, "", "skill", "remove", "review-pr")
	if code == 0 {
		t.Fatal("skill remove succeeded without --yes and without a terminal")
	}
	path := filepath.Join(home, "data", "skills", "review-pr")
	want := "use --yes to remove skill review-pr: this deletes " + path
	if !strings.Contains(stderr, want) {
		t.Fatalf("stderr = %q, want %q", stderr, want)
	}
	if _, err := os.Stat(filepath.Join(path, "SKILL.md")); err != nil {
		t.Fatalf("the skill was removed: %v", err)
	}
}
