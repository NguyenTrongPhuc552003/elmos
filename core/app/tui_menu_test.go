package app

import (
	"path/filepath"
	"sort"
	"testing"

	"github.com/NguyenTrongPhuc552003/elmos/core/ui/tui"
)

// Every TUI menu item must run an elmos command that exists, with flags
// that command accepts: an item whose arguments resolve to nothing runs
// bare elmos, which only prints the help.
func TestEveryTUIMenuItemNamesACommand(t *testing.T) {
	root := t.TempDir()
	changeDir(t, root)
	t.Setenv("HOME", filepath.Join(root, "home"))
	application, _ := newTestApp(t)
	cmd := application.BuildRootCommand()

	items := tui.MenuCommands()
	paths := make([]string, 0, len(items))
	for p := range items {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		t.Fatal("the TUI menu has no items")
	}
	for _, path := range paths {
		args := items[path]
		if len(args) == 0 {
			t.Errorf("%s: no arguments, the TUI would run bare elmos", path)
			continue
		}
		found, rest, err := cmd.Find(args)
		if err != nil || found == cmd {
			t.Errorf("%s: %q names no elmos command (%v)", path, args, err)
			continue
		}
		if err := found.ParseFlags(rest); err != nil {
			t.Errorf("%s: %q: %v", path, args, err)
		}
	}
}

// qemu debug reads the graphical setting, so it must accept -g as run does.
func TestQEMUDebugAcceptsGraphical(t *testing.T) {
	root := t.TempDir()
	changeDir(t, root)
	t.Setenv("HOME", filepath.Join(root, "home"))
	application, _ := newTestApp(t)
	cmd := application.BuildRootCommand()
	for _, sub := range []string{"run", "debug"} {
		found, rest, err := cmd.Find([]string{"qemu", sub, "-g"})
		if err != nil || found.Name() != sub {
			t.Fatalf("qemu %s not found (%v)", sub, err)
		}
		if err := found.ParseFlags(rest); err != nil {
			t.Errorf("qemu %s -g: %v", sub, err)
		}
	}
}
