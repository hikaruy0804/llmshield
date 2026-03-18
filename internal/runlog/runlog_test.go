package runlog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hikaruy/llmshield/internal/config"
)

func TestAppendCreatesWorkspaceLogAndAppends(t *testing.T) {
	workspace := t.TempDir()
	logRoot := t.TempDir()
	cfg := config.Config{LogDir: logRoot}

	first := Entry{
		StartedAt: time.Unix(100, 0).UTC(),
		EndedAt:   time.Unix(101, 0).UTC(),
		Command:   []string{"llmshield", "scan", "--workspace", workspace},
	}
	if err := Append(workspace, cfg, first); err != nil {
		t.Fatalf("Append() first error = %v", err)
	}

	second := Entry{
		StartedAt: time.Unix(200, 0).UTC(),
		EndedAt:   time.Unix(201, 0).UTC(),
		Command:   []string{"llmshield", "show", "--workspace", workspace},
		Err:       os.ErrPermission,
	}
	if err := Append(workspace, cfg, second); err != nil {
		t.Fatalf("Append() second error = %v", err)
	}

	files, err := os.ReadDir(logRoot)
	if err != nil {
		t.Fatalf("os.ReadDir() error = %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("log files = %d, want 1", len(files))
	}

	path := filepath.Join(logRoot, files[0].Name())
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}
	body := string(data)
	if strings.Count(body, "workspace="+workspace) != 2 {
		t.Fatalf("log body missing workspace entries: %q", body)
	}
	if !strings.Contains(body, "status=success") {
		t.Fatalf("log body missing success status: %q", body)
	}
	if !strings.Contains(body, "status=error") {
		t.Fatalf("log body missing error status: %q", body)
	}
	if !strings.Contains(body, "command=\"llmshield\" \"scan\"") {
		t.Fatalf("log body missing command record: %q", body)
	}
	if !strings.Contains(body, "error=permission denied") {
		t.Fatalf("log body missing error message: %q", body)
	}
}

func TestAppendCreatesDifferentFilesPerWorkspace(t *testing.T) {
	root := t.TempDir()
	logRoot := t.TempDir()
	cfg := config.Config{LogDir: logRoot}

	workspaceA := filepath.Join(root, "proj-a")
	workspaceB := filepath.Join(root, "proj-b")
	if err := os.MkdirAll(workspaceA, 0o755); err != nil {
		t.Fatalf("os.MkdirAll() workspaceA error = %v", err)
	}
	if err := os.MkdirAll(workspaceB, 0o755); err != nil {
		t.Fatalf("os.MkdirAll() workspaceB error = %v", err)
	}

	entry := Entry{
		StartedAt: time.Unix(300, 0).UTC(),
		EndedAt:   time.Unix(301, 0).UTC(),
		Command:   []string{"llmshield", "status"},
	}
	if err := Append(workspaceA, cfg, entry); err != nil {
		t.Fatalf("Append() workspaceA error = %v", err)
	}
	if err := Append(workspaceB, cfg, entry); err != nil {
		t.Fatalf("Append() workspaceB error = %v", err)
	}

	files, err := os.ReadDir(logRoot)
	if err != nil {
		t.Fatalf("os.ReadDir() error = %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("log files = %d, want 2", len(files))
	}
}
