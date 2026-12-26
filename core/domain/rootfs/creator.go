// Package rootfs provides rootfs creation functionality for elmos.
package rootfs

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	v1 "github.com/google/go-containerregistry/pkg/v1"

	"github.com/NguyenTrongPhuc552003/elmos/assets"

	elconfig "github.com/NguyenTrongPhuc552003/elmos/core/config"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
)

// Creator handles rootfs creation.
type Creator struct {
	exec executor.Executor
	fs   filesystem.FileSystem
	cfg  *elconfig.Config
	// pull fetches a flattened OCI image; nil means the registry. Tests
	// replace it to stay offline.
	pull func(ctx context.Context, ref string, platform *v1.Platform) (io.ReadCloser, error)
}

// NewCreator creates a new rootfs Creator.
func NewCreator(exec executor.Executor, fs filesystem.FileSystem, cfg *elconfig.Config) *Creator {
	return &Creator{
		exec: exec,
		fs:   fs,
		cfg:  cfg,
	}
}

// Create creates an ext4 disk image with Debian rootfs.
func (c *Creator) Create(ctx context.Context, opts CreateOptions) error {
	size := opts.Size
	if size == "" {
		size = "5G"
	}

	diskImage := c.cfg.Paths.DiskImage
	rootfsDir := c.cfg.Paths.RootfsDir

	switch opts.Engine {
	case "", EngineOCI:
		return c.createFromOCI(ctx, diskImage, opts.Image, size, opts.SourceDateEpoch)
	case EngineDebootstrap:
	default:
		return fmt.Errorf("unknown rootfs engine %q (use %s or %s)", opts.Engine, EngineOCI, EngineDebootstrap)
	}

	// signatures are settled before anything is removed (A3-E5)
	verify, err := debootstrapVerify(opts.NoCheckGPG)
	if err != nil {
		return err
	}

	if err := c.cleanRootfsDir(ctx, rootfsDir); err != nil {
		return err
	}

	if err := c.runDebootstrap(ctx, rootfsDir, verify); err != nil {
		return err
	}

	if err := c.createInitScript(rootfsDir); err != nil {
		return fmt.Errorf("failed to create init script: %w", err)
	}

	if err := c.removeDiskImage(ctx, diskImage); err != nil {
		return err
	}

	if err := c.fixAptLists(rootfsDir); err != nil {
		fmt.Printf("Warning: failed to fix apt lists: %v\n", err)
	}

	return c.createDiskImage(ctx, diskImage, rootfsDir, size)
}

// cleanRootfsDir cleans old rootfs directory and creates fresh one.
func (c *Creator) cleanRootfsDir(ctx context.Context, rootfsDir string) error {
	if err := c.checkRemovable(rootfsDir); err != nil {
		return err
	}
	if c.fs.Exists(rootfsDir) {
		if err := c.exec.Run(ctx, "sudo", "rm", "-rf", rootfsDir); err != nil {
			return fmt.Errorf("failed to clean old rootfs: %w", err)
		}
	}
	if err := c.exec.Run(ctx, "mkdir", "-p", rootfsDir); err != nil {
		return fmt.Errorf("failed to create rootfs directory: %w", err)
	}
	return nil
}

// runDebootstrap runs debootstrap to create the base Debian rootfs.
func (c *Creator) runDebootstrap(ctx context.Context, rootfsDir, verify string) error {
	arch := c.getDebianArch()
	debootstrapDir := filepath.Join(c.cfg.Paths.ProjectRoot, "tools", "debootstrap")
	debootstrapPath := filepath.Join(debootstrapDir, "debootstrap")

	if !c.fs.Exists(debootstrapPath) {
		return fmt.Errorf("debootstrap not found at %s", debootstrapPath)
	}

	if err := c.exec.Run(ctx,
		"sudo", "-E", "DEBOOTSTRAP_DIR="+debootstrapDir,
		"fakeroot", debootstrapPath,
		"--foreign",
		"--arch="+arch,
		verify,
		"stable",
		rootfsDir,
		c.cfg.Paths.DebianMirror,
	); err != nil {
		return fmt.Errorf("debootstrap failed: %w", err)
	}
	return nil
}

// removeDiskImage removes old disk image if exists.
func (c *Creator) removeDiskImage(ctx context.Context, diskImage string) error {
	if c.fs.Exists(diskImage) {
		if err := c.exec.Run(ctx, "rm", "-f", diskImage); err != nil {
			return fmt.Errorf("failed to remove old disk image: %w", err)
		}
	}
	return nil
}

