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

// checkRemovable refuses a rootfs directory that `sudo rm -rf` must never
// get: not absolute, fewer than two levels deep, or the home, project or
// mount directory or one of their parents. One on the volume needs the
// volume mounted, or the path is just a directory on the host disk (A3-E6,
// docs/developer/a3-minors-b-20261225.md).
func (c *Creator) checkRemovable(dir string) error {
	if dir == "" || !filepath.IsAbs(dir) {
		return fmt.Errorf("rootfs_dir %q is not an absolute path; not removing it", dir)
	}
	clean := filepath.Clean(dir)
	vol := filepath.VolumeName(clean)
	parts := strings.Split(strings.Trim(filepath.ToSlash(clean[len(vol):]), "/"), "/")
	if len(parts) < 2 || parts[0] == "" {
		return fmt.Errorf("rootfs_dir %q is too close to the root; not removing it", dir)
	}
	for _, keep := range []string{os.Getenv("HOME"), c.cfg.Paths.ProjectRoot, c.cfg.Image.MountPoint} {
		if keep != "" && within(filepath.Clean(keep), clean) {
			return fmt.Errorf("rootfs_dir %q holds %s; not removing it", dir, keep)
		}
	}
	if mp := c.cfg.Image.MountPoint; mp != "" && within(clean, filepath.Clean(mp)) {
		if !elcontext.New(c.cfg, c.exec, c.fs).IsMounted() {
			return fmt.Errorf("rootfs_dir %q is on the volume, which is not mounted (elmos image mount)", dir)
		}
	}
	return nil
}
