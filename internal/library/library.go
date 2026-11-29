package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

const (
	SkillFile            = "SKILL.md"
	maxNameLength        = 64
	maxDescriptionLength = 1024
	maxFiles             = 1000
	maxBytes             = 25 << 20
)

var (
	ErrNotFound = errors.New("skill not found")
	ErrExists   = errors.New("skill already exists")
)

type File struct {
	Data       []byte
	Executable bool
}

type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Dir         string `json:"path"`
	Problem     string `json:"problem,omitempty"`
}

type Library struct {
	Dir string
}

type contentProblem struct {
	message string
}

func (p contentProblem) Error() string {
	return p.message
}

func ValidateName(name string) error {
	valid := utf8.RuneCountInString(name) >= 1 && utf8.RuneCountInString(name) <= maxNameLength
	if valid {
		for _, char := range name {
			if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '-' {
				valid = false
				break
			}
		}
	}
	if valid && (strings.HasPrefix(name, "-") || strings.HasSuffix(name, "-") || strings.Contains(name, "--")) {
		valid = false
	}
	if !valid {
		return fmt.Errorf("invalid skill name %q: use 1 to 64 lowercase letters, digits and single hyphens, not starting or ending with a hyphen", name)
	}
	if name == "pandora" {
		return errors.New("pandora is the name of Pandora's own skill: choose another name")
	}
	return nil
}

func ValidateDescription(description string) error {
	trimmed := strings.TrimSpace(description)
	if trimmed == "" {
		return errors.New("the skill needs a description: say what it does and when the AI should use it")
	}
	if count := utf8.RuneCountInString(trimmed); count > maxDescriptionLength {
		return fmt.Errorf("the description has %d characters, the limit is 1024", count)
	}
	return nil
}

func Hash(files map[string]File) string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)

	hash := sha256.New()
	for _, name := range names {
		file := files[name]
		flag := "-"
		if file.Executable {
			flag = "x"
		}
		_, _ = fmt.Fprintf(hash, "%s\x00%s\x00%d\x00", name, flag, len(file.Data))
		_, _ = hash.Write(file.Data)
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil))
}

func (l Library) Put(ctx context.Context, name string, files map[string]File) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateName(name); err != nil {
		return err
	}

	desired, err := putFiles(files)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(l.Dir, 0o755); err != nil {
		return fmt.Errorf("creating skill library at %s: %w", l.Dir, err)
	}

	temp, err := os.MkdirTemp(l.Dir, ".new-"+name+"-*")
	if err != nil {
		return fmt.Errorf("creating temporary skill directory in %s: %w", l.Dir, err)
	}
	removeTemp := true
	defer func() {
		if removeTemp {
			_ = os.RemoveAll(temp)
		}
	}()

	if err := writePutFiles(ctx, temp, desired); err != nil {
		return err
	}

	destination := filepath.Join(l.Dir, name)
	if _, err := os.Lstat(destination); errors.Is(err, fs.ErrNotExist) {
		if err := os.Rename(temp, destination); err != nil {
			return fmt.Errorf("writing skill %s at %s: %w", name, destination, err)
		}
		removeTemp = false
		return nil
	} else if err != nil {
		return fmt.Errorf("checking skill %s at %s: %w", name, destination, err)
	}

	old, err := os.MkdirTemp(l.Dir, ".old-"+name+"-*")
	if err != nil {
		return fmt.Errorf("creating temporary old directory for skill %s: %w", name, err)
	}
	if err := os.Remove(old); err != nil {
		return fmt.Errorf("preparing old copy of skill %s: %w", name, err)
	}
	if err := os.Rename(destination, old); err != nil {
		return fmt.Errorf("moving old copy of skill %s: %w", name, err)
	}
	if err := os.Rename(temp, destination); err != nil {
		if restoreErr := os.Rename(old, destination); restoreErr != nil {
			return fmt.Errorf("writing skill %s: %w (restoring the previous copy: %v)", name, err, restoreErr)
		}
		return fmt.Errorf("writing skill %s: %w", name, err)
	}
	removeTemp = false
	if err := os.RemoveAll(old); err != nil {
		return fmt.Errorf("removing old copy of skill %s: %w", name, err)
	}
	return nil
}

func putFiles(files map[string]File) (map[string]File, error) {
	out := make(map[string]File, len(files))
	for path, file := range files {
		clean, err := cleanPutPath(path)
		if err != nil {
			return nil, err
		}
		if _, exists := out[clean]; exists {
			return nil, fmt.Errorf("duplicate skill file path %q", clean)
		}
		out[clean] = File{
			Data:       append([]byte(nil), file.Data...),
			Executable: file.Executable,
		}
	}
	return out, nil
}

