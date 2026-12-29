package commands

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/NguyenTrongPhuc552003/elmos/core/config"
	elcontext "github.com/NguyenTrongPhuc552003/elmos/core/context"
	"github.com/NguyenTrongPhuc552003/elmos/core/domain/builder"
	"github.com/NguyenTrongPhuc552003/elmos/core/domain/patch"
	"github.com/NguyenTrongPhuc552003/elmos/core/domain/toolchain"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
	"github.com/NguyenTrongPhuc552003/elmos/core/ui"
)

// gitAndPatchCalls drops the volume checks (hdiutil) that RunEWithContext makes.
func gitAndPatchCalls(rec *executor.Recorder) []string {
	var out []string
	for _, c := range rec.Calls {
		if strings.HasPrefix(c, "git ") || strings.HasPrefix(c, "patch ") {
			out = append(out, c)
		}
	}
	return out
}

func newKernelTestContext(t *testing.T) (*Context, *executor.Recorder) {
	t.Helper()
	cfg := &config.Config{}
	cfg.Paths.KernelDir = filepath.Join(t.TempDir(), "linux")
	cfg.Build.Arch = "arm64"
	rec := executor.NewRecorder()
	// a mounted volume: with no mount point the empty image path matched
	// hdiutil's empty output as a substring (A3-E13)
	cfg.Image.MountPoint = t.TempDir()
	rec.Outputs["mount"] = "/dev/disk4s1 on " + cfg.Image.MountPoint + " (apfs, local)\n"
	fs := filesystem.NewOSFileSystem()
	return &Context{Config: cfg, FS: fs, Exec: rec, Printer: ui.NewPrinter(),
		AppContext:   elcontext.New(cfg, rec, fs),
		PatchManager: patch.NewManager(rec, fs, cfg)}, rec
}

// Audit E10: the clone was a full, unpinned mainline history (12 minutes,
// several GB) and the shipped macOS patches were never applied.
func TestKernelCloneIsPinnedShallowAndPatched(t *testing.T) {
	ctx, rec := newKernelTestContext(t)
	cmd := buildKernelCloneCmd(ctx)
	cmd.SetContext(context.Background())
	cmd.SetArgs(nil)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	calls := gitAndPatchCalls(rec)
	if len(calls) == 0 {
		t.Fatal("no command ran")
	}
	want := "git clone --depth 1 --branch " + config.DefaultKernelRef + " " +
		config.DefaultKernelURL + " " + ctx.Config.Paths.KernelDir
	if calls[0] != want {
		t.Fatalf("clone = %q\nwant    %q", calls[0], want)
	}
	if len(patch.Builtin(config.DefaultKernelRef, "arm64")) == 0 {
		t.Fatalf("no built-in patches for %s", config.DefaultKernelRef)
	}
	patched := false
	for _, c := range calls[1:] {
		if strings.HasPrefix(c, "patch -p1 --forward -i ") {
			patched = true
		}
	}
	if !patched {
		t.Fatalf("built-in patches not applied: %v", calls)
	}
}

func TestKernelCloneFullAndNoPatches(t *testing.T) {
	ctx, rec := newKernelTestContext(t)
	cmd := buildKernelCloneCmd(ctx)
	cmd.SetContext(context.Background())
	cmd.SetArgs([]string{"--full", "--no-patches", "--ref", "v6.12"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	calls := gitAndPatchCalls(rec)
	if len(calls) != 1 || strings.Contains(calls[0], "--depth") ||
		!strings.Contains(calls[0], "--branch v6.12") {
		t.Fatalf("calls = %v", calls)
	}
}

// E5-3: `kernel config -E` edits the tree's .config with scripts/config
// before olddefconfig; an arm64 .config with arch riscv is refused before
// either runs.
func TestKernelConfigEnableRefusesAnotherArchitecturesConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("kernel builds run on macOS and Linux")
	}
	for _, tc := range []struct {
		arch    string
		refused bool
	}{{"riscv", true}, {"arm64", false}} {
		ctx, rec := newKernelTestContext(t)
		ctx.Config.Build.Arch = tc.arch
		if err := os.MkdirAll(ctx.Config.Paths.KernelDir, 0o755); err != nil {
			t.Fatal(err)
		}
		arm := "#\n# Automatically generated file; DO NOT EDIT.\n# Linux/arm64 6.18.0 Kernel Configuration\n#\n"
		if err := os.WriteFile(filepath.Join(ctx.Config.Paths.KernelDir, ".config"), []byte(arm), 0o644); err != nil {
			t.Fatal(err)
		}
		ctx.KernelBuilder = builder.NewKernelBuilder(rec, ctx.FS, ctx.Config, ctx.AppContext,
			toolchain.NewManager(rec, ctx.FS, ctx.Config, ctx.Printer))
		cmd := buildKernelConfigCmd(ctx)
		cmd.SetContext(context.Background())
		cmd.SetArgs([]string{"-E", "NETFILTER"})
		cmd.SilenceUsage, cmd.SilenceErrors = true, true
		err := cmd.Execute()
		var edits []string
		for _, c := range rec.Calls {
			if strings.Contains(c, "scripts/config") || strings.HasPrefix(c, "make ") {
				edits = append(edits, c)
			}
		}
		if tc.refused {
			if err == nil || !strings.Contains(err.Error(), "configured for arm64") || len(edits) != 0 {
				t.Errorf("-E on an arm64 .config with arch riscv: error %v, edits %q; want a refusal and none", err, edits)
			}
		} else if err != nil || len(edits) == 0 {
			t.Errorf("-E on an arm64 .config with arch arm64: error %v, edits %q; want scripts/config and make", err, edits)
		}
	}
}
