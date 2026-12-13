package install

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const (
	skillName          = "pandora"
	skillMarker        = ".pandora-managed"
	skillMarkerContent = "managed by pandora\n"
)

type SkillFile struct {
	Data       []byte
	Executable bool
}

type SkillConflictError struct {
	Name string
	Dir  string
}

func (e *SkillConflictError) Error() string {
	return fmt.Sprintf("a skill named %s already exists at %s and was not created by Pandora; remove or rename it first", e.Name, e.Dir)
}

func SkillClients() []Client {
	return []Client{ClaudeCode, OpenCode, Codex, Antigravity}
}

func SkillsRoot(env Env, c Client) (string, error) {
	switch c {
	case ClaudeCode:
		return filepath.Join(env.Home, ".claude", "skills"), nil
	case OpenCode:
		return filepath.Join(env.Home, ".config", "opencode", "skills"), nil
	case Codex:
		return filepath.Join(env.Home, ".agents", "skills"), nil
	case Antigravity:
		return filepath.Join(env.Home, ".gemini", "config", "skills"), nil
	case Cursor:
		return filepath.Join(env.Home, ".cursor", "skills"), nil
	default:
		return "", fmt.Errorf("%s does not support skills: use pandora install %s --mcp", c, c)
	}
}

func SkillDir(env Env, c Client) (string, error) {
	return NamedSkillDir(env, c, skillName)
}

func NamedSkillDir(env Env, c Client, name string) (string, error) {
	if err := validateSkillName(name); err != nil {
		return "", err
	}
	root, err := SkillsRoot(env, c)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, name), nil
}

func WriteSkill(ctx context.Context, env Env, c Client, files map[string][]byte) (Result, error) {
	return WriteNamedSkill(ctx, env, c, skillName, nonExecutableSkillFiles(files))
}

func WriteNamedSkill(ctx context.Context, env Env, c Client, name string, files map[string]SkillFile) (Result, error) {
	dir, err := NamedSkillDir(env, c, name)
	res := Result{Client: c, Method: "file", ConfigPath: dir}
	if err != nil {
		return res, err
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}
	desired, err := desiredSkillFiles(files)
	if err != nil {
		return res, err
	}
	info, err := os.Lstat(dir)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return res, fmt.Errorf("checking %s: %w", dir, err)
	}
	if exists {
		if !info.IsDir() {
			return res, &SkillConflictError{Name: name, Dir: dir}
		}
		markerInfo, err := os.Lstat(filepath.Join(dir, skillMarker))
		if errors.Is(err, fs.ErrNotExist) {
			return res, &SkillConflictError{Name: name, Dir: dir}
		}
		if err != nil {
			return res, fmt.Errorf("checking %s: %w", filepath.Join(dir, skillMarker), err)
		}
		if !markerInfo.Mode().IsRegular() {
			return res, &SkillConflictError{Name: name, Dir: dir}
		}
		equal, err := skillTreeEqual(ctx, dir, desired)
		if err != nil {
			return res, err
		}
		if equal {
			return res, nil
		}
	}
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return res, fmt.Errorf("creating %s: %w", parent, err)
	}
	temp, err := os.MkdirTemp(parent, filepath.Base(dir)+".tmp-*")
	if err != nil {
		return res, fmt.Errorf("creating temporary skill directory in %s: %w", parent, err)
	}
	removeTemp := true
	defer func() {
		if removeTemp {
			_ = os.RemoveAll(temp)
		}
	}()
	if err := writeSkillTree(ctx, temp, desired); err != nil {
		return res, err
	}
	if exists {
		old, err := os.MkdirTemp(parent, filepath.Base(dir)+".old-*")
		if err != nil {
			return res, fmt.Errorf("creating old skill directory in %s: %w", parent, err)
		}
		if err := os.Remove(old); err != nil {
			return res, fmt.Errorf("preparing %s: %w", old, err)
		}
		if err := os.Rename(dir, old); err != nil {
			return res, fmt.Errorf("moving old skill %s: %w", dir, err)
		}
		if err := os.Rename(temp, dir); err != nil {
			_ = os.Rename(old, dir)
			return res, fmt.Errorf("installing skill at %s: %w", dir, err)
		}
		removeTemp = false
		if err := os.RemoveAll(old); err != nil {
			return res, fmt.Errorf("removing old skill %s: %w", old, err)
		}
		res.Changed = true
		return res, nil
	}
	if err := os.Rename(temp, dir); err != nil {
		return res, fmt.Errorf("installing skill at %s: %w", dir, err)
	}
	removeTemp = false
	res.Changed = true
	return res, nil
}

