package library

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

type SourceKind string

const (
	SourceGit   SourceKind = "git"
	SourceLocal SourceKind = "local"
	SourceURL   SourceKind = "url"
)

type Source struct {
	Kind     SourceKind
	Location string
	Ref      string
	Path     string
}

func (s Source) String() string {
	if s.Kind == SourceLocal {
		if s.Path == "" || s.Path == "." {
			return s.Location
		}
		return filepath.Join(s.Location, filepath.FromSlash(s.Path))
	}
	if s.Kind == SourceURL {
		return s.Location
	}

	location := s.Location
	for _, prefix := range []string{"https://", "http://", "ssh://", "git://"} {
		if strings.HasPrefix(location, prefix) {
			location = strings.TrimPrefix(location, prefix)
			break
		}
	}
	location = strings.TrimSuffix(location, ".git")
	if s.Path != "" && s.Path != "." {
		location += "/" + s.Path
	}
	if s.Ref != "" {
		location += "@" + s.Ref
	}
	return location
}

func ParseSource(raw, ref, cwd, home string) (Source, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Source{}, errors.New("enter a skill source: use owner/repo, a git or https address, or a local folder")
	}

	lower := strings.ToLower(raw)
	if isLocalSource(raw) {
		if ref != "" {
			return Source{}, errors.New("a local folder has no ref")
		}
		location, err := localSourcePath(raw, cwd, home)
		if err != nil {
			return Source{}, err
		}
		return Source{Kind: SourceLocal, Location: location}, nil
	}
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "git://") {
		return Source{}, errors.New("use an https or ssh address")
	}
	if strings.HasPrefix(lower, "https://") {
		return parseHTTPS(raw, ref)
	}
	if strings.HasPrefix(lower, "ssh://") || isSCPSource(raw) {
		return finishGitSource(raw, ref, "", "")
	}

	shortcut := regexp.MustCompile(`^([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)(/[^@\s]+)?(@[^@\s]+)?$`)
	if match := shortcut.FindStringSubmatch(raw); match != nil {
		owner := match[1]
		repository := strings.TrimSuffix(match[2], ".git")
		location := "https://github.com/" + owner + "/" + repository + ".git"
		sourceRef := ""
		if match[4] != "" {
			sourceRef = strings.TrimPrefix(match[4], "@")
		}
		sourcePath := ""
		if match[3] != "" {
			sourcePath = strings.TrimPrefix(match[3], "/")
		}
		return finishGitSource(location, ref, sourcePath, sourceRef)
	}

	return Source{}, fmt.Errorf("unknown skill source %q: use owner/repo, a git or https address, or a local folder", raw)
}

func isLocalSource(raw string) bool {
	lower := strings.ToLower(raw)
	return raw == "." ||
		raw == "~" ||
		strings.HasPrefix(raw, "./") ||
		strings.HasPrefix(raw, "../") ||
		strings.HasPrefix(raw, "/") ||
		strings.HasPrefix(raw, "~/") ||
		filepath.IsAbs(raw) ||
		strings.HasPrefix(lower, "file://")
}

func localSourcePath(raw, cwd, home string) (string, error) {
	if strings.HasPrefix(strings.ToLower(raw), "file://") {
		parsed, err := url.Parse(raw)
		if err != nil {
			return "", fmt.Errorf("invalid local folder %q: %w", raw, err)
		}
		location := parsed.Path
		if parsed.Host != "" {
			location = "//" + parsed.Host + location
		}
		if location == "" {
			return "", fmt.Errorf("invalid local folder %q", raw)
		}
		return filepath.Clean(location), nil
	}
	if raw == "~" {
		return filepath.Clean(home), nil
	}
	if strings.HasPrefix(raw, "~/") {
		return filepath.Clean(filepath.Join(home, strings.TrimPrefix(raw, "~/"))), nil
	}
	if filepath.IsAbs(raw) {
		return filepath.Clean(raw), nil
	}
	return filepath.Clean(filepath.Join(cwd, raw)), nil
}

func parseHTTPS(raw, ref string) (Source, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return Source{}, fmt.Errorf("invalid skill source %q: %w", raw, err)
	}
	if parsed.User != nil {
		if _, hasPassword := parsed.User.Password(); hasPassword {
			return Source{}, errors.New("remove the password from the address: git uses your saved credentials")
		}
	}
	segments := splitURLPath(parsed.Path)
	host := strings.ToLower(parsed.Hostname())

	if host == "github.com" {
		if source, ok, err := parseGitHub(segments, ref); ok || err != nil {
			return source, err
		}
	}
	if source, ok, err := parseGitLab(parsed, segments, ref); ok || err != nil {
		return source, err
	}

	pathLower := strings.ToLower(parsed.Path)
	if strings.HasSuffix(parsed.Path, "/SKILL.md") ||
		strings.HasSuffix(pathLower, ".zip") ||
		strings.HasSuffix(pathLower, ".tar.gz") ||
		strings.HasSuffix(pathLower, ".tgz") {
		return finishURLSource(raw, ref)
	}

	return finishGitSource(raw, ref, "", "")
}

