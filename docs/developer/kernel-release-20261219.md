# The kernel release of an ELMOS-built kernel (EL-10, 2026-12-19)

**Status:** design and expectations, written before the change.
**[F]** observed, **[I]** inference, **[P]** proposal or prediction.

## The problem

The SDK (`sdk.yml`) builds Linux 6.18 from the kernel.org tarball: no git,
so its release is `6.18.0` and `kdal.ko` and every module built against
the SDK carry vermagic `6.18.0`. `elmos kernel clone` makes a git checkout
of tag `v6.18` and applies ELMOS's patches, so the tree has local changes,
and `elmos kernel build` passes no `LOCALVERSION`. The kernel's
`scripts/setlocalversion` then appends `-dirty` (owner's records,
`STABILIZATION.md`, EL-10): a module built against the SDK would not load
in an ELMOS-built kernel, nor the reverse.

**Observed first [F]** (before this record, the kernel's own
`scripts/setlocalversion` from Linux 6.6, run on a git tree tagged `v6.18`
with `KERNELVERSION=6.18.0`):

| `CONFIG_LOCALVERSION_AUTO` | tree | `LOCALVERSION` unset | `LOCALVERSION=` |
|---|---|---|---|
| y | clean | `6.18.0` | |
| y | changed | `6.18.0-dirty` | `6.18.0-dirty` |
| n | clean | `6.18.0` | |
| n | changed | `6.18.0-dirty` | `6.18.0` |

Only `CONFIG_LOCALVERSION_AUTO=n` with an empty `LOCALVERSION` gives the
SDK's release from a patched tree; `LOCALVERSION_AUTO` defaults to `y`.

## The change [P]

- After a non-interactive `elmos kernel config` (`defconfig`, `tinyconfig`,
  `kvm_guest.config`), ELMOS disables `CONFIG_LOCALVERSION_AUTO`
  (`scripts/config`, then `olddefconfig`), as it already forces options
  for `kvm_guest.config`. After `menuconfig`, `xconfig` or `nconfig` the
  person's choice stands.
- `elmos kernel build` passes `LOCALVERSION=` to make.
- `scripts/ci/getting-started.sh` gains row G5-release: the console of
  G5's boot must say `Linux version 6.18.0 ` (the SDK's release, from
  `sdk/versions.env`).

## Expectations

| Row | Check | Expected |
|---|---|---|
| R1 | getting started on this pull request with only the new row (first commit) | G5-release fails on arm64, arm and riscv: `Linux version 6.18.0-dirty` [P, from the table] |
| R2 | getting started with the change | every row ok, G5-release included, on the three |
| R3 | `go test ./...` and the other CI jobs | pass |

## Results (pull request #66)

| Row | Result |
|---|---|
| R1 | holds: run 50496485284 (first commit, `861fcc8`): rows G1 to G5-run ok, G5-release FAIL on arm64, arm and riscv, each `got: Linux version 6.18.0-dirty` [F] |
| R2 | holds: run 50498391739 (the change, `3f2ad76`): 9 of 9 rows ok on arm64, arm and riscv, each `got: Linux version 6.18.0` [F] |
| R3 | holds: `go vet`, `go test`, the build and the quality gate pass on the change [F] |

There is no unit test of `KernelBuilder`: the end-to-end row on the real
patched tree for three architectures is the check. KDAL's
`scripts/ci/kernel-prepare.sh` already says the old hand-made kernel
release carried `-dirty` from ELMOS's macOS patch, the same cause seen
from the other side.
