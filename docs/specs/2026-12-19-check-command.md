# Spec: the check command of horus

Date: 2026-12-19 (the ratification). The task:
[issue #356](https://github.com/hieplam/horus/issues/356). The decision record:
[ADR 0058](../adr/0058-one-check-command-with-a-fast-tier-and-a-journey-tier.md).
This work fits in one pull request, and the owner ratified goal rows for it, so
it has this short spec and a goal suite.

> **Record of a finished phase.** Both goal rows passed on 2026-12-19, on
> Linux, on the branch of the pull request that closes issue #356:
> `Goal rows pass: 2 of 2`. The fast tier took 8 s. The journey tier took
> 157 s in its first run on the machine, with the build of the two images, and
> 67 s after that. The count of the tests of `cmd/horus` that skip went from
> 10 to 0. The first run of the journey tier found two defects of tests, which
> pull requests #360 and #361 fixed before this one: `TestStackSpeechOnPostgres`
> failed on Linux (issue #358), and three tests of `internal/comfy` failed now
> and then (issue #359). The part of the row `G2` for holygrail, saber and
> agent-plugins is proved in those repositories, not here.

## What this work delivers

Before this work, an agent that changed horus ran four commands by hand
(`lint-public`, `gofmt`, `go vet`, `go test ./...`), and `go test ./...`
was green while each Postgres test skipped, because no test Postgres ran. Only
CI started a Postgres, and CI ran only a part of the Postgres tests of
`cmd/horus`.

After this work, horus has one check command with two tiers:

1. `scripts/check.sh fast` runs `lint-public`, `gofmt`, `go vet` and
   `go test ./...`. Its last line is `CHECK PASS fast <n>s` or
   `CHECK FAIL fast <step>: <first failing line>`.
2. `scripts/check.sh journey` starts a throwaway Postgres container, runs
   each Go test with `HORUS_TEST_DATABASE_URL`, and then runs the stack
   contract (`scripts/stack-contract.sh`). A test that skips fails the tier,
   unless `allowSkips` of `.claude/check.json` names it.

CI calls the same scripts.

## Terms

- **Tier:** one of the two sets of checks, `fast` and `journey`.
- **Check command:** `scripts/check.sh <tier>`. `.claude/check.json` names both commands for tools.
- **Postgres test:** a Go test that needs `HORUS_TEST_DATABASE_URL` and skips without it ([the Postgres tests](../mcp.md#the-postgres-tests)).
- **Allow list:** `allowSkips` of `.claude/check.json`: the names of the tests that may skip in the journey tier, because they need the GPU machine or a paid service.
- **Stack contract:** `tests/mcp_contract.py` on a test stack, over stdio and over HTTP ([the contract test on the stack](../mcp.md#the-contract-test-on-the-stack)).

## Ratified goal (owner, 2026-12-19)

The owner ratified these two rows on 2026-12-19 in the spec of the self-verify
work, which is in a private repository (rows G2 and G3 of its section 4). Each
cell here is a copy of that spec, word for word. Only the name of the row has
backticks here, because the link check of the goal suites reads a name in
backticks.

| Row | What the user sees | Oracle | The stub that must fail | Ratchet |
|---|---|---|---|---|
| `G2` | In holygrail, saber, horus and agent-plugins: one command runs the fast tier from a clean worktree, the last line is `CHECK PASS fast <n>s`, the exit code is 0, and it takes at most 120 s | the real run; then a planted wrong test gives `CHECK FAIL fast <step>: ...` and an exit code that is not 0 | a wrapper that always prints PASS fails the planted case | none (new behaviour) |
| `G3` | The journey tier of horus runs the 9 Postgres tests; none skips in silence | the output names the 9 tests as PASS and has no SKIP line outside the allow list; with no database the run is red | a run with no database must not be green | skipped Postgres tests in the journey tier of horus: 9 -> 0 |

## How the suite reads the rows

The suite `goals/2026-12-19-check-command/` holds the two oracles. It tests horus
from the outside: it starts `scripts/check.sh` and reads its output.

- **`G2` names four repositories.** Each repository proves its own part. This
  suite proves the part of horus. The planted wrong test is a test file that
  the suite adds to a copy of the repo.
- **The 9 tests of `G3`** are `TestHorusUI`, `TestRunningStep`,
  `TestReadinessOnPostgres`, `TestAPIServesMCP`,
  `TestReadyWithoutTheDatabase`, `TestAPIServesLAN`, `TestLANLine`,
  `TestAPIServesFiles` and `TestStackSpeechOnPostgres` of `cmd/horus`. The
  names come from an audit of 2026-12-19. The code differs from the audit in
  two points. `TestReadyWithoutTheDatabase` and `TestLANLine` need no
  database: they pass with and without it. And three more tests of
  `cmd/horus` skip without a database: `TestWorkerOnPostgres`,
  `TestWorkerTakesTheLockAgain` and `TestWorkerRunsASpeechJobBesideAnImageJob`.
  So 10 tests of `cmd/horus` skipped before this work, not 9. The journey tier
  must show `--- PASS` for all 12 names, and for the two brokers and the two
  job stores of `internal/brokertest`.
- **"With no database"** is a run where Docker does not answer. The suite sets
  `DOCKER_HOST` to a socket that does not exist. The last line must be
  `CHECK FAIL journey postgres: ...`.
- **The ratchet of `G3`** is the count of the tests of `cmd/horus` that skip
  in the journey tier. `scripts/check.sh skips` prints it.
  `goals/2026-12-19-check-command/baseline.json` holds the number before the build,
  10: `go test ./cmd/horus/ -v 2>&1 | grep -c -- '--- SKIP'` on `main` at
  commit 7b41923 with no database, which was the only run that an agent had.
  After the build the number is 0. The journey tier keeps it at 0: a skip
  outside the allow list fails the tier, and CI runs the tier.

## The design

- **`scripts/check.sh`** runs the steps of a tier in order and stops at the
  first step that fails. The step name and the first failing line go into the
  last line. A skipped test prints `SKIP <name>: <reason>` in both tiers.
- **The Postgres of the journey tier** is a new `postgres:18.6` container for
  each run, on a free port of `127.0.0.1`, with a new random password that is
  only in the environment. The script removes the container at its end.
- **The must-pass list.** `scripts/check.sh` names the tests that must report
  `--- PASS` in the journey tier. A test that is renamed or removed fails the
  tier.
- **`scripts/stack-contract.sh`** holds the steps that the CI job
  `stack-contract` had in `ci.yml`. It makes its own folders, password and
  token, and it stops the stack at its end. It refuses to start when a stack
  with the same name already has containers.
- **`.claude/check.json`** names the two commands and the allow list. The
  allow list holds `TestRealWorker`: it needs the real speech models on the
  GPU machine.
- **`.claude/protected-paths`** names the oracle files that a tool must not
  let an agent change: the `baseline.json` files, `scripts/pr-verify.py` and
  `scripts/check.sh`.
- **CI.** The job `go` runs `scripts/check.sh fast` on Linux. The job
  `postgres` runs `scripts/check.sh journey postgres`, and the job
  `stack-contract` runs `scripts/check.sh journey stack-contract`. A run of
  one part ends with `CHECK PASS journey <n>s (only: <part>)`.

**Done** means:

1. The 2 rows pass from `go test -tags goal -count=1 -timeout 60m -v ./goals/2026-12-19-check-command` on Linux.
2. `scripts/check.sh fast` and `scripts/check.sh journey` end with `CHECK PASS`.
3. CI is green on the pull request.
