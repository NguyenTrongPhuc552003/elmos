package config

import (
	"sort"
	"testing"
)

// doctor lists the architectures in this order, so it must not change
// from one run to the next.
func TestSupportedArchitecturesSorted(t *testing.T) {
	for i := 0; i < 20; i++ {
		if a := SupportedArchitectures(); !sort.StringsAreSorted(a) || len(a) != len(Architectures) {
			t.Fatalf("SupportedArchitectures() = %v", a)
		}
	}
}
