# Spec: a property test of the idempotency key

Date: 2026-12-19 (the ratification). The task:
[issue #357](https://github.com/hieplam/horus/issues/357). This work fits in
one pull request, and the owner ratified a goal row for it, so it has this
short spec and a goal suite.

> **Record of a finished phase.** The goal row passed on 2026-12-19, on Linux,
> on the branch of the pull request that closes issue #357:
> `Goal rows pass: 1 of 1`. The property test takes less than 0.1 s. The fast
> tier took 8 s with it. The part of the row `G6` for holygrail and saber is
> proved in those repositories, not here. The test proves one key for two calls
> with the same `idempotency_key`. It does not prove one job: the dedupe is
> off ([ADR 0027](../adr/0027-the-idempotency-key-and-the-idempotent-consumer.md)).

## What this work delivers

Before this work, the tests of the idempotency key were fixed vectors:
`TestRecipeVectors` holds 12 requests with their exact key, and
`TestRecipeRelations` compares those 12. No test made its own requests.

After this work, `internal/jobs` has one property test,
`TestIdempotencyKeyKeepsTheContract`. It makes 300 groups of calls of
`generate_image` from a fixed seed, gives each call to the job queue, and
reads the job rows:

1. **First half.** Two calls with the same `idempotency_key` give one key,
   and the same call two times gives the same result of the recipe.
2. **Second half.** Two calls with two different values of
   `idempotency_key` give two keys.

A failure prints the request. The fast tier of the check command runs the
test (`scripts/check.sh fast`): it needs no database.

## Terms

- **Property test:** a test that makes many inputs from a fixed seed and
  checks a rule that each input must keep. A failure prints the input.
- **Key of the caller:** the argument `idempotency_key` of `generate_image`.
- **Key:** the idempotency key of a job row, the column `idempotency_key`:
  `k1:` and a SHA-256, for a call with a key of the caller
  ([ADR 0027](../adr/0027-the-idempotency-key-and-the-idempotent-consumer.md)).
- **Recipe:** `jobs.Recipe`, the pure function that computes the request
  fingerprint and the key.
- **Planted bug:** a wrong change of horus that the suite makes in a copy of
  the repo, to see the test fail.

## Ratified goal (owner, 2026-12-19)

The owner ratified this row on 2026-12-19 in the spec of the self-verify work,
which is in a private repository (row G6 of its section 4). Each cell here is
a copy of that spec, word for word. Only the name of the row has backticks
here, because the link check of the goal suites reads a name in backticks.

| Row | What the user sees | Oracle | The stub that must fail | Ratchet |
|---|---|---|---|---|
| `G6` | holygrail, saber and horus each have one property test; saber has a journey where the channel answers with an error | the tests pass; a planted bug makes each one red and it prints the failing input | a function that returns nothing fails | none (new behaviour) |

## How the suite reads the row

The suite `goals/2026-12-19-idempotency-key-property/` holds the oracle. It tests
horus from the outside: it starts `go test` and `scripts/check.sh`, and it
changes files only in a copy of the repo.

- **`G6` names three repositories.** Each repository proves its own part. This
  suite proves the part of horus. The journey of saber is not a part of horus.
- **The property is about the key, not about the count of jobs.** The plan of
  the task asks for "two calls with the same key give one job and the same
  result; two different keys give two jobs". In horus the dedupe is off, by
  the decision of
  [ADR 0027](../adr/0027-the-idempotency-key-and-the-idempotent-consumer.md):
  two equal calls make two jobs, and the goal row `idempotency-recorded` of
  the job queue requires it. So the test cannot require one job. It requires
  what the later dedupe stands on: the two job rows hold one key, and two
  different keys of the caller never give one key. When the dedupe is turned
  on, "one job" becomes true for the same pairs of calls, and that work gets
  its own spec and its own test.
- **The planted bug** is the one of the plan: the key is not read. In the
  copy, the recipe does not read the key of the caller. The test must fail
  alone and in the fast tier of the check command, and the failure must print
  the request.
- **"A function that returns nothing"** is a recipe that returns an empty
  fingerprint and no key.
- **Two more stubs**, from the plan of the task, one for each half. A queue
  that makes a new key for each call fails the first half. A recipe that
  returns the first key for each call fails the second half.

## The design

- **The test is `internal/jobs/idempotency_test.go`**, next to the recipe and
  the service of the job queue. It uses the in-memory broker and the in-memory
  job store of `internal/brokertest`, as the other tests of the service do.
- **One run** makes four calls. Call 1 is a generated request with a key of
  the caller. Call 2 is call 1 again. Call 3 is another generated request with
  the same key of the caller. Call 4 is call 1 with another key of the caller.
  Each call goes through `jobs.Recipe` and `jobs.Service.Submit`, and the test
  reads the key from the job row.
- **The checks of one run.** The rows of calls 1, 2 and 3 hold one key, which
  starts with `k1:`. The recipe gives calls 1 and 2 the same fingerprint. The
  row of call 4 holds another key. The count of the queue of the jobs that
  share a key (`SameKeyToday`, the measurement for the dedupe) is 3.
- **The generated values.** A subject has Vietnamese marks, more than one
  space and the characters `<`, `>` and `&`. A seed is absent, 0, 2^64-1 or a
  random number. A key of the caller has spaces, a line end or marks. The
  other key of call 4 is often close to the first one: one more space, a line
  end, or another case.
- **The seed is fixed** (`rand.NewSource(1)`), in the style of
  `TestWordTimesKeepsTheContract`, so each run of the test makes the same
  requests.

**Done** means:

1. The row passes from `go test -tags goal -count=1 -timeout 30m -v ./goals/2026-12-19-idempotency-key-property`.
2. `scripts/check.sh fast` and `scripts/check.sh journey` end with `CHECK PASS`.
3. CI is green on the pull request.
