package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A project root set by hand survives a save and reload, the paths derived
// from it follow it, and a default toolchains_dir is not written (A3-E4,
// docs/developer/a3-minors-a-20261225.md, C1).
func TestSaveKeepsAProjectRootSetByHand(t *testing.T) {
	root := t.TempDir()
	changeDir(t, root)
	t.Setenv("HOME", filepath.Join(root, "home"))
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(root, "elsewhere")
	cfg.Paths.ProjectRoot = other
	cfg.Paths.ModulesDir = filepath.Join(other, "examples", "modules")
	path := filepath.Join(root, "elmos.yaml")
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "toolchains_dir:") && !strings.Contains(string(data), "toolchains_dir: \"\"") {
		t.Errorf("saved file names the default toolchains_dir:\n%s", data)
	}
	again, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if again.Paths.ProjectRoot != other {
		t.Errorf("project_root after reload = %q, want %q", again.Paths.ProjectRoot, other)
	}
	if want := filepath.Join(other, "examples", "modules"); again.Paths.ModulesDir != want {
		t.Errorf("modules_dir after reload = %q, want %q", again.Paths.ModulesDir, want)
	}
}