func writePutFiles(ctx context.Context, root string, files map[string]File) error {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return err
		}
		file := files[name]
		target := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("creating %s: %w", filepath.Dir(target), err)
		}
		mode := fs.FileMode(0o644)
		if file.Executable {
			mode = 0o755
		}
		if err := os.WriteFile(target, file.Data, mode); err != nil {
			return fmt.Errorf("writing %s: %w", target, err)
		}
		if err := os.Chmod(target, mode); err != nil {
			return fmt.Errorf("setting permissions on %s: %w", target, err)
		}
	}

	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.Chmod(path, 0o755)
		}
		return nil
	})
}

func cleanPutPath(path string) (string, error) {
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

func (l Library) Create(ctx context.Context, name, description string) (Skill, error) {
	if err := ctx.Err(); err != nil {
		return Skill{}, err
	}
	if err := ValidateName(name); err != nil {
		return Skill{}, err
	}
	if err := ValidateDescription(description); err != nil {
		return Skill{}, err
	}

	dir := filepath.Join(l.Dir, name)
	if _, err := os.Lstat(dir); err == nil {
		return Skill{}, existsError(name, dir)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Skill{}, fmt.Errorf("checking skill %s at %s: %w", name, dir, err)
	}

	if err := os.MkdirAll(l.Dir, 0o755); err != nil {
		return Skill{}, fmt.Errorf("creating skill library at %s: %w", l.Dir, err)
	}

	header, err := yaml.Marshal(struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}{
		Name:        name,
		Description: strings.TrimSpace(description),
	})
	if err != nil {
		return Skill{}, fmt.Errorf("generating front matter for skill %s: %w", name, err)
	}
	content := "---\n" + string(header) + "---\n\n# " + name + "\n\nWrite the instructions for the AI here: when to use this skill and the steps to follow.\n"

	temp, err := os.MkdirTemp(l.Dir, ".new-"+name+"-*")
	if err != nil {
		return Skill{}, fmt.Errorf("creating temporary skill directory in %s: %w", l.Dir, err)
	}
	removeTemp := true
	defer func() {
		if removeTemp {
			_ = os.RemoveAll(temp)
		}
	}()

	file := filepath.Join(temp, SkillFile)
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		return Skill{}, fmt.Errorf("writing %s: %w", file, err)
	}
	if err := os.Chmod(file, 0o644); err != nil {
		return Skill{}, fmt.Errorf("setting permissions on %s: %w", file, err)
	}
	if err := os.Chmod(temp, 0o755); err != nil {
		return Skill{}, fmt.Errorf("setting permissions on %s: %w", temp, err)
	}

	if err := os.Rename(temp, dir); err != nil {
		if _, statErr := os.Lstat(dir); statErr == nil {
			return Skill{}, existsError(name, dir)
		}
		return Skill{}, fmt.Errorf("creating skill %s at %s: %w", name, dir, err)
	}
	removeTemp = false

	return l.Get(ctx, name)
}

func (l Library) List(ctx context.Context) ([]Skill, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(l.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return []Skill{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("listing skills in %s: %w", l.Dir, err)
	}

	skills := make([]Skill, 0, len(entries))
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		path := filepath.Join(l.Dir, name)
		if entry.Type()&fs.ModeSymlink != 0 {
			info, err := os.Stat(path)
			if err == nil && info.IsDir() {
				skills = append(skills, Skill{
					Name:    name,
					Dir:     path,
					Problem: "the skill folder is a symbolic link: Pandora only manages real folders",
				})
			}
			continue
		}
		if !entry.IsDir() {
			continue
		}
		if err := ValidateName(name); err != nil {
			skills = append(skills, Skill{
				Name:    name,
				Dir:     path,
				Problem: "the folder name is not a valid skill name: use lowercase letters, digits and single hyphens",
			})
			continue
		}
		skill, err := l.Get(ctx, name)
		if err != nil {
			return nil, err
		}
		skills = append(skills, skill)
	}

	sort.Slice(skills, func(i, j int) bool {
		return skills[i].Name < skills[j].Name
	})
	return skills, nil
}

func (l Library) Get(ctx context.Context, name string) (Skill, error) {
	if err := ctx.Err(); err != nil {
		return Skill{}, err
	}
	skill, err := inspectSkill(l.Dir, name)
	if err != nil {
		return Skill{}, err
	}
	if skill.Problem != "" {
		return skill, nil
	}
	if _, err := collectFiles(ctx, l.Dir, name); err != nil {
		var problem contentProblem
		if errors.As(err, &problem) {
			skill.Problem = problem.Error()
			return skill, nil
		}
		return Skill{}, err
	}
	return skill, nil
}

func (l Library) Files(ctx context.Context, name string) (map[string]File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	skill, err := inspectSkill(l.Dir, name)
	if err != nil {
		return nil, err
	}
	if skill.Problem != "" {
		return nil, fmt.Errorf("skill %s cannot be delivered: %s", name, skill.Problem)
	}
	return collectFiles(ctx, l.Dir, name)
}

