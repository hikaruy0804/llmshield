package cli

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/hikaruy/llmshield/internal/config"
	"github.com/hikaruy/llmshield/internal/manifest"
	"github.com/hikaruy/llmshield/internal/runlog"
	"github.com/hikaruy/llmshield/internal/vault"
)

func Run(args []string) error {
	startedAt := time.Now()
	if len(args) == 0 {
		return usageError()
	}

	var err error
	switch args[0] {
	case "init":
		err = runInit(args[1:])
	case "scan":
		err = runScan(args[1:])
	case "hide":
		err = runHide(args[1:])
	case "show":
		err = runShow(args[1:])
	case "status":
		err = runStatus(args[1:])
	case "run":
		err = runCommand(args[1:])
	default:
		err = usageError()
	}

	if root, ok := workspaceFromArgs(args[1:]); ok {
		cfg := config.Default()
		if loaded, _, loadErr := config.Load(root); loadErr == nil {
			cfg = loaded
		}
		if logErr := runlog.Append(root, cfg, runlog.Entry{
			StartedAt: startedAt,
			EndedAt:   time.Now(),
			Command:   append([]string{"llmshield"}, args...),
			Err:       err,
		}); logErr != nil {
			fmt.Fprintf(os.Stderr, "warning: failed to write log: %v\n", logErr)
		}
	}
	return err
}

func usageError() error {
	return errors.New("usage: llmshield <init|scan|hide|show|status|run> --workspace <path>")
}

func runInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	workspace := fs.String("workspace", "", "target workspace path")
	fromGitignore := fs.Bool("from-gitignore", false, "import non-comment entries from .gitignore as exclude patterns")
	if err := fs.Parse(args); err != nil {
		return err
	}

	root, err := resolveWorkspace(*workspace)
	if err != nil {
		return err
	}
	path := filepath.Join(root, config.FileName)
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	cfg := config.Default()
	if *fromGitignore {
		excludes, err := readGitignore(filepath.Join(root, ".gitignore"))
		if err != nil {
			return err
		}
		cfg.Excludes = append(cfg.Excludes, excludes...)
	}
	if err := config.Save(path, cfg); err != nil {
		return err
	}
	fmt.Printf("created %s\n", path)
	return nil
}

func runScan(args []string) error {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	workspace := fs.String("workspace", "", "target workspace path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root, cfg, err := loadConfig(*workspace)
	if err != nil {
		return err
	}
	result, err := vault.Scan(root, cfg)
	if err != nil {
		return err
	}
	if len(result.Matches) == 0 {
		fmt.Println("no sensitive files found")
		return nil
	}
	for _, path := range result.Matches {
		rel, _ := filepath.Rel(root, path)
		fmt.Println(rel)
	}
	fmt.Printf("total: %d\n", len(result.Matches))
	return nil
}

func runHide(args []string) error {
	fs := flag.NewFlagSet("hide", flag.ContinueOnError)
	workspace := fs.String("workspace", "", "target workspace path")
	dryRun := fs.Bool("dry-run", false, "print actions without moving files")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root, cfg, err := loadConfig(*workspace)
	if err != nil {
		return err
	}
	stashRoot, err := config.ResolveStashDir(root, cfg)
	if err != nil {
		return err
	}
	lock, err := vault.AcquireLock(stashRoot, root)
	if err != nil {
		return err
	}
	defer lock.Release()

	m, err := vault.Hide(root, cfg, vault.Options{DryRun: *dryRun})
	if err != nil {
		return err
	}
	printHideResult(root, m, *dryRun)
	return nil
}

func runShow(args []string) error {
	fs := flag.NewFlagSet("show", flag.ContinueOnError)
	workspace := fs.String("workspace", "", "target workspace path")
	dryRun := fs.Bool("dry-run", false, "print actions without restoring files")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root, cfg, err := loadConfig(*workspace)
	if err != nil {
		return err
	}
	stashRoot, err := config.ResolveStashDir(root, cfg)
	if err != nil {
		return err
	}
	lock, err := vault.AcquireLock(stashRoot, root)
	if err != nil {
		return err
	}
	defer lock.Release()

	m, err := vault.Show(root, cfg, vault.Options{DryRun: *dryRun})
	if err != nil {
		if errors.Is(err, manifest.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			fmt.Println("nothing to restore")
			return nil
		}
		return err
	}
	printShowResult(root, m, *dryRun)
	return nil
}

func runStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	workspace := fs.String("workspace", "", "target workspace path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root, cfg, err := loadConfig(*workspace)
	if err != nil {
		return err
	}
	hidden, m, err := vault.Status(root, cfg)
	if err != nil {
		return err
	}
	if !hidden {
		fmt.Println("status: visible")
		return nil
	}
	fmt.Println("status: hidden")
	fmt.Printf("files: %d\n", len(m.Entries))
	for _, entry := range m.Entries {
		rel, _ := filepath.Rel(root, entry.OriginalPath)
		fmt.Println(rel)
	}
	return nil
}

func runCommand(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	workspace := fs.String("workspace", "", "target workspace path")
	dryRun := fs.Bool("dry-run", false, "print actions without moving files")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cmdArgs := fs.Args()
	if len(cmdArgs) > 0 && cmdArgs[0] == "--" {
		cmdArgs = cmdArgs[1:]
	}
	if len(cmdArgs) == 0 {
		return errors.New("usage: llmshield run -- <command>")
	}

	root, cfg, err := loadConfig(*workspace)
	if err != nil {
		return err
	}
	stashRoot, err := config.ResolveStashDir(root, cfg)
	if err != nil {
		return err
	}
	lock, err := vault.AcquireLock(stashRoot, root)
	if err != nil {
		return err
	}
	defer lock.Release()

	m, err := vault.Hide(root, cfg, vault.Options{DryRun: *dryRun})
	if err != nil {
		return err
	}
	printHideResult(root, m, *dryRun)

	if *dryRun {
		fmt.Printf("would run: %s\n", strings.Join(cmdArgs, " "))
		printShowResult(root, m, true)
		return nil
	}

	// Run the wrapped command inside the target workspace even though llmshield is invoked elsewhere.
	cmd := exec.Command(cmdArgs[0], cmdArgs[1:]...)
	cmd.Dir = root
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		_, _ = vault.Show(root, cfg, vault.Options{})
		return err
	}

	sigCh := make(chan os.Signal, 8)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigCh)
	waitCh := make(chan error, 1)

	go func() {
		for sig := range sigCh {
			if cmd.Process != nil {
				// Forward terminal signals so the wrapped command can stop cleanly before restore.
				_ = syscall.Kill(-cmd.Process.Pid, sig.(syscall.Signal))
			}
		}
	}()

	go func() {
		waitCh <- cmd.Wait()
	}()

	runErr := <-waitCh
	restoreErr := restoreAndReport(root, cfg)
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			if restoreErr != nil {
				return fmt.Errorf("command failed: %w; restore failed: %v", exitErr, restoreErr)
			}
			return exitErr
		}
		if restoreErr != nil {
			return fmt.Errorf("command wait failed: %w; restore failed: %v", runErr, restoreErr)
		}
		return runErr
	}
	return restoreErr
}

