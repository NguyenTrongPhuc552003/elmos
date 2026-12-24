// Package context provides build context management for elmos.
package context

import (
	gocontext "context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/NguyenTrongPhuc552003/elmos/core/config"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/homebrew"
)

// Context holds the current build context and state.
type Context struct {
	Config  *config.Config
	Exec    executor.Executor
	FS      filesystem.FileSystem
	Brew    *homebrew.Resolver
	Verbose bool
}

// New creates a new build context with the given dependencies.
func New(cfg *config.Config, exec executor.Executor, fs filesystem.FileSystem) *Context {
	return &Context{
		Config: cfg,
		Exec:   exec,
		FS:     fs,
		Brew:   homebrew.NewResolver(exec),
	}
}

// IsMounted checks if the kernel volume is currently mounted.
func (ctx *Context) IsMounted() bool {
	mountPoint := ctx.Config.Image.MountPoint

	// Check if the directory exists first
	if !ctx.FS.IsDir(mountPoint) {
		// It might be mounted at a different location
		// Check hdiutil info for our image file path
		out, err := ctx.Exec.Output(gocontext.Background(), "hdiutil", "info")
		if err != nil {
			return false
		}
		// Check if our image file is mounted (regardless of mount point)
		return hdiutilHasImage(string(out), ctx.Config.Image.Path)
	}

	// Verify it's actually a mount point using 'mount'
	out, err := ctx.Exec.Output(gocontext.Background(), "mount")
	if err != nil {
		return false
	}

	return mountListHas(string(out), mountPoint)
}

// mountListHas reports whether mount's output names point whole as a mount
// point: "dev on POINT (opts)" on macOS, "dev on POINT type fs (opts)" on
// Linux. A substring match took /Volumes/elmos-old for /Volumes/elmos
// (A3-E13, docs/developer/a3-minors-a-20261225.md).
func mountListHas(output, point string) bool {
	for _, line := range strings.Split(output, "\n") {
		_, rest, ok := strings.Cut(line, " on ")
		if !ok {
			continue
		}
		if i := strings.Index(rest, " type "); i >= 0 {
			rest = rest[:i]
		} else if i := strings.LastIndex(rest, " ("); i >= 0 {
			rest = rest[:i]
		}
		if rest == point {
			return true
		}
	}
	return false
}

// hdiutilHasImage reports whether hdiutil info names image whole as an
// "image-path : PATH" value (A3-E13).
func hdiutilHasImage(output, image string) bool {
	for _, line := range strings.Split(output, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if ok && strings.TrimSpace(key) == "image-path" && strings.TrimSpace(value) == image {
			return true
		}
	}
	return false
}

// EnsureMounted ensures the kernel volume is mounted.
func (ctx *Context) EnsureMounted() error {
	if !ctx.IsMounted() {
		return ImageError("kernel volume not mounted", ErrNotMounted)
	}
	return nil
}

// GetMountPoint returns the actual mount point path of the kernel volume.
// This handles cases where the volume is mounted at a different location (e.g. " 1" suffix).
func (ctx *Context) GetActualMountPoint() (string, error) {
	mountPoint := ctx.Config.Image.MountPoint

	// Fast path: if configured path exists
	if ctx.FS.IsDir(mountPoint) {
		return mountPoint, nil
	}

	// Slow path: check hdiutil info for our specific image file
	out, err := ctx.Exec.Output(gocontext.Background(), "hdiutil", "info")
	if err != nil {
		return "", err
	}

	return parseMountPointFromHdiutil(string(out), ctx.Config.Image.Path)
}

// parseMountPointFromHdiutil extracts the mount point for an image from hdiutil info output.
func parseMountPointFromHdiutil(output, imagePath string) (string, error) {
	lines := strings.Split(output, "\n")

	// Find the image block and look for mount point
	foundImage := false
	for i, line := range lines {
		if hdiutilHasImage(line, imagePath) {
			foundImage = true
			// Look for /Volumes/ in subsequent lines (up to 20 lines)
			if mp := findMountPointInLines(lines, i+1, i+20); mp != "" {
				return mp, nil
			}
			break
		}
	}

	if !foundImage {
		return "", fmt.Errorf("image not mounted: %s", imagePath)
	}
	return "", fmt.Errorf("volume not found")
}

// findMountPointInLines searches for a /Volumes/ path in a range of lines.
func findMountPointInLines(lines []string, start, end int) string {
	for j := start; j < len(lines) && j < end; j++ {
		if idx := strings.Index(lines[j], "/Volumes/"); idx != -1 {
			mountStr := strings.TrimSpace(lines[j][idx:])
			if parts := strings.Fields(mountStr); len(parts) > 0 {
				return parts[0]
			}
		}
	}
	return ""
}

