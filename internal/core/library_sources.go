package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/PierreOliveira1/pandora/internal/config"
	"github.com/PierreOliveira1/pandora/internal/install"
	"github.com/PierreOliveira1/pandora/internal/library"
)

type SkillFileInfo struct {
	Path       string `json:"path"`
	Size       int    `json:"size"`
	Executable bool   `json:"executable"`
	Script     bool   `json:"script"`
}

type SkillOffer struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Path        string          `json:"path"`
	Problem     string          `json:"problem,omitempty"`
	Files       []SkillFileInfo `json:"files"`
	Replaces    bool            `json:"replaces"`
}

type SkillFetch struct {
	Source     string       `json:"source"`
	Commit     string       `json:"commit,omitempty"`
	Skills     []SkillOffer `json:"skills"`
	source     library.Source
	candidates []library.Candidate
	cleanup    func()
	closed     bool
}

type SkillFileChange struct {
	Path       string `json:"path"`
	Change     string `json:"change"`
	Executable bool   `json:"executable"`
	Script     bool   `json:"script"`
}

type SkillUpdate struct {
	Name       string            `json:"name"`
	Source     string            `json:"source"`
	From       string            `json:"from,omitempty"`
	To         string            `json:"to,omitempty"`
	Changes    []SkillFileChange `json:"changes"`
	LocalEdits bool              `json:"local_edits,omitempty"`
	Problem    string            `json:"problem,omitempty"`
}

type SkillUpdates struct {
	Updates []SkillUpdate `json:"updates"`
	pending map[string]pendingSkillUpdate
	cleanup []func()
	closed  bool
}

type pendingSkillUpdate struct {
	files  map[string]library.File
	commit string
}

type SkillImport struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Client      string `json:"client"`
	Dir         string `json:"dir"`
	Problem     string `json:"problem,omitempty"`
}

func (c *Core) FetchSkills(ctx context.Context, raw, ref, cwd string) (*SkillFetch, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	src, err := library.ParseSource(raw, ref, cwd, c.installEnv.Home)
	if err != nil {
		return nil, err
	}
	fetchCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	fetched, cleanup, err := (library.Fetcher{}).Fetch(fetchCtx, src)
	if err != nil {
		return nil, err
	}
	keep := false
	defer func() {
		if !keep {
			cleanup()
		}
	}()
	candidates, err := library.Discover(ctx, fetched.Dir, src.Path)
	if err != nil {
		return nil, err
	}
	cfg, err := c.store.Load()
	if err != nil {
		return nil, err
	}
	existing, err := c.skillLibrary().List(ctx)
	if err != nil {
		return nil, err
	}
	existingNames := make(map[string]bool, len(existing))
	for _, skill := range existing {
		existingNames[skill.Name] = true
	}
	offers := make([]SkillOffer, 0, len(candidates))
	for _, candidate := range candidates {
		originPath := sourceSkillPath(src.Path, candidate.Path)
		origin := cfg.Skills[candidate.Name]
		replaces := existingNames[candidate.Name] && origin != nil &&
			origin.Kind == string(src.Kind) && origin.Location == src.Location && origin.Path == originPath
		offers = append(offers, SkillOffer{
			Name:        candidate.Name,
			Description: candidate.Description,
			Path:        candidate.Path,
			Problem:     candidate.Problem,
			Files:       skillFileInfos(candidate.Files),
			Replaces:    replaces,
		})
	}
	keep = true
	return &SkillFetch{
		Source:     src.String(),
		Commit:     fetched.Commit,
		Skills:     offers,
		source:     src,
		candidates: candidates,
		cleanup:    cleanup,
	}, nil
}

func (f *SkillFetch) Close() {
	if f == nil || f.closed {
		return
	}
	f.closed = true
	if f.cleanup != nil {
		f.cleanup()
		f.cleanup = nil
	}
}

