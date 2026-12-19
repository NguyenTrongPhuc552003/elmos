package builder

import (
	"strings"
	"testing"
)

// P2 of docs/developer/paths-20261219.md.
func TestKbuildPathRefusesSpacesAndColons(t *testing.T) {
	for _, p := range []string{"/w/linux", "/w/mods/led", "/w/a,b"} {
		if err := kbuildPath("module directory", p); err != nil {
			t.Errorf("%q refused: %v", p, err)
		}
	}
	for _, p := range []string{"/w/my mod", "/w/a:b"} {
		err := kbuildPath("module directory", p)
		if err == nil {
			t.Errorf("%q accepted", p)
			continue
		}
		if !strings.Contains(err.Error(), p) || !strings.Contains(err.Error(), "space or colon") {
			t.Errorf("%q: message %q does not name the path and the reason", p, err)
		}
	}
}
