package library_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PierreOliveira1/pandora/internal/library"
)

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	commandArgs := args
	if dir != "" {
		commandArgs = append([]string{"-C", dir}, args...)
	}
	command := exec.Command("git", commandArgs...)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(output))
}

func initRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	gitRun(t, "", "init", "-q", repo)
	gitRun(t, repo, "config", "user.name", "Pandora Test")
	gitRun(t, repo, "config", "user.email", "pandora@example.com")
	return repo
}

func writeRepoFile(t *testing.T, repo, relative, content string) {
	t.Helper()
	path := filepath.Join(repo, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func skillDocument(name, description, body string) string {
	return fmt.Sprintf("---\nname: %s\ndescription: %s\n---\n\n# %s\n\n%s\n", name, description, name, body)
}

func commitRepo(t *testing.T, repo, message string) string {
	t.Helper()
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", message)
	return gitRun(t, repo, "rev-parse", "HEAD")
}

func TestEverySkillInARepositoryIsFoundWithItsCommit(t *testing.T) {
	requireGit(t)
	repo := initRepo(t)
	writeRepoFile(t, repo, "skills/a/SKILL.md", skillDocument("alpha", "Alpha skill.", "Alpha instructions."))
	writeRepoFile(t, repo, "skills/b/SKILL.md", skillDocument("bravo", "Bravo skill.", "Bravo instructions."))
	writeRepoFile(t, repo, ".claude/skills/c/SKILL.md", skillDocument("charlie", "Charlie skill.", "Charlie instructions."))
	writeRepoFile(t, repo, "README.md", "# Skills\n")
	commit := commitRepo(t, repo, "initial skills")

	fetched, cleanup, err := (library.Fetcher{Protocols: "file"}).Fetch(context.Background(), library.Source{
		Kind:     library.SourceGit,
		Location: "file://" + repo,
	})
	defer cleanup()
	if err != nil {
		t.Fatal(err)
	}
	if fetched.Commit != commit {
		t.Fatalf("Commit = %q, want %q", fetched.Commit, commit)
	}

	candidates, err := library.Discover(context.Background(), fetched.Dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 3 {
		t.Fatalf("Discover returned %d candidates, want 3", len(candidates))
	}
	wantNames := []string{"alpha", "bravo", "charlie"}
	for index, want := range wantNames {
		candidate := candidates[index]
		if candidate.Name != want || candidate.Problem != "" {
			t.Fatalf("candidate %d = %+v, want name %q without a problem", index, candidate, want)
		}
		if _, ok := candidate.Files[library.SkillFile]; !ok {
			t.Fatalf("candidate %q has no %s", candidate.Name, library.SkillFile)
		}
	}
	wantPaths := []string{"skills/a", "skills/b", ".claude/skills/c"}
	for index, want := range wantPaths {
		if candidates[index].Path != want {
			t.Fatalf("candidate %d path = %q, want %q", index, candidates[index].Path, want)
		}
	}
}

func TestAPinnedRefFetchesThatVersion(t *testing.T) {
	requireGit(t)
	repo := initRepo(t)
	writeRepoFile(t, repo, "SKILL.md", skillDocument("demo", "Demo skill.", "Old version."))
	commitRepo(t, repo, "old version")
	gitRun(t, repo, "tag", "v1")
	writeRepoFile(t, repo, "SKILL.md", skillDocument("demo", "Demo skill.", "New version."))
	commitRepo(t, repo, "new version")

	fetched, cleanup, err := (library.Fetcher{Protocols: "file"}).Fetch(context.Background(), library.Source{
		Kind:     library.SourceGit,
		Location: "file://" + repo,
		Ref:      "v1",
	})
	defer cleanup()
	if err != nil {
		t.Fatal(err)
	}

	candidates, err := library.Discover(context.Background(), fetched.Dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 {
		t.Fatalf("Discover returned %d candidates, want 1", len(candidates))
	}
	content := string(candidates[0].Files[library.SkillFile].Data)
	if !strings.Contains(content, "Old version.") || strings.Contains(content, "New version.") {
		t.Fatalf("pinned skill content = %q", content)
	}
}

func TestAGitAddressThatRunsCommandsIsRefused(t *testing.T) {
	requireGit(t)
	marker := filepath.Join(t.TempDir(), "marker")
	source := library.Source{
		Kind:     library.SourceGit,
		Location: "ext::sh -c touch% " + marker,
	}

	_, cleanup, err := (library.Fetcher{}).Fetch(context.Background(), source)
	defer cleanup()
	if err == nil {
		t.Fatal("Fetch returned nil error for an ext:: source")
	}
	if _, statErr := os.Stat(marker); !os.IsNotExist(statErr) {
		t.Fatalf("the ext:: source created %s", marker)
	}
}

func TestASkillWithAnInvalidNameInASourceIsShownWithAProblem(t *testing.T) {
	root := t.TempDir()
	writeRepoFile(t, root, "skills/bad-name/SKILL.md", skillDocument("Bad Name", "Invalid skill.", "Body."))

	candidates, err := library.Discover(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 {
		t.Fatalf("Discover returned %d candidates, want 1", len(candidates))
	}
	if !strings.Contains(candidates[0].Problem, "invalid skill name") {
		t.Fatalf("Problem = %q, want an invalid-name problem", candidates[0].Problem)
	}
}
