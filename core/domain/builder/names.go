package builder

import (
	"fmt"
	"strings"
)

// checkName refuses a module or app name that is not a letter followed by
// letters, digits, '-' and '_', 64 characters at most: the name is joined
// into a path ("../x" left the directory) and becomes a C identifier
// (A3-E12, docs/developer/a3-minors-a-20261225.md).
func checkName(kind, name string) error {
	ok := len(name) > 0 && len(name) <= 64
	for i, c := range name {
		letter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		other := (c >= '0' && c <= '9') || c == '-' || c == '_'
		if !letter && (i == 0 || !other) {
			ok = false
		}
	}
	if !ok {
		return fmt.Errorf("invalid %s name %q: a letter, then letters, digits, '-' or '_' (64 at most)", kind, name)
	}
	return nil
}

// cName is a name as a C identifier: the source file, the object and the
// .ko are named by it ("my-mod" builds my_mod.ko).
func cName(name string) string {
	return strings.ReplaceAll(name, "-", "_")
}
