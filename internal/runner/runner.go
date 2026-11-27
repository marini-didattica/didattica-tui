// Package runner launches typst, zathura, editors, shells and file managers.
package runner

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"didattica-tui/internal/config"
)

type watchProcess struct {
	key  string
	cmd  *exec.Cmd
	log  *os.File
	done chan struct{}
}

// Runner owns the single active typst watch process and detached launchers.
type Runner struct {
	cfg      config.Config
	root     string
	cacheDir string

	mu      sync.Mutex
	watcher *watchProcess
}

func New(cfg config.Config, root string) *Runner {
	cacheDir := cfg.CacheDir
	if !filepath.IsAbs(cacheDir) {
		cacheDir = filepath.Join(root, cacheDir)
	}
	return &Runner{
		cfg:      cfg,
		root:     root,
		cacheDir: filepath.Join(cacheDir, "entries"),
	}
}

// Prepared describes a compiled Typst entry point and its PDF.
type Prepared struct {
	Key   string
	Entry string
	PDF   string
}

// Prepare writes source, compiles it once, opens zathura, then starts a watch.
// Only one watch process is kept alive; switching entries stops the old one.
func (r *Runner) Prepare(key, source, entryName, pdfName string) (Prepared, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	dir := r.cachePath(key)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Prepared{}, fmt.Errorf("cache %s: %w", dir, err)
	}

	if entryName == "" {
		entryName = "entry.typ"
	}
	entry := filepath.Join(dir, entryName)
	pdf := filepath.Join(dir, pdfName)

	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		return Prepared{}, fmt.Errorf("scrivo %s: %w", entry, err)
	}

	if err := r.compile(entry, pdf); err != nil {
		return Prepared{}, err
	}

	if err := r.openZathura(pdf); err != nil {
		return Prepared{}, err
	}

	r.stopWatcherLocked()
	if err := r.startWatcher(key, entry, pdf, dir); err != nil {
		return Prepared{}, err
	}

	return Prepared{Key: key, Entry: entry, PDF: pdf}, nil
}

func (r *Runner) compile(entry, pdf string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	parts := commandParts(r.cfg.Typst)
	cmd := exec.CommandContext(ctx, parts[0], append(
		parts[1:],
		"compile", "--root", r.root, entry, pdf,
	)...)
	cmd.Dir = r.root
	output, err := cmd.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("typst compile: %s", message)
	}
	return nil
}

func (r *Runner) startWatcher(key, entry, pdf, dir string) error {
	logFile, err := os.Create(filepath.Join(dir, "typst-watch.log"))
	if err != nil {
		return fmt.Errorf("log typst: %w", err)
	}

	parts := commandParts(r.cfg.Typst)
	cmd := exec.Command(parts[0], append(parts[1:], "watch", "--root", r.root, entry, pdf)...)
	cmd.Dir = r.root
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return fmt.Errorf("typst watch: %w", err)
	}

	watcher := &watchProcess{key: key, cmd: cmd, log: logFile, done: make(chan struct{})}
	r.watcher = watcher
	go func() {
		_ = cmd.Wait()
		_ = logFile.Close()
		close(watcher.done)
	}()
	return nil
}

func (r *Runner) stopWatcherLocked() {
	watcher := r.watcher
	if watcher == nil {
		return
	}
	r.watcher = nil

	if watcher.cmd.Process != nil {
		_ = syscall.Kill(-watcher.cmd.Process.Pid, syscall.SIGTERM)
		select {
		case <-watcher.done:
		case <-time.After(2 * time.Second):
			_ = syscall.Kill(-watcher.cmd.Process.Pid, syscall.SIGKILL)
			select {
			case <-watcher.done:
			case <-time.After(time.Second):
			}
		}
	}
}

// Close stops the active watcher. Zathura windows are intentionally left open.
func (r *Runner) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopWatcherLocked()
}

func (r *Runner) openZathura(pdf string) error {
	parts := commandParts(r.cfg.Zathura)
	cmd := exec.Command(parts[0], append(parts[1:], pdf)...)
	cmd.Dir = r.root
	return StartDetached(cmd)
}

// EditorCommand returns the nvim command for one file.
func (r *Runner) EditorCommand(path string) *exec.Cmd {
	parts := commandParts(r.cfg.Editor)
	cmd := exec.Command(parts[0], append(parts[1:], path)...)
	cmd.Dir = r.root
	return cmd
}

// ShellSpec is either an interactive command (run through tea.ExecProcess) or
// a detached terminal window.
type ShellSpec struct {
	Command     *exec.Cmd
	Interactive bool
}

// Shell returns the `gt` command for a directory.
func (r *Runner) Shell(dir string) (ShellSpec, error) {
	if r.cfg.Terminal.Mode == config.TerminalWindow {
		parts := commandParts(r.cfg.Terminal.Command)
		if len(parts) == 0 {
			return ShellSpec{}, fmt.Errorf(
				"terminal.mode = \"window\" ma terminal.command è vuoto",
			)
		}
		cmd := exec.Command(parts[0], parts[1:]...)
		cmd.Dir = dir
		return ShellSpec{Command: cmd, Interactive: false}, nil
	}

	parts := commandParts(r.cfg.Shell)
	if len(parts) == 0 {
		parts = []string{"/bin/sh"}
	}
	cmd := exec.Command(parts[0], parts[1:]...)
	cmd.Dir = dir
	return ShellSpec{Command: cmd, Interactive: true}, nil
}

// ExplorerCommand returns the `gx` command for a directory.
func (r *Runner) ExplorerCommand(dir string) *exec.Cmd {
	parts := commandParts(r.cfg.Explorer)
	if len(parts) == 0 {
		parts = []string{"xdg-open"}
	}
	cmd := exec.Command(parts[0], append(parts[1:], dir)...)
	cmd.Dir = dir
	return cmd
}

// StartDetached starts cmd in its own session with stdio sent to /dev/null.
func StartDetached(cmd *exec.Cmd) error {
	devnull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err == nil {
		cmd.Stdin = devnull
		cmd.Stdout = devnull
		cmd.Stderr = devnull
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		if devnull != nil {
			_ = devnull.Close()
		}
		return err
	}

	go func() {
		_ = cmd.Wait()
		if devnull != nil {
			_ = devnull.Close()
		}
	}()
	return nil
}

func (r *Runner) cachePath(key string) string {
	parts := strings.Split(key, "/")
	safe := make([]string, 0, len(parts))
	for _, part := range parts {
		safe = append(safe, safeSegment(part))
	}
	return filepath.Join(r.cacheDir, filepath.Join(safe...))
}

func safeSegment(value string) string {
	value = strings.ReplaceAll(value, "/", "_")
	value = strings.ReplaceAll(value, "\\", "_")
	if value == "" || value == "." || value == ".." {
		return "_"
	}
	return value
}

func commandParts(value string) []string {
	parts := config.SplitCommand(value)
	if len(parts) == 0 {
		return []string{""}
	}
	return parts
}
