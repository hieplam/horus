# Spec: horus serves the home network

Date: 2026-12-02 (the findings) and 2026-12-03 (the ratification). The epic:
[issue #277](https://github.com/hieplam/horus/issues/277). The decision records:
[ADR 0045](../adr/0045-serve-the-home-network-on-a-second-listener-without-the-horus-ui.md)
and
[ADR 0046](../adr/0046-give-a-png-to-a-client-on-another-device-through-a-download-route.md).
This work builds on the stack of
[`2026-11-19-job-queue.md`](2026-11-19-job-queue.md), whose suite is frozen.

> **Record of a finished phase.** All 4 goal rows passed on 2026-12-04 on
> `main` at commit 847a84b, on the PC, with the real stack and the real
> ComfyUI. The real stack is open to the home network: the LAN listener
> answers on `0.0.0.0:8191`. The test on the Mac is not done. The owner said on
> 2026-12-04: "no need i test it later assume it work"
> ([the decision](https://github.com/hieplam/horus/issues/284#issuecomment-7387334007)),
> so the owner does the test later, with release `v0.1.10` and the steps of
> [`docs/setup.md`](../setup.md#serve-the-home-network). No agent has seen an
> image made for the Mac. The loop added 3 issues to the epic:
> [#286](https://github.com/hieplam/horus/issues/286),
> [#292](https://github.com/hieplam/horus/issues/292) and
> [#295](https://github.com/hieplam/horus/issues/295). One follow-up is outside
> the epic: [#294](https://github.com/hieplam/horus/issues/294). A problem that
> the test on the Mac finds becomes a new issue. The suite
> `goals/2026-12-03-home-network/` is frozen: nobody edits it. A change to this
> work gets a new spec and a new suite.

## What this work delivers

The PC has the GPU, and the stack of horus runs on it. Another device of the
home network, for example a Mac with 16 GB, is too weak to make images. Today
that device cannot use horus on the PC:

- `compose.yaml` publishes port 8190 only on `127.0.0.1` of the PC, so a
  request from another device gets no answer.
- `/mcp` accepts only the `Host` header `127.0.0.1:<port>` or
  `localhost:<port>`, so a request with the LAN address gets 403.
- `generate_image` returns a host path of the PC, so an agent on another
  device cannot open the PNG.

After this work, an agent on another device of the home network calls
`generate_image` at the LAN address of the PC. The GPU of the PC makes the
image, and the agent downloads the PNG to its own disk. The Horus UI stays on
the PC. Without the new settings, horus behaves as today.

## Terms

- **Home network:** the devices behind one router, for example the PC and the Mac on one Wi-Fi.
- **LAN address:** the IPv4 address of the PC on the home network, for example `192.168.1.20`.
- **Main listener:** the HTTP listener of `horus api` on port `HORUS_API_PORT` (8190). It serves `/mcp`, the Horus UI, `/readyz` and `/livez`. `compose.yaml` publishes it only on `127.0.0.1`.
- **LAN listener:** a second HTTP listener of `horus api` on port `HORUS_API_LAN_PORT` (8191). It serves only `/mcp` and the download route.
- **Listed host:** a name in `HORUS_API_HOSTS`, for example the LAN address of the PC. The LAN listener accepts only a `Host` header with a listed host and its port.
- **Download route:** `GET /files/<job id>` on both listeners. It sends the PNG of one job that succeeded.
- **`download_url`:** a new field of the result of `generate_image`: the URL of the download route for the job. It is `null` when the call did not come over HTTP.
- **Other device:** a machine of the home network that is not the PC.
- **Real stack:** the stack `horus` of the owner on the PC, with the ComfyUI of the owner on port 8188. The goal suite tests the real stack.

## Ratified goal (owner, 2026-12-03)

| Row | Outcome | Oracle | Threshold | Ratchet |
|---|---|---|---|---|
| `lan-session` | An agent on another device uses horus at the LAN address of the PC: the same tools and the same results as on the PC. | End-to-end run on the real stack with the LAN listener open: the suite sends `tools/list`, `list_workflows` and `describe_workflow` of `it-illustration` to the main listener and to the LAN address, and compares the answers. | The 3 answers are equal on both listeners | Answers that are equal at the LAN address: 0 → 3 |
| `lan-guard` | On the home network, only a client with the token and a listed host gets in, and the Horus UI is never served there. Without the new settings, the home network gets no answer. | `docker compose config` without `HORUS_API_LAN_BIND`, then 7 requests to the LAN listener of the real stack: no token, a wrong token, a host that is not listed, a foreign `Origin`, the Horus UI, the Horus UI with the header `Host: 127.0.0.1:<port>`, and a right request. | The LAN port is published on `127.0.0.1` only. Then 401, 401, 403, 403, 404, 404, 200. | Checks with the right result: 0 → 8 |
| `png-to-client` | An agent on another device gets the PNG on its own disk, byte for byte the file that horus wrote on the PC. | End-to-end run on the real stack with the real ComfyUI: `generate_image` of `it-illustration` over the LAN listener, then `GET download_url` with the token into a scratch folder, then the SHA-256 of both files. Then 4 bad downloads: no token, an unknown job id, a job id with path characters, and a job that has not succeeded (for example a job that still runs). | The same SHA-256. 4 of 4 bad downloads refused, with no byte of a PNG. | PNG files that reach a client through the download route: 0 → 1 |
| `register-remote` | On another device, one horus command adds horus at a LAN URL to Claude Code or Codex. The config names the variable of the token, never the token. | A Go test of `horus register -http -url` with a fake `claude` and a fake `codex` that record their arguments. | The exact argument list of both clients. A URL with a user part, a query or a fragment is refused. | Clients that register a LAN URL: 0 → 2 |

The suite tests the real stack of the PC from the outside:

- It reads the token with `docker exec horus-api printenv HORUS_API_TOKEN`, and it never prints the token.
- The LAN address is the address of the default route of the PC, or `HORUS_TEST_LAN_ADDR` when it is set. The suite reaches the LAN listener at that address from the PC itself, so it needs no second machine.
- The row `png-to-client` needs the ComfyUI on port 8188. When that ComfyUI does not answer, the suite starts it with `horus start-comfyui`, and stops it with `horus stop-comfyui` at the end.

**Done** means:

1. The 4 rows pass from `go test -tags goal -v ./goals/2026-12-03-home-network` on `main`, on the PC.
2. The real stack stays open to the home network, with the settings of this spec.
3. The owner accepts the result on the Mac: Claude Code on the Mac makes one image with the GPU of the PC, and the PNG opens on the Mac. The owner writes the result as a comment on the last task issue.

After this ratification, the owner does only the steps of
[The steps of the owner](#the-steps-of-the-owner). One of them is the test on
the Mac. A finding becomes an issue that blocks the task that it threatens.

## The design

### The two listeners

`horus api` serves two HTTP listeners in one process
([ADR 0045](../adr/0045-serve-the-home-network-on-a-second-listener-without-the-horus-ui.md)):

| | Main listener | LAN listener |
|---|---|---|
| Port in the container and on the host | `HORUS_API_PORT` (8190) | `HORUS_API_LAN_PORT` (8191) |
| `compose.yaml` publishes it on | `127.0.0.1`, always | `HORUS_API_LAN_BIND`: `127.0.0.1` by default, `0.0.0.0` to open it |
| Routes | `/mcp`, `/files/<job id>`, the Horus UI, `/api/summary`, `/api/events`, `/readyz`, `/livez` | `/mcp` and `/files/<job id>` only. Each other path gets 404. |
| `Host` header | `127.0.0.1:<port>` or `localhost:<port>` (as today) | `<listed host>:<HORUS_API_LAN_PORT>` |
| `Origin` header | absent, or the origin of the main listener (as today) | absent, or `http://<listed host>:<HORUS_API_LAN_PORT>` |
| Bearer token | `HORUS_API_TOKEN` | the same `HORUS_API_TOKEN` |
| Readiness gate of a new session | yes | yes |

A client on the home network can send any `Host` header. So the `Host` check
cannot keep the Horus UI on the PC when its port is open. The LAN listener has
no route to the Horus UI, so no header can reach it. The main listener and its
checks stay as they are.

With an empty `HORUS_API_HOSTS`, the LAN listener refuses each request with
403, and the text names the setting. With an empty `HORUS_API_TOKEN`, it
refuses each request with 401, as `/mcp` does today. `horus api` writes one
log line at its start with the state of the LAN listener: the listed hosts and
whether the token is set, never the token.

The checks are pure functions in `internal/httpguard`, as
[ADR 0040](../adr/0040-mcp-over-http-checks-the-host-the-origin-the-token-and-the-readiness.md)
asks. The order of the checks on the LAN listener is the order of `/mcp`:
`Host` (403), `Origin` (403), the token (401), then the readiness (503) of a
new session.

### One image for another device, step by step

```mermaid
sequenceDiagram
  participant M as Agent (other device)
  participant L as LAN listener (horus-api)
  participant DB as horus-db
  participant W as horus-worker
  participant C as ComfyUI (PC)
  participant D as Shared folder (PC disk)
  M->>L: POST /mcp initialize, Host <LAN address>:8191, Bearer token
  L->>L: Host listed, no Origin, token, readiness
  L-->>M: 200, Mcp-Session-Id
  M->>L: POST /mcp tools/call generate_image (no out_path)
  L->>DB: insert the job, NOTIFY horus_messages
  DB-->>W: NOTIFY
  W->>C: POST /prompt, then GET /history and GET /view
  loop every 5 s
    L-->>M: notifications/progress, one SSE event
  end
  W->>D: write the PNG
  W->>DB: succeeded, NOTIFY horus_events
  L-->>M: result: path (a host path of the PC), job_id, download_url
  M->>L: GET /files/<job id>, Bearer token
  L->>DB: read the job: succeeded, the container path
  L->>D: open the PNG
  L-->>M: 200, image/png, the bytes
  M->>M: write the PNG to its own disk
```

### The download route

[ADR 0046](../adr/0046-give-a-png-to-a-client-on-another-device-through-a-download-route.md)
gives the decision. The rules:

- `GET /files/<job id>` runs the checks of its listener first: `Host`,
  `Origin` and the token. It has no readiness gate, but it needs `horus-db`.
  When `horus-db` does not answer, it gets 503.
- The job id must be a UUID of the form of `jobs.NewID`. Another value gets
  404, and horus reads no file.
- The job must exist, be of the tool `generate_image`, and be in the state
  `succeeded`. Else 404, with a text that says which.
- horus reads the container path from the result of the job. The path must be
  inside a shared folder of `HORUS_SHARED_DIRS` after `filepath.Clean`. Else
  404, and horus reads no file.
- A missing file gets 404.
- The answer is `200` with `Content-Type: image/png`, `Content-Length`,
  `Cache-Control: no-store` and
  `Content-Disposition: attachment; filename="<file name>"`.
- The route never lists a folder, and it never takes a path from the client.

### `download_url` in the result

- The result of `generate_image` always has the field `download_url`, so the
  schema is the same on each transport.
- Over HTTP, on either listener, its value is
  `http://<Host header of the call>/files/<job id>`. The `Host` header passed
  the check of its listener, so the URL names a host that the client can reach.
- Over stdio and on the direct path, its value is `null`.
- The description of `path` and of `download_url`, and the instructions of the
  server, tell an agent this: when `path` is not on its machine, download the
  PNG from `download_url` with the header `Authorization: Bearer <its
  HORUS_API_TOKEN>`.
- An agent on another device gives no `out_path`, or a host path of a shared
  folder of the PC. A path of its own machine gets `INVALID_ARGUMENT` with the
  shared folders, as today.

### Settings

| Setting | Default | Who reads it |
|---|---|---|
| `HORUS_API_LAN_BIND` | `127.0.0.1` | `compose.yaml`: the host address of the published LAN port. `0.0.0.0` opens it to the home network. |
| `HORUS_API_LAN_PORT` | `8191` | `compose.yaml` and `horus api` (`-lan-listen`) |
| `HORUS_API_HOSTS` | empty | the LAN listener: the listed hosts, with `,` between two names |

Only `horus-api` gets `HORUS_API_HOSTS` and `HORUS_API_TOKEN`. `.env.example`
documents the 3 new settings.

### `horus register -http -url`

- `-url <url>` works only with `-http`. Without `-url`, the URL is
  `http://127.0.0.1:<HORUS_API_PORT>/mcp`, as today.
- The URL must be absolute, with the scheme `http` or `https` and a host. A
  URL with a user part, a query or a fragment is refused, because a token can
  hide there.
- The config of the client names the variable `HORUS_API_TOKEN`, never its
  value, as [ADR 0040](../adr/0040-mcp-over-http-checks-the-host-the-origin-the-token-and-the-readiness.md)
  decided.

### The docs

- `docs/setup.md` gets the section "Serve the home network": the 3 settings,
  `docker compose up -d`, the firewall rule of the PC, the DHCP reservation in
  the router, and the token on the other device. Each step that puts the
  token somewhere reads it without a command line, a URL or a log.
- `docs/mcp.md` gets the LAN listener, the download route and `download_url`.

### The steps of the owner

Only these steps need a person. Only the last task of the epic waits for them.

On the PC:

1. Add one inbound rule to the Windows firewall, for TCP on
   `HORUS_API_LAN_PORT`, the Private profile only. This needs an
   administrator. `docs/setup.md` gives the command.
2. Recommended: give the PC a DHCP reservation in the router, so that its LAN
   address does not change.

On the Mac:

3. Install a horus with `register -url`: the install line of the README, or
   `go install ./cmd/horus` in the clone.
4. Put the value of `HORUS_API_TOKEN` of the `.env` of the PC into the
   environment of the user, with the command of `docs/setup.md`. The token
   never goes on a command line.
5. Run `horus register -http -url http://<LAN address of the PC>:8191/mcp`,
   then start `claude` again.
6. Ask Claude Code for one image. Check that the PNG opens on the Mac.
7. Write the result as a comment on the last task issue of the epic.

## Scope

- In: the LAN listener, `HORUS_API_LAN_BIND`, `HORUS_API_LAN_PORT`,
  `HORUS_API_HOSTS`, the download route, `download_url`,
  `horus register -http -url`, the docs, the goal suite, and the test of the
  owner on the Mac.
- Out, each one a follow-up outside the epic:
  - HTTPS on the home network;
  - access from outside the home network, for example through Tailscale;
  - one token for each device, and a token that expires;
  - the Horus UI on the home network;
  - `generate_speech` in the stack (issue #235);
  - a `horus doctor` check of the firewall rule;
  - a start of ComfyUI when the PC starts;
  - the direct path (`horus mcp` on the host) over the network;
  - a name of the PC through mDNS.

## Standing rules

- The tests use the real stack `horus` and the ComfyUI of the owner on port
  8188. Only one task at a time uses the real stack.
- A task that changes the stack rebuilds the real stack with the code of its
  branch (`docker compose up -d --build --wait`) to run the rows. After the
  merge, it rebuilds the real stack from `main`.
- When the ComfyUI on port 8188 does not answer, start it with
  `horus start-comfyui`. Stop only a ComfyUI that the task started, with
  `horus stop-comfyui`.
- The model files are never deleted, moved or downloaded.
- The token is never printed, written to a log, put on a command line or put
  in a URL.
- A test never changes the Windows firewall, the router or the environment of
  the user.
- The repository, the issues and the pull requests hold no real LAN address,
  no name of a machine and no token. They use an example address such as
  `192.168.1.20`.
- A design gap: decide inside the design rules and this spec, write the
  decision in the `## Decisions` section of the pull request, and go on. A
  decision that later work must follow also gets an ADR.
- When the build differs from this spec, the pull request says so in
  `## Decisions`.
- When a command of a task no longer fits the tree, use the command that
  proves the same goal row, and record why. Never weaken what a row proves.
- A flaky test gets a fix of its cause. No retry, no longer wait, no weaker
  check.
- Every check must fail on an empty implementation.
- `internal/archtest` keeps no allow list.
- The frozen suite `goals/2026-11-19-job-queue` is never edited, and its rows
  `http-guard` and `same-contract` must still pass.
- No agent approves, merges or checks out a pull request from a fork.
- Run only this suite: `go test -tags goal -v ./goals/2026-12-03-home-network`.
