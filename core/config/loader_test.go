package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadSearchOrderDoesNotCreateConfig(t *testing.T) {
	root := t.TempDir()
	changeDir(t, root)
	home := filepath.Join(root, "home")
	t.Setenv("HOME", home)

	// With no config, loading uses defaults and leaves the workspace untouched.
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConfigFile != "" || cfg.Build.Arch != DefaultArch {
		t.Fatalf("no-config load = (%q, %q)", cfg.ConfigFile, cfg.Build.Arch)
	}
	assertMissing(t, filepath.Join(root, "build"))
	assertMissing(t, filepath.Join(root, "elmos.yaml"))

	homeConfig := filepath.Join(home, ".config", "elmos", "elmos.yaml")
	writeConfig(t, homeConfig, "riscv")
	cfg, err = Load("")
	if err != nil || cfg.Build.Arch != "riscv" {
		t.Fatalf("home config: arch=%q, err=%v", cfg.Build.Arch, err)
	}
	assertMissing(t, filepath.Join(root, "build"))

	writeConfig(t, filepath.Join(root, "build", "elmos.yaml"), "arm")
	cfg, err = Load("")
	if err != nil || cfg.Build.Arch != "arm" {
		t.Fatalf("build config: arch=%q, err=%v", cfg.Build.Arch, err)
	}

	writeConfig(t, filepath.Join(root, "elmos.yaml"), "arm64")
	cfg, err = Load("")
	if err != nil || cfg.Build.Arch != "arm64" {
		t.Fatalf("cwd config: arch=%q, err=%v", cfg.Build.Arch, err)
	}
}

func changeDir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}

func writeConfig(t *testing.T, path, arch string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("build:\n  arch: "+arch+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
}

func assertMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be absent, stat error: %v", path, err)
	}
}

// The documented build puts the binary at build/elmos, which is also a
// config search path; the binary must not be taken for the config file,
// or 'elmos init' writes its YAML over the binary (getting-started CI,
// docs/developer/getting-started-ci.md).
func TestLoadDoesNotTakeTheBinaryForTheConfig(t *testing.T) {
	root := t.TempDir()
	changeDir(t, root)
	t.Setenv("HOME", filepath.Join(root, "home"))
	bin := filepath.Join(root, "build", "elmos")
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("\x7fELF\x02\x01\x01 not yaml\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("load with the binary in build/: %v", err)
	}
	if cfg.ConfigFile != "" {
		t.Fatalf("config file = %q, want none", cfg.ConfigFile)
	}
}

// A configuration file that does not parse is an error, not a silent
// fall-back to defaults that the next save writes over the file
// (docs/developer/stabilization-20261217.md, S2).
func TestLoadReportsAConfigThatDoesNotParse(t *testing.T) {
	root := t.TempDir()
	changeDir(t, root)
	t.Setenv("HOME", filepath.Join(root, "home"))
	if err := os.WriteFile(filepath.Join(root, "elmos.yaml"), []byte("build: [arch: arm64\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(""); err == nil {
		t.Fatal("Load accepted an elmos.yaml that does not parse")
	}
}

// Save leaves out workspace paths that equal the defaults computed for the
// configuration's own volume, so they stay derived on reload and a later
// 'init NEWNAME' moves them (S3).
func TestSaveLeavesDerivedWorkspacePathsOut(t *testing.T) {
	root := t.TempDir()
	changeDir(t, root)
	t.Setenv("HOME", filepath.Join(root, "home"))
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "elmos.yaml")
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"kernel_dir", "rootfs_dir", "disk_image", "mount_point"} {
		if strings.Contains(string(data), key+":") && !strings.Contains(string(data), key+": \"\"") {
			t.Errorf("saved file names %s although it is derived:\n%s", key, data)
		}
	}
	again, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if again.ExplicitPaths.KernelDir || again.ExplicitPaths.RootfsDir || again.ExplicitPaths.DiskImage {
		t.Errorf("derived paths came back explicit: %+v", again.ExplicitPaths)
	}
}

// QEMU's virt machine takes at most 8 CPUs with its default GIC, so the
// default must not follow a larger host (S4).
func TestDefaultSMPIsAtMostEight(t *testing.T) {
	root := t.TempDir()
	changeDir(t, root)
	t.Setenv("HOME", filepath.Join(root, "home"))
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.QEMU.SMP < 1 || cfg.QEMU.SMP > 8 {
		t.Fatalf("qemu.smp default %d, want 1 to 8", cfg.QEMU.SMP)
	}
}
