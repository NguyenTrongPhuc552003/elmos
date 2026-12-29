// Package builder provides kernel and module build orchestration for elmos.
package builder

import (
	"context"
	"fmt"
	"path/filepath"

	elconfig "github.com/NguyenTrongPhuc552003/elmos/core/config"
	elcontext "github.com/NguyenTrongPhuc552003/elmos/core/context"
	"github.com/NguyenTrongPhuc552003/elmos/core/domain/toolchain"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
)

// KernelBuilder orchestrates kernel build operations.
type KernelBuilder struct {
	exec executor.Executor
	fs   filesystem.FileSystem
	cfg  *elconfig.Config
	ctx  *elcontext.Context
	tm   *toolchain.Manager
}

// NewKernelBuilder creates a new KernelBuilder with the given dependencies.
func NewKernelBuilder(exec executor.Executor, fs filesystem.FileSystem, cfg *elconfig.Config, ctx *elcontext.Context, tm *toolchain.Manager) *KernelBuilder {
	return &KernelBuilder{
		exec: exec,
		fs:   fs,
		cfg:  cfg,
		ctx:  ctx,
		tm:   tm,
	}
}

// BuildOptions contains options for building the kernel.
type BuildOptions struct {
	Jobs    int
	Targets []string
}

// Build builds the kernel with the specified targets.
func (b *KernelBuilder) Build(ctx context.Context, opts BuildOptions) error {
	// Validate targets
	for _, target := range opts.Targets {
		if !elconfig.ValidBuildTargets[target] {
			return fmt.Errorf("invalid build target: %s", target)
		}
	}

	if err := kbuildPath("kernel directory", b.cfg.Paths.KernelDir); err != nil {
		return err
	}
	if err := checkTreeArch(b.fs, b.cfg.Paths.KernelDir, b.cfg.Build.Arch); err != nil {
		return err
	}

	// Determine job count
	jobs := opts.Jobs
	if jobs <= 0 {
		jobs = b.cfg.Build.Jobs
	}

	// Get environment with correct toolchain
	env, crossCompile, err := getToolchainEnv(b.ctx, b.cfg, b.tm, b.fs, b.cfg.Build.Arch)
	if err != nil {
		return fmt.Errorf("failed to configure toolchain environment: %w", err)
	}

	// Build make arguments
	args := kernelTreeArgs(b.cfg.Paths.KernelDir,
		fmt.Sprintf("-j%d", jobs),
		fmt.Sprintf("ARCH=%s", b.cfg.Build.Arch),
		"LLVM=1",
		fmt.Sprintf("CROSS_COMPILE=%s", crossCompile),
	)
	args = append(args, opts.Targets...)

	return b.exec.RunWithEnv(ctx, env, "make", args...)
}

// Configure runs kernel configuration (menuconfig, defconfig, etc.).
func (b *KernelBuilder) Configure(ctx context.Context, configType string) error {
	// Validate config type
	valid := false
	for _, ct := range elconfig.KernelConfigTypes {
		if ct == configType {
			valid = true
			break
		}
	}
	if !valid {
		return fmt.Errorf("invalid config type: %s", configType)
	}
	// a type that starts from the tree's .config would write another
	// architecture's options back for this one (E5-3)
	if !regeneratesConfig[configType] {
		if err := b.CheckTreeArch(); err != nil {
			return err
		}
	}

	// Get environment with correct toolchain
	env, crossCompile, err := getToolchainEnv(b.ctx, b.cfg, b.tm, b.fs, b.cfg.Build.Arch)
	if err != nil {
		return fmt.Errorf("failed to configure toolchain environment: %w", err)
	}

	args := []string{
		"-C", b.cfg.Paths.KernelDir,
		fmt.Sprintf("ARCH=%s", b.cfg.Build.Arch),
		"LLVM=1",
		fmt.Sprintf("CROSS_COMPILE=%s", crossCompile),
		configType,
	}

	if err := b.exec.RunWithEnv(ctx, env, "make", args...); err != nil {
		return err
	}

	// For kvm_guest.config, force graphics options to be built-in (=y)
	if configType == "kvm_guest.config" {
		if err := b.forceGraphicsConfig(ctx); err != nil {
			return fmt.Errorf("failed to enable graphics options: %w", err)
		}
	}

	// After the interactive editors the person's choice stands
	if !interactiveConfig[configType] {
		if err := b.releaseConfig(ctx); err != nil {
			return fmt.Errorf("failed to set the kernel release options: %w", err)
		}
	}

	return nil
}

// regeneratesConfig lists the config types that write a new .config for
// the build's architecture without reading the tree's one; every other
// type (oldconfig, olddefconfig, the editors, kvm_guest.config,
// localmodconfig, localyesconfig) starts from the tree's .config and is
// refused on another architecture's (E5-3,
// docs/developer/a5-elmos-go-20261229.md).
var regeneratesConfig = map[string]bool{
	"defconfig": true, "tinyconfig": true, "allnoconfig": true, "allyesconfig": true, "allmodconfig": true,
}

