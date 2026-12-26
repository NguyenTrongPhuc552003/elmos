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
| P1 | test-only commit at main | the new tests fail (they need `UUID`, `SourceDateEpoch`, the new `withInit`, `pinned`, `release`) | (to fill) |
| P2 | the tests with the change, Linux, macOS, Windows | pass: a fixed UUID gives the same ext4 bytes, a random one differs; `Create` with a source date is reproducible and the UUID follows the image reference; `/init` takes the given time; `pinned` refuses `alpine:3`, a tag without digest and a short digest; `release` reads 3.25.1 and refuses an image without `/etc/alpine-release` | (to fill) |
| P3 | pull-request job `rootfs` | the pinned image pulls for arm64, holds 3.25.1, two builds give the same hash, the two info files match; `alpine:3` refused | (to fill) |
| P4 | build 13 on `main` | double build equal, smoke boot passes, manifest lists the digests and release, published privately | (to fill) |
| P5 | build 14 (the next SDK build, from any later change to the inputs) | `rootfs.ext4.gz` hash equal to build 13's if the root file system inputs did not change | (to fill when it runs) |