func (c *Core) AddSkills(ctx context.Context, f *SkillFetch, names []string) ([]SkillChange, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	offers := make(map[string]SkillOffer, len(f.Skills))
	candidates := make(map[string]library.Candidate, len(f.candidates))
	for _, offer := range f.Skills {
		offers[offer.Name] = offer
	}
	for _, candidate := range f.candidates {
		candidates[candidate.Name] = candidate
	}
	existing, err := c.skillLibrary().List(ctx)
	if err != nil {
		return nil, err
	}
	existingNames := make(map[string]bool, len(existing))
	for _, skill := range existing {
		existingNames[skill.Name] = true
	}
	type selectedSkill struct {
		name       string
		candidate  library.Candidate
		originPath string
	}
	selected := make([]selectedSkill, 0, len(names))
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		offer, ok := offers[name]
		if !ok {
			return nil, fmt.Errorf("skill %s is not in this source", name)
		}
		if offer.Problem != "" {
			return nil, fmt.Errorf("skill %s cannot be installed: %s", name, offer.Problem)
		}
		if existingNames[name] && !offer.Replaces {
			return nil, fmt.Errorf("skill %s is already in your library: remove it first with pandora skill remove %s", name, name)
		}
		candidate, ok := candidates[name]
		if !ok {
			return nil, fmt.Errorf("skill %s is not in this source", name)
		}
		selected = append(selected, selectedSkill{
			name:       name,
			candidate:  candidate,
			originPath: sourceSkillPath(f.source.Path, candidate.Path),
		})
	}
	lib := c.skillLibrary()
	for _, skill := range selected {
		if err := lib.Put(ctx, skill.name, skill.candidate.Files); err != nil {
			return nil, err
		}
	}
	now := time.Now().UTC()
	if err := c.store.Update(func(cfg *config.Config) error {
		if cfg.Skills == nil {
			cfg.Skills = map[string]*config.SkillOrigin{}
		}
		for _, skill := range selected {
			cfg.Skills[skill.name] = &config.SkillOrigin{
				Kind:        string(f.source.Kind),
				Location:    f.source.Location,
				Ref:         f.source.Ref,
				Path:        skill.originPath,
				Commit:      f.Commit,
				Hash:        library.Hash(skill.candidate.Files),
				InstalledAt: now,
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return c.SyncLibrary(ctx)
}

func (c *Core) CheckSkillUpdates(ctx context.Context, names []string) (*SkillUpdates, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cfg, err := c.store.Load()
	if err != nil {
		return nil, err
	}
	selected := make([]string, 0, len(names))
	if len(names) == 0 {
		selected = sortedMapKeys(cfg.Skills)
	} else {
		seen := make(map[string]bool, len(names))
		for _, name := range names {
			if seen[name] {
				continue
			}
			seen[name] = true
			if cfg.Skills[name] == nil {
				return nil, fmt.Errorf("skill %s was created here and has no source to update from", name)
			}
			selected = append(selected, name)
		}
	}
	sort.Strings(selected)
	groups := make(map[string]*updateGroup, len(selected))
	for _, name := range selected {
		origin := cfg.Skills[name]
		source, err := originLibrarySource(origin)
		if err != nil {
			return nil, fmt.Errorf("checking the source of %s: %w", name, err)
		}
		key := string(source.Kind) + "\x00" + source.Location + "\x00" + source.Ref
		group := groups[key]
		if group == nil {
			group = &updateGroup{source: source}
			groups[key] = group
		}
		group.names = append(group.names, name)
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	updates := &SkillUpdates{
		Updates: []SkillUpdate{},
		pending: make(map[string]pendingSkillUpdate),
	}
	lib := c.skillLibrary()
	for _, key := range keys {
		group := groups[key]
		fetchCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		fetched, cleanup, fetchErr := (library.Fetcher{}).Fetch(fetchCtx, group.source)
		cancel()
		if cleanup != nil {
			updates.cleanup = append(updates.cleanup, cleanup)
		}
		if fetchErr != nil {
			for _, name := range group.names {
				origin := cfg.Skills[name]
				updates.Updates = append(updates.Updates, SkillUpdate{
					Name:    name,
					Source:  c.skillSource(origin),
					From:    shortCommit(origin),
					Problem: fetchErr.Error(),
				})
			}
			continue
		}
		for _, name := range group.names {
			origin := cfg.Skills[name]
			update := SkillUpdate{
				Name:   name,
				Source: c.skillSource(origin),
				From:   shortCommit(origin),
				To:     shortCommitString(fetched.Commit),
			}
			candidates, err := library.Discover(ctx, fetched.Dir, origin.Path)
			if err != nil {
				update.Problem = "the skill is no longer in its source"
				updates.Updates = append(updates.Updates, update)
				continue
			}
			var candidate *library.Candidate
			for index := range candidates {
				if candidates[index].Name == name {
					candidate = &candidates[index]
					break
				}
			}
			if candidate == nil {
				update.Problem = "the skill is no longer in its source"
				updates.Updates = append(updates.Updates, update)
				continue
			}
			if candidate.Problem != "" {
				update.Problem = candidate.Problem
				updates.Updates = append(updates.Updates, update)
				continue
			}
			current, err := lib.Files(ctx, name)
			if err != nil {
				updates.Close()
				return nil, err
			}
			update.Changes = skillFileChanges(current, candidate.Files)
			update.LocalEdits = library.Hash(current) != origin.Hash
			if len(update.Changes) == 0 {
				continue
			}
			updates.Updates = append(updates.Updates, update)
			updates.pending[name] = pendingSkillUpdate{files: candidate.Files, commit: fetched.Commit}
		}
	}
	sort.SliceStable(updates.Updates, func(i, j int) bool {
		if updates.Updates[i].Name != updates.Updates[j].Name {
			return updates.Updates[i].Name < updates.Updates[j].Name
		}
		return updates.Updates[i].Source < updates.Updates[j].Source
	})
	return updates, nil
}

func (u *SkillUpdates) Close() {
	if u == nil || u.closed {
		return
	}
	u.closed = true
	for _, cleanup := range u.cleanup {
		cleanup()
	}
	u.cleanup = nil
}

func (c *Core) ApplySkillUpdates(ctx context.Context, u *SkillUpdates, names []string) ([]SkillChange, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(names) == 0 {
		for _, update := range u.Updates {
			if update.Problem == "" {
				names = append(names, update.Name)
			}
		}
	}
	seen := make(map[string]bool, len(names))
	applied := make([]string, 0, len(names))
	lib := c.skillLibrary()
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		pending, ok := u.pending[name]
		if !ok {
			continue
		}
		if err := lib.Put(ctx, name, pending.files); err != nil {
			return nil, err
		}
		applied = append(applied, name)
	}
	if len(applied) == 0 {
		return []SkillChange{}, nil
	}
	now := time.Now().UTC()
	if err := c.store.Update(func(cfg *config.Config) error {
		for _, name := range applied {
			origin := cfg.Skills[name]
			pending := u.pending[name]
			if origin == nil {
				return fmt.Errorf("skill %s has no source to update", name)
			}
			origin.Commit = pending.commit
			origin.Hash = library.Hash(pending.files)
			origin.InstalledAt = now
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return c.SyncLibrary(ctx)
}

func (c *Core) ImportableSkills(ctx context.Context) ([]SkillImport, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	existing, err := c.skillLibrary().List(ctx)
	if err != nil {
		return nil, err
	}
	inLibrary := make(map[string]bool, len(existing))
	for _, skill := range existing {
		inLibrary[skill.Name] = true
	}
	imports := make([]SkillImport, 0)
	hashes := make(map[string]string)
	clients := append(install.SkillClients(), install.Cursor)
	for _, client := range clients {
		names, err := install.ForeignSkills(c.installEnv, client)
		if err != nil {
			return nil, fmt.Errorf("listing skills of %s: %w", client, err)
		}
		for _, folder := range names {
			dir, err := install.NamedSkillDir(c.installEnv, client, folder)
			if err != nil {
				return nil, err
			}
			real, err := filepath.EvalSymlinks(dir)
			if err != nil {
				return nil, fmt.Errorf("resolving %s: %w", dir, err)
			}
			candidates, err := library.Discover(ctx, real, "")
			if err != nil {
				continue
			}
			var candidate *library.Candidate
			for index := range candidates {
				if candidates[index].Path == "." || candidates[index].Path == "" {
					candidate = &candidates[index]
					break
				}
			}
			if candidate == nil || candidate.Name == "pandora" || inLibrary[candidate.Name] {
				continue
			}
			hash := library.Hash(candidate.Files)
			if index, ok := indexOfSkillImport(imports, candidate.Name); ok {
				if hashes[candidate.Name] != hash {
					imports[index].Problem = fmt.Sprintf("%s and %s have different versions: keep one of them, then import", imports[index].Client, client)
				}
				continue
			}
			hashes[candidate.Name] = hash
			imports = append(imports, SkillImport{
				Name:        candidate.Name,
				Description: candidate.Description,
				Client:      string(client),
				Dir:         real,
				Problem:     candidate.Problem,
			})
		}
	}
	sort.Slice(imports, func(i, j int) bool {
		return imports[i].Name < imports[j].Name
	})
	return imports, nil
}

func (c *Core) ImportSkills(ctx context.Context, names []string) ([]SkillChange, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	importable, err := c.ImportableSkills(ctx)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]SkillImport, len(importable))
	for _, skill := range importable {
		byName[skill.Name] = skill
	}
	selected := make([]SkillImport, 0, len(names))
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		skill, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("skill %s is not available to import", name)
		}
		if skill.Problem != "" {
			return nil, fmt.Errorf("skill %s cannot be imported: %s", name, skill.Problem)
		}
		selected = append(selected, skill)
	}
	lib := c.skillLibrary()
	now := time.Now().UTC()
	for _, skill := range selected {
		candidates, err := library.Discover(ctx, skill.Dir, "")
		if err != nil {
			return nil, err
		}
		var candidate *library.Candidate
		for index := range candidates {
			if candidates[index].Name == skill.Name {
				candidate = &candidates[index]
				break
			}
		}
		if candidate == nil {
			return nil, fmt.Errorf("skill %s is no longer in %s", skill.Name, skill.Dir)
		}
		if candidate.Problem != "" {
			return nil, fmt.Errorf("skill %s cannot be imported: %s", skill.Name, candidate.Problem)
		}
		if err := lib.Put(ctx, skill.Name, candidate.Files); err != nil {
			return nil, err
		}
		if err := c.store.Update(func(cfg *config.Config) error {
			if cfg.Skills == nil {
				cfg.Skills = map[string]*config.SkillOrigin{}
			}
			cfg.Skills[skill.Name] = &config.SkillOrigin{
				Kind:        "import",
				Location:    skill.Dir,
				Hash:        library.Hash(candidate.Files),
				InstalledAt: now,
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return c.SyncLibrary(ctx)
}

func (c *Core) skillLibrary() library.Library {
	return library.Library{Dir: c.store.Paths().SkillLibraryDir()}
}

func (c *Core) skillClients() ([]install.Client, error) {
	cfg, err := c.store.Load()
	if err != nil {
		return nil, err
	}
	clients, _ := integrationClients(cfg.Integrations)
	connected := make(map[install.Client]bool, len(clients))
	for _, client := range clients {
		connected[client] = true
	}
	out := make([]install.Client, 0, len(clients))
	for _, client := range clients {
		switch client {
		case install.ClaudeCode, install.Codex, install.OpenCode, install.Antigravity:
			out = append(out, client)
		case install.Cursor:
			if !connected[install.ClaudeCode] {
				out = append(out, client)
			}
		}
	}
	return out, nil
}

func (c *Core) removeManagedLibrarySkills(ctx context.Context, client install.Client) ([]string, []error) {
	names, err := install.ManagedSkills(c.installEnv, client)
	if err != nil {
		return nil, []error{fmt.Errorf("listing delivered skills for %s: %w", client, err)}
	}
	removed := make([]string, 0, len(names))
	var errs []error
	for _, name := range names {
		if name == "pandora" {
			continue
		}
		result, err := install.RemoveNamedSkill(ctx, c.installEnv, client, name)
		if err != nil {
			errs = append(errs, fmt.Errorf("removing delivered skill %s from %s: %w", name, client, err))
			continue
		}
		if result.Changed {
			removed = append(removed, name)
		}
	}
	return removed, errs
}

func (c *Core) skillSource(origin *config.SkillOrigin) string {
	if origin == nil {
		return ""
	}
	if origin.Kind == "import" {
		return "imported from " + c.homeRelative(origin.Location)
	}
	text := library.Source{
		Kind:     library.SourceKind(origin.Kind),
		Location: origin.Location,
		Ref:      origin.Ref,
		Path:     origin.Path,
	}.String()
	if origin.Kind == string(library.SourceLocal) {
		return c.homeRelative(text)
	}
	return text
}

func (c *Core) homeRelative(dir string) string {
	home := c.installEnv.Home
	if home == "" {
		return dir
	}
	relative, err := filepath.Rel(home, dir)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return dir
	}
	if relative == "." {
		return "~"
	}
	return "~" + string(filepath.Separator) + relative
}

func shortCommit(origin *config.SkillOrigin) string {
	if origin == nil {
		return ""
	}
	return shortCommitString(origin.Commit)
}

func shortCommitString(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

func originLibrarySource(origin *config.SkillOrigin) (library.Source, error) {
	if origin == nil {
		return library.Source{}, errors.New("skill has no source")
	}
	switch origin.Kind {
	case "import":
		return library.Source{Kind: library.SourceLocal, Location: origin.Location}, nil
	case string(library.SourceGit):
		return library.Source{Kind: library.SourceGit, Location: origin.Location, Ref: origin.Ref}, nil
	case string(library.SourceLocal):
		return library.Source{Kind: library.SourceLocal, Location: origin.Location, Ref: origin.Ref}, nil
	case string(library.SourceURL):
		return library.Source{Kind: library.SourceURL, Location: origin.Location, Ref: origin.Ref}, nil
	default:
		return library.Source{}, fmt.Errorf("unknown skill source kind %q", origin.Kind)
	}
}

func sourceSkillPath(sourcePath, candidatePath string) string {
	candidatePath = strings.TrimPrefix(candidatePath, "./")
	if candidatePath == "" || candidatePath == "." {
		return sourcePath
	}
	if sourcePath == "" || candidatePath == sourcePath || strings.HasPrefix(candidatePath, sourcePath+"/") {
		return candidatePath
	}
	return path.Join(sourcePath, candidatePath)
}

func skillFileInfos(files map[string]library.File) []SkillFileInfo {
	names := sortedMapKeys(files)
	infos := make([]SkillFileInfo, 0, len(names))
	for _, name := range names {
		file := files[name]
		infos = append(infos, SkillFileInfo{Path: name, Size: len(file.Data), Executable: file.Executable, Script: isSkillScript(name, file.Executable)})
	}
	return infos
}

func skillFileChanges(current, next map[string]library.File) []SkillFileChange {
	paths := make(map[string]bool, len(current)+len(next))
	for name := range current {
		paths[name] = true
	}
	for name := range next {
		paths[name] = true
	}
	names := make([]string, 0, len(paths))
	for name := range paths {
		names = append(names, name)
	}
	sort.Strings(names)
	changes := make([]SkillFileChange, 0)
	for _, name := range names {
		before, had := current[name]
		after, has := next[name]
		switch {
		case !had:
			changes = append(changes, SkillFileChange{Path: name, Change: "added", Executable: after.Executable, Script: isSkillScript(name, after.Executable)})
		case !has:
			changes = append(changes, SkillFileChange{Path: name, Change: "removed", Executable: before.Executable, Script: isSkillScript(name, before.Executable)})
		case !bytes.Equal(before.Data, after.Data) || before.Executable != after.Executable:
			changes = append(changes, SkillFileChange{Path: name, Change: "changed", Executable: after.Executable, Script: isSkillScript(name, after.Executable)})
		}
	}
	return changes
}

func indexOfSkillImport(imports []SkillImport, name string) (int, bool) {
	for index := range imports {
		if imports[index].Name == name {
			return index, true
		}
	}
	return 0, false
}

type updateGroup struct {
	source library.Source
	names  []string
}

func isSkillScript(name string, executable bool) bool {
	if executable || strings.HasPrefix(name, "scripts/") {
		return true
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".sh", ".bash", ".zsh", ".fish", ".py", ".js", ".mjs", ".cjs", ".ts", ".rb", ".pl", ".php", ".ps1", ".bat", ".cmd", ".exe", ".go", ".lua":
		return true
	}
	return false
}
