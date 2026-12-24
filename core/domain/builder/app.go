// Package builder provides kernel and module build orchestration for elmos.
package builder

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"text/template"

	"github.com/NguyenTrongPhuc552003/elmos/assets"
	elconfig "github.com/NguyenTrongPhuc552003/elmos/core/config"
	elcontext "github.com/NguyenTrongPhuc552003/elmos/core/context"
	"github.com/NguyenTrongPhuc552003/elmos/core/domain/toolchain"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
)

// AppInfo contains information about a userspace application.
type AppInfo struct {
	Name  string
	Path  string
	Built bool
}

// AppBuilder orchestrates userspace application build operations.
type AppBuilder struct {
	exec executor.Executor
	fs   filesystem.FileSystem
	cfg  *elconfig.Config
	ctx  *elcontext.Context
	tm   *toolchain.Manager
}

// NewAppBuilder creates a new AppBuilder with the given dependencies.
func NewAppBuilder(exec executor.Executor, fs filesystem.FileSystem, cfg *elconfig.Config, ctx *elcontext.Context, tm *toolchain.Manager) *AppBuilder {
	return &AppBuilder{
		exec: exec,
		fs:   fs,
		cfg:  cfg,
		ctx:  ctx,
		tm:   tm,
	}
}

// Build builds one or all userspace applications.
func (a *AppBuilder) Build(ctx context.Context, name string) error {
	apps, err := a.GetApps(name)
	if err != nil {
		return err
	}

	if len(apps) == 0 {
		return nil
	}

	// Get environment with correct toolchain
	env, crossCompile, err := getToolchainEnv(a.ctx, a.cfg, a.tm, a.fs, a.cfg.Build.Arch)
	if err != nil {
		return fmt.Errorf("failed to configure toolchain environment: %w", err)
	}

	compiler, err := a.getCrossCompiler(crossCompile)
	if err != nil {
		return err
	}

	for _, app := range apps {
		if err := a.buildApp(ctx, app, compiler, env); err != nil {
			return err
		}
	}

	return nil
}

// buildApp builds a single application.
func (a *AppBuilder) buildApp(ctx context.Context, app AppInfo, compiler string, env []string) error {
	// Check for Makefile
	makefilePath := filepath.Join(app.Path, "Makefile")
	if a.fs.Exists(makefilePath) {
		return a.exec.RunWithEnvInDir(ctx, env, app.Path, "make",
			fmt.Sprintf("CC=%s", compiler),
			fmt.Sprintf("ARCH=%s", a.cfg.Build.Arch),
		)
	}

	// Simple compilation
	srcFile := filepath.Join(app.Path, cName(app.Name)+".c")
	if !a.fs.Exists(srcFile) {
		return fmt.Errorf("no source file found for %s", app.Name)
	}

	outFile := filepath.Join(app.Path, cName(app.Name))
	return a.exec.RunWithEnv(ctx, env, compiler, "-static", "-o", outFile, srcFile)
}

// Clean cleans one or all applications.
func (a *AppBuilder) Clean(ctx context.Context, name string) error {
	apps, err := a.GetApps(name)
	if err != nil {
		return err
	}

	// every app is tried; the first error is returned (A3-E7)
	var first error
	for _, app := range apps {
		makefilePath := filepath.Join(app.Path, "Makefile")
		if a.fs.Exists(makefilePath) {
			err = a.exec.RunInDir(ctx, app.Path, "make", "clean")
		} else {
			binPath := filepath.Join(app.Path, cName(app.Name))
			if err = a.fs.Remove(binPath); errors.Is(err, os.ErrNotExist) {
				err = nil
			}
		}
		if err != nil && first == nil {
			first = fmt.Errorf("clean %s: %w", app.Name, err)
		}
	}
	return first
}

// GetApps returns a list of applications, optionally filtered by name.
func (a *AppBuilder) GetApps(name string) ([]AppInfo, error) {
	if !a.fs.Exists(a.cfg.Paths.AppsDir) {
		return nil, nil
	}

	if name != "" {
		return a.getSpecificApp(name)
	}
	return a.getAllApps()
}

// getSpecificApp returns a single app by name.
func (a *AppBuilder) getSpecificApp(name string) ([]AppInfo, error) {
	if err := checkName("app", name); err != nil {
		return nil, err
	}
	appPath := filepath.Join(a.cfg.Paths.AppsDir, name)
	if !a.fs.Exists(appPath) {
		return nil, fmt.Errorf("app not found: %s", name)
	}

	info := a.getAppInfo(name, appPath)
	return []AppInfo{info}, nil
}

