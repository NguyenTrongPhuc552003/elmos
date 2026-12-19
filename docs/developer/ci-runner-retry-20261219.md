# CI: one retry when a hosted runner never came (2026-12-19)

**Status:** design and expectations, written before the change.
**[F]** observed, **[I]** inference, **[P]** proposal.

## The problem [F]

Between 2026-12-14 and 2026-12-18, five scheduled or push runs of
`macos`, `getting started` and `first boot` on `main` ended red. In each,
the macOS job has no steps and no runner, and GitHub's annotation says
"The job was not acquired by Runner of type hosted even after multiple
attempts" (with "jobs targeting macOS arm64 runners may experience longer
queue times"). The job is cancelled after 15 minutes. No ELMOS code ran,
so these runs are not results, but they read as failures. Re-run by hand
on 2026-12-19, all three of the latest ones passed (`macos` run
50272273083, `first boot` 49373826960, attempt 2).

## The change [P]

`.github/workflows/runner-retry.yml` runs when `macos`, `getting started`
or `first boot` completes on `main`. `scripts/ci/runner-retry.py` reads the
run's jobs and retries the failed jobs once (`gh run rerun --failed`) only
when all of these hold: it is the run's first attempt, the run did not
succeed, and every failed or cancelled job has no steps and carries
GitHub's annotation "not acquired by Runner" (it never got a machine). A
job a person cancelled has no steps either, but no such annotation. A job that started and failed is never retried, so a real
failure stays red; a second capacity miss stays red too. The workflow has
`actions: write` and nothing else.

## Expectations

| Row | Check | Expected |
| - | - | - |
| Q1 | `scripts/ci/test_runner_retry.py` on job lists shaped like the API's (the three runs above, a real failure, a mix, a second attempt, a success, a job cancelled by a person) | retry only for the three runner misses on attempt 1 |
| Q2 | `runner-retry.yml` after the next `macos` run on `main` | the job runs and logs its decision ("nothing to retry" when the run passed): the trigger and the token work |
| Q3 | the next runner miss on `main` | retried once, without a person; recorded when it happens |

## Results (pull request #62)

| Row | Result |
| - | - |
| Q1 | holds: 6 tests pass in CI and locally [F]. The workflow's own commands, run by hand against real runs, decide "retry" for ELMOS's miss (macos 50272273083, attempt 1), "no" for its second attempt, and "no: started and failed" for three real failures (kdal 44885116332, elmos 50074227619, haven 50460355374) [F] |
| Q2 | holds: `macos` run 50464950365 on `main` (passed) triggered `runner retry`, which skipped itself as the run passed (50464976972, 50465095570) [F] |
| Q3 | open until the next runner miss |
