// Package executor provides abstractions for executing shell commands.
package executor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// resolveInEnv finds cmd in the PATH carried by env, when env sets one.
// os/exec looks a bare name up in the PATH of the elmos process itself, so
// a tool prepended to the child PATH (for example GNU make from Homebrew)
// would otherwise be ignored in favour of the system one.
func resolveInEnv(cmd string, env []string) string {
	if strings.ContainsRune(cmd, os.PathSeparator) {
		return cmd
	}
	path := ""
	for _, e := range env {
		if strings.HasPrefix(e, "PATH=") {
			path = e[len("PATH="):] // the last PATH wins, as in the child
		}
	}
	if path == "" {
		return cmd
	}
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, cmd)
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() && fi.Mode()&0111 != 0 {
			return cand
		}
	}
	return cmd
}

// ShellExecutor implements Executor using os/exec.
type ShellExecutor struct {
	// Stdout is the writer for command stdout. Defaults to os.Stdout.
	Stdout *os.File
	// Stderr is the writer for command stderr. Defaults to os.Stderr.
	Stderr *os.File
	// Stdin is the reader for command stdin. Defaults to os.Stdin.
	Stdin *os.File
}

// NewShellExecutor creates a new ShellExecutor with default stdio.
func NewShellExecutor() *ShellExecutor {
	return &ShellExecutor{
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Stdin:  os.Stdin,
	}
}

// Run executes a command and waits for it to complete.
func (e *ShellExecutor) Run(ctx context.Context, cmd string, args ...string) error {
	return e.RunWithEnvInDir(ctx, nil, "", cmd, args...)
}

// RunWithEnv executes a command with custom environment variables.
func (e *ShellExecutor) RunWithEnv(ctx context.Context, env []string, cmd string, args ...string) error {
	return e.RunWithEnvInDir(ctx, env, "", cmd, args...)
}

// RunInDir executes a command in a specific working directory.
func (e *ShellExecutor) RunInDir(ctx context.Context, dir string, cmd string, args ...string) error {
	return e.RunWithEnvInDir(ctx, nil, dir, cmd, args...)
}

// RunWithEnvInDir executes a command with custom environment in a specific directory.
func (e *ShellExecutor) RunWithEnvInDir(ctx context.Context, env []string, dir string, cmd string, args ...string) error {
	c := command(ctx, resolveInEnv(cmd, env), args...)
	c.Stdout = e.Stdout
	c.Stderr = e.Stderr
	c.Stdin = e.Stdin

	if dir != "" {
		c.Dir = dir
	}

	if len(env) > 0 {
		// Merge custom env with current environment
		c.Env = append(os.Environ(), env...)
	}

	return c.Run()
}

// Output executes a command and returns its stdout.
func (e *ShellExecutor) Output(ctx context.Context, cmd string, args ...string) ([]byte, error) {
	return e.OutputWithEnv(ctx, nil, cmd, args...)
}

// OutputWithEnv executes a command with custom environment and returns its stdout.
func (e *ShellExecutor) OutputWithEnv(ctx context.Context, env []string, cmd string, args ...string) ([]byte, error) {
	c := command(ctx, resolveInEnv(cmd, env), args...)
	if len(env) > 0 {
		// Merge custom env with current environment
		c.Env = append(os.Environ(), env...)
	}
	return c.Output()
}

// RunWithEnvSilent executes a command with custom environment, suppressing stderr.
func (e *ShellExecutor) RunWithEnvSilent(ctx context.Context, env []string, cmd string, args ...string) error {
	c := command(ctx, resolveInEnv(cmd, env), args...)
	c.Stdout = e.Stdout
	c.Stderr = nil // Suppress stderr
	c.Stdin = e.Stdin

	if len(env) > 0 {
		c.Env = append(os.Environ(), env...)
	}

	return c.Run()
}

// LookPath searches for an executable in the system PATH.
func (e *ShellExecutor) LookPath(cmd string) (string, error) {
	return exec.LookPath(cmd)
}

// Exec replaces the current process with the specified command.
func (e *ShellExecutor) Exec(cmd string, args []string, env []string) error {
	return syscall.Exec(cmd, args, env)
}

// command is exec.CommandContext with a gentler stop: a cancelled command
// gets SIGTERM, and SIGKILL only if it is still running 5 s later. Go's
// default, SIGKILL at once, left QEMU no chance to restore the terminal
// (A3-E9, docs/developer/a3-minors-b-20261225.md). Windows has no SIGTERM:
// the process is killed there.
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, name, args...)
	c.Cancel = func() error {
		if runtime.GOOS == "windows" {
			return c.Process.Kill()
		}
		return c.Process.Signal(syscall.SIGTERM)
	}
	c.WaitDelay = 5 * time.Second
	return c
}

// Ensure ShellExecutor implements Executor.
var _ Executor = (*ShellExecutor)(nil)
