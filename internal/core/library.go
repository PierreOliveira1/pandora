package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/PierreOliveira1/pandora/internal/config"
	"github.com/PierreOliveira1/pandora/internal/install"
	"github.com/PierreOliveira1/pandora/internal/library"
)

type SkillDelivery struct {
	Client string `json:"client"`
	Status string `json:"status"`
}

type SkillView struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Path        string          `json:"path"`
	Problem     string          `json:"problem,omitempty"`
	Source      string          `json:"source,omitempty"`
	Commit      string          `json:"commit,omitempty"`
	Edited      bool            `json:"edited,omitempty"`
	Clients     []SkillDelivery `json:"clients"`
}

type SkillChange struct {
	Skill  string `json:"skill"`
	Client string `json:"client"`
	Action string `json:"action"`
	Detail string `json:"detail,omitempty"`
}

func (c *Core) LibrarySkills(ctx context.Context) ([]SkillView, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	lib := c.skillLibrary()
	skills, err := lib.List(ctx)
	if err != nil {
		return nil, err
	}
	cfg, err := c.store.Load()
	if err != nil {
		return nil, err
	}
	clients, err := c.skillClients()
	if err != nil {
		return nil, err
	}
	managed := make(map[install.Client]map[string]bool, len(clients))
	for _, client := range clients {
		names, err := install.ManagedSkills(c.installEnv, client)
		if err != nil {
			return nil, fmt.Errorf("listing delivered skills for %s: %w", client, err)
		}
		managed[client] = nameSet(names)
	}

	views := make([]SkillView, 0, len(skills))
	for _, skill := range skills {
		origin := cfg.Skills[skill.Name]
		view := SkillView{
			Name:        skill.Name,
			Description: skill.Description,
			Path:        skill.Dir,
			Problem:     skill.Problem,
			Source:      c.skillSource(origin),
			Commit:      shortCommit(origin),
			Clients:     []SkillDelivery{},
		}
		if skill.Problem == "" {
			files, err := lib.Files(ctx, skill.Name)
			if err != nil {
				return nil, err
			}
			if origin != nil {
				view.Edited = library.Hash(files) != origin.Hash
			}
			desired := librarySkillFiles(files)
			for _, client := range clients {
				status, err := c.skillStatus(ctx, client, skill.Name, desired, managed[client])
				if err != nil {
					return nil, err
				}
				view.Clients = append(view.Clients, SkillDelivery{Client: string(client), Status: status})
			}
		}
		views = append(views, view)
	}
	return views, nil
}

func (c *Core) LibrarySkillFiles(ctx context.Context, name string) ([]string, error) {
	files, err := c.skillLibrary().Files(ctx, name)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(files))
	for file := range files {
		names = append(names, file)
	}
	sort.Strings(names)
	return names, nil
}

func (c *Core) LibrarySkillFile(ctx context.Context, name, file string) (string, error) {
	if file == "" {
		file = library.SkillFile
	}
	file = filepath.ToSlash(filepath.Clean(file))
	files, err := c.skillLibrary().Files(ctx, name)
	if err != nil {
		return "", err
	}
	data, ok := files[file]
	if !ok {
		names := make([]string, 0, len(files))
		for path := range files {
			names = append(names, path)
		}
		sort.Strings(names)
		return "", fmt.Errorf("skill %s has no file %s: the files are %s", name, file, strings.Join(names, ", "))
	}
	if !utf8.Valid(data.Data) {
		return "", fmt.Errorf("%s is a binary file of %d bytes", file, len(data.Data))
	}
	if len(data.Data) > 256<<10 {
		return "", fmt.Errorf("%s is too large to read: %d bytes (maximum 256 KiB)", file, len(data.Data))
	}
	return string(data.Data), nil
}

func (c *Core) HomeDir() string {
	return c.installEnv.Home
}

