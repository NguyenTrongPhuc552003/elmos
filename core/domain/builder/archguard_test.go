package builder

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	elconfig "github.com/NguyenTrongPhuc552003/elmos/core/config"
	elcontext "github.com/NguyenTrongPhuc552003/elmos/core/context"
	"github.com/NguyenTrongPhuc552003/elmos/core/domain/toolchain"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
	"github.com/NguyenTrongPhuc552003/elmos/core/ui"
)

const armConfig = "#\n# Automatically generated file; DO NOT EDIT.\n# Linux/arm64 6.18.0 Kernel Configuration\n#\nCONFIG_CC_VERSION_TEXT=\"clang\"\n"

func TestConfigArchReadsTheKconfigHeader(t *testing.T) {
	for in, want := range map[string]string{
		armConfig: "arm64",
		"#\n# Automatically generated file; DO NOT EDIT.\n# Linux/riscv 6.18.0 Kernel Configuration\n": "riscv",
		"# Linux/arm 6.6.0-rc1 Kernel Configuration\n":                                                 "arm",
		"CONFIG_X=y\n": "",
		"":             "",
	} {
		if got := configArch(in); got != want {
			t.Errorf("configArch(%q) = %q, want %q", in, got, want)
		}
	}
}

func makeCalls(rec *executor.Recorder) int {
	n := 0
	for _, c := range rec.Calls {
		if strings.HasPrefix(c, "make ") {
			n++
		}
	}
	return n
}

// buildsOnlyOnUnix skips a test that goes through a kernel build: kbuild
// paths cannot hold a drive colon, and ELMOS builds kernels on macOS and
// Linux only (the check itself, configArch, is tested everywhere).
func buildsOnlyOnUnix(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("kernel builds run on macOS and Linux; a Windows temporary path has a drive colon kbuild refuses")
	}
}

