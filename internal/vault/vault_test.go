package vault

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/hikaruy/llmshield/internal/config"
	"github.com/hikaruy/llmshield/internal/manifest"
)

func TestScanMatchesIncludesAndExcludes(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, ".env"), "A=1\n")
	writeTestFile(t, filepath.Join(root, "nested", "server.key"), "secret\n")
	writeTestFile(t, filepath.Join(root, "nested", "ignore.key"), "ignored\n")
	writeTestFile(t, filepath.Join(root, "notes.txt"), "hello\n")

	cfg := config.Config{
		Includes: []string{".env", "*.key"},
		Excludes: []string{"nested/ignore.key"},
	}

	result, err := Scan(root, cfg)
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}

	var got []string
	for _, match := range result.Matches {
		rel, err := filepath.Rel(root, match)
		if err != nil {
			t.Fatalf("filepath.Rel() error = %v", err)
		}
		got = append(got, filepath.ToSlash(rel))
	}
	slices.Sort(got)

	want := []string{".env", "nested/server.key"}
	if !slices.Equal(got, want) {
		t.Fatalf("Scan() = %v, want %v", got, want)
	}
}

func TestHideShowRoundTrip(t *testing.T) {
	root := t.TempDir()
	stashRoot := t.TempDir()
	envPath := filepath.Join(root, ".env")
	keyPath := filepath.Join(root, "config", "server.key")
	writeTestFile(t, envPath, "TOKEN=123\n")
	writeTestFile(t, keyPath, "keydata\n")

	cfg := config.Config{
		Includes: []string{".env", "*.key"},
		StashDir: stashRoot,
	}

	hidden, err := Hide(root, cfg, Options{})
	if err != nil {
		t.Fatalf("Hide() error = %v", err)
	}
	if len(hidden.Entries) != 2 {
		t.Fatalf("Hide() entries = %d, want 2", len(hidden.Entries))
	}
	if _, err := os.Stat(envPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf(".env should be moved out of workspace, stat err = %v", err)
	}
	if _, err := manifest.Load(workspaceDir(stashRoot, root)); err != nil {
		t.Fatalf("manifest.Load() after hide error = %v", err)
	}

	shown, err := Show(root, cfg, Options{})
	if err != nil {
		t.Fatalf("Show() error = %v", err)
	}
	if len(shown.Entries) != 2 {
		t.Fatalf("Show() entries = %d, want 2", len(shown.Entries))
	}
	assertFileContent(t, envPath, "TOKEN=123\n")
	assertFileContent(t, keyPath, "keydata\n")
	if _, err := manifest.Load(workspaceDir(stashRoot, root)); !errors.Is(err, manifest.ErrNotFound) {
		t.Fatalf("manifest should be removed after show, err = %v", err)
	}
}

func TestHideDryRunDoesNotMoveFiles(t *testing.T) {
	root := t.TempDir()
	stashRoot := t.TempDir()
	envPath := filepath.Join(root, ".env")
	writeTestFile(t, envPath, "TOKEN=123\n")

	cfg := config.Config{
		Includes: []string{".env"},
		StashDir: stashRoot,
	}

	result, err := Hide(root, cfg, Options{DryRun: true})
	if err != nil {
		t.Fatalf("Hide() error = %v", err)
	}
	if len(result.Entries) != 1 {
		t.Fatalf("Hide() entries = %d, want 1", len(result.Entries))
	}
	assertFileContent(t, envPath, "TOKEN=123\n")
	if _, err := manifest.Load(workspaceDir(stashRoot, root)); !errors.Is(err, manifest.ErrNotFound) {
		t.Fatalf("manifest should not exist for dry-run, err = %v", err)
	}
}

func TestAcquireLockRejectsConcurrentUse(t *testing.T) {
	root := t.TempDir()
	stashRoot := t.TempDir()

	lock, err := AcquireLock(stashRoot, root)
	if err != nil {
		t.Fatalf("AcquireLock() first error = %v", err)
	}
	defer lock.Release()

	if _, err := AcquireLock(stashRoot, root); err == nil {
		t.Fatal("AcquireLock() second call expected error")
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("os.MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}
}

func assertFileContent(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}
	if string(data) != want {
		t.Fatalf("%s = %q, want %q", path, string(data), want)
	}
}
