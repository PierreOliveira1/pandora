package library_test

import (
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PierreOliveira1/pandora/internal/library"
)

func TestSourcesAreReadTheWayNpxSkillsReadsThem(t *testing.T) {
	cwd := filepath.Join(t.TempDir(), "work")
	home := filepath.Join(t.TempDir(), "home")
	localFileURL := (&url.URL{Scheme: "file", Path: filepath.Join(cwd, "skills")}).String()

	tests := []struct {
		label   string
		raw     string
		ref     string
		want    library.Source
		wantErr string
	}{
		{
			label:   "empty",
			raw:     "",
			wantErr: "enter a skill source",
		},
		{
			label: "absolute local",
			raw:   filepath.Join(cwd, "skills"),
			want:  library.Source{Kind: library.SourceLocal, Location: filepath.Join(cwd, "skills")},
		},
		{
			label: "relative local",
			raw:   "./skills",
			want:  library.Source{Kind: library.SourceLocal, Location: filepath.Join(cwd, "skills")},
		},
		{
			label: "parent local",
			raw:   "../shared",
			want:  library.Source{Kind: library.SourceLocal, Location: filepath.Join(cwd, "..", "shared")},
		},
		{
			label: "current folder",
			raw:   ".",
			want:  library.Source{Kind: library.SourceLocal, Location: cwd},
		},
		{
			label: "home",
			raw:   "~",
			want:  library.Source{Kind: library.SourceLocal, Location: home},
		},
		{
			label: "home subfolder",
			raw:   "~/skills",
			want:  library.Source{Kind: library.SourceLocal, Location: filepath.Join(home, "skills")},
		},
		{
			label: "file URL",
			raw:   localFileURL,
			want:  library.Source{Kind: library.SourceLocal, Location: filepath.Join(cwd, "skills")},
		},
		{
			label:   "local with ref",
			raw:     filepath.Join(cwd, "skills"),
			ref:     "v1",
			wantErr: "a local folder has no ref",
		},
		{
			label:   "http",
			raw:     "http://github.com/owner/repo",
			wantErr: "use an https or ssh address",
		},
		{
			label:   "git protocol",
			raw:     "git://github.com/owner/repo.git",
			wantErr: "use an https or ssh address",
		},
		{
			label: "github repository",
			raw:   "https://github.com/owner/repo",
			want:  library.Source{Kind: library.SourceGit, Location: "https://github.com/owner/repo.git"},
		},
		{
			label: "github repository with git suffix",
			raw:   "https://github.com/owner/repo.git",
			want:  library.Source{Kind: library.SourceGit, Location: "https://github.com/owner/repo.git"},
		},
		{
			label: "github tree",
			raw:   "https://github.com/owner/repo/tree/v1/skills/x",
			want: library.Source{
				Kind:     library.SourceGit,
				Location: "https://github.com/owner/repo.git",
				Ref:      "v1",
				Path:     "skills/x",
			},
		},
		{
			label: "github blob",
			raw:   "https://github.com/owner/repo/blob/v1/skills/x/SKILL.md",
			want: library.Source{
				Kind:     library.SourceGit,
				Location: "https://github.com/owner/repo.git",
				Ref:      "v1",
				Path:     "skills/x",
			},
		},
		{
			label: "gitlab tree",
			raw:   "https://gitlab.com/group/sub/repo/-/tree/v1/skills/x",
			want: library.Source{
				Kind:     library.SourceGit,
				Location: "https://gitlab.com/group/sub/repo.git",
				Ref:      "v1",
				Path:     "skills/x",
			},
		},
		{
			label: "gitlab blob",
			raw:   "https://gitlab.com/group/repo/-/blob/v1/skills/x/SKILL.md",
			want: library.Source{
				Kind:     library.SourceGit,
				Location: "https://gitlab.com/group/repo.git",
				Ref:      "v1",
				Path:     "skills/x",
			},
		},
		{
			label: "skill file URL",
			raw:   "https://example.com/skills/x/SKILL.md",
			want:  library.Source{Kind: library.SourceURL, Location: "https://example.com/skills/x/SKILL.md"},
		},
		{
			label: "username without password",
			raw:   "https://user@example.com/skills/x/SKILL.md",
			want:  library.Source{Kind: library.SourceURL, Location: "https://user@example.com/skills/x/SKILL.md"},
		},
		{
			label:   "password in address",
			raw:     "https://user:token@example.com/skills/x/SKILL.md",
			wantErr: "remove the password from the address: git uses your saved credentials",
		},
		{
			label:   "password in GitHub address",
			raw:     "https://user:token@github.com/owner/repo",
			wantErr: "remove the password from the address: git uses your saved credentials",
		},
		{
			label: "zip URL",
			raw:   "https://example.com/skills.zip",
			want:  library.Source{Kind: library.SourceURL, Location: "https://example.com/skills.zip"},
		},
		{
			label: "tar gz URL",
			raw:   "https://example.com/skills.tar.gz",
			want:  library.Source{Kind: library.SourceURL, Location: "https://example.com/skills.tar.gz"},
		},
		{
			label: "tgz URL",
			raw:   "https://example.com/skills.tgz",
			want:  library.Source{Kind: library.SourceURL, Location: "https://example.com/skills.tgz"},
		},
		{
			label: "other git https",
			raw:   "https://example.com/owner/repo.git",
			want:  library.Source{Kind: library.SourceGit, Location: "https://example.com/owner/repo.git"},
		},
		{
			label: "ssh URL",
			raw:   "ssh://git@example.com/owner/repo.git",
			want:  library.Source{Kind: library.SourceGit, Location: "ssh://git@example.com/owner/repo.git"},
		},
		{
			label: "scp address",
			raw:   "git@github.com:owner/repo.git",
			want:  library.Source{Kind: library.SourceGit, Location: "git@github.com:owner/repo.git"},
		},
		{
			label: "github shortcut",
			raw:   "owner/repo",
			want:  library.Source{Kind: library.SourceGit, Location: "https://github.com/owner/repo.git"},
		},
		{
			label: "github shortcut path",
			raw:   "owner/repo/skills/x",
			want:  library.Source{Kind: library.SourceGit, Location: "https://github.com/owner/repo.git", Path: "skills/x"},
		},
		{
			label: "github shortcut ref",
			raw:   "owner/repo@v1",
			want:  library.Source{Kind: library.SourceGit, Location: "https://github.com/owner/repo.git", Ref: "v1"},
		},
		{
			label: "github shortcut path and ref",
			raw:   "owner/repo/skills/x@v1",
			want: library.Source{
				Kind:     library.SourceGit,
				Location: "https://github.com/owner/repo.git",
				Ref:      "v1",
				Path:     "skills/x",
			},
		},
		{
			label: "explicit ref with source ref",
			raw:   "owner/repo/skills/x@v1",
			ref:   "v1",
			want:  library.Source{Kind: library.SourceGit, Location: "https://github.com/owner/repo.git", Ref: "v1", Path: "skills/x"},
		},
		{
			label:   "conflicting refs",
			raw:     "owner/repo@v1",
			ref:     "v2",
			wantErr: "conflicts",
		},
		{
			label:   "invalid source ref",
			raw:     "owner/repo@-bad",
			wantErr: "invalid ref",
		},
		{
			label:   "invalid explicit ref",
			raw:     "owner/repo",
			ref:     "-bad",
			wantErr: "invalid ref",
		},
		{
			label:   "path traversal",
			raw:     "owner/repo/../x",
			wantErr: "invalid skill path",
		},
		{
			label:   "unknown",
			raw:     "not-a-source",
			wantErr: "unknown skill source",
		},
	}

	for _, test := range tests {
		t.Run(test.label, func(t *testing.T) {
			source, err := library.ParseSource(test.raw, test.ref, cwd, home)
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("ParseSource() error = %v, want an error containing %q", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseSource() error = %v", err)
			}
			if source.Kind != test.want.Kind || source.Location != test.want.Location || source.Ref != test.want.Ref || source.Path != test.want.Path {
				t.Fatalf("ParseSource() = %+v, want %+v", source, test.want)
			}
		})
	}
}

func TestASourceUsesAShortDisplayName(t *testing.T) {
	cwd := t.TempDir()
	home := t.TempDir()
	source, err := library.ParseSource("owner/repo/skills/x@v1", "", cwd, home)
	if err != nil {
		t.Fatal(err)
	}
	if got := source.String(); got != "github.com/owner/repo/skills/x@v1" {
		t.Fatalf("String() = %q", got)
	}
}
