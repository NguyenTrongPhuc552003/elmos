package builder

import (
	"fmt"
	"strings"
)

// kbuildPath refuses a directory that Linux's kbuild cannot build in: a
// path with a space or a colon. Kbuild's own message for a module path
// with a space ("building multiple external modules is not supported")
// does not name the cause (EL-13, docs/developer/paths-20261219.md).
func kbuildPath(what, path string) error {
	if strings.ContainsAny(path, " :") {
		return fmt.Errorf("%s %q has a space or colon in its path; Linux's kbuild cannot build there (move it to a path without them)", what, path)
	}
	return nil
}