// getAllApps returns all apps in the apps directory.
func (a *AppBuilder) getAllApps() ([]AppInfo, error) {
	entries, err := a.fs.ReadDir(a.cfg.Paths.AppsDir)
	if err != nil {
		return nil, err
	}

	var apps []AppInfo
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		name := entry.Name()
		appPath := filepath.Join(a.cfg.Paths.AppsDir, name)

		// Check for source file or Makefile
		srcPath := filepath.Join(appPath, name+".c")
		makePath := filepath.Join(appPath, "Makefile")

		if !a.fs.Exists(srcPath) && !a.fs.Exists(makePath) {
			continue
		}

		info := a.getAppInfo(name, appPath)
		apps = append(apps, info)
	}

	return apps, nil
}

// getAppInfo builds AppInfo for an application.
func (a *AppBuilder) getAppInfo(name, path string) AppInfo {
	info := AppInfo{
		Name: name,
		Path: path,
	}

	// Check if built: the binary carries the C name (A3-E12)
	binPath := filepath.Join(path, cName(name))
	info.Built = a.fs.Exists(binPath)

	return info
}

// getCrossCompiler returns the cross-compiler for the current architecture.
func (a *AppBuilder) getCrossCompiler(prefix string) (string, error) {
	// A GNU triple prefix (riscv64-unknown-linux-gnu-) names a toolchain
	// with a Linux libc. "llvm-" is only the kernel's LLVM=1 convention:
	// LLVM alone has no Linux libc, so it cannot link a userspace program
	// (audit E12: the host llvm-gcc linked for macOS and failed on crt0.o).
	if prefix != "" && prefix != "llvm-" {
		return prefix + "gcc", nil
	}

	archCfg := a.cfg.GetArchConfig()
	if archCfg != nil && archCfg.GCCBinary != "" {
		if path, err := a.exec.LookPath(archCfg.GCCBinary); err == nil {
			return path, nil
		}
		return "", fmt.Errorf("no Linux C toolchain for %s: userspace apps need %s "+
			"(run 'elmos toolchains install' and 'elmos toolchains build')",
			a.cfg.Build.Arch, archCfg.GCCBinary)
	}
	return "", fmt.Errorf("no Linux C toolchain configured for %s", a.cfg.Build.Arch)
}

// CreateApp creates a new application from template.
func (a *AppBuilder) CreateApp(name string) error {
	if err := checkName("app", name); err != nil {
		return err
	}
	appPath := filepath.Join(a.cfg.Paths.AppsDir, name)

	// Ensure apps directory exists
	if err := a.fs.MkdirAll(a.cfg.Paths.AppsDir, 0755); err != nil {
		return err
	}

	// Check if already exists
	if a.fs.Exists(appPath) {
		return fmt.Errorf("app already exists: %s", name)
	}

	// Create directory
	if err := a.fs.MkdirAll(appPath, 0755); err != nil {
		return err
	}

	// Template data
	data := struct {
		Name  string
		CName string
	}{
		Name:  name,
		CName: cName(name),
	}

	// Load and execute source template
	srcTmpl, err := assets.GetAppTemplate()
	if err != nil {
		return fmt.Errorf("failed to load app template: %w", err)
	}

	srcContent, err := executeTemplate("app.c", string(srcTmpl), data)
	if err != nil {
		return fmt.Errorf("failed to execute app template: %w", err)
	}

	srcPath := filepath.Join(appPath, cName(name)+".c")
	if err := a.fs.WriteFile(srcPath, []byte(srcContent), 0644); err != nil {
		return err
	}

	// Load and execute Makefile template
	makeTmpl, err := assets.GetAppMakefile()
	if err != nil {
		return fmt.Errorf("failed to load makefile template: %w", err)
	}

	makeContent, err := executeTemplate("Makefile", string(makeTmpl), data)
	if err != nil {
		return fmt.Errorf("failed to execute makefile template: %w", err)
	}

	makePath := filepath.Join(appPath, "Makefile")
	return a.fs.WriteFile(makePath, []byte(makeContent), 0644)
}

// executeTemplate executes a Go template with the given data.
func executeTemplate(name, tmplContent string, data interface{}) (string, error) {
	tmpl, err := template.New(name).Parse(tmplContent)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}
