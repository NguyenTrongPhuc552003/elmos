package rootfs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	elconfig "github.com/NguyenTrongPhuc552003/elmos/core/config"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
)

func ranRemove(rec *executor.Recorder) bool {
	for _, c := range rec.Calls {
		if strings.HasPrefix(c, "sudo rm") {
			return true
		}
	}
	return false
}

// rootfs clean never removes a directory that holds more than a rootfs, and
// one on the volume only when the volume is mounted (A3-E6,
// docs/developer/a3-minors-b-20261225.md, R1).
func TestRootfsCleanRefusesUnsafeDirectories(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	project := filepath.Join(home, "project")
	mount := filepath.Join(home, "volume")
	for _, d := range []string{project, mount} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"/", home, project, mount, filepath.Dir(home), "relative/rootfs"} {
		t.Run(dir, func(t *testing.T) {
			rec := executor.NewRecorder()
			cfg := &elconfig.Config{}
			cfg.Paths.ProjectRoot = project
			cfg.Image.MountPoint = mount
			cfg.Paths.RootfsDir = dir
			cfg.Paths.DiskImage = filepath.Join(t.TempDir(), "disk.img")
			c := NewCreator(rec, filesystem.NewOSFileSystem(), cfg)
			if err := c.Clean(context.Background()); err == nil {
				t.Errorf("Clean with rootfs_dir %q succeeded", dir)
			}
			if ranRemove(rec) {
				t.Errorf("Clean with rootfs_dir %q ran %v", dir, rec.Calls)
			}
		})
	}

	// on the volume, while mount does not list it
	rootfsDir := filepath.Join(mount, "rootfs")
	if err := os.MkdirAll(rootfsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := executor.NewRecorder()
	rec.Outputs["mount"] = "/dev/disk1s1 on / (apfs, local)\n"
	cfg := &elconfig.Config{}
	cfg.Paths.ProjectRoot = project
	cfg.Image.MountPoint = mount
	cfg.Paths.RootfsDir = rootfsDir
	cfg.Paths.DiskImage = filepath.Join(t.TempDir(), "disk.img")
	if err := NewCreator(rec, filesystem.NewOSFileSystem(), cfg).Clean(context.Background()); err == nil || ranRemove(rec) {
		t.Errorf("Clean on an unmounted volume: err %v, calls %v", err, rec.Calls)
	}
}

// The debootstrap engine checks package signatures with a keyring, or stops
// (A3-E5, R2).
func TestDebootstrapChecksSignatures(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	project := filepath.Join(home, "project")
	tool := filepath.Join(project, "tools", "debootstrap", "debootstrap")
	if err := os.MkdirAll(filepath.Dir(tool), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tool, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	mount := filepath.Join(home, "volume")
	// a mounted volume: the directory exists and mount lists it (with
	// whole-path matches, A3-E13, a missing directory is not mounted)
	if err := os.MkdirAll(mount, 0o755); err != nil {
		t.Fatal(err)
	}
	newCreator := func(rec *executor.Recorder) *Creator {
		rec.Outputs["mount"] = "/dev/disk4s1 on " + mount + " (apfs, local)\n"
		cfg := &elconfig.Config{}
		cfg.Paths.ProjectRoot = project
		cfg.Image.MountPoint = mount
		cfg.Paths.RootfsDir = filepath.Join(mount, "rootfs")
		cfg.Paths.DiskImage = filepath.Join(mount, "disk.img")
		cfg.Paths.DebianMirror = elconfig.DefaultDebianMirror
		cfg.Build.Arch = "arm64"
		return NewCreator(rec, filesystem.NewOSFileSystem(), cfg)
	}
	debootstrapCall := func(rec *executor.Recorder) string {
		for _, c := range rec.Calls {
			if strings.Contains(c, "debootstrap --foreign") {
				return c
			}
		}
		return ""
	}

	t.Setenv("ELMOS_DEBIAN_KEYRING", filepath.Join(home, "no-such-keyring.gpg"))
	rec := executor.NewRecorder()
	if err := newCreator(rec).Create(context.Background(), CreateOptions{Engine: EngineDebootstrap}); err == nil {
		t.Error("debootstrap ran with no keyring and no --no-check-gpg")
	}
	if c := debootstrapCall(rec); c != "" {
		t.Errorf("debootstrap ran: %s", c)
	}

	keyring := filepath.Join(home, "debian-archive-keyring.gpg")
	if err := os.WriteFile(keyring, []byte("key"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ELMOS_DEBIAN_KEYRING", keyring)
	rec = executor.NewRecorder()
	_ = newCreator(rec).Create(context.Background(), CreateOptions{Engine: EngineDebootstrap})
	c := debootstrapCall(rec)
	if !strings.Contains(c, "--keyring="+keyring) || strings.Contains(c, "--no-check-gpg") {
		t.Errorf("debootstrap with a keyring ran %q", c)
	}
}