// A4-E1 (EL-05): after `elmos arch riscv` the tree's .config is still the
// arm64 one; building with it would mix the two, so the build stops first.
func TestKernelBuildRefusesAnotherArchitecturesConfig(t *testing.T) {
	buildsOnlyOnUnix(t)
	for _, tc := range []struct {
		config, arch string
		refused      bool
	}{
		{armConfig, "riscv", true},
		{armConfig, "arm", true},
		{armConfig, "arm64", false},
		{"", "riscv", false}, // no .config yet: make says so itself
	} {
		rec := executor.NewRecorder()
		m, _, cfg := testBuilders(t, rec)
		_ = m
		cfg.Build.Arch = tc.arch
		if err := os.MkdirAll(cfg.Paths.KernelDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if tc.config != "" {
			if err := os.WriteFile(filepath.Join(cfg.Paths.KernelDir, ".config"), []byte(tc.config), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		fs := filesystem.NewOSFileSystem()
		ctx := elcontext.New(cfg, rec, fs)
		k := NewKernelBuilder(rec, fs, cfg, ctx, toolchain.NewManager(rec, fs, cfg, ui.NewPrinter()))
		err := k.Build(context.Background(), BuildOptions{Jobs: 1})
		if tc.refused {
			if err == nil || !strings.Contains(err.Error(), "arm64") || !strings.Contains(err.Error(), tc.arch) {
				t.Errorf("arch %s on an arm64 .config: error %v, want a refusal naming both", tc.arch, err)
			}
			if makeCalls(rec) != 0 {
				t.Errorf("arch %s on an arm64 .config: make ran: %q", tc.arch, rec.Calls)
			}
		} else if err != nil || makeCalls(rec) == 0 {
			t.Errorf("arch %s, .config present %v: error %v, calls %q; want make to run", tc.arch, tc.config != "", err, rec.Calls)
		}
	}
}

// the same for a module: it builds against the kernel tree
func TestModuleBuildRefusesAnotherArchitecturesTree(t *testing.T) {
	buildsOnlyOnUnix(t)
	rec := executor.NewRecorder()
	m, _, cfg := testBuilders(t, rec)
	if err := m.CreateModule("hello"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfg.Paths.KernelDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.Paths.KernelDir, ".config"), []byte(armConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg.Build.Arch = "riscv"
	if err := m.Build(context.Background(), "hello"); err == nil || makeCalls(rec) != 0 {
		t.Fatalf("module on an arm64 tree with arch riscv: error %v, calls %q", err, rec.Calls)
	}
	cfg.Build.Arch = "arm64"
	if err := m.Build(context.Background(), "hello"); err != nil || makeCalls(rec) == 0 {
		t.Fatalf("module on an arm64 tree with arch arm64: error %v, calls %q", err, rec.Calls)
	}
}

// writeArmTree writes an arm64 .config into the test kernel tree.
func writeArmTree(t *testing.T, kernelDir string) {
	t.Helper()
	if err := os.MkdirAll(kernelDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(kernelDir, ".config"), []byte(armConfig), 0o644); err != nil {
		t.Fatal(err)
	}
}

// E5-3: a config type that starts from the tree's .config (oldconfig,
// olddefconfig, the editors, kvm_guest.config, localmodconfig) would write
// the arm64 options back for riscv, so it is refused before any command;
// a type that writes a new .config (defconfig and the all*config types)
// runs.
func TestConfigureRefusesAnotherArchitecturesConfigUnlessItRegenerates(t *testing.T) {
	buildsOnlyOnUnix(t)
	regenerates := map[string]bool{"defconfig": true, "tinyconfig": true, "allnoconfig": true,
		"allyesconfig": true, "allmodconfig": true}
	for _, configType := range elconfig.KernelConfigTypes {
		rec := executor.NewRecorder()
		_, _, cfg := testBuilders(t, rec)
		writeArmTree(t, cfg.Paths.KernelDir)
		cfg.Build.Arch = "riscv"
		fs := filesystem.NewOSFileSystem()
		k := NewKernelBuilder(rec, fs, cfg, elcontext.New(cfg, rec, fs), toolchain.NewManager(rec, fs, cfg, ui.NewPrinter()))
		err := k.Configure(context.Background(), configType)
		if regenerates[configType] {
			if err != nil || makeCalls(rec) == 0 {
				t.Errorf("%s on an arm64 tree for riscv: error %v, calls %q; want make to run", configType, err, rec.Calls)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), "configured for arm64") {
			t.Errorf("%s on an arm64 tree for riscv: error %v, want the arch refusal", configType, err)
		}
		if len(rec.Calls) != 0 {
			t.Errorf("%s on an arm64 tree for riscv: commands ran: %q", configType, rec.Calls)
		}
		// the same tree for its own architecture
		rec2 := executor.NewRecorder()
		cfg.Build.Arch = "arm64"
		k = NewKernelBuilder(rec2, fs, cfg, elcontext.New(cfg, rec2, fs), toolchain.NewManager(rec2, fs, cfg, ui.NewPrinter()))
		if err := k.Configure(context.Background(), configType); err != nil || makeCalls(rec2) == 0 {
			t.Errorf("%s on an arm64 tree for arm64: error %v, calls %q; want make to run", configType, err, rec2.Calls)
		}
	}
}

// E5-3: modules_prepare (elmos module header) runs syncconfig on the
// tree's .config
func TestPrepareHeadersRefusesAnotherArchitecturesTree(t *testing.T) {
	buildsOnlyOnUnix(t)
	rec := executor.NewRecorder()
	m, _, cfg := testBuilders(t, rec)
	writeArmTree(t, cfg.Paths.KernelDir)
	cfg.Build.Arch = "riscv"
	if err := m.PrepareHeaders(context.Background()); err == nil || makeCalls(rec) != 0 {
		t.Fatalf("modules_prepare on an arm64 tree with arch riscv: error %v, calls %q", err, rec.Calls)
	}
	cfg.Build.Arch = "arm64"
	if err := m.PrepareHeaders(context.Background()); err != nil || makeCalls(rec) == 0 {
		t.Fatalf("modules_prepare on an arm64 tree with arch arm64: error %v, calls %q", err, rec.Calls)
	}
}
