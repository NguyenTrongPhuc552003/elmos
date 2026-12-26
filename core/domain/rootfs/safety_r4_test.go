package rootfs

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	elconfig "github.com/NguyenTrongPhuc552003/elmos/core/config"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
)

// R4-1: the guard compared spellings, so another spelling of the home (a
// symlink to it, one through a symlinked parent; on macOS a case or a
// firmlink) passed and `sudo rm -rf` ran on it. The guard now compares
// files, and refuses a rootfs_dir that is itself a symlink.
func TestRootfsCleanRefusesOtherSpellingsOfTheHome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows; rootfs clean runs on macOS and Linux")
	}
	base := t.TempDir()
	home := filepath.Join(base, "users", "me")
	if err := os.MkdirAll(filepath.Join(home, "work"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	link := filepath.Join(base, "link-to-home")
	alias := filepath.Join(base, "alias-of-users")
	for old, nw := range map[string]string{home: link, filepath.Dir(home): alias} {
		if err := os.Symlink(old, nw); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{
		link,                             // the symlink itself
		link + "/",                       // rm -rf on link/ empties the home
		filepath.Join(alias, "me"),       // the home through a symlinked parent
		filepath.Join(alias, "me") + "/", // the same, trailing slash
		filepath.Join(alias, "."),        // a parent of the home
	} {
		t.Run(dir, func(t *testing.T) {
			rec := executor.NewRecorder()
			cfg := &elconfig.Config{}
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
}

// a safe directory is removed by its cleaned path: never with a trailing
// slash, which would follow a symlink
func TestRootfsCleanRemovesTheCleanedPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(t.TempDir(), "elmos", "rootfs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := executor.NewRecorder()
	cfg := &elconfig.Config{}
	cfg.Paths.RootfsDir = dir + string(filepath.Separator)
	cfg.Paths.DiskImage = filepath.Join(t.TempDir(), "disk.img")
	c := NewCreator(rec, filesystem.NewOSFileSystem(), cfg)
	if err := c.Clean(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := "sudo rm -rf " + dir
	found := false
	for _, call := range rec.Calls {
		if strings.HasPrefix(call, "sudo rm") {
			found = call == want
		}
	}
	if !found {
		t.Fatalf("calls %q, want %q", rec.Calls, want)
	}
}
