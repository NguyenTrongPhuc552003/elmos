// Package config provides configuration management for elmos.
// This file contains configuration saving and profile management.
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

// Save saves the configuration to a YAML file.
func (cfg *Config) Save(path string) error {
	v := viper.New()
	v.SetConfigType("yaml")

	defaults := cfg.computeDefaults()
	saveCfg := cfg.prepareForSave(defaults)

	v.Set("image", saveCfg.Image)
	v.Set("build", saveCfg.Build)
	v.Set("qemu", saveCfg.QEMU)
	v.Set("paths", saveCfg.Paths)
	v.Set("profiles", saveCfg.Profiles)

	if err := ensureDir(filepath.Dir(path)); err != nil {
		return err
	}

	if err := v.WriteConfigAs(path); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// computeDefaults calculates default config for comparison: the defaults
// of THIS volume and THIS project root, so the paths derived from them stay
// derived (stabilization-20261217, S3).
func (cfg *Config) computeDefaults() *Config {
	defaults := &Config{}
	defaults.Image.VolumeName = cfg.Image.VolumeName
	defaults.Paths.ProjectRoot = cfg.Paths.ProjectRoot
	applyComputedDefaults(defaults)
	return defaults
}

// prepareForSave creates a copy with default values cleared. The project
// root is compared with the true default, the working directory: compared
// with itself it was never saved, and a root set by hand was lost on the
// next load (A3-E4, docs/developer/a3-minors-a-20261225.md).
func (cfg *Config) prepareForSave(defaults *Config) Config {
	saveCfg := *cfg
	saveCfg.Paths = clearDefaultPaths(cfg.Paths, defaults.Paths)
	saveCfg.Paths.ProjectRoot = cfg.Paths.ProjectRoot
	root := &Config{}
	applyProjectRoot(root)
	if cfg.Paths.ProjectRoot == root.Paths.ProjectRoot {
		saveCfg.Paths.ProjectRoot = ""
	}
	saveCfg.Image = clearDefaultImage(cfg.Image, defaults.Image)
	return saveCfg
}

// clearDefaultPaths clears derived path values that match defaults; the
// caller decides the project root.
func clearDefaultPaths(paths, defaults PathsConfig) PathsConfig {
	result := paths
	for _, p := range []struct {
		value, def string
		out        *string
	}{
		{paths.KernelDir, defaults.KernelDir, &result.KernelDir},
		{paths.ModulesDir, defaults.ModulesDir, &result.ModulesDir},
		{paths.AppsDir, defaults.AppsDir, &result.AppsDir},
		{paths.LibrariesDir, defaults.LibrariesDir, &result.LibrariesDir},
		{paths.PatchesDir, defaults.PatchesDir, &result.PatchesDir},
		{paths.RootfsDir, defaults.RootfsDir, &result.RootfsDir},
		{paths.DiskImage, defaults.DiskImage, &result.DiskImage},
		{paths.ToolchainsDir, defaults.ToolchainsDir, &result.ToolchainsDir},
	} {
		if p.value == p.def {
			*p.out = ""
		}
	}
	return result
}

// clearDefaultImage clears image values that match defaults.
func clearDefaultImage(image, defaults ImageConfig) ImageConfig {
	result := image
	if image.Path == defaults.Path {
		result.Path = ""
	}
	if image.MountPoint == defaults.MountPoint {
		result.MountPoint = ""
	}
	return result
}

// ensureDir creates a directory if it doesn't exist.
func ensureDir(dir string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create config directory %s: %w", dir, err)
	}
	return nil
}

// ApplyProfile applies a named profile to the current configuration.
func (cfg *Config) ApplyProfile(name string) error {
	profile, ok := cfg.Profiles[name]
	if !ok {
		return fmt.Errorf("profile not found: %s", name)
	}

	if profile.Arch != "" {
		cfg.Build.Arch = profile.Arch
	}
	if profile.Jobs > 0 {
		cfg.Build.Jobs = profile.Jobs
	}
	if profile.Memory != "" {
		cfg.QEMU.Memory = profile.Memory
	}
	if profile.CrossCompile != "" {
		cfg.Build.CrossCompile = profile.CrossCompile
	}

	return nil
}

// GetArchConfig returns the architecture configuration for the current build arch.
func (cfg *Config) GetArchConfig() *ArchConfig {
	return GetArchConfig(cfg.Build.Arch)
}
