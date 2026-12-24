package builder

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	elconfig "github.com/NguyenTrongPhuc552003/elmos/core/config"
	elcontext "github.com/NguyenTrongPhuc552003/elmos/core/context"
	"github.com/NguyenTrongPhuc552003/elmos/core/domain/toolchain"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
	"github.com/NguyenTrongPhuc552003/elmos/core/ui"
)

func testBuilders(t *testing.T, rec *executor.Recorder) (*ModuleBuilder, *AppBuilder, *elconfig.Config) {
	t.Helper()
	dir := t.TempDir()
	cfg := &elconfig.Config{}
	cfg.Build.Arch = "arm64"
	cfg.Paths.KernelDir = filepath.Join(dir, "linux")
	cfg.Paths.ModulesDir = filepath.Join(dir, "modules")
	cfg.Paths.AppsDir = filepath.Join(dir, "apps")
	cfg.Paths.ToolchainsDir = filepath.Join(dir, "toolchains")
	fs := filesystem.NewOSFileSystem()
	ctx := elcontext.New(cfg, rec, fs)
	tm := toolchain.NewManager(rec, fs, cfg, ui.NewPrinter())
	return NewModuleBuilder(rec, fs, cfg, ctx, tm), NewAppBuilder(rec, fs, cfg, ctx, tm), cfg
}

// A dashed name's module is found by its C name, and a name that is not one
// is refused before it reaches a path (A3-E12,
// docs/developer/a3-minors-a-20261225.md, C3).
func TestModuleNamesAreCheckedAndDashedNamesFound(t *testing.T) {
	m, a, cfg := testBuilders(t, executor.NewRecorder())
	if err := m.CreateModule("my-mod"); err != nil {
		t.Fatal(err)
	}
	ko := filepath.Join(cfg.Paths.ModulesDir, "my-mod", "my_mod.ko")
	if err := os.WriteFile(ko, []byte("ko"), 0o644); err != nil {
		t.Fatal(err)
	}
	mods, err := m.GetModules("my-mod")
	if err != nil || len(mods) != 1 || !mods[0].Built {
		t.Fatalf("GetModules(my-mod) = %+v, %v; want one built module", mods, err)
	}
	for _, bad := range []string{"../escape", "a/b", "-x", ""} {
		if bad == "" {
			continue // "" means every module
		}
		if err := m.CreateModule(bad); err == nil {
			t.Errorf("CreateModule(%q) accepted", bad)
		}
		if err := a.CreateApp(bad); err == nil {
			t.Errorf("CreateApp(%q) accepted", bad)
		}
		if _, err := m.GetModules(bad); err == nil {
			t.Errorf("GetModules(%q) accepted", bad)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(cfg.Paths.ModulesDir), "escape")); err == nil {
		t.Error("CreateModule(../escape) made a directory outside the modules directory")
	}
}

// Clean runs the build's make with the build's arguments and reports a
// failure (A3-E7, C4).
func TestModuleCleanUsesTheBuildMakeAndReportsErrors(t *testing.T) {
	rec := executor.NewRecorder()
	m, _, _ := testBuilders(t, rec)
	if err := m.CreateModule("one"); err != nil {
		t.Fatal(err)
	}
	if err := m.Clean(context.Background(), "one"); err != nil {
		t.Fatal(err)
	}
	var clean string
	for _, c := range rec.Calls {
		if strings.HasPrefix(c, "make ") && strings.HasSuffix(c, " clean") {
			clean = c
		}
	}
	if !strings.Contains(clean, kbuildLocalVersion) {
		t.Errorf("clean ran %q, without %s", clean, kbuildLocalVersion)
	}
	rec.Fail["make "] = errors.New("make: *** failed")
	if err := m.Clean(context.Background(), "one"); err == nil {
		t.Error("Clean dropped make's error")
	}
}

func TestAppCleanReportsErrors(t *testing.T) {
	rec := executor.NewRecorder()
	_, a, _ := testBuilders(t, rec)
	if err := a.CreateApp("hello"); err != nil {
		t.Fatal(err)
	}
	rec.Fail["make clean"] = errors.New("make: *** failed")
	if err := a.Clean(context.Background(), "hello"); err == nil {
		t.Error("app Clean dropped make's error")
	}
}
