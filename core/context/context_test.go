package context

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/NguyenTrongPhuc552003/elmos/core/config"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
)

// A mount point counts as mounted only when mount names it whole, not when
// it names a longer path that starts with it (A3-E13,
// docs/developer/a3-minors-a-20261225.md, C2).
func TestIsMountedMatchesTheWholeMountPoint(t *testing.T) {
	mp := filepath.Join(t.TempDir(), "elmos")
	if err := os.MkdirAll(mp, 0o755); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, mount string
		want        bool
	}{
		{"macOS, a longer path", "/dev/disk4s1 on " + mp + "-old (apfs, local, nodev)\n", false},
		{"macOS, the mount point", "/dev/disk4s1 on " + mp + " (apfs, local, nodev)\n", true},
		{"Linux, the mount point", "/dev/loop0 on " + mp + " type ext4 (rw,relatime)\n", true},
		{"Linux, a longer path", "/dev/loop0 on " + mp + "/sub type ext4 (rw)\n", false},
		{"nothing mounted", "/dev/disk1s1 on / (apfs, local)\n", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := executor.NewRecorder()
			rec.Outputs["mount"] = c.mount
			cfg := &config.Config{}
			cfg.Image.MountPoint = mp
			ctx := New(cfg, rec, filesystem.NewOSFileSystem())
			if got := ctx.IsMounted(); got != c.want {
				t.Fatalf("IsMounted with %q = %v, want %v", c.mount, got, c.want)
			}
		})
	}
}

// With the mount point gone, the image counts as attached only when
// hdiutil names its path whole (C2).
func TestIsMountedMatchesTheWholeImagePath(t *testing.T) {
	dir := t.TempDir()
	image := filepath.Join(dir, "elmos.sparseimage")
	for _, c := range []struct {
		info string
		want bool
	}{
		{"image-path      : " + image + "-old\n", false},
		{"image-path      : " + image + "\n", true},
	} {
		rec := executor.NewRecorder()
		rec.Outputs["hdiutil info"] = c.info
		cfg := &config.Config{}
		cfg.Image.MountPoint = filepath.Join(dir, "not-there")
		cfg.Image.Path = image
		ctx := New(cfg, rec, filesystem.NewOSFileSystem())
		if got := ctx.IsMounted(); got != c.want {
			t.Fatalf("IsMounted with %q = %v, want %v", c.info, got, c.want)
		}
	}
}