func RemoveSkill(ctx context.Context, env Env, c Client) (Result, error) {
	return RemoveNamedSkill(ctx, env, c, skillName)
}

func RemoveNamedSkill(ctx context.Context, env Env, c Client, name string) (Result, error) {
	dir, err := NamedSkillDir(env, c, name)
	res := Result{Client: c, Method: "file", ConfigPath: dir}
	if err != nil {
		return res, err
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return res, nil
	}
	if err != nil {
		return res, fmt.Errorf("checking %s: %w", dir, err)
	}
	if !info.IsDir() {
		return res, nil
	}
	markerInfo, err := os.Lstat(filepath.Join(dir, skillMarker))
	if errors.Is(err, fs.ErrNotExist) {
		return res, nil
	}
	if err != nil {
		return res, fmt.Errorf("checking %s: %w", filepath.Join(dir, skillMarker), err)
	}
	if !markerInfo.Mode().IsRegular() {
		return res, nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return res, fmt.Errorf("removing skill at %s: %w", dir, err)
	}
	res.Changed = true
	return res, nil
}

func HasSkill(env Env, c Client) (bool, error) {
	dir, err := SkillDir(env, c)
	if err != nil {
		return false, err
	}
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking %s: %w", dir, err)
	}
	if !info.IsDir() {
		return false, nil
	}
	markerInfo, err := os.Lstat(filepath.Join(dir, skillMarker))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking %s: %w", filepath.Join(dir, skillMarker), err)
	}
	return markerInfo.Mode().IsRegular(), nil
}

func SkillUpToDate(ctx context.Context, env Env, c Client, files map[string][]byte) (bool, error) {
	return NamedSkillUpToDate(ctx, env, c, skillName, nonExecutableSkillFiles(files))
}

func NamedSkillUpToDate(ctx context.Context, env Env, c Client, name string, files map[string]SkillFile) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	dir, err := NamedSkillDir(env, c, name)
	if err != nil {
		return false, err
	}
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking %s: %w", dir, err)
	}
	if !info.IsDir() {
		return false, nil
	}
	markerInfo, err := os.Lstat(filepath.Join(dir, skillMarker))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking %s: %w", filepath.Join(dir, skillMarker), err)
	}
	if !markerInfo.Mode().IsRegular() {
		return false, nil
	}
	desired, err := desiredSkillFiles(files)
	if err != nil {
		return false, err
	}
	return skillTreeEqual(ctx, dir, desired)
}

func SkillMatches(ctx context.Context, env Env, c Client, name string, files map[string]SkillFile) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	dir, err := NamedSkillDir(env, c, name)
	if err != nil {
		return false, err
	}
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("checking %s: %w", dir, err)
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("resolving %s: %w", dir, err)
	}
	info, err := os.Stat(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("checking %s: %w", root, err)
	}
	if !info.IsDir() {
		return false, nil
	}
	desired, err := cleanSkillFiles(files)
	if err != nil {
		return false, err
	}
	return compareSkillTree(ctx, root, desired, true)
}

func ManagedSkills(env Env, c Client) ([]string, error) {
	root, err := SkillsRoot(env, c)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading skills directory %s: %w", root, err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		markerInfo, err := os.Lstat(filepath.Join(dir, skillMarker))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("checking %s: %w", filepath.Join(dir, skillMarker), err)
		}
		if markerInfo.Mode().IsRegular() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

