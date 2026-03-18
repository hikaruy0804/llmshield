package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/hikaruy/llmshield/internal/config"
	"github.com/hikaruy/llmshield/internal/manifest"
)

type Options struct {
	DryRun bool
}

type ScanResult struct {
	Matches []string
}

type Lock struct {
	path string
}

func workspaceDir(stashRoot, root string) string {
	sum := sha256.Sum256([]byte(root))
	base := filepath.Base(root)
	base = sanitizeName(base)
	if base == "" || base == "." || base == string(filepath.Separator) {
		base = "workspace"
	}
	// Combine a readable workspace name with a short hash so different roots do not collide.
	return filepath.Join(stashRoot, fmt.Sprintf("%s-%s", base, hex.EncodeToString(sum[:8])))
}

func AcquireLock(stashRoot, root string) (*Lock, error) {
	dir := workspaceDir(stashRoot, root)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(dir, ".lock")
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("workspace is locked: %s", lockPath)
		}
		return nil, err
	}
	_ = file.Close()
	return &Lock{path: lockPath}, nil
}

func (l *Lock) Release() error {
	if l == nil {
		return nil
	}
	err := os.Remove(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func Scan(root string, cfg config.Config) (ScanResult, error) {
	var matches []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == ".git" || rel == ".git/" {
				return filepath.SkipDir
			}
			return nil
		}
		if matched(rel, cfg.Includes) && !matched(rel, cfg.Excludes) {
			matches = append(matches, path)
		}
		return nil
	})
	if err != nil {
		return ScanResult{}, err
	}
	return ScanResult{Matches: matches}, nil
}

func Hide(root string, cfg config.Config, opts Options) (manifest.Manifest, error) {
	stashRoot, err := config.ResolveStashDir(root, cfg)
	if err != nil {
		return manifest.Manifest{}, err
	}
	scan, err := Scan(root, cfg)
	if err != nil {
		return manifest.Manifest{}, err
	}
	workDir := workspaceDir(stashRoot, root)
	m := manifest.Manifest{
		Root:      root,
		CreatedAt: time.Now(),
		Entries:   make([]manifest.Entry, 0, len(scan.Matches)),
	}
	if !opts.DryRun {
		// Refuse to hide twice for the same workspace while a manifest still exists.
		if _, err := manifest.Load(workDir); err == nil {
			return manifest.Manifest{}, errors.New("sensitive files are already hidden")
		} else if !errors.Is(err, manifest.ErrNotFound) {
			return manifest.Manifest{}, err
		}
	}

	for _, path := range scan.Matches {
		info, err := os.Lstat(path)
		if err != nil {
			return manifest.Manifest{}, err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return manifest.Manifest{}, err
		}
		stashedPath := filepath.Join(workDir, "files", rel)
		entry := manifest.Entry{
			OriginalPath: path,
			StashedPath:  stashedPath,
			Mode:         info.Mode(),
			ModTime:      info.ModTime(),
		}
		m.Entries = append(m.Entries, entry)
		if opts.DryRun {
			continue
		}
		// Preserve the original relative layout under the stash directory.
		if err := os.MkdirAll(filepath.Dir(stashedPath), 0o700); err != nil {
			return manifest.Manifest{}, err
		}
		if err := moveFile(path, stashedPath, info); err != nil {
			return manifest.Manifest{}, err
		}
	}

	if !opts.DryRun && len(m.Entries) > 0 {
		if err := manifest.Save(workDir, m); err != nil {
			return manifest.Manifest{}, err
		}
	}
	return m, nil
}

func Show(root string, cfg config.Config, opts Options) (manifest.Manifest, error) {
	stashRoot, err := config.ResolveStashDir(root, cfg)
	if err != nil {
		return manifest.Manifest{}, err
	}
	workDir := workspaceDir(stashRoot, root)
	m, err := manifest.Load(workDir)
	if err != nil {
		return manifest.Manifest{}, err
	}

	for i := len(m.Entries) - 1; i >= 0; i-- {
		entry := m.Entries[i]
		if opts.DryRun {
			continue
		}
		// Restore in reverse order to avoid path conflicts if nested files are involved.
		if err := os.MkdirAll(filepath.Dir(entry.OriginalPath), 0o700); err != nil {
			return manifest.Manifest{}, err
		}
		info, err := os.Lstat(entry.StashedPath)
		if err != nil {
			return manifest.Manifest{}, err
		}
		if err := moveFile(entry.StashedPath, entry.OriginalPath, info); err != nil {
			return manifest.Manifest{}, err
		}
		_ = os.Chmod(entry.OriginalPath, entry.Mode)
		_ = os.Chtimes(entry.OriginalPath, time.Now(), entry.ModTime)
	}

	if !opts.DryRun {
		if err := manifest.Remove(workDir); err != nil {
			return manifest.Manifest{}, err
		}
	}
	return m, nil
}

func Status(root string, cfg config.Config) (bool, manifest.Manifest, error) {
	stashRoot, err := config.ResolveStashDir(root, cfg)
	if err != nil {
		return false, manifest.Manifest{}, err
	}
	workDir := workspaceDir(stashRoot, root)
	m, err := manifest.Load(workDir)
	if errors.Is(err, manifest.ErrNotFound) {
		return false, manifest.Manifest{}, nil
	}
	if err != nil {
		return false, manifest.Manifest{}, err
	}
	return true, m, nil
}

func matched(rel string, patterns []string) bool {
	base := filepath.Base(rel)
	for _, p := range patterns {
		if p == "" {
			continue
		}
		p = filepath.ToSlash(p)
		if ok, _ := filepath.Match(p, base); ok {
			return true
		}
		if ok, _ := filepath.Match(p, rel); ok {
			return true
		}
		if strings.HasSuffix(p, "/**") {
			prefix := strings.TrimSuffix(p, "/**")
			if rel == prefix || strings.HasPrefix(rel, prefix+"/") {
				return true
			}
		}
		if strings.HasSuffix(p, "/*") {
			prefix := strings.TrimSuffix(p, "/*")
			if dir := filepath.ToSlash(filepath.Dir(rel)); dir == prefix {
				return true
			}
		}
	}
	return false
}

func moveFile(src, dst string, info fs.FileInfo) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	} else if !errors.Is(err, syscall.EXDEV) {
		return err
	}

	// Fall back to copy+remove when the stash lives on another filesystem.
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := os.Chtimes(dst, time.Now(), info.ModTime()); err != nil {
		return err
	}
	return os.Remove(src)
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
