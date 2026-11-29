package library

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"unicode/utf8"
)

type Fetched struct {
	Dir    string
	Commit string
}

type Fetcher struct {
	Git       string
	Protocols string
	TempDir   string
	HTTP      *http.Client
}

func (f Fetcher) Fetch(ctx context.Context, src Source) (Fetched, func(), error) {
	cleanup := func() {}

	if err := ctx.Err(); err != nil {
		return Fetched{}, cleanup, err
	}

	switch src.Kind {
	case SourceLocal:
		info, err := os.Stat(src.Location)
		if err != nil || !info.IsDir() {
			return Fetched{}, cleanup, fmt.Errorf("folder %s not found", src.Location)
		}
		return Fetched{Dir: src.Location}, cleanup, nil
	case SourceURL:
		return f.fetchURL(ctx, src)
	case SourceGit:
	default:
		return Fetched{}, cleanup, fmt.Errorf("unknown skill source kind %q", src.Kind)
	}

	if strings.HasPrefix(src.Location, "-") {
		return Fetched{}, cleanup, fmt.Errorf("invalid git address %q", src.Location)
	}
	if strings.HasPrefix(src.Ref, "-") {
		return Fetched{}, cleanup, fmt.Errorf("invalid ref %q", src.Ref)
	}

	git := f.Git
	if git == "" {
		git = "git"
	}
	gitPath, err := exec.LookPath(git)
	if err != nil {
		return Fetched{}, cleanup, fmt.Errorf("git is needed to install skills from %s: install git and try again", src.Location)
	}

	protocols := f.Protocols
	if protocols == "" {
		protocols = "https:ssh"
	}
	tempRoot := f.TempDir
	if tempRoot == "" {
		tempRoot = os.TempDir()
	}
	dir, err := os.MkdirTemp(tempRoot, "pandora-skill-*")
	if err != nil {
		return Fetched{}, cleanup, fmt.Errorf("creating a temporary git checkout: %w", err)
	}
	cleanup = func() {
		_ = os.RemoveAll(dir)
	}

	run := func(args ...string) (string, string, error) {
		command := exec.CommandContext(ctx, gitPath, args...)
		command.Env = gitEnvironment(protocols)
		var stdout bytes.Buffer
		var stderr bytes.Buffer
		command.Stdout = &stdout
		command.Stderr = &stderr
		err := command.Run()
		return stdout.String(), stderr.String(), err
	}

	if _, stderr, err := run("init", "-q", dir); err != nil {
		return Fetched{}, cleanup, fmt.Errorf("initializing git checkout for %s: %s: %w", src.String(), gitErrorText(stderr, err), err)
	}
	if _, stderr, err := run("-C", dir, "remote", "add", "origin", src.Location); err != nil {
		return Fetched{}, cleanup, fmt.Errorf("adding the git remote for %s: %s: %w", src.String(), gitErrorText(stderr, err), err)
	}
	ref := src.Ref
	if ref == "" {
		ref = "HEAD"
	}
	if _, stderr, err := run("-C", dir, "fetch", "--depth", "1", "--no-tags", "-q", "origin", ref); err != nil {
		return Fetched{}, cleanup, fmt.Errorf("fetching %s: %s: check that you can clone it with git clone %s", src.String(), gitErrorText(stderr, err), src.Location)
	}
	if _, stderr, err := run("-C", dir, "-c", "advice.detachedHead=false", "checkout", "-q", "FETCH_HEAD"); err != nil {
		return Fetched{}, cleanup, fmt.Errorf("checking out %s: %s: %w", src.String(), gitErrorText(stderr, err), err)
	}
	stdout, stderr, err := run("-C", dir, "rev-parse", "FETCH_HEAD")
	if err != nil {
		return Fetched{}, cleanup, fmt.Errorf("reading the commit for %s: %s: %w", src.String(), gitErrorText(stderr, err), err)
	}
	commit := strings.TrimSpace(stdout)
	if commit == "" {
		return Fetched{}, cleanup, fmt.Errorf("reading the commit for %s: git returned an empty commit", src.String())
	}

	return Fetched{Dir: dir, Commit: commit}, cleanup, nil
}

func gitEnvironment(protocols string) []string {
	env := os.Environ()
	filtered := make([]string, 0, len(env)+2)
	for _, value := range env {
		if strings.HasPrefix(value, "GIT_TERMINAL_PROMPT=") || strings.HasPrefix(value, "GIT_ALLOW_PROTOCOL=") {
			continue
		}
		filtered = append(filtered, value)
	}
	return append(filtered, "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL="+protocols)
}

func gitErrorText(stderr string, err error) string {
	text := strings.TrimSpace(stderr)
	if text == "" && err != nil {
		text = err.Error()
	}
	runes := []rune(text)
	if len(runes) > 500 {
		text = string(runes[:500])
	}
	if utf8.RuneCountInString(text) == 0 {
		return "git failed"
	}
	return text
}
