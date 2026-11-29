package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Candidate struct {
	Name        string
	Description string
	Path        string
	Dir         string
	Files       map[string]File
	Problem     string
}

func Discover(ctx context.Context, root, sub string) ([]Candidate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolving skill source %s: %w", root, err)
	}
	root = absoluteRoot
	start := filepath.Join(root, filepath.FromSlash(sub))
	info, err := os.Stat(start)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("folder %s not found in the source", start)
	}

	if _, err := os.Stat(filepath.Join(start, SkillFile)); err == nil {
		candidate, err := candidateFromDir(ctx, root, start)
		if err != nil {
			return nil, err
		}
		return []Candidate{candidate}, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("checking for %s in %s: %w", SkillFile, start, err)
	}

	candidates := make([]Candidate, 0)
	err = filepath.WalkDir(start, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == start || !entry.IsDir() {
			return nil
		}
		name := entry.Name()
		if name == ".git" || name == "node_modules" {
			return fs.SkipDir
		}
		relative, err := filepath.Rel(start, path)
		if err != nil {
			return err
		}
		depth := len(strings.Split(relative, string(filepath.Separator)))
		if depth > 6 {
			return fs.SkipDir
		}
		if _, err := os.Stat(filepath.Join(path, SkillFile)); err == nil {
			candidate, err := candidateFromDir(ctx, root, path)
			if err != nil {
				return err
			}
			candidates = append(candidates, candidate)
			return fs.SkipDir
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("checking for %s in %s: %w", SkillFile, path, err)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walking skill source %s: %w", start, err)
	}
	if len(candidates) == 0 {
		return nil, errors.New("no skills found in this source: a skill is a folder with a SKILL.md file")
	}

	seen := make(map[string]bool, len(candidates))
	for index := range candidates {
		name := candidates[index].Name
		if seen[name] {
			candidates[index].Problem = "another skill in this source has the same name"
			continue
		}
		seen[name] = true
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Name < candidates[j].Name
	})
	return candidates, nil
}

func candidateFromDir(ctx context.Context, root, dir string) (Candidate, error) {
	relative, err := filepath.Rel(root, dir)
	if err != nil {
		return Candidate{}, err
	}
	header, problem, err := readSkillHeader(dir)
	if err != nil {
		return Candidate{}, err
	}
	candidate := Candidate{
		Name:        header.Name,
		Description: header.Description,
		Path:        filepath.ToSlash(relative),
		Dir:         dir,
		Problem:     problem,
	}
	if candidate.Problem != "" {
		return candidate, nil
	}
	if err := ValidateName(candidate.Name); err != nil {
		candidate.Problem = err.Error()
		return candidate, nil
	}
	if strings.TrimSpace(candidate.Description) == "" {
		candidate.Problem = "the description in SKILL.md is empty"
		return candidate, nil
	}

	files, err := collectDirectory(ctx, dir, candidate.Name)
	if err != nil {
		var content contentProblem
		if errors.As(err, &content) {
			candidate.Problem = content.Error()
			return candidate, nil
		}
		return Candidate{}, err
	}
	candidate.Files = files
	return candidate, nil
}
