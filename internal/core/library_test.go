package core_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/PierreOliveira1/pandora/internal/config"
	"github.com/PierreOliveira1/pandora/internal/core"
	"github.com/PierreOliveira1/pandora/internal/install"
	"github.com/PierreOliveira1/pandora/internal/library"
	"github.com/PierreOliveira1/pandora/internal/secrets"
	"github.com/PierreOliveira1/pandora/internal/source"
)

type libraryFixture struct {
	home  string
	store *config.Store
	env   install.Env
	core  *core.Core
}

func newLibraryFixture(t *testing.T) *libraryFixture {
	t.Helper()
	root := t.TempDir()
	home := t.TempDir()
	paths := config.Paths{
		ConfigDir: filepath.Join(root, "config"),
		CacheDir:  filepath.Join(root, "cache"),
		StateDir:  filepath.Join(root, "state"),
		DataDir:   filepath.Join(root, "data"),
	}
	store := config.NewStore(paths)
	env := install.Env{Home: home, GOOS: "darwin"}
	app := core.New(core.Options{
		Store:      store,
		Secrets:    secrets.NewMemoryStore(),
		Openers:    source.Openers{},
		Version:    "test",
		InstallEnv: env,
	})
	t.Cleanup(func() {
		_ = app.Close()
	})
	return &libraryFixture{home: home, store: store, env: env, core: app}
}

func (f *libraryFixture) install(t *testing.T, clients ...install.Client) {
	t.Helper()
	if _, err := f.core.Install(context.Background(), clients, core.InstallOptions{}); err != nil {
		t.Fatalf("Install() error = %v", err)
	}
}

func (f *libraryFixture) skillPath(t *testing.T, client install.Client, name string) string {
	t.Helper()
	path, err := install.NamedSkillDir(f.env, client, name)
	if err != nil {
		t.Fatalf("NamedSkillDir() error = %v", err)
	}
	return path
}

func (f *libraryFixture) libraryPath(name string) string {
	return filepath.Join(f.store.Paths().SkillLibraryDir(), name)
}

func viewForSkill(t *testing.T, views []core.SkillView, name string) core.SkillView {
	t.Helper()
	for _, view := range views {
		if view.Name == name {
			return view
		}
	}
	t.Fatalf("skill %q not found in %+v", name, views)
	return core.SkillView{}
}

func deliveryStatus(t *testing.T, view core.SkillView, client install.Client) string {
	t.Helper()
	for _, delivery := range view.Clients {
		if delivery.Client == string(client) {
			return delivery.Status
		}
	}
	t.Fatalf("client %q not found in %+v", client, view.Clients)
	return ""
}

func changeFor(t *testing.T, changes []core.SkillChange, skill, client, action string) core.SkillChange {
	t.Helper()
	for _, change := range changes {
		if change.Skill == skill && change.Client == client && change.Action == action {
			return change
		}
	}
	t.Fatalf("change %s/%s/%s not found in %+v", skill, client, action, changes)
	return core.SkillChange{}
}

func writeTestFile(t *testing.T, path string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("creating %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatalf("setting mode on %s: %v", path, err)
	}
}

