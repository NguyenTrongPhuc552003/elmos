// Package app provides the CLI application layer for elmos.
package app

import (
	"errors"
	"os"

	"github.com/spf13/cobra"

	"github.com/NguyenTrongPhuc552003/elmos/core/app/commands"
	"github.com/NguyenTrongPhuc552003/elmos/core/app/version"
	"github.com/NguyenTrongPhuc552003/elmos/core/config"
	elcontext "github.com/NguyenTrongPhuc552003/elmos/core/context"
	"github.com/NguyenTrongPhuc552003/elmos/core/domain/builder"
	"github.com/NguyenTrongPhuc552003/elmos/core/domain/doctor"
	"github.com/NguyenTrongPhuc552003/elmos/core/domain/emulator"
	"github.com/NguyenTrongPhuc552003/elmos/core/domain/patch"
	"github.com/NguyenTrongPhuc552003/elmos/core/domain/rootfs"
	"github.com/NguyenTrongPhuc552003/elmos/core/domain/toolchain"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
	"github.com/NguyenTrongPhuc552003/elmos/core/ui"
)

// App holds all the application dependencies.
type App struct {
	Exec             executor.Executor
	FS               filesystem.FileSystem
	Config           *config.Config
	Context          *elcontext.Context
	KernelBuilder    *builder.KernelBuilder
	ModuleBuilder    *builder.ModuleBuilder
	AppBuilder       *builder.AppBuilder
	QEMURunner       *emulator.QEMURunner
	HealthChecker    *doctor.HealthChecker
	AutoFixer        *doctor.AutoFixer
	RootfsCreator    *rootfs.Creator
	PatchManager     *patch.Manager
	ToolchainManager *toolchain.Manager
	Printer          *ui.Printer
	Verbose          bool
	ConfigFile       string
	// LoadErr is the default configuration's load error; commands other
	// than version, help and completion return it unless -c names another
	// file (A3-E11, docs/developer/a3-minors-a-20261225.md).
	LoadErr error
}

// New creates a new App with all dependencies wired up.
func New(exec executor.Executor, fs filesystem.FileSystem, cfg *config.Config) *App {
	ctx := elcontext.New(cfg, exec, fs)
	printer := ui.NewPrinter()
	tm := toolchain.NewManager(exec, fs, cfg, printer)

	return &App{
		Exec:             exec,
		FS:               fs,
		Config:           cfg,
		Context:          ctx,
		KernelBuilder:    builder.NewKernelBuilder(exec, fs, cfg, ctx, tm),
		ModuleBuilder:    builder.NewModuleBuilder(exec, fs, cfg, ctx, tm),
		AppBuilder:       builder.NewAppBuilder(exec, fs, cfg, ctx, tm),
		QEMURunner:       emulator.NewQEMURunner(exec, fs, cfg, ctx),
		HealthChecker:    doctor.NewHealthChecker(exec, fs, cfg, tm),
		AutoFixer:        doctor.NewAutoFixer(fs, cfg),
		RootfsCreator:    rootfs.NewCreator(exec, fs, cfg),
		PatchManager:     patch.NewManager(exec, fs, cfg),
		ToolchainManager: tm,
		Printer:          printer,
	}
}

// BuildRootCommand builds the root cobra command with all subcommands.
func (a *App) BuildRootCommand() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "elmos",
		Short: "Embedded Linux on Multi-OS - kernels, modules, root file systems and QEMU",
		Long: `ELMOS (Embedded Linux on Multi-OS) builds Linux kernels, modules, root file
systems and QEMU runs from the laptop you already have (macOS today; Linux and
Windows hosts in progress).

Common workflow:
  elmos init              # Initialize workspace
  elmos doctor            # Check dependencies
  elmos kernel config     # Configure kernel
  elmos kernel build      # Build kernel
  elmos qemu run          # Test in QEMU
  elmos tui               # Launch interactive TUI`,
		Version: version.Get().String(),
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			// Arguments are valid by now: a later failure is a runtime
			// error, and the full usage text would only bury it (audit E8).
			cmd.SilenceUsage = true
			// Reload config if custom path is provided
			if a.ConfigFile != "" {
				newCfg, err := config.Load(a.ConfigFile)
				if err != nil {
					if cmd.Name() != "init" || !errors.Is(err, os.ErrNotExist) {
						return err
					}
					// An explicit init may create a new config at the requested path.
					newCfg.ConfigFile = a.ConfigFile
				}
				// update the struct contents so pointers passed to builders remain valid
				*a.Config = *newCfg
				a.LoadErr = nil
			}
			if a.LoadErr != nil && !needsNoConfig(cmd) {
				return a.LoadErr
			}
			if cmd.Name() == "version" || cmd.Name() == "help" || cmd.Name() == "completion" || cmd.Name() == "tui" || cmd.Name() == "init" {
				return nil
			}
			a.Context.Verbose = a.Verbose
			return nil
		},
	}

	rootCmd.PersistentFlags().BoolVarP(&a.Verbose, "verbose", "e", false, "enable verbose output")
	rootCmd.PersistentFlags().StringVarP(&a.ConfigFile, "config", "c", "", "config file (default is elmos.yaml)")

	// Create command context and register all commands
	cmdCtx := &commands.Context{
		Exec:             a.Exec,
		FS:               a.FS,
		Config:           a.Config,
		AppContext:       a.Context,
		KernelBuilder:    a.KernelBuilder,
		ModuleBuilder:    a.ModuleBuilder,
		AppBuilder:       a.AppBuilder,
		QEMURunner:       a.QEMURunner,
		HealthChecker:    a.HealthChecker,
		AutoFixer:        a.AutoFixer,
		RootfsCreator:    a.RootfsCreator,
		PatchManager:     a.PatchManager,
		ToolchainManager: a.ToolchainManager,
		Printer:          a.Printer,
		Verbose:          &a.Verbose,
		ConfigFile:       &a.ConfigFile,
	}

	commands.Register(cmdCtx, rootCmd)

	// Apply custom styled help output
	ui.SetCustomUsageFunc(rootCmd)

	return rootCmd
}

// needsNoConfig reports whether cmd runs without a configuration: version,
// help and completion (and completion's subcommands).
func needsNoConfig(cmd *cobra.Command) bool {
	for c := cmd; c != nil; c = c.Parent() {
		switch c.Name() {
		case "version", "help", "completion", "__complete":
			return true
		}
	}
	return false
}
