package builder

// kbuildLocalVersion is passed to every make in the kernel tree that can
// write include/config/kernel.release (the kernel build, modules_prepare)
// and to module builds. With CONFIG_LOCALVERSION_AUTO off (Configure), an
// empty LOCALVERSION keeps scripts/setlocalversion from adding "-dirty" to
// a patched tree, so the release stays the SDK's and modules built against
// it load (EL-10, docs/developer/kernel-release-20261219.md; R2-E1,
// docs/developer/module-release-20261220.md).
const kbuildLocalVersion = "LOCALVERSION="

// kernelTreeArgs is make's arguments for the kernel tree at dir: -C dir,
// the release flag, then rest.
func kernelTreeArgs(dir string, rest ...string) []string {
	return append([]string{"-C", dir, kbuildLocalVersion}, rest...)
}
