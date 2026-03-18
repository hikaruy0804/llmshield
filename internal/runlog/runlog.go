package runlog

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hikaruy/llmshield/internal/config"
)

type Entry struct {
	StartedAt time.Time
	EndedAt   time.Time
	Command   []string
	Err       error
}

func Append(workspace string, cfg config.Config, entry Entry) error {
	logRoot, err := config.ResolveLogDir(workspace, cfg)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(logRoot, 0o700); err != nil {
		return err
	}
	logPath := workspaceLogPath(logRoot, workspace)
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()

	status := "success"
	result := "ok"
	errMsg := ""
	if entry.Err != nil {
		status = "error"
		result = "failed"
		errMsg = sanitizeOneLine(entry.Err.Error())
	}
	duration := entry.EndedAt.Sub(entry.StartedAt)
	record := fmt.Sprintf(
		"[%s] status=%s\nworkspace=%s\nstarted_at=%s\nended_at=%s\nduration_ms=%d\ncommand=%s\nresult=%s\nerror=%s\n---\n",
		entry.EndedAt.Format(time.RFC3339),
		status,
		workspace,
		entry.StartedAt.Format(time.RFC3339),
		entry.EndedAt.Format(time.RFC3339),
		duration.Milliseconds(),
		quoteArgs(entry.Command),
		result,
		errMsg,
	)
	_, err = file.WriteString(record)
	return err
}

func workspaceLogPath(logRoot, workspace string) string {
	sum := sha256.Sum256([]byte(workspace))
	base := sanitizeName(filepath.Base(workspace))
	if base == "" || base == "." || base == string(filepath.Separator) {
		base = "workspace"
	}
	return filepath.Join(logRoot, fmt.Sprintf("%s-%s.log", base, hex.EncodeToString(sum[:8])))
}

func quoteArgs(args []string) string {
	if len(args) == 0 {
		return ""
	}
	quoted := make([]string, 0, len(args))
	for _, arg := range args {
		quoted = append(quoted, strconv.Quote(arg))
	}
	return strings.Join(quoted, " ")
}

func sanitizeOneLine(s string) string {
	s = strings.ReplaceAll(s, "\r", "\\r")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return s
}

func sanitizeName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_' || r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}