func (c *Core) SyncLibrary(ctx context.Context) ([]SkillChange, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	lib := c.skillLibrary()
	skills, err := lib.List(ctx)
	if err != nil {
		return nil, err
	}
	clients, err := c.skillClients()
	if err != nil {
		return nil, err
	}
	before := make(map[install.Client]map[string]bool, len(clients))
	for _, client := range clients {
		names, err := install.ManagedSkills(c.installEnv, client)
		if err != nil {
			return nil, fmt.Errorf("listing delivered skills for %s: %w", client, err)
		}
		before[client] = nameSet(names)
	}

	changes := make([]SkillChange, 0)
	libraryNames := make(map[string]bool, len(skills))
	var errs []error
	for _, skill := range skills {
		libraryNames[skill.Name] = true
		if skill.Problem != "" {
			changes = append(changes, SkillChange{Skill: skill.Name, Action: "skipped", Detail: skill.Problem})
			continue
		}
		files, err := lib.Files(ctx, skill.Name)
		if err != nil {
			changes = append(changes, SkillChange{Skill: skill.Name, Action: "skipped", Detail: err.Error()})
			continue
		}
		desired := librarySkillFiles(files)
		for _, client := range clients {
			result, err := install.WriteNamedSkill(ctx, c.installEnv, client, skill.Name, desired)
			if err != nil {
				var conflict *install.SkillConflictError
				if errors.As(err, &conflict) {
					matches, matchErr := install.SkillMatches(ctx, c.installEnv, client, skill.Name, desired)
					if matchErr != nil {
						errs = append(errs, fmt.Errorf("checking existing skill %s for %s: %w", skill.Name, client, matchErr))
						continue
					}
					if matches {
						continue
					}
					changes = append(changes, SkillChange{
						Skill:  skill.Name,
						Client: string(client),
						Action: "conflict",
						Detail: fmt.Sprintf("%s already has a skill named %s that Pandora did not create: rename or remove it there to receive this one", client, skill.Name),
					})
					continue
				}
				errs = append(errs, fmt.Errorf("delivering skill %s to %s: %w", skill.Name, client, err))
				continue
			}
			if !result.Changed {
				continue
			}
			action := "added"
			if before[client][skill.Name] {
				action = "updated"
			}
			changes = append(changes, SkillChange{Skill: skill.Name, Client: string(client), Action: action})
		}
	}

	for _, client := range clients {
		names, err := install.ManagedSkills(c.installEnv, client)
		if err != nil {
			errs = append(errs, fmt.Errorf("listing delivered skills for %s: %w", client, err))
			continue
		}
		for _, name := range names {
			if name == "pandora" || libraryNames[name] {
				continue
			}
			result, err := install.RemoveNamedSkill(ctx, c.installEnv, client, name)
			if err != nil {
				errs = append(errs, fmt.Errorf("removing delivered skill %s from %s: %w", name, client, err))
				continue
			}
			if result.Changed {
				changes = append(changes, SkillChange{Skill: name, Client: string(client), Action: "removed"})
			}
		}
	}
	cursorTarget := false
	for _, client := range clients {
		if client == install.Cursor {
			cursorTarget = true
			break
		}
	}
	if !cursorTarget {
		removed, removeErrs := c.removeManagedLibrarySkills(ctx, install.Cursor)
		errs = append(errs, removeErrs...)
		for _, name := range removed {
			changes = append(changes, SkillChange{Skill: name, Client: string(install.Cursor), Action: "removed"})
		}
	}

	sort.SliceStable(changes, func(i, j int) bool {
		if changes[i].Skill != changes[j].Skill {
			return changes[i].Skill < changes[j].Skill
		}
		if changes[i].Client != changes[j].Client {
			return changes[i].Client < changes[j].Client
		}
		return changes[i].Action < changes[j].Action
	})
	return changes, errors.Join(errs...)
}

func (c *Core) CreateLibrarySkill(ctx context.Context, name, description string) (SkillView, []SkillChange, error) {
	lib := c.skillLibrary()
	skill, err := lib.Create(ctx, name, description)
	if err != nil {
		return SkillView{}, nil, err
	}
	if err := c.store.Update(func(cfg *config.Config) error {
		delete(cfg.Skills, name)
		return nil
	}); err != nil {
		return SkillView{}, nil, err
	}
	changes, syncErr := c.SyncLibrary(ctx)
	views, listErr := c.LibrarySkills(ctx)
	if listErr != nil {
		return SkillView{}, changes, errors.Join(syncErr, listErr)
	}
	for _, view := range views {
		if view.Name == name {
			return view, changes, syncErr
		}
	}
	return SkillView{
		Name:        skill.Name,
		Description: skill.Description,
		Path:        skill.Dir,
		Clients:     []SkillDelivery{},
	}, changes, syncErr
}

func (c *Core) RemoveLibrarySkill(ctx context.Context, name string) ([]SkillChange, error) {
	lib := c.skillLibrary()
	if err := lib.Remove(ctx, name); err != nil {
		return nil, err
	}
	if err := c.store.Update(func(cfg *config.Config) error {
		delete(cfg.Skills, name)
		return nil
	}); err != nil {
		return nil, err
	}
	return c.SyncLibrary(ctx)
}

func (c *Core) skillStatus(ctx context.Context, client install.Client, name string, files map[string]install.SkillFile, managed map[string]bool) (string, error) {
	upToDate, err := install.NamedSkillUpToDate(ctx, c.installEnv, client, name, files)
	if err != nil {
		return "", err
	}
	if upToDate {
		return "installed", nil
	}
	if managed[name] {
		return "outdated", nil
	}
	matches, err := install.SkillMatches(ctx, c.installEnv, client, name, files)
	if err != nil {
		return "", err
	}
	if matches {
		return "installed", nil
	}
	dir, err := install.NamedSkillDir(c.installEnv, client, name)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(dir); err == nil {
		return "conflict", nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("checking %s: %w", dir, err)
	}
	return "missing", nil
}

func librarySkillFiles(files map[string]library.File) map[string]install.SkillFile {
	out := make(map[string]install.SkillFile, len(files))
	for name, file := range files {
		out[name] = install.SkillFile{Data: file.Data, Executable: file.Executable}
	}
	return out
}

func nameSet(names []string) map[string]bool {
	out := make(map[string]bool, len(names))
	for _, name := range names {
		out[name] = true
	}
	return out
}
