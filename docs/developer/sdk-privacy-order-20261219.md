# The SDK's privacy check runs before the SDK is uploaded (EL-14, 2026-12-19)

**[F]** observed, **[P]** proposal.

**The problem [F].** `sdk.yml` pushes the SDK (kernel, config, root file
system) to `ghcr.io/nguyentrongphuc552003/elmos-sdk` and only then checks
that an anonymous fetch is refused. GHCR makes a package that this public
repository's workflow creates public until the owner changes it (HAVEN's
board kit showed it on 2026-12-17: its first publish was stopped by the
same kind of probe). If the package were ever new or public again, the
SDK would already be out when the check failed. The check also took any
failed fetch as "private", whatever the error.

**The change [P].** As HAVEN's `board-kit.yml`: before the upload, the
workflow pushes a harmless probe tag (`visibility-probe`, one text file),
logs out, and requires the anonymous fetch of it to fail with an
authorization or not-found error; then it uploads. The check after the
upload stays and gets the same positive control.

| Row | Check | Expected | Result |
|---|---|---|---|
| Z1 | the steps' order and conditions in `sdk.yml` (read) | probe, then publish, then the check | holds: steps "Visibility probe, before the SDK", "Publish", "Privacy check", in that order, same conditions (the job runs only on request or on a push to main touching `sdk/` or the workflow) [F] |
| Z2 | the next SDK build (the merge of this change starts one) | probe refused, SDK published, anonymous fetch refused | holds: run 50499550572 (push to main, `5fc614f`): "probe refused without credentials", "published linux-6.18-9", "anonymous fetch refused" [F] |
