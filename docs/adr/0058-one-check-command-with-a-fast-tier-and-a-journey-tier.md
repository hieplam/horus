# 0058. One check command with a fast tier and a journey tier, and a skip fails the journey tier

- **Status:** Accepted
- **Date:** 2026-12-19
- **Deciders:** the owner (the design of the check command, ratified on 2026-12-19)

## Context

- Before a pull request, an agent ran four commands by hand: `lint-public`,
  `gofmt`, `go vet` and `go test ./...`. Each command had its own form of
  output, so a tool could not read one result.
- A Postgres test skips without `HORUS_TEST_DATABASE_URL`. On 2026-12-19,
  `go test ./cmd/horus/ -v` on a machine with no test Postgres reported 10
  skipped tests and `ok`. The CI job `postgres` ran only the tests
  `TestWorker*` of `cmd/horus` with a database. So 7 Postgres tests of
  `cmd/horus` ran with a database only when a person started one. One of
  them, `TestStackSpeechOnPostgres`, failed on Linux, and nothing showed it
  (issue #358).
- The steps of the CI job `stack-contract` were only in `ci.yml`. No person
  and no agent could run them on a machine with one command.

## Decision

- horus has one check command, `scripts/check.sh`, with two tiers. `fast`
  runs `lint-public`, `gofmt`, `go vet` and `go test ./...`. `journey`
  starts a throwaway Postgres container, runs each Go test with
  `HORUS_TEST_DATABASE_URL`, and runs the stack contract
  (`scripts/stack-contract.sh`).
- A tier starts what it needs, or it fails with the name of the program that
  is missing. It needs no login and no service that a person started.
- Exit code 0 means pass. The last line is `CHECK PASS <tier> <n>s` or
  `CHECK FAIL <tier> <step>: <first failing line>`.
- A skipped test prints `SKIP <name>: <reason>`. In the journey tier, a skip
  fails the tier, unless `allowSkips` of `.claude/check.json` names the
  test. The allow list is only for a test that needs the GPU machine or a
  paid service.
- `scripts/check.sh` names the tests that must report `--- PASS` in the
  journey tier.
- CI calls the same scripts. A check that CI runs on Linux and that a person
  can run on a machine is a step of a tier, not a step of `ci.yml` only.
- `.claude/check.json` names the two commands for tools.
  `.claude/protected-paths` names the oracle files that a tool must not let
  an agent change.

## Consequences

- An agent runs one command and reads one line. A tool can run the fast tier
  after each change.
- A new test that needs a service must start the service in the journey tier,
  or its name goes into the allow list in a pull request that says why.
- The journey tier needs Docker. It builds the two images of the stack, so its
  first run on a machine takes minutes.
- A change of the steps of a tier changes `scripts/check.sh`, which is a
  protected path: the owner sees it.
- To reverse the decision, move the steps back into `ci.yml` and remove the
  two scripts and the two files of `.claude`. The tests do not change.
