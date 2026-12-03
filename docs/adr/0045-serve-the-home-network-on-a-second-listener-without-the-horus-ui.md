# 0045. Serve the home network on a second listener of `horus api` that has only `/mcp` and the download route

- **Status:** Accepted
- **Date:** 2026-12-03
- **Deciders:** the owner, at the ratification of the spec `2026-12-03-home-network`

## Context

The spec: [`2026-12-03-home-network.md`](../specs/2026-12-03-home-network.md),
the goal rows `lan-session` and `lan-guard`.

- The owner wants an agent on another device of the home network to make
  images with the GPU of the PC, through `/mcp` of the stack.
- [ADR 0003](0003-stdio-transport-http-later.md) decided that the HTTP server
  binds `127.0.0.1`.
  [ADR 0040](0040-mcp-over-http-checks-the-host-the-origin-the-token-and-the-readiness.md)
  decided that `/mcp` accepts only the `Host` header `127.0.0.1:<port>` or
  `localhost:<port>`. Measured on 2026-12-02 on the stack of the PC: a request
  to the LAN address of the PC got no answer, and a request with the `Host`
  header of the LAN address got 403.
- The owner decided on 2026-12-03 that the Horus UI stays on the PC. The Horus
  UI has no token.
- The `Host` check stops a web page that uses DNS rebinding, because the
  browser sends the name of the page. A client on the home network is not a
  browser: it can send any `Host` header, for example `127.0.0.1:8190`. So
  when the port of the Horus UI is open to the home network, the `Host` check
  cannot keep the Horus UI on the PC.
- Not verified: whether the container sees a different source address for a
  client on the PC and for a client of the home network, behind the published
  port of Docker Desktop. A check of the address of the client depends on
  that, and this decision does not.
- The frozen suite `goals/2026-11-19-job-queue` tests the main listener (the
  row `http-guard`). A change of the checks of the main listener puts that row
  at risk.

## Decision

- `horus api` serves a second HTTP listener, the LAN listener, on
  `HORUS_API_LAN_PORT` (default 8191), with the flag `-lan-listen`.
- The LAN listener serves only `/mcp` and the download route
  ([ADR 0046](0046-give-a-png-to-a-client-on-another-device-through-a-download-route.md)).
  Each other path gets 404. It has no route to the Horus UI, `/api/summary`,
  `/api/events`, `/readyz` or `/livez`.
- The LAN listener accepts only the `Host` header `<name>:<HORUS_API_LAN_PORT>`
  for a name in `HORUS_API_HOSTS`. With an empty `HORUS_API_HOSTS`, it refuses
  each request with 403.
- The LAN listener runs the checks of `/mcp` in the same order: `Host` (403),
  `Origin` (403), the bearer token of `HORUS_API_TOKEN` (401), then the
  readiness of a new session (503). The `Origin` header is absent or
  `http://<listed name>:<HORUS_API_LAN_PORT>`.
- `compose.yaml` publishes the LAN listener on the host address
  `HORUS_API_LAN_BIND`, default `127.0.0.1`. The owner sets `0.0.0.0` to open
  it to the home network.
- The main listener, its routes and its checks do not change, and
  `compose.yaml` publishes it only on `127.0.0.1`.
- The checks stay pure functions in `internal/httpguard`.

## Consequences

- Without the new settings, horus behaves as before: nothing on the home
  network reaches horus.
- An agent on another device uses one URL:
  `http://<LAN address>:<HORUS_API_LAN_PORT>/mcp`.
- The token goes over the home network without encryption. HTTPS, access from
  outside the home network, and one token for each device are follow-ups.
- The PC needs an inbound rule of its firewall for the LAN port. A person
  adds it, because it needs an administrator.
- A new route of `horus api` goes on the main listener only, unless a record
  decides that a client of the home network needs it.
- To reverse this decision, remove the flag `-lan-listen` and the LAN port of
  `compose.yaml`. The main listener does not change.
