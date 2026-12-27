# KDAL's code runs isolated in the demo release (R4-7, 2026-12-27)

**[F]** observed, **[S]** read in the code, **[P]** proposal.

**The problem [S].** The independent review R4 found that the demo release's
`build` job, which later holds `contents: write` for the draft, runs KDAL's
code (`kernel-prepare.sh` and KDAL's Kbuild, `make M=kdal`). A3-E3 had kept
the token out of those steps, but that code could still append to
`$GITHUB_ENV` or `$GITHUB_PATH` (a `gh` of its own before the draft step) or
change files in the workspace. That includes `build/sdk`, whose `Image.gz` and
`rootfs.ext4.gz` the demo ships "unchanged": `kernel-prepare.sh` writes into
the directory it is given.

**Why not two jobs.** The fix proposed in R4 (build without the token,
publish with it, an artifact between them) is ruled out by the demo release's
own rule: the repository is public, and an Actions artifact can be downloaded
by any signed-in user, which would publish the assets before the owner's yes
on the draft (`demo-release.md`).

**The change [P].**

- `scripts/ci/kdal-isolated-build.sh SDK_DIR KDAL_DIR WORK_DIR` runs KDAL's
  two steps in `ubuntu:24.04` by digest (the release and clang 18 the SDK
  kernel was built with). The container gets a copy of the SDK (`WORK_DIR/kbuild`)
  and the KDAL tree, nothing else: not the workspace, not the runner's file
  commands, not `build/sdk`. Afterwards `build/sdk` is checked against its
  own `SHA256SUMS`.
- `demo-release.yml`: KDAL's `qemu-test-device.json` is copied out before
  KDAL's code runs; D2 calls the script; the vermagic check stays on the
  runner. The MANIFEST says which Alpine release the root file system holds
  (recorded from SDK build 17 on).
- A `pull_request` job `kdal-isolated` (read and package-read tokens only,
  no draft) builds `kdal.ko` that way from the pins on haven's main, then
  runs a negative control: a KDAL tree whose `kernel-prepare.sh` appends to
  the job's `$GITHUB_ENV` and `$GITHUB_PATH` and to `Image.gz` must change
  none of them.

| Row | Check | Expected | Result |
|---|---|---|---|
| I1 | `kdal-isolated` on this pull request | `kdal.ko` built in the container, vermagic matches the SDK release | **holds**: `vermagic: 6.18.0 SMP preempt mod_unload aarch64` (SDK release 6.18.0), KDAL at haven main's pin, SDK at its pin [F] |
| I2 | negative control | the tree's build fails; `$GITHUB_ENV`, `$GITHUB_PATH` hold nothing of it; `build/sdk` matches its `SHA256SUMS` | **holds**: inside the container the tree's writes to the job's files failed (`cannot create /home/runner/work/_temp/_runner_file_commands/set_env_...: Directory nonexistent`, the same for `add_path_...`); its append to `/k/Image.gz` reached only the copy; neither file holds its line; `build/sdk` checks [F] |
| I3 | the next demo release (on demand) | D1 to D8 as before, kdal.ko from the container | (to fill when the owner asks for a demo release) |
