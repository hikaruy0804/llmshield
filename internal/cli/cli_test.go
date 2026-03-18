package cli

import (
	"fmt"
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

func TestWorkspaceFromArgs(t *testing.T) {
	root := t.TempDir()

	got, ok := workspaceFromArgs([]string{"--workspace", root, "hide"})
	if !ok {
		t.Fatal("workspaceFromArgs() should detect --workspace")
	}
	if got != root {
		t.Fatalf("workspaceFromArgs() = %q, want %q", got, root)
	}

	got, ok = workspaceFromArgs([]string{"--workspace=" + root, "scan"})
	if !ok {
		t.Fatal("workspaceFromArgs() should detect --workspace=...")
	}
	if got != root {
		t.Fatalf("workspaceFromArgs() = %q, want %q", got, root)
	}
}

func TestWorkspaceFromArgsMissingValue(t *testing.T) {
	if _, ok := workspaceFromArgs([]string{"--workspace"}); ok {
		t.Fatal("workspaceFromArgs() should fail when value is missing")
	}
}

func TestRunWritesWorkspaceLog(t *testing.T) {
	root := t.TempDir()
	logRoot := t.TempDir()
	configPath := filepath.Join(root, ".llmshield.json")
	cfg := fmt.Sprintf("{\"includes\":[\".env\"],\"log_dir\":%q}\n", logRoot)
	if err := os.WriteFile(configPath, []byte(cfg), 0o600); err != nil {
		t.Fatalf("os.WriteFile() config error = %v", err)
	}

	if err := Run([]string{"scan", "--workspace", root}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	entries, err := os.ReadDir(logRoot)
	if err != nil {
		t.Fatalf("os.ReadDir() error = %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("log file count = %d, want 1", len(entries))
	}
	logPath := filepath.Join(logRoot, entries[0].Name())
	body, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("os.ReadFile() log error = %v", err)
	}
	text := string(body)
	if !strings.Contains(text, "command=\"llmshield\" \"scan\" \"--workspace\"") {
		t.Fatalf("log content missing command: %q", text)
	}
	if !strings.Contains(text, "status=success") {
		t.Fatalf("log content missing status: %q", text)
	}
}
