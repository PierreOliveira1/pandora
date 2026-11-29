package library_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PierreOliveira1/pandora/internal/library"
)

func newLibrary(t *testing.T) library.Library {
	t.Helper()
	return library.Library{Dir: filepath.Join(t.TempDir(), "skills")}
}

func TestASkillNameMustFollowTheAgentSkillsRules(t *testing.T) {
	tests := []struct {
		label    string
		name     string
		wantErr  bool
		reserved bool
	}{
		{label: "valid", name: "review-prs"},
		{label: "valid digits", name: "pr-2026"},
		{label: "uppercase", name: "Review", wantErr: true},
		{label: "leading hyphen", name: "-review", wantErr: true},
		{label: "trailing hyphen", name: "review-", wantErr: true},
		{label: "double hyphen", name: "review--prs", wantErr: true},
		{label: "too long", name: strings.Repeat("a", 65), wantErr: true},
		{label: "empty", name: "", wantErr: true},
		{label: "reserved", name: "pandora", wantErr: true, reserved: true},
	}

	for _, test := range tests {
		t.Run(test.label, func(t *testing.T) {
			err := library.ValidateName(test.name)
			if test.wantErr && err == nil {
				t.Fatalf("ValidateName(%q) returned nil, want an error", test.name)
			}
			if !test.wantErr && err != nil {
				t.Fatalf("ValidateName(%q) returned %v, want nil", test.name, err)
			}
			if test.reserved && (err == nil || !strings.Contains(err.Error(), "Pandora's own skill")) {
				t.Fatalf("ValidateName(%q) returned %v, want the reserved-name error", test.name, err)
			}
		})
	}
}

func TestANewSkillIsListedWithItsDescription(t *testing.T) {
	lib := newLibrary(t)
	description := `Review pull requests: use the "checklist" before merging.`

	created, err := lib.Create(context.Background(), "review-prs", description)
	if err != nil {
		t.Fatal(err)
	}
	if created.Name != "review-prs" || created.Description != description || created.Problem != "" {
		t.Fatalf("Create returned %+v", created)
	}

	skills, err := lib.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) != 1 {
		t.Fatalf("List returned %d skills, want 1", len(skills))
	}
	if skills[0].Name != "review-prs" || skills[0].Description != description || skills[0].Problem != "" {
		t.Fatalf("List returned %+v", skills[0])
	}

	files, err := lib.Files(context.Background(), "review-prs")
	if err != nil {
		t.Fatal(err)
	}
	skillFile, ok := files[library.SkillFile]
	if !ok {
		t.Fatalf("Files does not contain %s", library.SkillFile)
	}
	if !strings.HasPrefix(string(skillFile.Data), "---\n") {
		t.Fatalf("SKILL.md does not start with front matter: %q", skillFile.Data)
	}
}

func TestCreatingASkillThatAlreadyExistsKeepsTheOriginal(t *testing.T) {
	lib := newLibrary(t)
	ctx := context.Background()

	if _, err := lib.Create(ctx, "review-prs", "First description."); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(lib.Dir, "review-prs", library.SkillFile)
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := lib.Create(ctx, "review-prs", "Second description."); !errors.Is(err, library.ErrExists) {
		t.Fatalf("Create returned %v, want ErrExists", err)
	}

	after, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("creating an existing skill changed its SKILL.md")
	}
}

func TestASkillWhoseNameDoesNotMatchItsFolderIsListedWithAProblem(t *testing.T) {
	lib := newLibrary(t)
	ctx := context.Background()

	if _, err := lib.Create(ctx, "review-prs", "Review pull requests."); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(lib.Dir, "review-prs", library.SkillFile)
	content := "---\nname: other-skill\ndescription: Review pull requests.\n---\n\n# other-skill\n"
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	skills, err := lib.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) != 1 {
		t.Fatalf("List returned %d skills, want 1", len(skills))
	}
	want := `the name in SKILL.md is "other-skill" but the folder is "review-prs": make them the same`
	if skills[0].Problem != want {
		t.Fatalf("Problem = %q, want %q", skills[0].Problem, want)
	}
}

func TestReplacingALibrarySkillLeavesNoOldFiles(t *testing.T) {
	lib := newLibrary(t)
	ctx := context.Background()
	document := []byte("---\nname: review-prs\ndescription: Review pull requests.\n---\n\n# review-prs\n")

	if err := lib.Put(ctx, "review-prs", map[string]library.File{
		library.SkillFile: {Data: document},
		"a.txt":           {Data: []byte("a")},
	}); err != nil {
		t.Fatal(err)
	}
	if err := lib.Put(ctx, "review-prs", map[string]library.File{
		library.SkillFile: {Data: document},
		"b.txt":           {Data: []byte("b")},
	}); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(filepath.Join(lib.Dir, "review-prs"))
	if err != nil {
		t.Fatal(err)
	}
	names := make(map[string]bool, len(entries))
	for _, entry := range entries {
		names[entry.Name()] = true
	}
	if len(entries) != 2 || !names[library.SkillFile] || !names["b.txt"] {
		t.Fatalf("skill folder contains %v, want only %s and b.txt", names, library.SkillFile)
	}
}

func TestHashChangesWithContentAndExecutableBits(t *testing.T) {
	base := map[string]library.File{
		"a.txt":           {Data: []byte("a")},
		library.SkillFile: {Data: []byte("skill")},
	}
	reordered := map[string]library.File{
		library.SkillFile: {Data: []byte("skill")},
		"a.txt":           {Data: []byte("a")},
	}
	executable := map[string]library.File{
		"a.txt":           {Data: []byte("a"), Executable: true},
		library.SkillFile: {Data: []byte("skill")},
	}
	changed := map[string]library.File{
		"a.txt":           {Data: []byte("b")},
		library.SkillFile: {Data: []byte("skill")},
	}

	hash := library.Hash(base)
	if !strings.HasPrefix(hash, "sha256:") {
		t.Fatalf("Hash() = %q", hash)
	}
	if hash != library.Hash(reordered) {
		t.Fatal("Hash depends on map order")
	}
	if hash == library.Hash(executable) {
		t.Fatal("Hash does not cover the executable bit")
	}
	if hash == library.Hash(changed) {
		t.Fatal("Hash does not cover file content")
	}
}

func TestASymbolicLinkInsideASkillIsNeverDelivered(t *testing.T) {
	lib := newLibrary(t)
	ctx := context.Background()

	if _, err := lib.Create(ctx, "review-prs", "Review pull requests."); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(target, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(lib.Dir, "review-prs", "linked.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("creating symbolic link: %v", err)
	}

	if _, err := lib.Files(ctx, "review-prs"); err == nil {
		t.Fatal("Files returned nil error for a skill with a symbolic link")
	}

	skills, err := lib.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) != 1 {
		t.Fatalf("List returned %d skills, want 1", len(skills))
	}
	if !strings.Contains(skills[0].Problem, "symbolic link") {
		t.Fatalf("Problem = %q, want the symbolic-link problem", skills[0].Problem)
	}
}
