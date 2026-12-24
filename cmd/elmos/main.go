// Package main is the entry point for the elmos CLI application.
// ELMOS (Embedded Linux on Multi-OS) builds Linux kernels, modules, root file
// systems and QEMU runs from macOS, Linux and Windows hosts.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/NguyenTrongPhuc552003/elmos/core/app"
	"github.com/NguyenTrongPhuc552003/elmos/core/config"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
)

func main() {
	// Initialize infrastructure
	exec := executor.NewShellExecutor()
	fs := filesystem.NewOSFileSystem()

	// Load configuration
	// A configuration that cannot be read is an error: running on
	// defaults would let the next save write over the user's file
	// (docs/developer/stabilization-20261217.md, S2)
	cfg, err := config.Load("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "elmos: %v\n", err)
		os.Exit(1)
	}

	// Create application with all dependencies wired
	application := app.New(exec, fs, cfg)

	// Build and execute root command. SIGINT and SIGTERM cancel the
	// context, so a running command (a download, QEMU, make) is stopped
	// with SIGTERM and waited for (A3-E9,
	// docs/developer/a3-minors-b-20261225.md).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	rootCmd := application.BuildRootCommand()
	err = rootCmd.ExecuteContext(ctx)
	stop()
	if err != nil {
		os.Exit(1)
	}
}
