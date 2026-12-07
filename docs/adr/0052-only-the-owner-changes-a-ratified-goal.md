# 0052. Only the owner changes a ratified goal, and the last pull request starts with a result table

- **Status:** Accepted
- **Date:** 2026-12-07
- **Deciders:** the owner

## Context

The owner ratifies the section `## Ratified goal` of a spec one time. After
that, agents build, verify and accept the work, and the owner is not asked.

- Pull request #230 changed the threshold of the row `speech-real` of the
  spec `2026-11-20-text-to-speech.md` from 0.17 to 0.344, after the row failed
  one of three real runs (issue #223). The change followed a rule of the spec
  and a measurement of 240 files. The heading of the section still gave the
  date of the ratification. No tool stopped the change.
- `scripts/frozen-suites.py` protects a goal suite after its spec is finished.
  Nothing protected the section while the work ran.
- The proof of a piece of work is long. Of the 106 pull requests since
  2026-11-15, 29 have a body of more than 10,000 characters, and the longest
  has 38,871. The owner cannot judge a goal row from that text.

## Decision

- Only the owner changes the section `## Ratified goal` of a merged spec. The
  section goes from its heading to the next `## ` heading.
- An agent that finds a wrong row or threshold writes the measurement and the
  row that it proposes in an issue, and waits for the owner.
- The CI job `ratified-goals` (`scripts/ratified-goals.py --base`) fails a
  pull request that changes the section of a spec that is on the base commit.
- The job passes when the pull request has the label `owner-ratified`. Only
  the owner adds that label.
- The body of the last pull request of a piece of work starts with a result
  table, one line for each goal row: the goal row, what the user sees, what
  the oracle ran on (the real stack or a fake), the stub that the row function
  failed on, and the ratchet or `none`.

## Consequences

- A threshold that a measurement proves wrong stops the work until the owner
  answers. This is the one question that an agent asks the owner after the
  ratification.
- An agent with the token of the owner can add the label. The rule is in
  `AGENTS.md`, and the label is in the history of the pull request.
- The pull request that adds a spec can still change its section, because the
  spec is not on the base commit.
- The owner reads one table to judge the work. The table does not replace the
  run output: the output comes after it.
- To reverse this decision, delete `.github/workflows/ratified-goals.yml` and
  `scripts/ratified-goals.py`, and rule 10 of the section "Goal suites" of
  `AGENTS.md`.
