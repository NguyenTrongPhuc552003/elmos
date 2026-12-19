# Stabilization, part 1 (design and expectations)

Owner on 2026-12-13: stabilize the ecosystem before the board arrives. An
independent read-only review of ELMOS (2026-12-13, at be50bf6) reported
15 findings, EL-01 to EL-15, kept in the owner's records
(`STABILIZATION.md`). This part fixes the ones that need no design
decision. The board role of ELMOS (EL-07, EL-08) waits for the owner's
decision; EL-05 (architecture switch on one kernel tree), EL-10 (`-dirty`
release), EL-13 (paths with spaces) and EL-14 (privacy check order) come
later. **[F]** observed, **[I]** inference, **[P]** proposal.

| Row | Finding | Proposal [P] |
| - | - | - |
| S1 | EL-01: `qemu debug`'s GDB stub (`-gdb tcp::PORT`) and the SSH forward (`hostfwd=tcp::PORT-:22`) listen on every interface, so a machine on the same network can reach them [F] | bind both to 127.0.0.1 |
| S2 | EL-02: a configuration file that does not parse is ignored without a word (`main` drops `Load`'s error), and the next save writes defaults over it [F] | print the error and exit 1 |
| S3 | EL-03: `Save` compares the paths with defaults computed for an empty volume name, so it always writes the workspace paths, and a later `init NEWNAME` keeps the old volume's paths [F] | compute the defaults with the configuration's own volume name |
| S4 | EL-04: `qemu.smp` defaults to the host's CPU count, but QEMU's `virt` machine with its default GICv2 takes at most 8 CPUs, so a 10 to 14 core Mac fails to start QEMU [I] | default to at most 8 |
| S5 | EL-11: `qemu debug` stops at `start_kernel`, which never hits with KASLR on [I] | add `nokaslr` to the command line in debug mode |
| S6 | EL-12: on SIGINT or SIGTERM elmos returns success and leaves QEMU running [F] | stop QEMU (cancel its context), wait for it, return an error |
| S7 | EL-15: `elmos doctor` exits 0 when required tools are missing [F] | exit 1 when any required check fails |
| S8 | EL-06: a re-run of the SDK workflow pushes over the same `linux-6.18-N` tag [F] | refuse to push when the run's tag already exists |
| S9 | EL-09: the SDK kernel's config fragment is merged without checking that its options survived `olddefconfig` [F] | fail the job for any fragment line not in the final `.config` |

## Expectations

| Row | Check | Expected |
| - | - | - |
| X1 | unit tests: the QEMU arguments in debug mode | `-gdb tcp:127.0.0.1:1234`, `hostfwd=tcp:127.0.0.1:2222-:22` (the test pins the new values), `nokaslr` in `-append` |
| X2 | unit test: `Load` on a file that does not parse | returns an error; the CLI prints it and exits 1 |
| X3 | unit test: `Save` with paths equal to the volume's computed defaults, reloaded | the file holds no `kernel_dir`, `rootfs_dir` or `disk_image`; `ExplicitPaths` all false; a second `init` with a new name moves the paths |
| X4 | unit test: the `qemu.smp` default | at most 8 |
| X5 | `go test ./...` and every CI job | pass |
| X6 | the weekly getting-started job (on request) | all rows pass on arm64, arm and riscv; G6 still answers on 127.0.0.1 |
| X7 | S8 and S9 | read in the workflow; they run with the next SDK build (no SDK build is made for this change) |

## Results (pull request #61)

| Row | Result |
| - | - |
| X1 | holds: the debug-argument tests pass with `tcp:127.0.0.1:1235`, `hostfwd=tcp:127.0.0.1:2222-:22` and `nokaslr` only in debug [F] |
| X2 | holds in part: `Load` returns the parse error, shown by the unit test [F]; that `main` prints it and exits 1 is read in the code, not run (2026-12-19: Go 1.24 here cannot fetch the 1.26 toolchain the module needs) [I] |
| X3 | holds: the saved file names no derived path, and they reload as not explicit [F] |
| X4 | holds: the default is 1 to 8 [F] |
| X5 | holds after one round: the doctor tests ran on runners missing required tools, so doctor now failed there as S7 intends; they accept exactly that error (and fail if doctor exits 0 while reporting a missing tool); the quality gate asked for QEMU's error after a signal to be used, not dropped. Every CI job then passed [F] |
| X6 | holds: the branch's run (50074218233) never got a macOS runner (cancelled after 15 minutes, no steps). Run again from `main` after the merge (2026-12-19, run 50464055888, `a33d5c4`): rows G1 to G6 ok on arm64, arm and riscv; G6 connects to the GDB stub on 127.0.0.1:1234 [F] |
| X7 | read in the workflow; runs with the next SDK build |
