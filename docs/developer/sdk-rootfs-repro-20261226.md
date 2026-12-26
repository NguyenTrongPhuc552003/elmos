# The SDK's root file system made reproducible (SDK-R1, 2026-12-26)

**[F]** observed, **[I]** inference, **[P]** proposal.

**The problem [F].** [The review of builds 10 to 12](sdk-builds-10-12-20261226.md)
found that `rootfs.ext4.gz` differs in every SDK build and that nothing
records which Alpine release it holds: `ROOTFS_IMAGE=alpine:3` is a moving
tag, `/init` gets `time.Now()`, the ext4 writer gives a writable file system
a random UUID, and `gzip -9` stores the name and time.

**The image [F].** Alpine 3.25.1 was released on 2026-12-15. Docker Hub's
tag records (stored copies of 2026-12-16 and 2026-12-22) give the same
index digest for `alpine:3.25.1` and `alpine:3`,
`sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e`
(arm64 image `sha256:b5ac4df5e99669dffdfe70f57cf3002dc86c84de66424814811c8c035428ed4a`).
**[I]** Builds 9 to 12 (2026-12-19 to 2026-12-24) therefore most likely
hold 3.25.1; the records of those builds cannot show it. The pull by digest
and the release check below confirm the digest independently of those
copies.

**The change [P].**

- `third_party/ext4/compactext4`: option `UUID` fixes the UUID of a
  writable file system (random as before without it).
- `core/domain/rootfs`: `CreateOptions.SourceDateEpoch`. Above zero, `/init`
  gets that time and the file system a UUID derived from the image reference
  and the time (SHA-256, an RFC 9562 version 8 UUID). Zero keeps today's
  behaviour, so `elmos rootfs create` is unchanged for users.
- `sdk/rootfs`: `-epoch`, `-info`, `-release`. With `-epoch` the image must
  be pinned by digest; `-info` writes the index and arm64 digests, the
  Alpine release and `PRETTY_NAME`, and `-release` refuses an image that
  holds another release.
- `sdk/versions.env`: `ROOTFS_IMAGE=alpine:3.25.1@sha256:deacde40...`,
  `ROOTFS_RELEASE=3.25.1`, `ROOTFS_EPOCH=1767225600` (2026-01-01 00:00:00
  UTC, the kernel's `KBUILD_BUILD_TIMESTAMP`).
- `sdk.yml`: the root file system is built twice and must give the same
  `rootfs.ext4.gz` (`gzip -9 -n`); the manifest adds the digests, release,
  source date and `"reproducible": true`. The push trigger also covers
  `core/domain/rootfs/**` and `third_party/ext4/**`, which make the root
  file system. A new pull-request job `rootfs` runs the same double build
  and a negative control (`alpine:3` refused); the publishing job runs only
  on `main` or on request and keeps `packages: write` to itself.

Moving the image is a reviewed change, like moving `LINUX_SHA256`: a new
digest and `ROOTFS_RELEASE` in one commit.

## Results

| Row | Check | Expected | Result |
|---|---|---|---|
| P1 | test-only commit `66e7704` | the new tests fail (they need `UUID`, `SourceDateEpoch`, the new `withInit`, `pinned`, `release`) | **holds**, locally with Go 1.25 (the session cannot fetch Go 1.26): `go vet ./third_party/ext4/...` stops at `undefined: UUID`; the other packages do not compile without the change either [F] |
| P2 | the tests with the change, Linux and Windows (pull request CI; macOS runs in its daily workflow) | pass: a fixed UUID gives the same ext4 bytes, a random one differs; `Create` with a source date is reproducible and the UUID follows the image reference; `/init` takes the given time; `pinned` refuses `alpine:3`, a tag without digest and a short digest; `release` reads 3.25.1 and refuses an image without `/etc/alpine-release` | **holds**: ci run 51923521656, vet, test, build on ubuntu-latest and windows-latest [F] |
| P3 | pull-request job `rootfs` | the pinned image pulls for arm64, holds 3.25.1, two builds give the same hash, the two info files match; `alpine:3` refused | **holds**: run 51923521555 pulled arm64 `sha256:b5ac4df5...` (the digest Docker Hub's copies gave), Alpine 3.25.1, "Alpine Linux v3.25"; both builds `98fb637face36bff171d6923005176e6f4de6988c4c8e10e496d7628c910c46a`, also equal to the earlier run 51923265776; `alpine:3` refused [F] |
| P4 | build on `main` after the merge (run 51923892826, run number 17) | double build equal, smoke boot passes, manifest lists the digests and release, published privately | **holds**: both builds `98fb637f...` (the hash of the two pull-request runs too); `Image.gz`, `config`, `Module.symvers`, `kernel.release` identical to builds 9 to 12; smoke boot powered off with exit status 0; Alpine 3.25.1, arm64 `sha256:b5ac4df5...`; probe and anonymous fetch refused; published `linux-6.18-17`, manifest digest `sha256:c4a7fd5d26b18a899bc202a19e158c8e637c3267c983b201db4e9aa248ced88a` [F] |
| P5 | the next SDK build from any later change to the inputs | `rootfs.ext4.gz` equal to `98fb637f...` if the root file system inputs did not change | **holds**: `linux-6.18-19` (run number 19, after the action pins of elmos #85) has `rootfs.ext4.gz` `98fb637face36bff171d6923005176e6f4de6988c4c8e10e496d7628c910c46a` and `Image.gz` `1601273de524a0d4...`, both as build 17 [F] |

**Found on the way [F].** The first run of the `rootfs` job recorded an
empty `os_release`: Alpine's `/etc/os-release` is a link to
`/usr/lib/os-release`. A test with the link, then the fix (commit
"reads os-release through Alpine's link"). The quality gate also caught an
unchecked `Close` (errcheck), fixed before merge.

**Run numbers [F].** The tag is `linux-6.18-<run number>`, and since this
change pull-request runs of `sdk.yml` take run numbers too: runs 13 to 16
were pull-request checks, so the first reproducible build is
`linux-6.18-17` and the published tags have gaps from now on. HAVEN's
`ecosystem.py newest_tag` takes the largest number and `check-sdk` compares
the manifest's run with the pin, so gaps do not affect either [F].
