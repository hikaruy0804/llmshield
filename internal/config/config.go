package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const FileName = ".llmshield.json"

var DefaultIncludePatterns = []string{
	".env",
	".env.*",
	"*.pem",
	"*.key",
}

type Config struct {
	Includes []string `json:"includes"`
	Excludes []string `json:"excludes,omitempty"`
	StashDir string   `json:"stash_dir,omitempty"`
	LogDir   string   `json:"log_dir,omitempty"`
}

func Default() Config {
	return Config{
		Includes: append([]string(nil), DefaultIncludePatterns...),
		Excludes: []string{
			".git/*",
			".git/**",
		},
	}
}

func Load(root string) (Config, string, error) {
	path := filepath.Join(root, FileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, "", err
	}

	cfg := Default()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, "", fmt.Errorf("parse %s: %w", path, err)
	}
	if len(cfg.Includes) == 0 {
		cfg.Includes = append([]string(nil), DefaultIncludePatterns...)
	}
	return cfg, path, nil
}

func Save(path string, cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o600)
}

func ResolveStashDir(root string, cfg Config) (string, error) {
	if cfg.StashDir != "" {
		stash := cfg.StashDir
		if !filepath.IsAbs(stash) {
			stash = filepath.Join(root, stash)
		}
		stash, err := filepath.Abs(stash)
		if err != nil {
			return "", err
		}
		if isWithin(root, stash) || root == stash {
			return "", errors.New("stash_dir must be outside the working directory")
		}
		return stash, nil
	}

	// Keep the default stash outside the target workspace and in a stable user-level location.
	configRoot, err := os.UserConfigDir()
	if err != nil {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return "", err
		}
		configRoot = filepath.Join(home, ".config")
	}
	stash := filepath.Join(configRoot, "llmshield", "stash")
	stash, err = filepath.Abs(stash)
	if err != nil {
		return "", err
	}
	if isWithin(root, stash) || root == stash {
		return "", errors.New("default stash dir resolved inside the working directory")
	}
	return stash, nil
}

func ResolveLogDir(root string, cfg Config) (string, error) {
	if cfg.LogDir != "" {
		logDir := cfg.LogDir
		if !filepath.IsAbs(logDir) {
			logDir = filepath.Join(root, logDir)
		}
		logDir, err := filepath.Abs(logDir)
		if err != nil {
			return "", err
		}
		if isWithin(root, logDir) || root == logDir {
			return "", errors.New("log_dir must be outside the working directory")
		}
		return logDir, nil
	}

	configRoot, err := os.UserConfigDir()
	if err != nil {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return "", err
		}
		configRoot = filepath.Join(home, ".config")
	}
	logDir := filepath.Join(configRoot, "llmshield", "logs")
	logDir, err = filepath.Abs(logDir)
	if err != nil {
		return "", err
	}
	if isWithin(root, logDir) || root == logDir {
		return "", errors.New("default log dir resolved inside the working directory")
	}
	return logDir, nil
}

func isWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	if rel == "." {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
