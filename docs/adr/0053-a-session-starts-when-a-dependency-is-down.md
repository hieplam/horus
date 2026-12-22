# 0053. Start a session when a dependency is down, and refuse only the calls that need it

- **Status:** Accepted
- **Date:** 2026-12-09
- **Deciders:** the owner, at the ratification of the spec `2026-12-09-caller-contract`

## Context

The spec: [`2026-12-09-caller-contract.md`](../specs/2026-12-09-caller-contract.md),
the goal row `session-starts-when-not-ready`.

- [ADR 0029](0029-horus-runs-as-a-stack-of-three-containers.md),
  [ADR 0036](0036-one-readiness-report-for-horus-ready-readyz-and-horus-mcp.md)
  and [ADR 0040](0040-mcp-over-http-checks-the-host-the-origin-the-token-and-the-readiness.md):
  when a dependency is down, `horus mcp` exits 1 at its start, and `/mcp`
  answers 503 to a request with no session id.
- On 2026-12-08, ComfyUI was down when an agent session of Claude Code
  started. `horus mcp` exited. Claude Code showed the server as failed and did
  not start it again. The agent had no horus tool until a person ran `/mcp`
  again, also after ComfyUI was up.
- In an open session, each call already runs the 4 checks and gets
  `NOT_READY` (action_by `human`) while a dependency is down. So the exit at
  the start protects nothing that the gate of each call does not protect.

## Decision

- `horus mcp` in the stack runs the 4 checks at its start. When one fails, it
  writes the report to its standard error and serves the session.
- `/mcp` starts a session with no readiness check. `/readyz` keeps its 503.
- `list_workflows` and `describe_workflow` have no readiness gate.
  `list_workflows` gives `ready` with the 4 checks, and `queue` `null` when
  `horus-db` is down.
- `generate_image`, `generate_speech`, `install_workflow` and
  `uninstall_workflow` keep the gate of each call and get `NOT_READY`.
- The `next_step` of `NOT_READY` names the action for each dependency that is
  down: `horus start-comfyui` for `comfyui`, `docker compose up -d --wait`
  for a container.

## Consequences

- An agent keeps its horus tools while ComfyUI is down, and a call works as
  soon as ComfyUI is up, in the same session.
- An agent sees the state of horus with `list_workflows` before it sends a
  long call.
- The rule "a new session cannot start while a dependency is down" of
  ADR 0029, ADR 0036 and ADR 0040 ends. The row `ready-when-four-up` of the
  frozen suite `goals/2026-11-19-job-queue` becomes false.
- To reverse this decision, put back the exit of `horus mcp` and the 503 of
  `/mcp`. The gate of each call stays.
