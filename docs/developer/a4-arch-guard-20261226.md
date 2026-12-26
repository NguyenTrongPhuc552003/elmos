# A build stops on another architecture's .config (A4-E1, 2026-12-26)

**[F]** observed, **[I]** inference, **[P]** proposal.

**The problem [F].** ELMOS builds the kernel in its source tree: `make -C
<kernel_dir> ARCH=<arch>`, with no `O=` directory per architecture.
`elmos arch <x>` changes only the configured architecture, so the next
`elmos kernel build` or `elmos module build` runs with the other
architecture's `.config` and objects (EL-05 of the stabilization register,
an inference until the fourth audit read it in the code).

**The change [P].** Before `make`, the kernel and module builds read the
first lines of `<kernel_dir>/.config`. Kconfig writes the architecture
there (`# Linux/arm64 6.18.0 Kernel Configuration`); when it is not the
configured one, the build stops and says what to do:

```
the kernel tree is configured for arm64, the build is for riscv: run
'elmos kernel clean' and 'elmos kernel config' for riscv, or
'elmos arch arm64' to go back
```

A tree without a `.config`, or a header without an architecture, is left
to `make` as before. Per-architecture build directories, the full fix,
stay with the board stream in February (O4).

| Row | Check | Expected | Result |
|---|---|---|---|
| G1 | test-only commit `419b29b` | the tests fail at main (`configArch` does not exist) | **holds by construction** [S]: the test file calls `configArch`, which main does not define, so the package does not compile; not run separately in CI |
| G2 | `configArch` | reads arm64, riscv and arm from the header; "" without one | **holds**: ci run 51956853712, Linux and Windows [F] |
| G3 | kernel build, arm64 `.config` | arch riscv and arm refused with both names and no `make`; arch arm64 runs `make`; no `.config` runs `make` | **holds** on Linux (ci run 51956853712); skipped on Windows, where kbuild refuses the drive colon of the temporary path (the first run showed it) [F] |
| G4 | module build, arm64 tree | arch riscv refused with no `make`; arch arm64 runs `make` | **holds** on Linux (ci run 51956853712); skipped on Windows as G3 [F] |