// createDiskImage creates ext4 disk image from rootfs directory.
func (c *Creator) createDiskImage(ctx context.Context, diskImage, rootfsDir, size string) error {
	if err := c.exec.Run(ctx,
		"sudo", "mke2fs", "-t", "ext4",
		"-E", "lazy_itable_init=0,lazy_journal_init=0",
		"-d", rootfsDir,
		diskImage, size,
	); err != nil {
		return fmt.Errorf("failed to create disk image: %w", err)
	}
	return nil
}

// fixAptLists smoothes over differences between debootstrap versions by symlinking
// http:__ prefix files to their non-prefixed counterparts.
func (c *Creator) fixAptLists(rootfsDir string) error {
	listsDir := filepath.Join(rootfsDir, "var", "lib", "apt", "lists")
	entries, err := os.ReadDir(listsDir)
	if err != nil {
		return nil // Directory might not exist yet, ignore
	}

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			continue
		}

		newName := name
		if len(name) > 7 && name[:7] == "http:__" {
			newName = name[7:]
		} else if len(name) > 8 && name[:8] == "https:__" {
			newName = name[8:]
		}

		if newName != name {
			newPath := filepath.Join(listsDir, newName)
			// Create symlink if it doesn't match
			// We need to use sudo because the directory is owned by root (created by sudo debootstrap)
			// Use absolute path for target to be safe, or just filename if relative
			// Here we use just name because they are in the same directory
			_ = c.exec.Run(context.Background(), "sudo", "ln", "-sf", name, newPath)
		}
	}
	return nil
}

// getDebianArch returns the Debian architecture name.
func (c *Creator) getDebianArch() string {
	switch c.cfg.Build.Arch {
	case "arm64":
		return "arm64"
	case "arm":
		return "armhf"
	case "riscv":
		return "riscv64"
	default:
		return "arm64"
	}
}

// createInitScript creates the /init script for the rootfs.
func (c *Creator) createInitScript(rootfsDir string) error {
	content, err := assets.GetInitScript()
	if err != nil {
		return err
	}
	return c.fs.WriteFile(filepath.Join(rootfsDir, "init"), content, 0755)
}

type RootfsInfo struct {
	DiskImageExists bool
	DiskImagePath   string
	DiskImageSize   int64
	RootfsDirExists bool
	RootfsDirPath   string
	Architecture    string
}

// Status returns information about the current rootfs.
func (c *Creator) Status() (*RootfsInfo, error) {
	info := &RootfsInfo{
		DiskImagePath: c.cfg.Paths.DiskImage,
		RootfsDirPath: c.cfg.Paths.RootfsDir,
		Architecture:  c.getDebianArch(),
	}

	info.DiskImageExists = c.fs.Exists(c.cfg.Paths.DiskImage)
	info.RootfsDirExists = c.fs.Exists(c.cfg.Paths.RootfsDir)

	if info.DiskImageExists {
		if fi, err := os.Stat(c.cfg.Paths.DiskImage); err == nil {
			info.DiskImageSize = fi.Size()
		}
	}

	return info, nil
}

// Clean removes the rootfs directory and disk image.
func (c *Creator) Clean(ctx context.Context) error {
	// nothing is removed unless the rootfs directory is safe to remove (A3-E6)
	if err := c.checkRemovable(c.cfg.Paths.RootfsDir); err != nil {
		return err
	}

	// Remove disk image
	if c.fs.Exists(c.cfg.Paths.DiskImage) {
		if err := c.exec.Run(ctx, "rm", "-f", c.cfg.Paths.DiskImage); err != nil {
			return fmt.Errorf("failed to remove disk image: %w", err)
		}
	}

	// Remove rootfs directory (needs sudo due to root-owned files)
	if c.fs.Exists(c.cfg.Paths.RootfsDir) {
		if err := c.exec.Run(ctx, "sudo", "rm", "-rf", c.cfg.Paths.RootfsDir); err != nil {
			return fmt.Errorf("failed to remove rootfs directory: %w", err)
		}
	}

	return nil
}

// Exists returns true if the rootfs disk image exists.
func (c *Creator) Exists() bool {
	return c.fs.Exists(c.cfg.Paths.DiskImage)
}
