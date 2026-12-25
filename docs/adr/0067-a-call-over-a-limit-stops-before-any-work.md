# 0067. A call over a limit stops before any work, and the error is in the envelope

- **Status:** Accepted
- **Date:** 2026-12-25
- **Deciders:** the owner, in the session of issue #378

## Context

The spec: [`2026-12-25-generate-music.md`](../specs/2026-12-25-generate-music.md).

- An agent handles an error by `error.code`, `error.action_by` and
  `error.next_step` of the envelope.
- Read in the code on 2026-12-25: `generate_image`, `edit_image` and
  `generate_speech` check their arguments before the queue, so a refusal does
  no work.
- Three gaps, in each tool:
  - The server ignores an argument that the tool does not have. A wrong name
    gives the default with no error. The spec
    [`2026-12-09-caller-contract.md`](../specs/2026-12-09-caller-contract.md)
    says that an unknown argument gets `INVALID_ARGUMENT`.
  - A value of a wrong type or a missing required argument gets a text with
    `isError` and no envelope: no `error.code`, no `action_by`, no
    `next_step`.
  - `idempotency_key` has no limit of its length.
- A music job can take 10 minutes. A call that is wrong must not cost that
  time.

## Decision

- A tool checks each argument before any work. Work is a request to ComfyUI or
  to the speech worker, a row in the table of jobs, or a new file in the
  output folder.
- horus never changes a value to make it fit a limit. A value over a limit is
  refused.
- A refusal is the envelope with `ok: false`, `error.code`
  `INVALID_ARGUMENT` and `error.action_by` `caller`. `error.details` has
  `field`, and the value and the limit when there is one. `error.next_step`
  says what to change.
- An argument that the tool does not have is refused. `error.details` has the
  names of the arguments of the tool.
- A value of a wrong type and a missing required argument are refused in the
  envelope, as each other refusal.
- `idempotency_key` has at most 200 characters.
- Each limit that a caller can meet is in the manifest of the workflow or in
  the description of the argument, so the caller can read it before the call.
- Each refusal has a test that counts the work: the fake ComfyUI got no
  request.

## Consequences

- An agent gets one form of error for each wrong call.
- A caller that sends an argument that a tool does not have gets an error
  after this change. Before, the call ran.
- A new argument or a new tool adds its refusals to the tests in the same
  pull request.
- The text "validation error for ...Arguments" is no longer an answer of the
  server. A test that reads that text changes.
- To reverse this decision, remove the check of the unknown argument and
  answer a wrong type with the text again.
