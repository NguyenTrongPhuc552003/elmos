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

// systemTop lists the top directories of macOS and Linux that hold the
// system or other people's files: neither they nor a directory just below
// them (/usr/local, /etc/ssl, /opt/homebrew, /Library/Caches) is a rootfs
// directory (E5-4, docs/developer/a5-elmos-go-20261229.md).
var systemTop = map[string]bool{
	"Applications": true, "Library": true, "System": true, "Users": true, "Volumes": true, "bin": true,
	"boot": true, "dev": true, "etc": true, "home": true, "lib": true, "lib32": true, "lib64": true,
	"libx32": true, "media": true, "mnt": true, "nix": true, "opt": true, "private": true, "proc": true,
	"root": true, "run": true, "sbin": true, "snap": true, "srv": true, "sys": true, "usr": true, "var": true,
}

// systemDir reports whether path (clean, absolute), as spelled or with its
// symlinks resolved, is a system top directory or a direct child of one;
// macOS's /private/... and /System/Volumes/Data/... spellings count as the
// path below them (/private/etc/ssl is /etc/ssl).
func systemDir(path string) bool {
	spellings := []string{path}
	if r, err := filepath.EvalSymlinks(path); err == nil {
		spellings = append(spellings, r)
	}
	for i := 0; i < len(spellings); i++ { // the loop adds spellings
		sp := filepath.ToSlash(spellings[i][len(filepath.VolumeName(spellings[i])):])
		for _, prefix := range []string{"/System/Volumes/Data", "/private"} {
			if rest, ok := strings.CutPrefix(sp, prefix+"/"); ok {
				spellings = append(spellings, "/"+rest)
			}
		}
		parts := strings.Split(strings.Trim(sp, "/"), "/")
		if len(parts) <= 2 && systemTop[parts[0]] {
			return true
		}
	}
	return false
}

// underWorkspace reports whether path is below the mount point or the
// project root (not one of them: holds refuses those).
func underWorkspace(path string, dirs ...string) bool {
	for _, d := range dirs {
		if d != "" && filepath.Clean(d) != path && within(path, filepath.Clean(d)) {
			return true
		}
	}
	return false
}

// keep lists the directories a rootfs directory must not be or hold: the
// home, the project, the mount point, and the workspace's kernel, modules,
// apps, libraries, patches and toolchains directories and the directories
// of the disk image and of the volume's image (E5-4).
func (c *Creator) keep() []string {
	p, img := c.cfg.Paths, c.cfg.Image
	dirOf := func(f string) string {
		if f == "" {
			return ""
		}
		return filepath.Dir(f)
	}
	return []string{os.Getenv("HOME"), p.ProjectRoot, img.MountPoint, p.KernelDir, p.ModulesDir, p.AppsDir,
		p.LibrariesDir, p.PatchesDir, p.ToolchainsDir, dirOf(p.DiskImage), dirOf(img.Path)}
}

// checkRemovable returns the path `sudo rm -rf` may get for a rootfs
// directory, or refuses it: not absolute, fewer than two levels deep, a
// symlink, the home, project or mount directory, a workspace directory
// (keep) or one of their parents, or a system directory or one just below
// it outside the workspace (E5-4). One on the volume needs the volume mounted, or the path is just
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
	for _, keep := range c.keep() {
		if keep != "" && holds(clean, keep) {
			return "", fmt.Errorf("rootfs_dir %q holds %s; not removing it", dir, keep)
		}
	}
	if !underWorkspace(clean, c.cfg.Image.MountPoint, c.cfg.Paths.ProjectRoot) && systemDir(clean) {
		return "", fmt.Errorf("rootfs_dir %q is a system directory or one just below it; not removing it", dir)
	}
	if mp := c.cfg.Image.MountPoint; mp != "" && within(clean, filepath.Clean(mp)) {
		if !elcontext.New(c.cfg, c.exec, c.fs).IsMounted() {
			return "", fmt.Errorf("rootfs_dir %q is on the volume, which is not mounted (elmos image mount)", dir)
		}
	}
	return clean, nil
}
