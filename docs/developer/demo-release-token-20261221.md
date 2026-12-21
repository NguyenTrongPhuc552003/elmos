# The demo release job's write token (A3-E3, A3-E14, 2026-12-21)

**[F]** observed, **[P]** proposal.

**The problem [F, read].** `demo-release.yml`'s build job has
`contents: write` and set `GH_TOKEN` for every step; its three checkouts
kept the token in `.git/config` (`persist-credentials` defaults to true).
The job runs code from other repositories, KDAL's `kernel-prepare.sh` and
Kbuild, at the repository and commit named by haven's
`ecosystem.lock.json` at a free-form `haven_ref`. A ref whose lock file
named another KDAL repository would run that code with a token that can
rewrite this repository's release assets (with A3-E2, code on users'
machines). `sdk.yml` wrote `${{ secrets.GITHUB_TOKEN }}` into its scripts;
`setup-oras` was pinned by a movable tag in both.

**The change [P].**

- `GH_TOKEN` only on the steps that call `gh` (the tag check, the draft,
  the macOS download, the mark), not on the job;
- every checkout in `demo-release.yml` and `sdk.yml` with
  `persist-credentials: false`;
- `haven_ref` must be `main`, a `vX.Y.Z` or `try-YYYYMMDD.N` tag or a full
  commit, checked before haven is checked out;
- the lock's KDAL repository must be `NguyenTrongPhuc552003/kdal`;
- `sdk.yml` passes its token through `env`;
- `setup-oras` pinned by commit (`7aaaa39`, what CI resolved `v2` to).

| Row | Check | Expected | Result |
|---|---|---|---|
| T1 | read: no step that runs KDAL's code (`kernel-prepare.sh`, `make M=kdal`) has `GH_TOKEN` or a persisted token | none | |
| T2 | the pull request's CI | passes | |
| T3 | the next demo release or SDK run (they publish, so not dispatched for this) | passes; checked when it runs | |