func ForeignSkills(env Env, c Client) ([]string, error) {
	root, err := SkillsRoot(env, c)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading skills directory %s: %w", root, err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		dir := filepath.Join(root, name)
		info, err := os.Stat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("checking %s: %w", dir, err)
		}
		if !info.IsDir() {
			continue
		}
		markerInfo, err := os.Lstat(filepath.Join(dir, skillMarker))
		if err == nil && markerInfo != nil {
			continue
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("checking %s: %w", filepath.Join(dir, skillMarker), err)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func desiredSkillFiles(files map[string]SkillFile) (map[string]SkillFile, error) {
	out, err := cleanSkillFiles(files)
	if err != nil {
		return nil, err
	}
	out[skillMarker] = SkillFile{Data: []byte(skillMarkerContent)}
	return out, nil
}

func cleanSkillFiles(files map[string]SkillFile) (map[string]SkillFile, error) {
	out := make(map[string]SkillFile, len(files))
	for name, file := range files {
		clean, err := cleanSkillPath(name)
		if err != nil {
			return nil, err
		}
		if clean == skillMarker {
			continue
		}
		if _, exists := out[clean]; exists {
			return nil, fmt.Errorf("duplicate skill file path %q", clean)
		}
		out[clean] = SkillFile{Data: append([]byte(nil), file.Data...), Executable: file.Executable}
	}
	return out, nil
}

func nonExecutableSkillFiles(files map[string][]byte) map[string]SkillFile {
	out := make(map[string]SkillFile, len(files))
	for name, data := range files {
		out[name] = SkillFile{Data: data}
	}
	return out
}

func validateSkillName(name string) error {
	if name == "" || name == "." || name == ".." ||
		strings.ContainsAny(name, `/\`) ||
		strings.ContainsRune(name, 0) ||
		filepath.VolumeName(name) != "" {
		return fmt.Errorf("invalid skill name %q", name)
	}
	return nil
}

func cleanSkillPath(path string) (string, error) {
	if path == "" {
		return "", errors.New("skill file path is empty")
	}
	if filepath.IsAbs(path) {
		return "", fmt.Errorf("skill file path %q must be relative", path)
	}
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if part == ".." {
			return "", fmt.Errorf("skill file path %q must not contain ..", path)
		}
	}
	clean := filepath.Clean(filepath.FromSlash(path))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("skill file path %q must stay inside the skill directory", path)
	}
	if strings.ContainsRune(clean, 0) {
		return "", fmt.Errorf("skill file path %q is invalid", path)
	}
	return clean, nil
}

func writeSkillTree(ctx context.Context, root string, files map[string]SkillFile) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		target := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("creating %s: %w", filepath.Dir(target), err)
		}
		mode := fs.FileMode(0o644)
		if files[name].Executable {
			mode = 0o755
		}
		if err := os.WriteFile(target, files[name].Data, mode); err != nil {
			return fmt.Errorf("writing %s: %w", target, err)
		}
	}
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.Chmod(path, 0o755)
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if files[relative].Executable {
			mode = 0o755
		}
		return os.Chmod(path, mode)
	})
}

func skillTreeEqual(ctx context.Context, root string, desired map[string]SkillFile) (bool, error) {
	return compareSkillTree(ctx, root, desired, false)
}

func compareSkillTree(ctx context.Context, root string, desired map[string]SkillFile, ignoreHidden bool) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	directories := desiredDirectories(desired)
	found := make(map[string]bool, len(desired))
	equal := true
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if ignoreHidden && strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if !directories[relative] {
				equal = false
			}
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			equal = false
			return nil
		}
		file, ok := desired[relative]
		if !ok || !entry.Type().IsRegular() {
			equal = false
			return nil
		}
		current, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, file.Data) {
			equal = false
		}
		if runtime.GOOS != "windows" {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			executable := info.Mode().Perm()&0o111 != 0
			if executable != file.Executable {
				equal = false
			}
		}
		found[relative] = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("reading skill at %s: %w", root, err)
	}
	if !equal || len(found) != len(desired) {
		return false, nil
	}
	for name := range desired {
		if !found[name] {
			return false, nil
		}
	}
	return true, nil
}

func desiredDirectories(files map[string]SkillFile) map[string]bool {
	directories := map[string]bool{}
	for name := range files {
		for dir := filepath.Dir(name); dir != "." && dir != string(filepath.Separator); dir = filepath.Dir(dir) {
			directories[dir] = true
		}
	}
	return directories
}