func (l Library) Remove(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateName(name); err != nil {
		return err
	}
	path := filepath.Join(l.Dir, name)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return notFoundError(name)
	}
	if err != nil {
		return fmt.Errorf("checking skill %s at %s: %w", name, path, err)
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("removing symbolic link for skill %s: %w", name, err)
		}
		return nil
	}
	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("removing skill %s at %s: %w", name, path, err)
	}
	return nil
}

func inspectSkill(dir, name string) (Skill, error) {
	if err := ValidateName(name); err != nil {
		return Skill{}, err
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Skill{}, notFoundError(name)
	}
	if err != nil {
		return Skill{}, fmt.Errorf("checking skill %s at %s: %w", name, path, err)
	}

	skill := Skill{Name: name, Dir: path}
	if info.Mode()&fs.ModeSymlink != 0 {
		skill.Problem = "the skill folder is a symbolic link: Pandora only manages real folders"
		return skill, nil
	}
	if !info.IsDir() {
		return Skill{}, notFoundError(name)
	}

	header, problem, err := readSkillHeader(path)
	if err != nil {
		return Skill{}, err
	}
	skill.Description = header.Description
	if problem != "" {
		skill.Problem = problem
		return skill, nil
	}
	if header.Name != name {
		skill.Problem = fmt.Sprintf("the name in SKILL.md is %q but the folder is %q: make them the same", header.Name, name)
		return skill, nil
	}
	if strings.TrimSpace(header.Description) == "" {
		skill.Problem = "the description in SKILL.md is empty"
		return skill, nil
	}
	return skill, nil
}

type skillHeader struct {
	Name        string
	Description string
}

func readSkillHeader(dir string) (skillHeader, string, error) {
	file := filepath.Join(dir, SkillFile)
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return skillHeader{}, "SKILL.md is missing", nil
	}
	if err != nil {
		return skillHeader{}, "", fmt.Errorf("reading %s: %w", file, err)
	}

	front, ok := frontMatter(data)
	if !ok {
		return skillHeader{}, "SKILL.md must start with front matter between --- lines, with name and description", nil
	}

	var header struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(front), &header); err != nil {
		return skillHeader{}, fmt.Sprintf("the front matter of SKILL.md is not valid YAML: %v", err), nil
	}
	return skillHeader{Name: header.Name, Description: header.Description}, "", nil
}

func collectFiles(ctx context.Context, dir, name string) (map[string]File, error) {
	return collectDirectory(ctx, filepath.Join(dir, name), name)
}

func collectDirectory(ctx context.Context, root, name string) (map[string]File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	files := map[string]File{}
	count := 0
	var total int64

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == root {
			return nil
		}
		entryName := entry.Name()
		if strings.HasPrefix(entryName, ".") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}

		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)

		if entry.Type()&fs.ModeSymlink != 0 {
			return contentProblem{message: fmt.Sprintf("skill %s has a symbolic link at %s: replace it with the real file", name, path)}
		}
		if entry.IsDir() {
			return nil
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return contentProblem{message: fmt.Sprintf("skill %s has an unsupported file at %s", name, path)}
		}

		count++
		if count > maxFiles {
			return contentProblem{message: fmt.Sprintf("skill %s has more than 1000 files", name)}
		}
		total += info.Size()
		if total > maxBytes {
			return contentProblem{message: fmt.Sprintf("skill %s is larger than 25 MB", name)}
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading %s in skill %s: %w", relative, name, err)
		}
		files[relative] = File{
			Data:       data,
			Executable: info.Mode()&0o111 != 0,
		}
		return nil
	})
	if err != nil {
		var problem contentProblem
		if errors.As(err, &problem) {
			return nil, problem
		}
		return nil, fmt.Errorf("walking skill %s at %s: %w", name, root, err)
	}
	return files, nil
}

func frontMatter(data []byte) (string, bool) {
	text := string(data)
	var rest string
	switch {
	case strings.HasPrefix(text, "---\n"):
		rest = text[4:]
	case strings.HasPrefix(text, "---\r\n"):
		rest = text[5:]
	default:
		return "", false
	}

	start := 0
	for start <= len(rest) {
		end := strings.IndexByte(rest[start:], '\n')
		line := ""
		if end == -1 {
			line = rest[start:]
		} else {
			line = rest[start : start+end]
		}
		if strings.TrimSuffix(line, "\r") == "---" {
			return rest[:start], true
		}
		if end == -1 {
			break
		}
		start += end + 1
	}
	return "", false
}

func notFoundError(name string) error {
	return fmt.Errorf("skill %s not found: run pandora skill list: %w", name, ErrNotFound)
}

func existsError(name, dir string) error {
	return fmt.Errorf("skill %s already exists at %s: edit it there or choose another name: %w", name, dir, ErrExists)
}