func parseGitHub(segments []string, ref string) (Source, bool, error) {
	if len(segments) < 2 {
		return Source{}, false, nil
	}
	owner := segments[0]
	repository := strings.TrimSuffix(segments[1], ".git")
	location := "https://github.com/" + owner + "/" + repository + ".git"

	if len(segments) == 2 {
		source, err := finishGitSource(location, ref, "", "")
		return source, true, err
	}
	if segments[2] != "tree" && segments[2] != "blob" {
		return Source{}, false, nil
	}
	if len(segments) < 4 {
		return Source{}, true, fmt.Errorf("unknown skill source %q: use owner/repo, a git or https address, or a local folder", strings.Join(segments, "/"))
	}

	sourceRef := segments[3]
	pathSegments := segments[4:]
	if segments[2] == "blob" {
		pathSegments = blobFolder(pathSegments)
	}
	source, err := finishGitSource(location, ref, strings.Join(pathSegments, "/"), sourceRef)
	return source, true, err
}

func parseGitLab(parsed *url.URL, segments []string, ref string) (Source, bool, error) {
	for index := 0; index+1 < len(segments); index++ {
		if segments[index] != "-" || (segments[index+1] != "tree" && segments[index+1] != "blob") {
			continue
		}
		if len(segments) < index+3 || index == 0 {
			return Source{}, true, fmt.Errorf("unknown skill source %q: use owner/repo, a git or https address, or a local folder", parsed.String())
		}
		repository := segments[:index]
		repository[len(repository)-1] = strings.TrimSuffix(repository[len(repository)-1], ".git")
		location := "https://" + parsed.Host + "/" + strings.Join(repository, "/") + ".git"
		sourceRef := segments[index+2]
		pathSegments := segments[index+3:]
		if segments[index+1] == "blob" {
			pathSegments = blobFolder(pathSegments)
		}
		source, err := finishGitSource(location, ref, strings.Join(pathSegments, "/"), sourceRef)
		return source, true, err
	}
	return Source{}, false, nil
}

func blobFolder(segments []string) []string {
	if len(segments) == 0 || segments[len(segments)-1] != SkillFile {
		return segments
	}
	return segments[:len(segments)-1]
}

func finishGitSource(location, ref, sourcePath, sourceRef string) (Source, error) {
	finalRef, err := combineRef(sourceRef, ref)
	if err != nil {
		return Source{}, err
	}
	cleanPath, err := cleanSourcePath(sourcePath)
	if err != nil {
		return Source{}, err
	}
	if strings.HasPrefix(location, "-") {
		return Source{}, fmt.Errorf("invalid git address %q", location)
	}
	return Source{Kind: SourceGit, Location: location, Ref: finalRef, Path: cleanPath}, nil
}

func finishURLSource(location, ref string) (Source, error) {
	finalRef, err := combineRef("", ref)
	if err != nil {
		return Source{}, err
	}
	return Source{Kind: SourceURL, Location: location, Ref: finalRef}, nil
}

func combineRef(sourceRef, ref string) (string, error) {
	if sourceRef != "" && ref != "" && sourceRef != ref {
		return "", fmt.Errorf("ref %q from the source conflicts with --ref %q", sourceRef, ref)
	}
	finalRef := sourceRef
	if ref != "" {
		finalRef = ref
	}
	if err := validateRef(finalRef); err != nil {
		return "", err
	}
	return finalRef, nil
}

func validateRef(ref string) error {
	if ref == "" {
		return nil
	}
	valid := ref[0] >= 'A' && ref[0] <= 'Z' || ref[0] >= 'a' && ref[0] <= 'z' || ref[0] >= '0' && ref[0] <= '9'
	for index := 1; valid && index < len(ref); index++ {
		char := ref[index]
		if (char < 'A' || char > 'Z') && (char < 'a' || char > 'z') && (char < '0' || char > '9') &&
			char != '.' && char != '_' && char != '/' && char != '-' {
			valid = false
		}
	}
	if !valid || strings.Contains(ref, "..") {
		return fmt.Errorf("invalid ref %q", ref)
	}
	return nil
}

func cleanSourcePath(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	if strings.HasPrefix(raw, "/") || strings.Contains(raw, "\\") || strings.ContainsRune(raw, 0) {
		return "", fmt.Errorf("invalid skill path %q", raw)
	}
	for _, part := range strings.Split(raw, "/") {
		if part == ".." {
			return "", fmt.Errorf("invalid skill path %q", raw)
		}
	}
	clean := path.Clean(raw)
	if clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", fmt.Errorf("invalid skill path %q", raw)
	}
	if filepath.VolumeName(filepath.FromSlash(clean)) != "" {
		return "", fmt.Errorf("invalid skill path %q", raw)
	}
	if clean == "." {
		return "", nil
	}
	return clean, nil
}

func splitURLPath(raw string) []string {
	trimmed := strings.Trim(raw, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func isSCPSource(raw string) bool {
	pattern := regexp.MustCompile(`^[A-Za-z0-9_.-]+@[A-Za-z0-9.-]+:[^\s]+$`)
	return pattern.MatchString(raw)
}
