// Package builder provides kernel and module build orchestration for elmos.
package builder

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/NguyenTrongPhuc552003/elmos/assets"
	elconfig "github.com/NguyenTrongPhuc552003/elmos/core/config"
	elcontext "github.com/NguyenTrongPhuc552003/elmos/core/context"
	"github.com/NguyenTrongPhuc552003/elmos/core/domain/toolchain"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
)

// ModuleInfo contains information about a kernel module.
type ModuleInfo struct {
	Name        string
	Path        string
	Description string
	Built       bool
}

// ModuleBuilder orchestrates kernel module build operations.
type ModuleBuilder struct {
	exec executor.Executor
	fs   filesystem.FileSystem
	cfg  *elconfig.Config
	ctx  *elcontext.Context
	tm   *toolchain.Manager
}

// NewModuleBuilder creates a new ModuleBuilder with the given dependencies.
func NewModuleBuilder(exec executor.Executor, fs filesystem.FileSystem, cfg *elconfig.Config, ctx *elcontext.Context, tm *toolchain.Manager) *ModuleBuilder {
	return &ModuleBuilder{
		exec: exec,
		fs:   fs,
		cfg:  cfg,
		ctx:  ctx,
		tm:   tm,
	}
}

// Build builds one or all kernel modules.
func (m *ModuleBuilder) Build(ctx context.Context, name string) error {
	modules, err := m.GetModules(name)
	if err != nil {
		return err
	}

	if len(modules) == 0 {
		return nil // No modules to build
	}

	for _, mod := range modules {
		if err := m.buildModule(ctx, mod); err != nil {
			return err
		}
	}

	return nil
}

// buildModule builds a single module.
func (m *ModuleBuilder) buildModule(ctx context.Context, mod ModuleInfo) error {
	// Get environment with correct toolchain
	env, crossCompile, err := getToolchainEnv(m.ctx, m.cfg, m.tm, m.fs, m.cfg.Build.Arch)
	if err != nil {
		return fmt.Errorf("failed to configure toolchain environment: %w", err)
	}

	if err := kbuildPath("kernel directory", m.cfg.Paths.KernelDir); err != nil {
		return err
	}
	if err := kbuildPath("module directory", mod.Path); err != nil {
		return err
	}
	if err := checkTreeArch(m.fs, m.cfg.Paths.KernelDir, m.cfg.Build.Arch); err != nil {
		return err
	}

	args := kernelTreeArgs(m.cfg.Paths.KernelDir,
		fmt.Sprintf("M=%s", mod.Path),
		fmt.Sprintf("ARCH=%s", m.cfg.Build.Arch),
		"LLVM=1",
		fmt.Sprintf("CROSS_COMPILE=%s", crossCompile),
		"modules",
	)

	return m.exec.RunWithEnv(ctx, env, "make", args...)
}

// Clean cleans one or all kernel modules with the build's make, its
// environment and arguments (macOS's system make 3.81 is refused by the
// kernel). Every module is tried; the first error is returned (A3-E7,
// docs/developer/a3-minors-a-20261225.md).
func (m *ModuleBuilder) Clean(ctx context.Context, name string) error {
	modules, err := m.GetModules(name)
	if err != nil {
		return err
	}
	if len(modules) == 0 {
		return nil
	}

	env, crossCompile, err := getToolchainEnv(m.ctx, m.cfg, m.tm, m.fs, m.cfg.Build.Arch)
	if err != nil {
		return fmt.Errorf("failed to configure toolchain environment: %w", err)
	}

	var first error
	for _, mod := range modules {
		args := kernelTreeArgs(m.cfg.Paths.KernelDir,
			fmt.Sprintf("M=%s", mod.Path),
			fmt.Sprintf("ARCH=%s", m.cfg.Build.Arch),
			"LLVM=1",
			fmt.Sprintf("CROSS_COMPILE=%s", crossCompile),
			"clean",
		)
		if err := m.exec.RunWithEnv(ctx, env, "make", args...); err != nil && first == nil {
			first = fmt.Errorf("clean %s: %w", mod.Name, err)
		}
	}
	return first
}

// GetModules returns a list of modules, optionally filtered by name.
func (m *ModuleBuilder) GetModules(name string) ([]ModuleInfo, error) {
	if name != "" {
		return m.getSpecificModule(name)
	}
	return m.getAllModules()
}

// getSpecificModule returns a single module by name.
func (m *ModuleBuilder) getSpecificModule(name string) ([]ModuleInfo, error) {
	if err := checkName("module", name); err != nil {
		return nil, err
	}
	modPath := filepath.Join(m.cfg.Paths.ModulesDir, name)
	if !m.fs.Exists(modPath) {
		return nil, fmt.Errorf("module not found: %s", name)
	}

	info := m.getModuleInfo(name, modPath)
	return []ModuleInfo{info}, nil
}

