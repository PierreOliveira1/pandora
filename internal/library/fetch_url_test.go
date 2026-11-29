package library_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PierreOliveira1/pandora/internal/library"
)

type archiveEntry struct {
	name string
	data string
	mode os.FileMode
}

func makeZip(t *testing.T, entries []archiveEntry) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		header.SetMode(entry.mode)
		file, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(file, entry.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func makeTarGz(t *testing.T, entries []archiveEntry) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	for _, entry := range entries {
		header := &tar.Header{
			Name:     entry.name,
			Mode:     int64(entry.mode.Perm()),
			Size:     int64(len(entry.data)),
			Typeflag: tar.TypeReg,
		}
		if err := tarWriter.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(tarWriter, entry.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestASkillMdLinkIsInstalledAsOneSkill(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/SKILL.md" {
			http.NotFound(writer, request)
			return
		}
		_, _ = io.WriteString(writer, skillDocument("demo", "Demo skill.", "Body."))
	}))
	defer server.Close()

	fetched, cleanup, err := (library.Fetcher{HTTP: server.Client()}).Fetch(context.Background(), library.Source{
		Kind:     library.SourceURL,
		Location: server.URL + "/SKILL.md",
	})
	defer cleanup()
	if err != nil {
		t.Fatal(err)
	}
	if fetched.Commit != "" {
		t.Fatalf("Commit = %q, want empty", fetched.Commit)
	}

	candidates, err := library.Discover(context.Background(), fetched.Dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 || candidates[0].Name != "demo" || candidates[0].Problem != "" {
		t.Fatalf("Discover returned %+v", candidates)
	}
}

func TestAZipOrTarballWithSkillsInSubfoldersIsRead(t *testing.T) {
	entries := []archiveEntry{
		{
			name: "repo-main/skills/a/SKILL.md",
			data: skillDocument("demo", "Demo skill.", "Body."),
			mode: 0o644,
		},
		{
			name: "repo-main/skills/a/run.sh",
			data: "#!/bin/sh\n",
			mode: 0o755,
		},
	}
	zipData := makeZip(t, entries)
	tarData := makeTarGz(t, entries)
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/skills.zip":
			_, _ = writer.Write(zipData)
		case "/skills.tar.gz":
			_, _ = writer.Write(tarData)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	for _, test := range []struct {
		name string
		path string
	}{
		{name: "zip", path: "/skills.zip"},
		{name: "tar.gz", path: "/skills.tar.gz"},
	} {
		t.Run(test.name, func(t *testing.T) {
			fetched, cleanup, err := (library.Fetcher{HTTP: server.Client()}).Fetch(context.Background(), library.Source{
				Kind:     library.SourceURL,
				Location: server.URL + test.path,
			})
			defer cleanup()
			if err != nil {
				t.Fatal(err)
			}

			candidates, err := library.Discover(context.Background(), fetched.Dir, "")
			if err != nil {
				t.Fatal(err)
			}
			if len(candidates) != 1 || candidates[0].Name != "demo" {
				t.Fatalf("Discover returned %+v", candidates)
			}
			if candidates[0].Path != "repo-main/skills/a" {
				t.Fatalf("candidate path = %q", candidates[0].Path)
			}
			script, ok := candidates[0].Files["run.sh"]
			if !ok || !script.Executable {
				t.Fatalf("script file = %+v, present=%v", script, ok)
			}
		})
	}
}

func TestAnArchiveThatEscapesItsFolderIsRefused(t *testing.T) {
	archive := makeZip(t, []archiveEntry{
		{name: "../evil.txt", data: "evil", mode: 0o644},
	})
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write(archive)
	}))
	defer server.Close()

	tempRoot := t.TempDir()
	_, cleanup, err := (library.Fetcher{HTTP: server.Client(), TempDir: tempRoot}).Fetch(context.Background(), library.Source{
		Kind:     library.SourceURL,
		Location: server.URL + "/unsafe.zip",
	})
	defer cleanup()
	if err == nil || !strings.Contains(err.Error(), "unsafe path") {
		t.Fatalf("Fetch error = %v, want an unsafe-path error", err)
	}
	for _, candidate := range []string{
		filepath.Join(tempRoot, "evil.txt"),
		filepath.Join(filepath.Dir(tempRoot), "evil.txt"),
	} {
		if _, statErr := os.Stat(candidate); !os.IsNotExist(statErr) {
			t.Fatalf("unsafe archive wrote %s", candidate)
		}
	}
}

func TestADownloadLargerThanTheLimitIsRefused(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write(bytes.Repeat([]byte("a"), (10<<20)+1))
	}))
	defer server.Close()

	_, cleanup, err := (library.Fetcher{HTTP: server.Client()}).Fetch(context.Background(), library.Source{
		Kind:     library.SourceURL,
		Location: server.URL + "/large.zip",
	})
	defer cleanup()
	if err == nil || !strings.Contains(err.Error(), "larger than 10 MB") {
		t.Fatalf("Fetch error = %v, want the download-size error", err)
	}
}

func TestARedirectToPlainHTTPIsRefused(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = io.WriteString(writer, "plain")
	}))
	defer plain.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, plain.URL, http.StatusFound)
	}))
	defer secure.Close()

	_, cleanup, err := (library.Fetcher{HTTP: secure.Client()}).Fetch(context.Background(), library.Source{
		Kind:     library.SourceURL,
		Location: secure.URL + "/skill.zip",
	})
	defer cleanup()
	if err == nil || !strings.Contains(err.Error(), "non-https") {
		t.Fatalf("Fetch error = %v, want a non-https redirect error", err)
	}
}
