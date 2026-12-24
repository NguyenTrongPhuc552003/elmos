# Toolchain Management

ELMOS integrates [crosstool-ng](https://crosstool-ng.github.io/) for building native cross-compilers on macOS.

## Overview

Toolchains enable cross-compilation for target architectures without VMs. ELMOS supports pre-configured targets with optimized settings.

## Supported Targets

| Target                           | Architecture | Description             |
| -------------------------------- | ------------ | ----------------------- |
| `aarch64-unknown-linux-gnu`      | ARM64        | 64-bit ARM              |
| `arm-cortex_a15-linux-gnueabihf` | ARM          | 32-bit ARM (Cortex-A15) |
| `riscv64-unknown-linux-gnu`      | RISC-V       | 64-bit RISC-V           |

## Commands

### Install crosstool-ng

```bash
./build/elmos toolchains install
```

Clones crosstool-ng's release `crosstool-ng-1.29.0` (checked to be commit
`d7a90ff1`) and builds it to `build/toolchains/crosstool-ng/`. A clone an
older ELMOS made from HEAD is kept and reported; remove
`<toolchains_dir>/crosstool-ng-src` to use the pinned release.

`toolchains build` needs `gcc` and `g++` from Homebrew under those names.
ELMOS links them in `<toolchains_dir>/host-bin`, on the build's PATH only.
Older versions put the links in `~/.local/bin`, where they hide Apple's
compiler from every shell; if `ls -l ~/.local/bin/gcc ~/.local/bin/g++`
shows links to Homebrew's `gcc-NN`, you can remove them.

### List Targets

```bash
./build/elmos toolchains list
```

Shows available configurations.

### Select Target

```bash
./build/elmos toolchains <target>
```

Example: `./build/elmos toolchains riscv64-unknown-linux-gnu`

Selection requires an initialized, mounted workspace and crosstool-ng. It writes the selected target's configuration under the workspace toolchains directory. For the supported targets above, it also saves the matching ELMOS architecture. Other sample names are passed to crosstool-ng for validation.

### Build Toolchain

```bash
./build/elmos toolchains build
```

Builds the selected toolchain (~30-60 min). Installs to `build/toolchains/install/`.

### Check Status

```bash
./build/elmos toolchains status
```

Verifies installation and environment variables.

### Show Environment

```bash
./build/elmos toolchains env
```

Displays `CROSS_COMPILE`, `PATH`, etc.

### Customize Config

```bash
./build/elmos toolchains menuconfig
```

Interactive configuration for advanced users.

### Clean Artifacts

```bash
./build/elmos toolchains clean
```

Removes build artifacts.

## Automatic Detection

Kernel, module, and app builds auto-detect installed toolchains based on selected architecture (`./build/elmos arch <arch>`).

Falls back to Homebrew LLVM if no toolchain installed.

## Custom Toolchains

For custom targets, modify configs in `assets/toolchains/configs/` and rebuild.

## Troubleshooting

- Build fails: Ensure all deps installed (`./build/elmos doctor`)
- Slow builds: Use more cores with `CT_PARALLEL_JOBS` env var
- Conflicts: Clean and rebuild
