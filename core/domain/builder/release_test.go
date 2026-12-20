package builder

import (
	"reflect"
	"testing"
)

// R2-E1: the release flag goes with every kernel-tree make that goes
// through kernelTreeArgs.
func TestKernelTreeArgsKeepTheRelease(t *testing.T) {
	got := kernelTreeArgs("/w/linux", "ARCH=arm64", "modules_prepare")
	want := []string{"-C", "/w/linux", "LOCALVERSION=", "ARCH=arm64", "modules_prepare"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
