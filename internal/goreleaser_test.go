// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Paul Buetow

package internal

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getcwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find go.mod walking up from cwd")
		}
		dir = parent
	}
}

var goreleaserConfigNames = []string{
	".goreleaser.yaml",
	".goreleaser.yml",
	"goreleaser.yaml",
	"goreleaser.yml",
	".gireleaser.yaml",
	".gireleaser.yml",
	filepath.Join(".config", "goreleaser.yaml"),
	filepath.Join(".config", "goreleaser.yml"),
}

// goreleaserPurgeProblems returns human-readable problems for a repo root
// that still has GoReleaser support.
func goreleaserPurgeProblems(root string) ([]string, error) {
	var problems []string
	for _, name := range goreleaserConfigNames {
		path := filepath.Join(root, name)
		_, err := os.Stat(path)
		if err == nil {
			problems = append(problems, name+" must not exist")
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}

	magefile, err := os.ReadFile(filepath.Join(root, "Magefile.go"))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	} else {
		text := string(magefile)
		lower := strings.ToLower(text)
		if strings.Contains(lower, "goreleaser") {
			problems = append(problems, "Magefile.go mentions goreleaser")
		}
		if strings.Contains(text, "func Release") {
			problems = append(problems, "Magefile.go still defines Release")
		}
	}

	for _, rel := range []string{"README.md"} {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, err
		}
		if strings.Contains(strings.ToLower(string(data)), "goreleaser") {
			problems = append(problems, rel+" mentions goreleaser")
		}
	}

	docsDir := filepath.Join(root, "docs")
	walkErr := filepath.WalkDir(docsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(strings.ToLower(string(data)), "goreleaser") {
			rel, _ := filepath.Rel(root, path)
			problems = append(problems, rel+" mentions goreleaser")
		}
		return nil
	})
	if walkErr != nil && !errors.Is(walkErr, fs.ErrNotExist) {
		return nil, walkErr
	}

	return problems, nil
}

func TestNoGoreleaserConfig(t *testing.T) {
	problems, err := goreleaserPurgeProblems(repoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Error(p)
	}
}

func TestGoreleaserPurgeProblemsDetectsLeftovers(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Magefile.go"), []byte("func Release() error {\n\treturn sh.RunV(\"goreleaser\", \"release\")\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("Use GoReleaser to ship.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".goreleaser.yml"), []byte("version: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "release.md"), []byte("goreleaser notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, err := goreleaserPurgeProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	wantSubstrs := []string{
		".goreleaser.yml must not exist",
		"Magefile.go mentions goreleaser",
		"Magefile.go still defines Release",
		"README.md mentions goreleaser",
		"docs/release.md mentions goreleaser",
	}
	joined := strings.Join(problems, "\n")
	for _, want := range wantSubstrs {
		if !strings.Contains(joined, want) {
			t.Errorf("expected problem containing %q; got:\n%s", want, joined)
		}
	}
	if len(problems) == 0 {
		t.Fatal("expected problems for planted leftovers; got none")
	}
}
