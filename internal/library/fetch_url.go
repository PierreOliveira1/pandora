package library

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const maxDownload = 10 << 20

func (f Fetcher) fetchURL(ctx context.Context, src Source) (Fetched, func(), error) {
	cleanup := func() {}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, src.Location, nil)
	if err != nil {
		return Fetched{}, cleanup, fmt.Errorf("downloading %s: %w", src.Location, err)
	}
	response, err := f.httpClient().Do(request)
	if err != nil {
		return Fetched{}, cleanup, fmt.Errorf("downloading %s: %w", src.Location, err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return Fetched{}, cleanup, fmt.Errorf("downloading %s: HTTP %d", src.Location, response.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, maxDownload+1))
	if err != nil {
		return Fetched{}, cleanup, fmt.Errorf("downloading %s: %w", src.Location, err)
	}
	if len(data) > maxDownload {
		return Fetched{}, cleanup, fmt.Errorf("the download from %s is larger than 10 MB", src.Location)
	}

	tempRoot := f.TempDir
	if tempRoot == "" {
		tempRoot = os.TempDir()
	}
	dir, err := os.MkdirTemp(tempRoot, "pandora-skill-*")
	if err != nil {
		return Fetched{}, cleanup, fmt.Errorf("creating a temporary skill download: %w", err)
	}
	cleanup = func() {
		_ = os.RemoveAll(dir)
	}

	urlPath := request.URL.Path
	pathLower := strings.ToLower(urlPath)
	switch {
	case strings.HasSuffix(urlPath, "/SKILL.md"):
		if err := writeDownloadedSkill(dir, data); err != nil {
			return Fetched{}, cleanup, err
		}
	case strings.HasSuffix(pathLower, ".zip"):
		if err := extractZip(dir, data); err != nil {
			return Fetched{}, cleanup, err
		}
	case strings.HasSuffix(pathLower, ".tar.gz"), strings.HasSuffix(pathLower, ".tgz"):
		if err := extractTarGz(dir, data); err != nil {
			return Fetched{}, cleanup, err
		}
	default:
		return Fetched{}, cleanup, fmt.Errorf("downloading %s: the URL must point to SKILL.md or a .zip, .tar.gz or .tgz archive", src.Location)
	}

	if err := chmodDirectories(dir); err != nil {
		return Fetched{}, cleanup, err
	}
	return Fetched{Dir: dir}, cleanup, nil
}

func (f Fetcher) httpClient() *http.Client {
	client := f.HTTP
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	copy := *client
	previous := client.CheckRedirect
	copy.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if !strings.EqualFold(request.URL.Scheme, "https") {
			return fmt.Errorf("redirected to a non-https address: %s", request.URL)
		}
		if previous != nil {
			return previous(request, via)
		}
		return nil
	}
	return &copy
}

func chmodDirectories(root string) error {
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			return nil
		}
		if err := os.Chmod(path, 0o755); err != nil {
			return fmt.Errorf("setting permissions on archive directory %s: %w", path, err)
		}
		return nil
	})
}

func writeDownloadedSkill(dir string, data []byte) error {
	target := filepath.Join(dir, SkillFile)
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", target, err)
	}
	if err := os.Chmod(target, 0o644); err != nil {
		return fmt.Errorf("setting permissions on %s: %w", target, err)
	}
	return nil
}

func extractZip(dir string, data []byte) error {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("reading zip archive: %w", err)
	}
	extractor := archiveExtractor{root: dir}
	for _, file := range reader.File {
		target, err := extractor.target(file.Name)
		if err != nil {
			return err
		}
		if target == "" {
			continue
		}
		mode := file.Mode()
		if mode&os.ModeSymlink != 0 {
			continue
		}
		if file.FileInfo().IsDir() || strings.HasSuffix(file.Name, "/") {
			if err := extractor.writeDir(target); err != nil {
				return err
			}
			continue
		}
		if !mode.IsRegular() {
			continue
		}
		source, err := file.Open()
		if err != nil {
			return fmt.Errorf("reading %s from the zip archive: %w", file.Name, err)
		}
		err = extractor.writeFile(target, mode, source)
		closeErr := source.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return fmt.Errorf("closing %s from the zip archive: %w", file.Name, closeErr)
		}
	}
	return nil
}

func extractTarGz(dir string, data []byte) error {
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("reading gzip archive: %w", err)
	}
	defer reader.Close()

	archive := tar.NewReader(reader)
	extractor := archiveExtractor{root: dir}
	for {
		header, err := archive.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading tar archive: %w", err)
		}
		target, err := extractor.target(header.Name)
		if err != nil {
			return err
		}
		if target == "" {
			continue
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := extractor.writeDir(target); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := extractor.writeFile(target, os.FileMode(header.Mode), archive); err != nil {
				return err
			}
		}
	}
}

type archiveExtractor struct {
	root  string
	count int
	total int64
}

func (e *archiveExtractor) target(name string) (string, error) {
	normalized := strings.ReplaceAll(name, "\\", "/")
	unsafe := normalized == "" || strings.ContainsRune(normalized, 0) || path.IsAbs(normalized)
	if !unsafe {
		for _, part := range strings.Split(normalized, "/") {
			if part == ".." {
				unsafe = true
				break
			}
		}
	}
	clean := path.Clean(normalized)
	if unsafe ||
		clean == ".." ||
		strings.HasPrefix(clean, "../") ||
		strings.HasPrefix(clean, "/") ||
		filepath.VolumeName(filepath.FromSlash(clean)) != "" {
		return "", fmt.Errorf("the archive has an unsafe path: %s", name)
	}
	if clean == "." {
		return "", nil
	}
	target := filepath.Join(e.root, filepath.FromSlash(clean))
	relative, err := filepath.Rel(e.root, target)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("the archive has an unsafe path: %s", name)
	}
	return target, nil
}

func (e *archiveExtractor) writeDir(target string) error {
	if err := os.MkdirAll(target, 0o755); err != nil {
		return fmt.Errorf("creating archive directory %s: %w", target, err)
	}
	if err := os.Chmod(target, 0o755); err != nil {
		return fmt.Errorf("setting permissions on archive directory %s: %w", target, err)
	}
	return nil
}

func (e *archiveExtractor) writeFile(target string, mode os.FileMode, reader io.Reader) error {
	e.count++
	if e.count > maxFiles {
		return fmt.Errorf("the archive has more than 1000 files")
	}
	remaining := int64(maxBytes) - e.total
	if remaining < 0 {
		return fmt.Errorf("the archive is larger than 25 MB when extracted")
	}
	data, err := io.ReadAll(io.LimitReader(reader, remaining+1))
	if err != nil {
		return fmt.Errorf("reading %s from the archive: %w", target, err)
	}
	if int64(len(data)) > remaining {
		return fmt.Errorf("the archive is larger than 25 MB when extracted")
	}
	e.total += int64(len(data))

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("creating archive directory %s: %w", filepath.Dir(target), err)
	}
	permissions := os.FileMode(0o644)
	if mode&0o111 != 0 {
		permissions = 0o755
	}
	if err := os.WriteFile(target, data, permissions); err != nil {
		return fmt.Errorf("writing archive file %s: %w", target, err)
	}
	if err := os.Chmod(target, permissions); err != nil {
		return fmt.Errorf("setting permissions on archive file %s: %w", target, err)
	}
	return nil
}
