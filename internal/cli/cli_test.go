package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReadGitignoreSkipsCommentsAndNegations(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".gitignore")
	content := "# comment\n.env\n\n!.env.example\nsecret/*.pem\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	got, err := readGitignore(path)
	if err != nil {
		t.Fatalf("readGitignore() error = %v", err)
	}

	want := []string{".env", "secret/*.pem"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("readGitignore() = %v, want %v", got, want)
	}
}

func TestReadGitignoreMissingFileReturnsNil(t *testing.T) {
	got, err := readGitignore(filepath.Join(t.TempDir(), ".gitignore"))
	if err != nil {
		t.Fatalf("readGitignore() error = %v", err)
	}
	if got != nil {
		t.Fatalf("readGitignore() = %v, want nil", got)
	}
}

func TestResolveWorkspaceRequiresPath(t *testing.T) {
	_, err := resolveWorkspace("")
	if err == nil {
		t.Fatal("resolveWorkspace() expected error")
	}
}

func TestResolveWorkspaceRejectsFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "file.txt")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	_, err := resolveWorkspace(path)
	if err == nil {
		t.Fatal("resolveWorkspace() expected error")
	}
}

func TestLoadConfigUsesWorkspaceFlag(t *testing.T) {
	root := t.TempDir()
	configPath := filepath.Join(root, ".llmshield.json")
	if err := os.WriteFile(configPath, []byte("{\"includes\":[\".env\"]}\n"), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	workspace, cfg, err := loadConfig(root)
	if err != nil {
		t.Fatalf("loadConfig() error = %v", err)
	}
	if workspace != root {
		t.Fatalf("loadConfig() workspace = %q, want %q", workspace, root)
	}
	if !reflect.DeepEqual(cfg.Includes, []string{".env"}) {
		t.Fatalf("loadConfig() includes = %v, want [.env]", cfg.Includes)
	}
}

func TestLoadConfigMissingFileReturnsHelpfulError(t *testing.T) {
	root := t.TempDir()

	_, _, err := loadConfig(root)
	if err == nil {
		t.Fatal("loadConfig() expected error")
	}
	if !strings.Contains(err.Error(), ".llmshield.json not found") {
		t.Fatalf("loadConfig() error = %q, want helpful message", err.Error())
	}
}