func TestASkillCreatedInTheLibraryReachesEveryConnectedClient(t *testing.T) {
	f := newLibraryFixture(t)
	f.install(t, install.ClaudeCode, install.Codex, install.Antigravity)
	ctx := context.Background()

	view, changes, err := f.core.CreateLibrarySkill(ctx, "review-pr", "Review pull requests.")
	if err != nil {
		t.Fatalf("CreateLibrarySkill() error = %v", err)
	}
	if view.Name != "review-pr" || view.Description != "Review pull requests." {
		t.Fatalf("view = %+v, want review-pr", view)
	}
	for _, client := range []install.Client{install.ClaudeCode, install.Codex, install.Antigravity} {
		data, err := os.ReadFile(filepath.Join(f.skillPath(t, client, "review-pr"), "SKILL.md"))
		if err != nil {
			t.Fatalf("reading copy for %s: %v", client, err)
		}
		if !strings.Contains(string(data), "review-pr") {
			t.Fatalf("copy for %s = %q, want the skill content", client, data)
		}
		if got := deliveryStatus(t, view, client); got != "installed" {
			t.Errorf("status for %s = %q, want installed", client, got)
		}
	}
	if len(changes) != 3 {
		t.Fatalf("changes = %+v, want three additions", changes)
	}
	for _, client := range []string{"claude-code", "codex", "antigravity"} {
		change := changeFor(t, changes, "review-pr", client, "added")
		if change.Detail != "" {
			t.Errorf("change for %s = %+v, want no detail", client, change)
		}
	}
}

