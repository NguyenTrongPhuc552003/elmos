package tui

import "testing"

func findItem(items []MenuItem, action string) *MenuItem {
	for i := range items {
		if items[i].Action == action {
			return &items[i]
		}
		if it := findItem(items[i].Children, action); it != nil {
			return it
		}
	}
	return nil
}

// Reset reclones the kernel tree, so it asks for the word typed out; rootfs
// clean may ask for a sudo password, so it runs in the terminal (A3-E8,
// docs/developer/a3-minors-b-20261225.md, R3).
func TestDestructiveAndSudoItems(t *testing.T) {
	menu := buildMenuStructure()
	m := &Model{}
	reset := findItem(menu, "kernel:reset")
	if reset == nil || !reset.NeedsInput {
		t.Fatalf("kernel reset item %+v: wants typed confirmation", reset)
	}
	if args := m.actionToArgs("kernel:reset", "y"); len(args) != 0 {
		t.Errorf("reset confirmed by %q: %v", "y", args)
	}
	if args := m.actionToArgs("kernel:reset", "reset"); len(args) != 2 || args[1] != "reset" {
		t.Errorf("reset confirmed by \"reset\": %v", args)
	}
	clean := findItem(menu, "rootfs:clean")
	if clean == nil || !clean.Interactive {
		t.Fatalf("rootfs clean item %+v: wants the terminal", clean)
	}
}

// Every command the TUI runs carries the -c and -e it was started with
// (A3-E8, R3).
func TestCommandsKeepGlobalFlags(t *testing.T) {
	m := &Model{execPath: "/usr/local/bin/elmos", globalArgs: []string{"--config", "/tmp/x.yaml", "--verbose"}}
	c := m.command("kernel", "build")
	want := []string{"/usr/local/bin/elmos", "--config", "/tmp/x.yaml", "--verbose", "kernel", "build"}
	if len(c.Args) != len(want) {
		t.Fatalf("args %q, want %q", c.Args, want)
	}
	for i := range want {
		if c.Args[i] != want[i] {
			t.Fatalf("args %q, want %q", c.Args, want)
		}
	}
}