// CheckTreeArch refuses a kernel tree whose .config is for another
// architecture than the build's (A4-E1); callers that edit .config
// themselves (kernel config -E) call it first.
func (b *KernelBuilder) CheckTreeArch() error {
	return checkTreeArch(b.fs, b.cfg.Paths.KernelDir, b.cfg.Build.Arch)
}

// interactiveConfig lists the config types where the person edits .config.
var interactiveConfig = map[string]bool{"menuconfig": true, "xconfig": true, "nconfig": true}

// releaseConfig turns CONFIG_LOCALVERSION_AUTO off, so a tree patched by
// ELMOS builds the release the SDK has (6.18.0, not 6.18.0-dirty) and
// modules built against the SDK load in it (EL-10,
// docs/developer/kernel-release-20261219.md).
func (b *KernelBuilder) releaseConfig(ctx context.Context) error {
	scriptPath := filepath.Join(b.cfg.Paths.KernelDir, "scripts", "config")
	configFile := filepath.Join(b.cfg.Paths.KernelDir, ".config")
	if err := b.exec.Run(ctx, scriptPath, "--file", configFile, "--disable", "CONFIG_LOCALVERSION_AUTO"); err != nil {
		return fmt.Errorf("scripts/config failed: %w", err)
	}
	args := []string{
		"-C", b.cfg.Paths.KernelDir,
		fmt.Sprintf("ARCH=%s", b.cfg.Build.Arch),
		"LLVM=1",
		"olddefconfig",
	}
	return b.exec.RunWithEnv(ctx, b.ctx.GetMakeEnv(), "make", args...)
}

// forceGraphicsConfig forces graphics-related options to be built-in for QEMU GUI.
func (b *KernelBuilder) forceGraphicsConfig(ctx context.Context) error {
	scriptPath := filepath.Join(b.cfg.Paths.KernelDir, "scripts", "config")
	configFile := filepath.Join(b.cfg.Paths.KernelDir, ".config")

	// Use scripts/config to force graphics options to =y (built-in)
	options := []string{
		"--enable", "CONFIG_DRM",
		"--enable", "CONFIG_DRM_VIRTIO_GPU",
		"--enable", "CONFIG_FB",
		"--enable", "CONFIG_FRAMEBUFFER_CONSOLE",
	}

	configArgs := append([]string{"--file", configFile}, options...)
	if err := b.exec.Run(ctx, scriptPath, configArgs...); err != nil {
		return fmt.Errorf("scripts/config failed: %w", err)
	}

	// Run olddefconfig to finalize the config
	args := []string{
		"-C", b.cfg.Paths.KernelDir,
		fmt.Sprintf("ARCH=%s", b.cfg.Build.Arch),
		"LLVM=1",
		"olddefconfig",
	}

	env := b.ctx.GetMakeEnv()
	return b.exec.RunWithEnv(ctx, env, "make", args...)
}

// EnableKVMConfig enables KVM-specific kernel config options.
func (b *KernelBuilder) EnableKVMConfig(ctx context.Context) error {
	configFile := filepath.Join(b.cfg.Paths.KernelDir, ".config")

	if !b.fs.Exists(configFile) {
		return fmt.Errorf(".config not found - run 'elmos kernel config' first")
	}
	if err := b.CheckTreeArch(); err != nil {
		return err
	}

	// Read current config
	content, err := b.fs.ReadFile(configFile)
	if err != nil {
		return err
	}

	// This is a simplified implementation
	// In practice, you'd use scripts/config or similar
	_ = content // For now, just run olddefconfig which applies defaults

	args := []string{
		"-C", b.cfg.Paths.KernelDir,
		fmt.Sprintf("ARCH=%s", b.cfg.Build.Arch),
		"LLVM=1",
		"olddefconfig",
	}

	env := b.ctx.GetMakeEnv()
	return b.exec.RunWithEnv(ctx, env, "make", args...)
}

// Clean runs distclean on the kernel source.
func (b *KernelBuilder) Clean(ctx context.Context) error {
	args := []string{
		"-C", b.cfg.Paths.KernelDir,
		fmt.Sprintf("ARCH=%s", b.cfg.Build.Arch),
		"LLVM=1",
		"distclean",
	}

	env := b.ctx.GetMakeEnv()
	return b.exec.RunWithEnvSilent(ctx, env, "make", args...)
}

// GetDefaultTargets returns the default build targets for the current architecture.
func (b *KernelBuilder) GetDefaultTargets() []string {
	return b.ctx.GetDefaultTargets()
}

// HasConfig checks if the kernel has been configured.
func (b *KernelBuilder) HasConfig() bool {
	return b.ctx.HasConfig()
}

// HasKernelImage checks if the kernel image has been built.
func (b *KernelBuilder) HasKernelImage() bool {
	return b.ctx.HasKernelImage()
}
