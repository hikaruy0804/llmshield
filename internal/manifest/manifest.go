package manifest

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

const FileName = "manifest.json"

var ErrNotFound = errors.New("manifest not found")

type Entry struct {
	OriginalPath string      `json:"original_path"`
	StashedPath  string      `json:"stashed_path"`
	Mode         os.FileMode `json:"mode"`
	ModTime      time.Time   `json:"mod_time"`
}

// Manifest tracks the files moved for one workspace hide/show cycle.
type Manifest struct {
	Root      string    `json:"root"`
	CreatedAt time.Time `json:"created_at"`
	Entries   []Entry   `json:"entries"`
}

func Path(workspaceDir string) string {
	return filepath.Join(workspaceDir, FileName)
}

func Load(workspaceDir string) (Manifest, error) {
	data, err := os.ReadFile(Path(workspaceDir))
	if errors.Is(err, os.ErrNotExist) {
		return Manifest{}, ErrNotFound
	}
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func Save(workspaceDir string, m Manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(Path(workspaceDir), data, 0o600)
}

func Remove(workspaceDir string) error {
	err := os.Remove(Path(workspaceDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
