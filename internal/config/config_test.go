package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveStashDir_DefaultOutsideWorkspace(t *testing.T) {
	root := t.TempDir()

	stashDir, err := ResolveStashDir(root, Default())
	if err != nil {
		t.Fatalf("ResolveStashDir() error = %v", err)
	}

	if stashDir == root {
		t.Fatalf("stashDir must not equal workspace root")
	}
	rel, err := filepath.Rel(root, stashDir)
	if err != nil {
		t.Fatalf("filepath.Rel() error = %v", err)
	}
	if rel == "." || rel == ".." || rel == "" {
		return
	}
	if len(rel) < 2 || rel[:2] != ".." {
		t.Fatalf("stashDir must be outside workspace, got rel=%q", rel)
	}
}

func TestResolveStashDir_RejectsPathInsideWorkspace(t *testing.T) {
	root := t.TempDir()
	cfg := Config{Includes: DefaultIncludePatterns, StashDir: ".stash"}

	if _, err := ResolveStashDir(root, cfg); err == nil {
		t.Fatal("ResolveStashDir() expected error for stash dir inside workspace")
	}
}

func TestLoadUsesDefaultIncludesWhenEmpty(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, FileName)
	if err := os.WriteFile(path, []byte("{\"includes\":[]}"), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	cfg, loadedPath, err := Load(root)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loadedPath != path {
		t.Fatalf("Load() path = %q, want %q", loadedPath, path)
	}
	if len(cfg.Includes) != len(DefaultIncludePatterns) {
		t.Fatalf("Load() includes len = %d, want %d", len(cfg.Includes), len(DefaultIncludePatterns))
	}
}

func TestResolveLogDir_DefaultOutsideWorkspace(t *testing.T) {
	root := t.TempDir()

	logDir, err := ResolveLogDir(root, Default())
	if err != nil {
		t.Fatalf("ResolveLogDir() error = %v", err)
	}

	if logDir == root {
		t.Fatalf("logDir must not equal workspace root")
	}
	rel, err := filepath.Rel(root, logDir)
	if err != nil {
		t.Fatalf("filepath.Rel() error = %v", err)
	}
	if rel == "." || rel == ".." || rel == "" {
		return
	}
	if len(rel) < 2 || rel[:2] != ".." {
		t.Fatalf("logDir must be outside workspace, got rel=%q", rel)
	}
}

func TestResolveLogDir_RejectsPathInsideWorkspace(t *testing.T) {
	root := t.TempDir()
	cfg := Config{Includes: DefaultIncludePatterns, LogDir: ".logs"}

	if _, err := ResolveLogDir(root, cfg); err == nil {
		t.Fatal("ResolveLogDir() expected error for log dir inside workspace")
	}
}
