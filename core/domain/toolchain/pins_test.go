package toolchain

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	elconfig "github.com/NguyenTrongPhuc552003/elmos/core/config"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
	"github.com/NguyenTrongPhuc552003/elmos/core/ui"
)

func testManager(t *testing.T, rec *executor.Recorder) *Manager {
	t.Helper()
	cfg := &elconfig.Config{}
	cfg.Paths.ToolchainsDir = filepath.Join(t.TempDir(), "toolchains")
	return NewManager(rec, filesystem.NewOSFileSystem(), cfg, ui.NewPrinter())
}

// The gcc and g++ links crosstool-ng needs stay in the toolchains
// directory, on the build's PATH only: in ~/.local/bin they shadowed Apple
// clang in every later shell (A3-E10, docs/developer/a3-minors-b-20261225.md,
// R5).
func TestBuildEnvKeepsGCCLinksPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links and a ':' PATH; toolchains are built on macOS and Linux")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	brew := t.TempDir()
	t.Setenv("HOMEBREW_PREFIX", brew)
	if err := os.MkdirAll(filepath.Join(brew, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"gcc-14", "g++-14"} {
		if err := os.WriteFile(filepath.Join(brew, "bin", f), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	m := testManager(t, executor.NewRecorder())
	env := m.getBuildEnv(m.Paths())
	if _, err := os.Lstat(filepath.Join(home, ".local", "bin", "gcc")); err == nil {
		t.Error("getBuildEnv left a gcc link in ~/.local/bin")
	}
	private := filepath.Join(m.Paths().Base, "host-bin")
	if _, err := os.Lstat(filepath.Join(private, "gcc")); err != nil {
		t.Errorf("no gcc link in %s: %v", private, err)
	}
	var path string
	for _, e := range env {
		if strings.HasPrefix(e, "PATH=") {
			path = e
		}
	}
	if !strings.HasPrefix(path, "PATH="+private+string(os.PathListSeparator)) {
		t.Errorf("the build's PATH does not start with %s: %s", private, path)
	}
}

// toolchains install clones crosstool-ng's pinned release, not HEAD (R5).
func TestInstallClonesThePinnedRelease(t *testing.T) {
	rec := executor.NewRecorder()
	m := testManager(t, rec)
	_ = m.Install(context.Background())
	var clone string
	for _, c := range rec.Calls {
		if strings.HasPrefix(c, "git clone") {
			clone = c
		}
	}
	if !strings.Contains(clone, "--branch crosstool-ng-1.29.0") {
		t.Errorf("crosstool-ng cloned with %q", clone)
	}
}
