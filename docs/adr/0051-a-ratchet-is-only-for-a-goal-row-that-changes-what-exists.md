# 0051. A ratchet is only for a goal row that changes what exists, and its baseline is a file of the suite

- **Status:** Accepted
- **Date:** 2026-12-07
- **Deciders:** the owner

## Context

Each goal row of a spec has a cell `Ratchet`, and each task had a `Ratchet`
line. The rule of the owner was: a committed tool measures a number before the
build, and the number can only move in the good direction.

Facts, read on 2026-12-07 from the 5 specs of 2026-11-15 to 2026-12-04:

- 26 of the 37 goal rows have a ratchet that counts the test cases of new
  behaviour, for example "Audio files that reach a client through the download
  route: 0 → 1". The number before the build is 0 because the behaviour does
  not exist. The number after the build is true when the Green passes. So the
  ratchet repeats Red and Green.
- 8 rows have a number of the code before the build, for example the 48.0 GPU
  seconds for an agent that left, from `tests/peak_load.py` (pull request
  #209). 3 rows keep a number that is already good.
- No tool reads a ratchet. `scripts/pr-verify.py` reads Red, Green and Stub
  check. A goal suite reads the thresholds.
- The suite of the job queue printed 15 of 15 `--- PASS` lines while 6 row
  functions passed a stub (issues #251, #252, #253, #256, #261, #262). The
  Stub check found them. The ratchet of those pull requests was "15 → 15".
- 125 of 174 merged pull requests and 133 of 158 issues have a ratchet line.
  A task issue gave the count of passed rows before the run, and the order of
  the merges made that count wrong (pull requests #156 and #225).

## Decision

- A ratchet is only for work that changes what exists: a refactor, a
  migration, a clean-up, a performance improvement.
- A ratchet is a number that the code of today has, and that can get worse
  while the tests still pass.
- A goal row of new behaviour has the cell `none (new behaviour)`. Its proof
  is Red, Green and the Stub check.
- A count of test cases, of files or of goal rows that pass is never a ratchet.
- The baseline of a ratchet is an entry in `goals/<spec stem>/baseline.json`,
  with the name of the row: `command`, `unit`, `better`, `before` and `runs`.
- The first task measures `before` on `main`, before the build, with the
  committed command.
- The row function runs the same command and fails when the new number is not
  better than `before`.
- The pull request gives the number before and after, and the change in
  percent.
- The link check (`goals/link_test.go`) fails an open spec with a ratchet cell
  that is not `none` and has no entry in the baseline file.
- The progress of a piece of work is the line `Goal rows pass: k of N` of its
  suite. It is not a ratchet.

## Consequences

- Most goal rows have no ratchet. A reader of a pull request sees a number
  only when a command measured it two times.
- A performance task must commit its measuring command before it changes the
  code, and it must give the same input to both runs.
- The baseline file is a file of the suite, so it is frozen with the suite. It
  is the record of the number before the work.
- CI does not run a goal suite. A number that must stay good after the phase
  needs its own test of `go test ./...` or its own CI step, as the contract
  count of `ci.yml` has.
- The specs before this record keep their cells. The link check does not read
  the ratchet cells of a finished spec.
- To reverse this decision, remove `checkRatchets` from `goals/link_test.go`
  and rule 9 of the section "Goal suites" of `AGENTS.md`.