// KernelExists checks if the kernel source directory exists.
func (ctx *Context) KernelExists() bool {
	gitDir := filepath.Join(ctx.Config.Paths.KernelDir, ".git")
	return ctx.FS.Exists(gitDir)
}

// HasConfig checks if the kernel has been configured (.config exists).
func (ctx *Context) HasConfig() bool {
	configFile := filepath.Join(ctx.Config.Paths.KernelDir, ".config")
	return ctx.FS.Exists(configFile)
}

// GetKernelImage returns the path to the built kernel image for the current arch.
func (ctx *Context) GetKernelImage() string {
	archCfg := ctx.Config.GetArchConfig()
	if archCfg == nil {
		return ""
	}
	return filepath.Join(ctx.Config.Paths.KernelDir, "arch", archCfg.KernelArch, "boot", archCfg.KernelImage)
}

// GetVmlinux returns the path to vmlinux (for debugging).
func (ctx *Context) GetVmlinux() string {
	return filepath.Join(ctx.Config.Paths.KernelDir, "vmlinux")
}

// HasKernelImage checks if the kernel image has been built.
func (ctx *Context) HasKernelImage() bool {
	return ctx.FS.Exists(ctx.GetKernelImage())
}

// GetMakeEnv returns environment variables for kernel make commands.
func (ctx *Context) GetMakeEnv() []string {
	cfg := ctx.Config

	var env []string
	originalPath := os.Getenv("PATH")
	newPath := originalPath

	// Prepend GNU tools to PATH
	if gnuSed := ctx.Brew.GetLibexecBin("gnu-sed"); gnuSed != "" {
		newPath = gnuSed + string(os.PathListSeparator) + newPath
	}
	if coreutils := ctx.Brew.GetLibexecBin("coreutils"); coreutils != "" {
		newPath = coreutils + string(os.PathListSeparator) + newPath
	}
	// GNU make 4.0+ (the kernel refuses the make 3.81 shipped with macOS)
	if gnuMake := ctx.Brew.GetLibexecBin("make"); gnuMake != "" {
		newPath = gnuMake + string(os.PathListSeparator) + newPath
	}

	// LLVM toolchain
	if llvmBin := ctx.Brew.GetBin("llvm"); llvmBin != "" {
		newPath = llvmBin + string(os.PathListSeparator) + newPath
	}
	if lldBin := ctx.Brew.GetBin("lld"); lldBin != "" {
		newPath = lldBin + string(os.PathListSeparator) + newPath
	}

	// e2fsprogs (sbin)
	if e2fsBin := ctx.Brew.GetSbin("e2fsprogs"); e2fsBin != "" {
		newPath = e2fsBin + string(os.PathListSeparator) + newPath
	}

	// Reconstruct env, skipping original PATH
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "PATH=") {
			env = append(env, e)
		}
	}
	env = append(env, "PATH="+newPath)

	// Add build-specific environment
	env = append(env,
		"ARCH="+cfg.Build.Arch,
		"LLVM=1",
		"CROSS_COMPILE="+cfg.Build.CrossCompile,
	)

	// Add HOSTCFLAGS for macOS compatibility
	hostcflags := ctx.buildHostCFlags()
	if hostcflags != "" {
		env = append(env, "HOSTCFLAGS="+hostcflags)
	}

	return env
}

// buildHostCFlags constructs the HOSTCFLAGS for macOS kernel builds.
func (ctx *Context) buildHostCFlags() string {
	var flags []string

	// Custom macOS headers
	if ctx.Config.Paths.LibrariesDir != "" {
		flags = append(flags, "-I"+ctx.Config.Paths.LibrariesDir)
	}

	// libelf include path (from Homebrew)
	if libelfInclude := ctx.Brew.GetInclude("libelf"); libelfInclude != "" {
		flags = append(flags, "-I"+libelfInclude)
	}

	// macOS compatibility flags
	flags = append(flags,
		"-D_UUID_T",
		"-D__GETHOSTUUID_H",
		"-D_DARWIN_C_SOURCE",
		"-D_FILE_OFFSET_BITS=64",
	)

	return strings.Join(flags, " ")
}

// GetDefaultTargets returns the default build targets for the current architecture.
func (ctx *Context) GetDefaultTargets() []string {
	archCfg := ctx.Config.GetArchConfig()
	if archCfg == nil {
		return []string{"Image", "dtbs", "modules"}
	}
	return archCfg.DefaultTargets
}
