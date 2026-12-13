# The getting-started path in CI (design and expectations)

Owner on 2026-12-13: "Approve" (the ELMOS maintenance batch, moved from
2027-01-04 to this week). Closes the open part of "the commands no audit
ran" (ELMOS-POSITIONING section 7, item 3): `qemu run`, `qemu debug` and
`kernel build` for every architecture had never run outside the owner's
Mac.

## Design [P]

`scripts/ci/getting-started.sh ARCH` runs the path of
[getting started](../user/getting-started.md) on a hosted macOS runner,
without prompts:

1. `elmos init ci`, `elmos arch ARCH`;
2. `elmos kernel clone` (shallow, pinned, patched),
   `elmos kernel config defconfig`, `elmos kernel build`;
3. `elmos rootfs create` (OCI engine, `alpine:3`);
4. `elmos qemu run` until the guest prints "System ready." (the line
   elmos's `/init` prints), then QEMU is stopped;
5. `elmos qemu debug`: QEMU waits for a debugger; the script connects to
   the GDB port and checks that the stub answers `qSupported`.

`.github/workflows/getting-started.yml` runs it for `arm64`, `arm` and
`riscv`, weekly, on request, and on pull requests that change the
workflow or the script. Not a required check: macOS runners are often not
available (see `macos.yml`).

Not covered: `elmos gdb`. It needs the cross GDB from an elmos toolchain
(`toolchains build`, 30 to 60 minutes per target) and opens GDB's text UI,
which needs a terminal. Step 5 checks the half that elmos itself starts.

## Expectations

| Row | Check | Expected |
| - | - | - |
| G1 | build, `init`, `arch` | pass on all three |
| G2 | `kernel clone` | pass on all three (the same source) |
| G3 | `kernel config defconfig` and `kernel build` | arm64 passes [P, the audit built it on the owner's Mac]; arm and riscv: not predicted [?] |
| G4 | `rootfs create` | arm64 passes [P]; arm and riscv: not predicted [?] |
| G5 | `qemu run` to "System ready." within 10 minutes | arm64 passes [P]; arm and riscv: not predicted [?] |
| G6 | `qemu debug` answers `qSupported` on port 1234 | passes where G3 and G4 pass [P] |

A failure in a row marked [?] is a finding: recorded, then fixed with a
test first where the cause is in elmos, or listed as a limit where it is
the host.

## Results

First run (49079310932): G1's `init` passed and then every architecture
failed at `arch` with "build:: command not found" [F]. `init` had written
its configuration over the binary: with a config type set, viper takes a
file named exactly `elmos` in a search path for the configuration, and
`build/` is a search path where the documented build puts the binary [F].
Fixed in #59, test first (the test failed on the old loader with "yaml:
control characters are not allowed"). It hit everyone who followed
[installation](../user/installation.md) from a fresh checkout without an
`elmos.yaml` [I].

Second run (49081530168, after #59):

| Row | arm64 | arm | riscv |
| - | - | - | - |
| G1 to G6 | all pass | all pass | all pass |
| Job time | 46 min | 24 min | 16 min |

G1 to G6 hold for all three, including the rows marked [?] [F]. The GDB
stub answered `qSupported` with `PacketSize=20020` on each [F]. `elmos gdb`
stays outside the check, as designed.
