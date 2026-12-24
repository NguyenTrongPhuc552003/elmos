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