func restoreAndReport(root string, cfg config.Config) error {
	m, err := vault.Show(root, cfg, vault.Options{})
	if err != nil {
		return err
	}
	printShowResult(root, m, false)
	return nil
}

func loadConfig(workspace string) (string, config.Config, error) {
	root, err := resolveWorkspace(workspace)
	if err != nil {
		return "", config.Config{}, err
	}
	cfg, _, err := config.Load(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", config.Config{}, fmt.Errorf("%s not found in %s; run `llmshield init --workspace %s` first", config.FileName, root, root)
		}
		return "", config.Config{}, err
	}
	return root, cfg, nil
}

func resolveWorkspace(workspace string) (string, error) {
	if strings.TrimSpace(workspace) == "" {
		return "", errors.New("--workspace is required")
	}
	// All commands operate on an explicit target workspace so they can run from another terminal.
	root, err := filepath.Abs(workspace)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("workspace is not a directory: %s", root)
	}
	return root, nil
}

func printHideResult(root string, m manifest.Manifest, dryRun bool) {
	if len(m.Entries) == 0 {
		fmt.Println("no sensitive files found")
		return
	}
	action := "hidden"
	if dryRun {
		action = "would hide"
	}
	for _, entry := range m.Entries {
		rel, _ := filepath.Rel(root, entry.OriginalPath)
		fmt.Printf("%s: %s\n", action, rel)
	}
	fmt.Printf("total: %d\n", len(m.Entries))
}

func printShowResult(root string, m manifest.Manifest, dryRun bool) {
	if len(m.Entries) == 0 {
		if dryRun {
			fmt.Println("nothing to restore")
			return
		}
		fmt.Println("restore complete: no files moved")
		return
	}
	action := "restored"
	if dryRun {
		action = "would restore"
	}
	for _, entry := range m.Entries {
		rel, _ := filepath.Rel(root, entry.OriginalPath)
		fmt.Printf("%s: %s\n", action, rel)
	}
	fmt.Printf("total: %d\n", len(m.Entries))
}

func readGitignore(path string) ([]string, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var patterns []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			continue
		}
		patterns = append(patterns, line)
	}
	return patterns, scanner.Err()
}

func workspaceFromArgs(args []string) (string, bool) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--workspace" || arg == "-workspace":
			if i+1 >= len(args) {
				return "", false
			}
			return normalizeWorkspace(args[i+1]), true
		case strings.HasPrefix(arg, "--workspace="):
			return normalizeWorkspace(strings.TrimPrefix(arg, "--workspace=")), true
		case strings.HasPrefix(arg, "-workspace="):
			return normalizeWorkspace(strings.TrimPrefix(arg, "-workspace=")), true
		}
	}
	return "", false
}

func normalizeWorkspace(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}
