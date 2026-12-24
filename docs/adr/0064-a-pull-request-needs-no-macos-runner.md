# 0064. The CI of a pull request needs no macOS runner

- **Status:** Accepted
- **Date:** 2026-12-24
- **Deciders:** the owner (on 2026-12-24)

## Context

- Four jobs of `ci.yml` ran on the runner `macos-latest` for each pull
  request: `go darwin/arm64`, `contract macos-latest`,
  `workflow-parity macos-latest` and `install macos-latest`.
- GitHub often had no macOS runner. A job then waited 15 minutes and failed
  with "The job was not acquired by Runner of type hosted even after multiple
  attempts", and it ran no step. On 2026-12-24 this happened two times on pull
  request #373 and on two jobs of pull request #372. No change of a pull
  request can repair it.
- The contract test and the parity test give the same result on Ubuntu:
  `contract: 78 of 78 passed` and `parity: 17 of 17 cases equal` (run on
  Ubuntu 26.04 on 2026-12-24).
- Go builds and vets the macOS program on Ubuntu (`GOOS=darwin`). It cannot
  run the macOS tests there.
- `install.sh` runs only on macOS.
- The workflow `fresh-machine` runs the install line and the setup on
  `macos-latest` at each published release
  ([0018](0018-real-runs-on-the-owners-machines.md)).

## Decision

- No job of `ci.yml` runs on a macOS runner.
- The jobs `contract` and `workflow-parity` run on `windows-latest` and
  `ubuntu-latest`.
- The job `go darwin/arm64` runs on `ubuntu-latest`: it builds the macOS
  program, and runs `go vet` for macOS on the code and on each goal suite.
  It runs no test.
- The job `install` runs only on `windows-latest`.
- macOS is tested at a release: the workflow `fresh-machine` on
  `macos-latest`. A person can also start it by hand for a commit
  (`source: build`).

## Consequences

- A pull request does not wait for a macOS runner, and it does not fail
  because GitHub has none.
- A defect that shows only on macOS is found at the release, or when a person
  starts `fresh-machine`, and not in the pull request. This holds for the Go
  tests of the macOS code in `internal/platform` and `internal/backend`, and
  for `install.sh`.
- A pull request that changes `install.sh` or the macOS code of
  `internal/platform` or `internal/backend` needs a run of `fresh-machine`
  with `source: build` before the merge. Put its link in the `## Verify`
  section.
- The frozen goal suite `goals/2026-11-20-text-to-speech` reads the job
  `contract macos-latest`. Its row passed when the spec ended, and it does
  not pass on a commit after this decision. Nobody edits a frozen suite
  ([0021](0021-goal-suites-are-go-test-packages.md)).
- This record supersedes two rules: "the CI jobs `install windows-latest` and
  `install macos-latest` test both scripts on each pull request" of
  [0015](0015-one-install-line.md), and "the oracle of macOS in an epic is the
  runner `macos-latest`" of [0018](0018-real-runs-on-the-owners-machines.md).
- To reverse this decision, put `macos-latest` back into the four matrices of
  `ci.yml`, and the macOS steps into the job `install`.
