# A module built after `elmos module header` matches the SDK kernel (R2-E1, 2026-12-20)

**[F]** observed, **[S]** source, **[I]** inference, **[P]** prediction.

**The problem.** EL-10 (`kernel-release-20261219.md`) made `elmos kernel
build` pass `LOCALVERSION=` so a patched tree's release stays `6.18.0`.
`elmos module header` runs `make modules_prepare`
(`core/domain/builder/module.go`, `PrepareHeaders`) without it [F, read].
`modules_prepare` regenerates `include/config/kernel.release` through
`scripts/setlocalversion` [S, Linux's top Makefile], and the EL-10 record's
own table gives `6.18.0-dirty` for a patched tree with
`CONFIG_LOCALVERSION_AUTO=n` and `LOCALVERSION` unset [S]. A module built
next would then carry vermagic `6.18.0-dirty` and not load in the SDK
kernel [I]. Found by the independent review of 2026-12-20; getting started
has no module row, so nothing checks it [F].

**The change [P].** One helper gives every kernel-tree `make` that can
regenerate the release (kernel build, `modules_prepare`, the module build)
the same `LOCALVERSION=`. A new getting-started row, G7-module, creates a
module, runs `elmos module header` and `elmos module build`, and reads the
module's vermagic.

| Row | Check | Expected | Result |
|---|---|---|---|
| V1 | getting started with only the G7-module row (first commit) | G7-module FAIL on arm64, arm and riscv: vermagic `6.18.0-dirty` [P] | holds: run 50650485688 (`14549d9`), G1 to G6 ok, G7-module FAIL on all three, `got: vermagic 6.18.0-dirty` [F] |
| V2 | getting started with the change | G1 to G7 ok on all three: vermagic `6.18.0` | holds: run 50654027227 (`a686087`), all rows ok on arm64, arm and riscv, `got: vermagic 6.18.0` [F] |
| V3 | CI (tests on Ubuntu and Windows, gate) | pass | holds: run 50654027217, with `TestKernelTreeArgsKeepTheRelease` [F] |
