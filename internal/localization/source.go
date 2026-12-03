package localization

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

var (
	commitID = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
	digest   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Source pins a repository blob. The live server only reads File and verifies its
// checksum. Only the staging command contacts Repository.
type Source struct {
	File       string `yaml:"file"`
	Repository string `yaml:"repository"`
	Commit     string `yaml:"commit"`
	Path       string `yaml:"path"`
	SHA256     string `yaml:"sha256"`
}

func (s Source) Validate() error {
	repo, err := url.Parse(s.Repository)
	if err != nil || repo.Scheme != "https" || repo.Hostname() == "" || repo.User != nil ||
		repo.RawQuery != "" || repo.Fragment != "" || repo.Path == "" {
		return fmt.Errorf("localization source requires an HTTPS Git repository URL")
	}
	if !commitID.MatchString(s.Commit) || !digest.MatchString(s.SHA256) {
		return fmt.Errorf("localization source requires a full commit ID and SHA-256")
	}
	if s.Path == "" || s.Path == "." || s.Path == ".." || path.IsAbs(s.Path) ||
		path.Clean(s.Path) != s.Path || strings.HasPrefix(s.Path, "../") ||
		strings.ContainsAny(s.Path, `:\`) || strings.IndexFunc(s.Path, unicode.IsControl) != -1 {
		return fmt.Errorf("localization source requires a repository-relative path")
	}
	if !filepath.IsAbs(s.File) {
		return fmt.Errorf("localization source requires an absolute local file")
	}
	return nil
}

func (s Source) verify(data []byte) (*Catalog, error) {
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != s.SHA256 {
		return nil, fmt.Errorf("localization catalog SHA-256 does not match the pinned source")
	}
	return Parse(data)
}

func (s Source) Load() (*Catalog, error) {
	data, err := os.ReadFile(s.File)
	if err != nil {
		return nil, err
	}
	return s.verify(data)
}

// Stage fetches just the pinned commit, extracts the catalog without checking
// out or running repository code, and replaces the local file only on success.
func (s Source) Stage(ctx context.Context) error {
	repository, err := os.MkdirTemp("", "relay-catalog-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(repository)
	git := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", repository}, args...)...)
		return cmd.Output()
	}
	format := "sha1"
	if len(s.Commit) == 64 {
		format = "sha256"
	}
	if _, err := git("init", "--bare", "--object-format="+format); err != nil {
		return fmt.Errorf("initialize catalog checkout: %w", err)
	}
	if _, err := git("fetch", "--depth=1", "--no-tags", s.Repository, s.Commit); err != nil {
		return fmt.Errorf("fetch catalog commit %s: %w", s.Commit, err)
	}
	data, err := git("show", s.Commit+":"+s.Path)
	if err != nil {
		return fmt.Errorf("extract catalog %s: %w", s.Path, err)
	}
	if _, err := s.verify(data); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.File), 0o755); err != nil {
		return err
	}
	destination, err := os.CreateTemp(filepath.Dir(s.File), ".catalog-*")
	if err != nil {
		return err
	}
	defer os.Remove(destination.Name())
	_, writeErr := destination.Write(data)
	closeErr := destination.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	// The catalog contains public message keys and text. The relay may run as a
	// different UID than the staging process.
	if err := os.Chmod(destination.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(destination.Name(), s.File)
}
