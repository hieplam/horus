# Spec: the caller contract: no file path, and a session that starts when horus is not ready

Date: 2026-12-09 (the findings and the ratification). The epic:
[issue #338](https://github.com/hieplam/horus/issues/338). The decision records:
[ADR 0053](../adr/0053-a-session-starts-when-a-dependency-is-down.md) and
[ADR 0054](../adr/0054-the-caller-gives-no-file-path-and-downloads-the-file.md).
This work changes the stack of
[`2026-11-19-job-queue.md`](2026-11-19-job-queue.md), the speech of
[`2026-11-20-text-to-speech.md`](2026-11-20-text-to-speech.md), the home
network of [`2026-12-03-home-network.md`](2026-12-03-home-network.md) and the
speech in the stack of
[`2026-12-04-speech-in-the-stack.md`](2026-12-04-speech-in-the-stack.md). The
suites of these specs are frozen.

> **Record of a finished phase.** Both goal rows passed on 2026-12-09 on
> `main` at commit 5a80ff2, on the PC, with the real stack and the real
> ComfyUI: `Goal rows pass: 2 of 2`. On the same day, the agent acceptance
> ([issue #342](https://github.com/hieplam/horus/issues/342)) found no open
> defect in horus. Three `claude -p` sessions, each with only the horus MCP
> server, made an image and a speech file with no path. Each file came from
> its `download_url`, and each matched the file on the PC by SHA-256. A
> session that started while ComfyUI was down read `NOT_READY` with
> `action_by` human, and made its image after ComfyUI was up, in the same
> session. Two HTTP runs did not count: their permission setup blocked the
> download, and the files they saved were 401 error text. The reasons are in
> the `## Decisions` section of the pull request that records this block.

## What this work delivers

Two problems came from an agent session of another repo on 2026-12-08. The
agent used horus over stdio (`docker exec -i horus-api horus mcp`):

- `generate_image` refused an `out_path` in the temporary folder of the agent:
  `INVALID_ARGUMENT`, "out_path must be an absolute path in a shared folder of
  horus: D:\horus-shared". The agent had no way to know the shared folder
  before the call.
- `horus mcp` exited at the start of the session, because ComfyUI was down.
  Claude Code showed the server as failed and did not try again. The agent
  could not use horus until a person ran `/mcp` again.

After this work:

1. A caller of `generate_image` and `generate_speech` gives no file path.
   horus writes the file into its output folder. The result gives
   `download_url` over stdio and over HTTP, and the caller downloads the file
   with one `GET`. The caller does not know where horus keeps its files.
2. A session starts over stdio and over HTTP also when a dependency of horus
   is down. `list_workflows` tells the caller which dependency is down. A call
   that needs the dependency gets `NOT_READY` with the next step for the user.
   When the dependency is up again, the same session works.

## Terms

- **Caller:** the agent that calls the tools of the horus MCP server.
- **Dependency:** one of the 4 parts that the readiness checks: `horus-db`, `comfyui`, `horus-worker` and `horus-api` ([ADR 0036](../adr/0036-one-readiness-report-for-horus-ready-readyz-and-horus-mcp.md)).
- **Stdio session:** a session of `horus mcp` over its standard input and output. In the stack, the agent starts it with `docker exec -i horus-api horus mcp` (`horus register -docker`).
- **HTTP session:** a session of `/mcp` of `horus api`, on the main listener (port 8190) or on the LAN listener (port 8191).
- **Direct path:** `horus mcp` on the host without `HORUS_DATABASE_URL`. It runs each job in its own process, and it has no `horus api`.
- **Download route:** `GET /files/<job id>` of `horus api` ([ADR 0046](../adr/0046-give-a-png-to-a-client-on-another-device-through-a-download-route.md), [ADR 0049](../adr/0049-the-download-route-also-gives-the-audio-file-of-a-speech-job.md)).
- **Output folder:** the folder where horus writes each file: on the host `HORUS_OUTPUT_DIR`, in the stack the first shared folder of `HORUS_SHARED_DIRS`.
- **Real stack:** the stack `horus` of the owner on the PC, with the owner's ComfyUI on port 8188 and the speech models of the PC. The goal suite tests the real stack.

## Facts found

- `out_path` comes from the first design of horus (2026-11-09). Then
  `horus mcp` ran only on the direct path, on the disk of the agent, and it
  could write to each path.
- In the stack, `horus-api` and `horus-worker` can write only to the folders
  that the stack mounts. So an `out_path` must be in a shared folder
  ([ADR 0039](../adr/0039-generate-image-in-the-stack-uses-shared-folders-of-host-paths.md)),
  and a call with another path gets `INVALID_ARGUMENT`
  (`internal/mcpserver/queue.go:152`). The schema of `out_path` says only
  "Absolute path of the PNG to write".
- A call with no `out_path` works today. horus writes the file into the
  output folder and returns its host path.
- The download route exists, with the bearer token of the listener. But the
  result gives `download_url` only over HTTP. Over stdio it is `null`
  (`internal/mcpserver/files.go:31`), because a stdio session has no `Host`
  header.
- `horus mcp` in the stack runs the 4 checks at its start, and exits 1 when
  one fails (`internal/cli/errors.go:51`). `/mcp` answers a request with no
  session id with 503 when one fails (`internal/mcpserver/http.go:107`). In an
  open session, each tool call gets `NOT_READY`, also `list_workflows`
  (`internal/mcpserver/server.go:139`).
- The `next_step` of `NOT_READY` is the same for each dependency: "A
  dependency of horus is down (details.down). Tell the user."
- Claude Code does not start a stdio server again after it exits. A caller
  then has no horus tools for the rest of the session.
- Without `HORUS_API_TOKEN`, the download route answers 401
  (`internal/mcpserver/http.go:129`).

## Ratified goal (owner, 2026-12-09)

| Row | Outcome | Oracle | Threshold | Ratchet |
|---|---|---|---|---|
| `no-out-path` | `generate_image` and `generate_speech` take no `out_path` and no `overwrite`. horus writes the file into its output folder. The result gives the file's `download_url` over stdio and over HTTP, and `GET download_url` gives the file. | End-to-end run on the real stack: the suite reads the schema of both tools, sends one call with an `out_path`, then makes 3 calls with no path: `generate_image` over stdio, `generate_speech` over stdio, `generate_speech` over `/mcp` of the main listener. For each, it sends `GET download_url` with the token and compares the bytes with the file at `path` on the PC. | 0 tools with `out_path` or `overwrite` in the schema. The call with `out_path` gets `INVALID_ARGUMENT` that names `out_path`. 3 of 3 calls are `ok`, each `download_url` is `http://127.0.0.1:<HORUS_API_PORT>/files/<job_id>`, and each download has HTTP 200, the `Content-Type` of the file and the same SHA-256 as the file at `path`. | none (new behaviour) |
| `session-starts-when-not-ready` | With ComfyUI down, a new session starts over stdio and over HTTP. `list_workflows` answers with `ready` false and names `comfyui`. `generate_image` gets `NOT_READY` with `action_by` `human` and a `next_step` that says to start ComfyUI. When ComfyUI is up again, the next call of the same session makes the image. | End-to-end run on the real stack: the suite stops the ComfyUI on port 8188 with `horus stop-comfyui`, opens a stdio session and an HTTP session, calls `list_workflows` and `generate_image` in each, starts ComfyUI with `horus start-comfyui`, then calls `generate_image` in each session again. | 2 of 2 sessions start, each in at most 10 s. Each `list_workflows` and each `NOT_READY` comes in at most 10 s. 2 of 2 sessions make an image after ComfyUI is up, with no new session. | none (new behaviour) |

The suite `goals/2026-12-09-caller-contract/` holds the two oracles. It tests
the real stack from the outside, as the suite of
[`2026-12-04-speech-in-the-stack.md`](2026-12-04-speech-in-the-stack.md) does.
It reads the token with `docker exec horus-api printenv HORUS_API_TOKEN`, and
never prints it. At its end, ComfyUI is in the state that it had at the start.

**Done** means:

1. The 2 rows pass from `go test -tags goal -v ./goals/2026-12-09-caller-contract` on `main`, on the PC.
2. `go test ./...` and `tests/mcp_contract.py` pass.
3. An agent acceptance finds 0 open defects: a real `claude -p` session over
   stdio and one over HTTP make an image and a speech file with no path,
   download each file from `download_url`, and open it. One more session
   starts over stdio while ComfyUI is down, reads `NOT_READY`, and gets the
   image after ComfyUI is up.

The frozen suites of the 4 specs above stay frozen. These rows of them become
false, and the owner accepted this at the ratification:

- `out-path-mapping` of `goals/2026-11-19-job-queue` (an `out_path` in a shared folder);
- `ready-when-four-up` of `goals/2026-11-19-job-queue` (no new session while a dependency is down);
- the check of the argument names of `generate_speech` in `goals/2026-11-20-text-to-speech`;
- each other check of a frozen suite that sends `out_path`.

After this ratification, the owner is not asked to verify or decide
anything. A finding becomes an issue that blocks the task that it threatens.

## The design

### The arguments and the result

[ADR 0054](../adr/0054-the-caller-gives-no-file-path-and-downloads-the-file.md)
gives the decision.

- `generate_image` takes `workflow`, `subject`, `seed`, `width`, `height` and
  `idempotency_key`. `generate_speech` takes `workflow`, `text` and `voice`.
  A call with `out_path` or `overwrite` gets `INVALID_ARGUMENT`, as each other
  unknown argument does.
- horus writes each file into the output folder, with the folder and the file
  name of a call with no `out_path` today. The rule is the same on the host
  and in the stack.
- The result keeps `path`: the absolute path of the file on the machine of
  horus. An agent on the same machine can open it with no download.
- In the stack, the result always has `download_url`:
  - over HTTP: `http://<Host header of the call>/files/<job id>`, as today;
  - over stdio: `http://127.0.0.1:<HORUS_API_PORT>/files/<job id>`.
    `docker exec` runs on the PC, and the stack publishes the main listener on
    127.0.0.1 of the PC.
- On the direct path, `download_url` is `null`. There is no `horus api`, and
  `path` is on the disk of the caller.
- The error code `OUTPUT_EXISTS` goes out of the list of error codes: no call
  can ask for a file that exists.
- The fingerprint of a job drops `out_path` and `overwrite`, and its version
  `v` becomes 2 ([ADR 0027](../adr/0027-the-idempotency-key-and-the-idempotent-consumer.md)).
  Two calls with the same arguments and the same seed get the same job, and
  so the same file.
- The descriptions of the tools and the instructions of the server tell the
  caller to download the file from `download_url` when `path` is not on its
  machine. They never name a shared folder.

### The download route

- The route keeps its checks: the `Host` header, the `Origin` header, a job id
  and never a path, a job that succeeded, a file in a shared folder.
- With `HORUS_API_TOKEN` set, the route needs the bearer token, as today.
- With `HORUS_API_TOKEN` empty, the route serves the file with no token, on
  both listeners. `/mcp` keeps its 401 with no token. This is the owner's
  choice: the stack serves only the home network.

### A session when a dependency is down

[ADR 0053](../adr/0053-a-session-starts-when-a-dependency-is-down.md) gives
the decision.

```mermaid
sequenceDiagram
  participant A as Agent
  participant M as horus mcp (stdio) or /mcp (HTTP)
  participant C as ComfyUI on port 8188
  Note over C: down
  A->>M: initialize
  M-->>A: session starts (stderr: the readiness report, 3 of 4)
  A->>M: list_workflows
  M-->>A: ok, ready false, down comfyui
  A->>M: generate_image
  M-->>A: NOT_READY, action_by human, next_step "start ComfyUI"
  Note over C: the user starts ComfyUI
  A->>M: generate_image (same session)
  M-->>A: ok, path, download_url
```

- `horus mcp` in the stack runs the 4 checks at its start. When one fails, it
  writes the report to its standard error and serves the session. It does not
  exit.
- `/mcp` starts a session with no readiness check. The 503 of a request with
  no session id goes away. `/readyz` keeps its 503.
- `list_workflows` and `describe_workflow` have no readiness gate.
  `list_workflows` gives `ready` with the 4 checks. When `horus-db` is down,
  its `queue` is `null`.
- `generate_image`, `generate_speech`, `install_workflow` and
  `uninstall_workflow` keep the readiness gate of each call, and get
  `NOT_READY` when a dependency is down.
- The `next_step` of `NOT_READY` names what the user does for each dependency
  that is down. For `comfyui`: start ComfyUI on the PC with
  `horus start-comfyui`, then call again. For a container: start the stack
  with `docker compose up -d --wait`, then call again.
- Each call runs the checks again, so the first call after the dependency is
  up works in the same session.

## Scope

In the scope: the 2 rows, the docs of each change (`docs/mcp.md`,
`docs/setup.md`, `docs/concepts.md`, `AGENTS.md`, the READMEs of the
workflows), `tests/mcp_contract.py`, `tests/peak_load.py` and
`tests/speech/real_run.py`, and the tests of each change.

Outside the scope:

- A time limit or a one-time link for `download_url`.
- An MCP tool that gives the bytes of the file in the result. The owner
  rejected it: the caller needs a file on its disk.
- A readiness gate that checks only the dependencies of one tool (for example
  `generate_speech` with ComfyUI down).
- The test on the Mac. The owner does it later.

## Standing rules

- The honest behaviour of the code wins over a sample text. The reference is
  corrected, and the pull request records it.
- A gap in the design: extend the design inside its own rules, record it in
  the `## Decisions` section of the pull request, and go on.
- A flaky test: fix the cause. Never add a retry, a longer sleep or a looser
  check.
- Never weaken or delete a test to make Green pass. Never edit a frozen suite.
- Only one task at a time uses the real stack, and each task that changes the
  stack rebuilds it with `docker compose up -d --build --wait` before its
  Green.
- Each task changes the docs of its behaviour in the same pull request.
