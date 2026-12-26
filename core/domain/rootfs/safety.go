package rootfs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	elcontext "github.com/NguyenTrongPhuc552003/elmos/core/context"
)

// within reports whether path is dir or below it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// holds reports whether dir is keep or one of keep's parents, comparing
// files, not spellings: another spelling of the same directory (a symlink,
// a symlinked parent; on macOS a case or a firmlink such as
// /System/Volumes/Data) is the same file (R4-1).
func holds(dir, keep string) bool {
	if within(filepath.Clean(keep), dir) {
		return true
	}
	di, err := os.Stat(dir)
	if err != nil {
		return false
	}
	k := filepath.Clean(keep)
	if r, err := filepath.EvalSymlinks(k); err == nil {
		k = r
	}
	for {
		if ki, err := os.Stat(k); err == nil && os.SameFile(di, ki) {
			return true
		}
		parent := filepath.Dir(k)
		if parent == k {
			return false
		}
		k = parent
	}
}

// checkRemovable returns the path `sudo rm -rf` may get for a rootfs
// directory, or refuses it: not absolute, fewer than two levels deep, a
// symlink, or the home, project or mount directory or one of their
// parents. One on the volume needs the volume mounted, or the path is just
// a directory on the host disk (A3-E6, docs/developer/a3-minors-b-20261225.md).
// The path returned is cleaned: no trailing slash, which would make rm
// follow a symlink (R4-1, docs/developer/r4-elmos-20261226.md).
func (c *Creator) checkRemovable(dir string) (string, error) {
	if dir == "" || !filepath.IsAbs(dir) {
		return "", fmt.Errorf("rootfs_dir %q is not an absolute path; not removing it", dir)
	}
	clean := filepath.Clean(dir)
	vol := filepath.VolumeName(clean)
	parts := strings.Split(strings.Trim(filepath.ToSlash(clean[len(vol):]), "/"), "/")
	if len(parts) < 2 || parts[0] == "" {
		return "", fmt.Errorf("rootfs_dir %q is too close to the root; not removing it", dir)
	}
	if fi, err := os.Lstat(clean); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("rootfs_dir %q is a symbolic link; not removing it (set rootfs_dir to the directory itself)", dir)
	}
	for _, keep := range []string{os.Getenv("HOME"), c.cfg.Paths.ProjectRoot, c.cfg.Image.MountPoint} {
		if keep != "" && holds(clean, keep) {
			return "", fmt.Errorf("rootfs_dir %q holds %s; not removing it", dir, keep)
		}
	}
	if mp := c.cfg.Image.MountPoint; mp != "" && within(clean, filepath.Clean(mp)) {
		if !elcontext.New(c.cfg, c.exec, c.fs).IsMounted() {
			return "", fmt.Errorf("rootfs_dir %q is on the volume, which is not mounted (elmos image mount)", dir)
		}
	}
	return clean, nil
}