// getAllModules returns all modules in the modules directory.
func (m *ModuleBuilder) getAllModules() ([]ModuleInfo, error) {
	entries, err := m.fs.ReadDir(m.cfg.Paths.ModulesDir)
	if err != nil {
		return nil, err
	}

	var modules []ModuleInfo
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		name := entry.Name()
		modPath := filepath.Join(m.cfg.Paths.ModulesDir, name)

		// Check for Makefile
		makePath := filepath.Join(modPath, "Makefile")
		if !m.fs.Exists(makePath) {
			continue
		}

		info := m.getModuleInfo(name, modPath)
		modules = append(modules, info)
	}

	return modules, nil
}

// getModuleInfo builds ModuleInfo for a module.
func (m *ModuleBuilder) getModuleInfo(name, path string) ModuleInfo {
	info := ModuleInfo{
		Name: name,
		Path: path,
	}

	// Check if built: the .ko and the source carry the C name (A3-E12)
	koFile := filepath.Join(path, cName(name)+".ko")
	info.Built = m.fs.Exists(koFile)

	// Extract description from source file
	srcFile := filepath.Join(path, cName(name)+".c")
	if content, err := m.fs.ReadFile(srcFile); err == nil {
		info.Description = extractModuleDescription(string(content))
	}

	return info
}

// extractModuleDescription extracts MODULE_DESCRIPTION from source code.
func extractModuleDescription(content string) string {
	lines := strings.Split(content, "\n")
	for _, line := range lines {
		if strings.Contains(line, "MODULE_DESCRIPTION") {
			start := strings.Index(line, "\"")
			end := strings.LastIndex(line, "\"")
			if start >= 0 && end > start {
				return line[start+1 : end]
			}
		}
	}
	return ""
}

// PrepareHeaders runs modules_prepare to set up headers for module building.
func (m *ModuleBuilder) PrepareHeaders(ctx context.Context) error {
	// modules_prepare runs syncconfig on the tree's .config (E5-3)
	if err := checkTreeArch(m.fs, m.cfg.Paths.KernelDir, m.cfg.Build.Arch); err != nil {
		return err
	}
	// Get environment with correct toolchain
	env, crossCompile, err := getToolchainEnv(m.ctx, m.cfg, m.tm, m.fs, m.cfg.Build.Arch)
	if err != nil {
		return fmt.Errorf("failed to configure toolchain environment: %w", err)
	}

	// modules_prepare writes include/config/kernel.release again (R2-E1)
	args := kernelTreeArgs(m.cfg.Paths.KernelDir,
		fmt.Sprintf("-j%d", m.cfg.Build.Jobs),
		fmt.Sprintf("ARCH=%s", m.cfg.Build.Arch),
		"LLVM=1",
		fmt.Sprintf("CROSS_COMPILE=%s", crossCompile),
		"modules_prepare",
	)

	return m.exec.RunWithEnv(ctx, env, "make", args...)
}

// CreateModule creates a new module from template.
func (m *ModuleBuilder) CreateModule(name string) error {
	if err := checkName("module", name); err != nil {
		return err
	}
	modPath := filepath.Join(m.cfg.Paths.ModulesDir, name)

	// Check if already exists
	if m.fs.Exists(modPath) {
		return fmt.Errorf("module already exists: %s", name)
	}

	// Create directory
	if err := m.fs.MkdirAll(modPath, 0755); err != nil {
		return err
	}

	// Template data
	data := struct {
		Name        string
		CName       string
		Description string
	}{
		Name:        name,
		CName:       cName(name),
		Description: "A simple kernel module",
	}

	// Load and execute source template
	srcTmpl, err := assets.GetModuleTemplate()
	if err != nil {
		return fmt.Errorf("failed to load module template: %w", err)
	}

	srcContent, err := executeModuleTemplate("module.c", string(srcTmpl), data)
	if err != nil {
		return fmt.Errorf("failed to execute module template: %w", err)
	}

	srcPath := filepath.Join(modPath, cName(name)+".c")
	if err := m.fs.WriteFile(srcPath, []byte(srcContent), 0644); err != nil {
		return err
	}

	// Load and execute Makefile template
	makeTmpl, err := assets.GetModuleMakefile()
	if err != nil {
		return fmt.Errorf("failed to load module makefile template: %w", err)
	}

	makeContent, err := executeModuleTemplate("Makefile", string(makeTmpl), data)
	if err != nil {
		return fmt.Errorf("failed to execute module makefile template: %w", err)
	}

	makePath := filepath.Join(modPath, "Makefile")
	return m.fs.WriteFile(makePath, []byte(makeContent), 0644)
}

// executeModuleTemplate executes a Go template with the given data.
func executeModuleTemplate(name, tmplContent string, data interface{}) (string, error) {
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