func TestAnEditedSkillReachesTheClientsAfterSync(t *testing.T) {
	f := newLibraryFixture(t)
	f.install(t, install.ClaudeCode, install.Codex)
	ctx := context.Background()
	if _, _, err := f.core.CreateLibrarySkill(ctx, "review-pr", "Review pull requests."); err != nil {
		t.Fatalf("CreateLibrarySkill() error = %v", err)
	}

	libraryFile := filepath.Join(f.libraryPath("review-pr"), "SKILL.md")
	data, err := os.ReadFile(libraryFile)
	if err != nil {
		t.Fatalf("reading library skill: %v", err)
	}
	updated := append(data, []byte("\nUse the new checklist.\n")...)
	writeTestFile(t, libraryFile, updated, 0o644)
	script := filepath.Join(f.libraryPath("review-pr"), "scripts", "run.sh")
	writeTestFile(t, script, []byte("#!/bin/sh\n"), 0o755)

	views, err := f.core.LibrarySkills(ctx)
	if err != nil {
		t.Fatalf("LibrarySkills() error = %v", err)
	}
	view := viewForSkill(t, views, "review-pr")
	for _, client := range []install.Client{install.ClaudeCode, install.Codex} {
		if got := deliveryStatus(t, view, client); got != "outdated" {
			t.Errorf("status for %s = %q, want outdated", client, got)
		}
	}

	if _, err := f.core.SyncLibrary(ctx); err != nil {
		t.Fatalf("SyncLibrary() error = %v", err)
	}
	for _, client := range []install.Client{install.ClaudeCode, install.Codex} {
		copyPath := filepath.Join(f.skillPath(t, client, "review-pr"), "SKILL.md")
		copied, err := os.ReadFile(copyPath)
		if err != nil {
			t.Fatalf("reading copy for %s: %v", client, err)
		}
		if !strings.Contains(string(copied), "Use the new checklist.") {
			t.Errorf("copy for %s = %q, want the new instructions", client, copied)
		}
		info, err := os.Stat(filepath.Join(f.skillPath(t, client, "review-pr"), "scripts", "run.sh"))
		if err != nil {
			t.Fatalf("stat script for %s: %v", client, err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
			t.Errorf("script for %s mode = %o, want executable", client, info.Mode().Perm())
		}
	}
	views, err = f.core.LibrarySkills(ctx)
	if err != nil {
		t.Fatalf("LibrarySkills() after sync error = %v", err)
	}
	view = viewForSkill(t, views, "review-pr")
	for _, client := range []install.Client{install.ClaudeCode, install.Codex} {
		if got := deliveryStatus(t, view, client); got != "installed" {
			t.Errorf("status after sync for %s = %q, want installed", client, got)
		}
	}
}

func TestRemovingASkillKeepsTheUsersOwnSkillsAndThePandoraSkill(t *testing.T) {
	f := newLibraryFixture(t)
	f.install(t, install.ClaudeCode)
	ctx := context.Background()
	if _, _, err := f.core.CreateLibrarySkill(ctx, "review-pr", "Review pull requests."); err != nil {
		t.Fatalf("CreateLibrarySkill() error = %v", err)
	}
	notes := filepath.Join(f.home, ".claude", "skills", "notes", "SKILL.md")
	writeTestFile(t, notes, []byte("# my notes\n"), 0o644)

	if _, err := f.core.RemoveLibrarySkill(ctx, "review-pr"); err != nil {
		t.Fatalf("RemoveLibrarySkill() error = %v", err)
	}
	if _, err := os.Stat(f.skillPath(t, install.ClaudeCode, "review-pr")); !os.IsNotExist(err) {
		t.Errorf("library copy still exists: %v", err)
	}
	if got := string(readTestFile(t, notes)); got != "# my notes\n" {
		t.Errorf("user skill = %q, want it untouched", got)
	}
	if _, err := os.Stat(f.skillPath(t, install.ClaudeCode, "pandora")); err != nil {
		t.Errorf("pandora skill is missing: %v", err)
	}
}

func TestAUserSkillWithTheSameNameIsReportedAndKept(t *testing.T) {
	f := newLibraryFixture(t)
	f.install(t, install.ClaudeCode)
	ctx := context.Background()
	lib := library.Library{Dir: f.store.Paths().SkillLibraryDir()}
	if _, err := lib.Create(ctx, "review-pr", "Review pull requests."); err != nil {
		t.Fatalf("library.Create() error = %v", err)
	}
	userFile := filepath.Join(f.skillPath(t, install.ClaudeCode, "review-pr"), "SKILL.md")
	writeTestFile(t, userFile, []byte("# my own review skill\n"), 0o644)

	changes, err := f.core.SyncLibrary(ctx)
	if err != nil {
		t.Fatalf("SyncLibrary() error = %v", err)
	}
	conflict := changeFor(t, changes, "review-pr", "claude-code", "conflict")
	wantDetail := "claude-code already has a skill named review-pr that Pandora did not create: rename or remove it there to receive this one"
	if conflict.Detail != wantDetail {
		t.Fatalf("conflict detail = %q, want %q", conflict.Detail, wantDetail)
	}
	if got := string(readTestFile(t, userFile)); got != "# my own review skill\n" {
		t.Errorf("user skill = %q, want it untouched", got)
	}
	views, err := f.core.LibrarySkills(ctx)
	if err != nil {
		t.Fatalf("LibrarySkills() error = %v", err)
	}
	view := viewForSkill(t, views, "review-pr")
	if got := deliveryStatus(t, view, install.ClaudeCode); got != "conflict" {
		t.Errorf("status = %q, want conflict", got)
	}
}

func TestASkillAlreadyInstalledByAnotherToolWithTheSameContentCountsAsDelivered(t *testing.T) {
	f := newLibraryFixture(t)
	f.install(t, install.ClaudeCode, install.Codex)
	ctx := context.Background()
	lib := library.Library{Dir: f.store.Paths().SkillLibraryDir()}
	if _, err := lib.Create(ctx, "x", "A skill installed by another tool."); err != nil {
		t.Fatalf("library.Create() error = %v", err)
	}
	files, err := lib.Files(ctx, "x")
	if err != nil {
		t.Fatalf("library.Files() error = %v", err)
	}
	codexDir := f.skillPath(t, install.Codex, "x")
	for name, file := range files {
		mode := os.FileMode(0o644)
		if file.Executable {
			mode = 0o755
		}
		writeTestFile(t, filepath.Join(codexDir, name), file.Data, mode)
	}
	writeTestFile(t, filepath.Join(codexDir, ".cache"), []byte("ignored"), 0o644)
	claudeDir := f.skillPath(t, install.ClaudeCode, "x")
	if err := os.MkdirAll(filepath.Dir(claudeDir), 0o755); err != nil {
		t.Fatalf("creating claude skills directory: %v", err)
	}
	if err := os.Symlink(codexDir, claudeDir); err != nil {
		t.Skipf("creating symbolic link: %v", err)
	}

	changes, err := f.core.SyncLibrary(ctx)
	if err != nil {
		t.Fatalf("SyncLibrary() error = %v", err)
	}
	for _, change := range changes {
		if change.Skill == "x" && change.Action == "conflict" {
			t.Fatalf("SyncLibrary() reported a conflict: %+v", change)
		}
	}
	views, err := f.core.LibrarySkills(ctx)
	if err != nil {
		t.Fatalf("LibrarySkills() error = %v", err)
	}
	view := viewForSkill(t, views, "x")
	for _, client := range []install.Client{install.ClaudeCode, install.Codex} {
		if got := deliveryStatus(t, view, client); got != "installed" {
			t.Errorf("status for %s = %q, want installed", client, got)
		}
	}
	info, err := os.Lstat(claudeDir)
	if err != nil {
		t.Fatalf("Lstat(%q) error = %v", claudeDir, err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("%s is no longer a symbolic link", claudeDir)
	}
	if got := string(readTestFile(t, filepath.Join(codexDir, library.SkillFile))); got != string(files[library.SkillFile].Data) {
		t.Fatalf("user skill content = %q, want the library content", got)
	}

	libraryFile := filepath.Join(f.libraryPath("x"), library.SkillFile)
	data := readTestFile(t, libraryFile)
	writeTestFile(t, libraryFile, append(data, []byte("\nChanged.\n")...), 0o644)
	views, err = f.core.LibrarySkills(ctx)
	if err != nil {
		t.Fatalf("LibrarySkills() after edit error = %v", err)
	}
	view = viewForSkill(t, views, "x")
	for _, client := range []install.Client{install.ClaudeCode, install.Codex} {
		if got := deliveryStatus(t, view, client); got != "conflict" {
			t.Errorf("status for %s after edit = %q, want conflict", client, got)
		}
	}
}

func TestASkillInstalledFromAFolderReachesEveryClientAndRemembersItsSource(t *testing.T) {
	f := newLibraryFixture(t)
	f.install(t, install.ClaudeCode, install.Codex)
	ctx := context.Background()
	source := t.TempDir()
	createSourceSkill(t, source, "alpha", "Alpha skill.")
	createSourceSkill(t, source, "bravo", "Bravo skill.")

	fetch, err := f.core.FetchSkills(ctx, source, "", t.TempDir())
	if err != nil {
		t.Fatalf("FetchSkills() error = %v", err)
	}
	defer fetch.Close()
	if len(fetch.Skills) != 2 {
		t.Fatalf("skills = %+v, want two offers", fetch.Skills)
	}
	if fetch.Skills[0].Name != "alpha" || fetch.Skills[1].Name != "bravo" {
		t.Fatalf("skill names = %s, %s; want alpha, bravo", fetch.Skills[0].Name, fetch.Skills[1].Name)
	}
	if len(fetch.Skills[0].Files) == 0 || fetch.Skills[0].Files[0].Path != "SKILL.md" {
		t.Fatalf("alpha files = %+v, want SKILL.md", fetch.Skills[0].Files)
	}
	if _, err := f.core.AddSkills(ctx, fetch, []string{"alpha"}); err != nil {
		t.Fatalf("AddSkills() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.libraryPath("alpha"), "SKILL.md")); err != nil {
		t.Fatalf("library skill was not written: %v", err)
	}
	for _, client := range []install.Client{install.ClaudeCode, install.Codex} {
		data, err := os.ReadFile(filepath.Join(f.skillPath(t, client, "alpha"), "SKILL.md"))
		if err != nil {
			t.Fatalf("reading %s copy: %v", client, err)
		}
		if !strings.Contains(string(data), "alpha") {
			t.Errorf("%s copy = %q, want the skill", client, data)
		}
	}
	views, err := f.core.LibrarySkills(ctx)
	if err != nil {
		t.Fatalf("LibrarySkills() error = %v", err)
	}
	view := viewForSkill(t, views, "alpha")
	if view.Source != filepath.Join(source, "alpha") {
		t.Fatalf("source = %q, want %q", view.Source, filepath.Join(source, "alpha"))
	}
	if got := deliveryStatus(t, view, install.ClaudeCode); got != "installed" {
		t.Errorf("claude-code status = %q, want installed", got)
	}
	if got := deliveryStatus(t, view, install.Codex); got != "installed" {
		t.Errorf("codex status = %q, want installed", got)
	}
	cfg, err := f.store.Load()
	if err != nil {
		t.Fatalf("loading config: %v", err)
	}
	origin := cfg.Skills["alpha"]
	if origin == nil || origin.Kind != string(library.SourceLocal) || origin.Location != source || origin.Path != "alpha" || origin.Hash == "" {
		t.Fatalf("origin = %+v, want local source for alpha", origin)
	}
	if origin.InstalledAt.IsZero() {
		t.Fatal("InstalledAt is zero")
	}
}

func TestInstallingOverASkillYouCreatedIsRefused(t *testing.T) {
	f := newLibraryFixture(t)
	ctx := context.Background()
	if _, _, err := f.core.CreateLibrarySkill(ctx, "alpha", "Created here."); err != nil {
		t.Fatalf("CreateLibrarySkill() error = %v", err)
	}
	before := readTestFile(t, filepath.Join(f.libraryPath("alpha"), "SKILL.md"))
	source := t.TempDir()
	createSourceSkill(t, source, "alpha", "From a source.")
	fetch, err := f.core.FetchSkills(ctx, source, "", t.TempDir())
	if err != nil {
		t.Fatalf("FetchSkills() error = %v", err)
	}
	defer fetch.Close()
	if _, err := f.core.AddSkills(ctx, fetch, []string{"alpha"}); err == nil || !strings.Contains(err.Error(), "already in your library") {
		t.Fatalf("AddSkills() error = %v, want the library error", err)
	}
	if after := readTestFile(t, filepath.Join(f.libraryPath("alpha"), "SKILL.md")); string(after) != string(before) {
		t.Fatal("AddSkills() changed the local skill")
	}
}

func TestAnUpdateShowsWhatChangedAndReplacesTheSkill(t *testing.T) {
	f := newLibraryFixture(t)
	f.install(t, install.ClaudeCode, install.Codex)
	ctx := context.Background()
	source := t.TempDir()
	createSourceSkill(t, source, "alpha", "Alpha skill.")
	fetch, err := f.core.FetchSkills(ctx, source, "", t.TempDir())
	if err != nil {
		t.Fatalf("FetchSkills() error = %v", err)
	}
	if _, err := f.core.AddSkills(ctx, fetch, []string{"alpha"}); err != nil {
		fetch.Close()
		t.Fatalf("AddSkills() error = %v", err)
	}
	fetch.Close()

	sourceFile := filepath.Join(source, "alpha", "SKILL.md")
	data := readTestFile(t, sourceFile)
	writeTestFile(t, sourceFile, append(data, []byte("\nUpstream change.\n")...), 0o644)
	writeTestFile(t, filepath.Join(source, "alpha", "scripts", "run.sh"), []byte("#!/bin/sh\n"), 0o755)

	updates, err := f.core.CheckSkillUpdates(ctx, nil)
	if err != nil {
		t.Fatalf("CheckSkillUpdates() error = %v", err)
	}
	defer updates.Close()
	update := updateForSkill(t, updates.Updates, "alpha")
	changePaths := make(map[string]core.SkillFileChange, len(update.Changes))
	for _, change := range update.Changes {
		changePaths[change.Path] = change
	}
	if changePaths["SKILL.md"].Change != "changed" {
		t.Fatalf("SKILL.md change = %+v, want changed", changePaths["SKILL.md"])
	}
	if change := changePaths["scripts/run.sh"]; change.Change != "added" || !change.Executable {
		t.Fatalf("script change = %+v, want added and executable", change)
	}
	if _, err := f.core.ApplySkillUpdates(ctx, updates, []string{"alpha"}); err != nil {
		t.Fatalf("ApplySkillUpdates() error = %v", err)
	}
	libraryData := readTestFile(t, filepath.Join(f.libraryPath("alpha"), "SKILL.md"))
	if !strings.Contains(string(libraryData), "Upstream change.") {
		t.Fatalf("library SKILL.md = %q, want the update", libraryData)
	}
	for _, client := range []install.Client{install.ClaudeCode, install.Codex} {
		clientData := readTestFile(t, filepath.Join(f.skillPath(t, client, "alpha"), "SKILL.md"))
		if !strings.Contains(string(clientData), "Upstream change.") {
			t.Errorf("%s copy = %q, want the update", client, clientData)
		}
		info, err := os.Stat(filepath.Join(f.skillPath(t, client, "alpha"), "scripts", "run.sh"))
		if err != nil {
			t.Fatalf("stat %s script: %v", client, err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
			t.Errorf("%s script mode = %o, want executable", client, info.Mode().Perm())
		}
	}
}

func TestYourEditsAreFlaggedBeforeAnUpdateReplacesThem(t *testing.T) {
	f := newLibraryFixture(t)
	ctx := context.Background()
	source := t.TempDir()
	createSourceSkill(t, source, "alpha", "Alpha skill.")
	fetch, err := f.core.FetchSkills(ctx, source, "", t.TempDir())
	if err != nil {
		t.Fatalf("FetchSkills() error = %v", err)
	}
	if _, err := f.core.AddSkills(ctx, fetch, []string{"alpha"}); err != nil {
		fetch.Close()
		t.Fatalf("AddSkills() error = %v", err)
	}
	fetch.Close()

	libraryFile := filepath.Join(f.libraryPath("alpha"), "SKILL.md")
	local := readTestFile(t, libraryFile)
	writeTestFile(t, libraryFile, append(local, []byte("\nMy local edit.\n")...), 0o644)
	sourceFile := filepath.Join(source, "alpha", "SKILL.md")
	upstream := readTestFile(t, sourceFile)
	writeTestFile(t, sourceFile, append(upstream, []byte("\nNew upstream.\n")...), 0o644)

	updates, err := f.core.CheckSkillUpdates(ctx, nil)
	if err != nil {
		t.Fatalf("CheckSkillUpdates() error = %v", err)
	}
	defer updates.Close()
	update := updateForSkill(t, updates.Updates, "alpha")
	if !update.LocalEdits {
		t.Fatal("LocalEdits = false, want true")
	}
	if len(update.Changes) == 0 {
		t.Fatal("Changes is empty, want the upstream change")
	}
}

func TestASkillInstalledByAnotherToolCanBeImportedAndReachesTheOtherClients(t *testing.T) {
	f := newLibraryFixture(t)
	f.install(t, install.OpenCode, install.Codex)
	ctx := context.Background()
	codexSkills := filepath.Join(f.home, ".agents", "skills")
	lib := library.Library{Dir: codexSkills}
	if _, err := lib.Create(ctx, "x", "Installed by npx skills."); err != nil {
		t.Fatalf("creating the foreign skill: %v", err)
	}
	codexDir := filepath.Join(codexSkills, "x")
	resolvedCodexDir, err := filepath.EvalSymlinks(codexDir)
	if err != nil {
		t.Fatalf("resolving codex skill: %v", err)
	}

	importable, err := f.core.ImportableSkills(ctx)
	if err != nil {
		t.Fatalf("ImportableSkills() error = %v", err)
	}
	if len(importable) != 1 || importable[0].Name != "x" || importable[0].Client != "codex" {
		t.Fatalf("importable = %+v, want x from codex", importable)
	}
	if importable[0].Dir != resolvedCodexDir {
		t.Fatalf("Dir = %q, want %q", importable[0].Dir, resolvedCodexDir)
	}
	if _, err := f.core.ImportSkills(ctx, []string{"x"}); err != nil {
		t.Fatalf("ImportSkills() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.libraryPath("x"), "SKILL.md")); err != nil {
		t.Fatalf("library import missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.skillPath(t, install.OpenCode, "x"), "SKILL.md")); err != nil {
		t.Fatalf("opencode did not receive the imported skill: %v", err)
	}
	if _, err := os.Stat(filepath.Join(codexDir, "SKILL.md")); err != nil {
		t.Fatalf("codex original was removed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(codexDir, ".pandora-managed")); !os.IsNotExist(err) {
		t.Fatalf("codex original gained a marker: %v", err)
	}
	views, err := f.core.LibrarySkills(ctx)
	if err != nil {
		t.Fatalf("LibrarySkills() error = %v", err)
	}
	view := viewForSkill(t, views, "x")
	if view.Source == "" {
		t.Fatal("source is empty, want where the skill was imported from")
	}
}

func TestCursorGetsTheSkillsOnlyWhenClaudeCodeIsNotConnected(t *testing.T) {
	f := newLibraryFixture(t)
	f.install(t, install.Cursor)
	ctx := context.Background()
	if _, _, err := f.core.CreateLibrarySkill(ctx, "alpha", "Alpha skill."); err != nil {
		t.Fatalf("CreateLibrarySkill() error = %v", err)
	}
	cursorDir := f.skillPath(t, install.Cursor, "alpha")
	if _, err := os.Stat(filepath.Join(cursorDir, "SKILL.md")); err != nil {
		t.Fatalf("cursor skill is missing: %v", err)
	}

	f.install(t, install.ClaudeCode)
	if _, err := f.core.SyncLibrary(ctx); err != nil {
		t.Fatalf("SyncLibrary() error = %v", err)
	}
	if _, err := os.Stat(cursorDir); !os.IsNotExist(err) {
		t.Fatalf("cursor copy still exists after claude-code connected: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.skillPath(t, install.ClaudeCode, "alpha"), "SKILL.md")); err != nil {
		t.Fatalf("claude-code did not receive the skill: %v", err)
	}
}

func TestUninstallingAClientTakesTheLibrarySkillsWithIt(t *testing.T) {
	f := newLibraryFixture(t)
	f.install(t, install.ClaudeCode, install.Codex)
	ctx := context.Background()
	if _, _, err := f.core.CreateLibrarySkill(ctx, "review-pr", "Review pull requests."); err != nil {
		t.Fatalf("CreateLibrarySkill() error = %v", err)
	}
	if _, err := f.core.Uninstall(ctx, []install.Client{install.ClaudeCode}); err != nil {
		t.Fatalf("Uninstall() error = %v", err)
	}
	if _, err := os.Stat(f.skillPath(t, install.ClaudeCode, "review-pr")); !os.IsNotExist(err) {
		t.Errorf("claude-code copy still exists: %v", err)
	}
	if _, err := os.Stat(f.skillPath(t, install.Codex, "review-pr")); err != nil {
		t.Errorf("codex copy was removed: %v", err)
	}
}

func createSourceSkill(t *testing.T, dir, name, description string) {
	t.Helper()
	lib := library.Library{Dir: dir}
	if _, err := lib.Create(context.Background(), name, description); err != nil {
		t.Fatalf("creating source skill %s: %v", name, err)
	}
}

func updateForSkill(t *testing.T, updates []core.SkillUpdate, name string) core.SkillUpdate {
	t.Helper()
	for _, update := range updates {
		if update.Name == name {
			return update
		}
	}
	t.Fatalf("update %q not found in %+v", name, updates)
	return core.SkillUpdate{}
}

func readTestFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return data
}
