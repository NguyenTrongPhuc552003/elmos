package rootfs

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	elconfig "github.com/NguyenTrongPhuc552003/elmos/core/config"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
)

// E5-4: the guard let `sudo rm -rf` have system directories two levels
// deep (/usr/lib, /etc/ssl, /opt/homebrew, /usr/local) and the
// workspace's own kernel, modules, apps and toolchains directories and the
// image's directory. Those are refused; a rootfs directory in the
// workspace, or one deeper on the host, is still removed.
func TestRootfsCleanRefusesSystemAndWorkspaceDirectories(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("rootfs clean runs on macOS and Linux")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	project := filepath.Join(home, "project")
	mount := filepath.Join(t.TempDir(), "volume")
	other := t.TempDir()
	cfg := func(rootfsDir string) *elconfig.Config {
		c := &elconfig.Config{}
		c.Paths.ProjectRoot = project
		c.Image.MountPoint = mount
		c.Image.Path = filepath.Join(project, "data", "elmos.sparseimage")
		c.Paths.KernelDir = filepath.Join(mount, "linux")
		c.Paths.ModulesDir = filepath.Join(project, "examples", "modules")
		c.Paths.AppsDir = filepath.Join(project, "examples", "apps")
		c.Paths.LibrariesDir = filepath.Join(project, "assets", "libraries")
		c.Paths.PatchesDir = filepath.Join(project, "patches")
		c.Paths.ToolchainsDir = filepath.Join(mount, "toolchains")
		c.Paths.DiskImage = filepath.Join(mount, "images", "disk.img")
		c.Paths.RootfsDir = rootfsDir
		return c
	}
	base := cfg("")
	for _, d := range []string{base.Paths.KernelDir, base.Paths.ModulesDir, base.Paths.AppsDir, base.Paths.ToolchainsDir,
		filepath.Dir(base.Paths.DiskImage), filepath.Dir(base.Image.Path), filepath.Join(mount, "rootfs"),
		filepath.Join(project, "build", "rootfs"), filepath.Join(other, "deep", "rootfs")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		dir     string
		removed bool
	}{
		{"/usr/lib", false},
		{"/usr/local", false},
		{"/etc/ssl", false},
		{"/opt/homebrew", false},
		{"/Library/Caches", false},
		{"/var/lib", false},
		{"/private/etc/ssl", false}, // macOS's spelling of /etc/ssl
		{"/System/Volumes/Data/usr/local", false},
		{"/home/someone", false},
		{base.Paths.KernelDir, false},
		{base.Paths.ModulesDir, false},
		{base.Paths.AppsDir, false},
		{base.Paths.LibrariesDir, false},
		{base.Paths.PatchesDir, false},
		{base.Paths.ToolchainsDir, false},
		{filepath.Dir(base.Paths.DiskImage), false},
		{filepath.Dir(base.Image.Path), false},
		{filepath.Join(project, "examples"), false}, // holds the modules and apps
		{filepath.Join(mount, "rootfs"), true},
		{filepath.Join(project, "build", "rootfs"), true},
		{filepath.Join(other, "deep", "rootfs"), true},
	} {
		t.Run(tc.dir, func(t *testing.T) {
			rec := executor.NewRecorder()
			// the volume is mounted
			rec.Outputs["mount"] = "/dev/disk4s1 on " + mount + " (apfs, local)\n"
			err := NewCreator(rec, filesystem.NewOSFileSystem(), cfg(tc.dir)).Clean(context.Background())
			if tc.removed {
				if err != nil || !ranRemove(rec) {
					t.Errorf("rootfs_dir %q: error %v, calls %v; want it removed", tc.dir, err, rec.Calls)
				}
				return
			}
			if err == nil || ranRemove(rec) {
				t.Errorf("rootfs_dir %q: error %v, calls %v; want a refusal and no rm", tc.dir, err, rec.Calls)
			}
		})
	}
}

func TestSystemDir(t *testing.T) {
	for in, want := range map[string]bool{
		"/usr": true, "/usr/lib": true, "/usr/lib/x": false, "/opt/homebrew": true, "/opt/elmos/rootfs": false,
		"/private/var/db": true, "/System/Volumes/Data/opt/homebrew": true, "/tmp/rootfs": false,
		"/srv/data": true, "/work/rootfs": false,
	} {
		if got := systemDir(in); got != want && runtime.GOOS != "windows" {
			t.Errorf("systemDir(%q) = %v, want %v", in, got, want)
		}
	}
}
