# 0046. Give a PNG to a client on another device through a download route of `horus api`, and `download_url` in the result

- **Status:** Accepted; "only a job of `generate_image`" is superseded by 0049, the `null` of `download_url` over stdio and the token when `HORUS_API_TOKEN` is empty by 0054
- **Date:** 2026-12-03
- **Deciders:** the owner, at the ratification of the spec `2026-12-03-home-network`

## Context

The spec: [`2026-12-03-home-network.md`](../specs/2026-12-03-home-network.md),
the goal row `png-to-client` and the test of the owner on the Mac.

- In the stack, `generate_image` returns a host path of the PC
  ([ADR 0039](0039-generate-image-in-the-stack-uses-shared-folders-of-host-paths.md)).
  An agent on another device cannot open that path, so it never gets the PNG.
- The worker writes the PNG into a shared folder. `horus-api` mounts the same
  folder, so `horus-api` can read each PNG that the worker wrote.
- The owner compared four ways on 2026-12-03:
  - a file server on another machine, for example a VPS: an upload, a second
    secret, and a route through the internet for a device on the same
    network;
  - the PNG inside the MCP result as image content: the agent sees the image,
    but no file is on its disk;
  - a proxy on the other device (`horus mcp` that forwards to the PC): each
    device needs horus, and more code;
  - a download route of `horus api`: one handler, the same token, the same
    connection.
- The owner chose the download route, and no file server.

## Decision

- `horus api` serves `GET /files/<job id>` on the main listener and on the LAN
  listener ([ADR 0045](0045-serve-the-home-network-on-a-second-listener-without-the-horus-ui.md)),
  behind the checks of the `Host` header, the `Origin` header and the bearer
  token of its listener.
- The route takes a job id, never a path. It sends the PNG of a job of
  `generate_image` in the state `succeeded`, and only when the path of the job
  is in a shared folder. Each other case gets 404, and horus reads no file.
- The result of `generate_image` always has the field `download_url`. Over
  HTTP its value is `http://<Host header of the call>/files/<job id>`. Over
  stdio and on the direct path its value is `null`.
- The descriptions of the tool and the instructions of the server tell an
  agent to download the PNG from `download_url` when `path` is not on its
  machine.

## Consequences

- An agent on another device needs a way to send one HTTP request with a
  header, for example `curl` in a shell.
- The PNG stays in the shared folder of the PC too. The deletion of old jobs
  removes the row, and then the route answers 404 for that job.
- The schema of `generate_image` gets one field. An agent that does not read
  it sees no change.
- A proxy on the other device can come later on top of this route.
- To reverse this decision, remove the route and the field. The result keeps
  `path`.
