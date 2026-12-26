package builder

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
)

// configArch is the architecture named in a kernel .config's header,
// "# Linux/<ARCH> <version> Kernel Configuration" (Kconfig's mainmenu),
// or "" when the header is not there.
func configArch(config string) string {
	for i, line := range strings.SplitN(config, "\n", 8) {
		if i >= 6 {
			break
		}
		rest, ok := strings.CutPrefix(line, "# Linux/")
		if !ok || !strings.HasSuffix(line, " Kernel Configuration") {
			continue
		}
		if arch, _, ok := strings.Cut(rest, " "); ok {
			return arch
		}
	}
	return ""
}

// checkTreeArch refuses a kernel tree configured for another architecture:
// the build is in the source tree (no O=), so after `elmos arch <x>` the
// .config and objects are still the other architecture's (A4-E1, EL-05,
// docs/developer/a4-arch-guard-20261226.md). A tree without a .config, or
// one whose header names no architecture, is left to make.
func checkTreeArch(fs filesystem.FileSystem, kernelDir, arch string) error {
	b, err := fs.ReadFile(filepath.Join(kernelDir, ".config"))
	if err != nil {
		return nil
	}
	if got := configArch(string(b)); got != "" && got != arch {
		return fmt.Errorf("the kernel tree is configured for %s, the build is for %s: "+
			"run 'elmos kernel clean' and 'elmos kernel config' for %s, or 'elmos arch %s' to go back",
			got, arch, arch, got)
	}
	return nil
}
