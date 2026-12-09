# 0054. The caller gives no file path, and downloads the file from `download_url`

- **Status:** Accepted
- **Date:** 2026-12-09
- **Deciders:** the owner, at the ratification of the spec `2026-12-09-caller-contract`

## Context

The spec: [`2026-12-09-caller-contract.md`](../specs/2026-12-09-caller-contract.md),
the goal row `no-out-path`.

- `out_path` comes from the direct path, where `horus mcp` ran on the disk of
  the agent and could write to each path.
- In the stack, a container writes only to a mounted folder. So an `out_path`
  must be in a shared folder of `HORUS_SHARED_DIRS`
  ([ADR 0039](0039-generate-image-in-the-stack-uses-shared-folders-of-host-paths.md)).
  On 2026-12-08 an agent sent a path in its temporary folder and got
  `INVALID_ARGUMENT`. Nothing told the agent the shared folder before the
  call. The owner: the caller must not know where horus keeps its files.
- The download route `GET /files/<job id>` gives the file of a job
  ([ADR 0046](0046-give-a-png-to-a-client-on-another-device-through-a-download-route.md),
  [ADR 0049](0049-the-download-route-also-gives-the-audio-file-of-a-speech-job.md)).
  The result gives `download_url` only over HTTP, and `null` over stdio.
- The owner compared 3 ways on 2026-12-09:
  - accept each host path, and copy the file there from the host: a process on
    the host, more code;
  - an MCP tool that gives the bytes of the file in its result: the agent sees
    the image, but no file is on its disk, and the size of a result has a
    limit;
  - no `out_path`, and `download_url` in each result of the stack: one change
    of the schema, and the route that exists.
- The owner chose the third way.

## Decision

- `generate_image` and `generate_speech` have no `out_path` and no
  `overwrite`. A call with one of them gets `INVALID_ARGUMENT`.
- horus writes each file into its output folder, with the folder and the
  file name of a call with no `out_path`.
- The result keeps `path`, the path of the file on the machine of horus.
- In the stack, the result always has `download_url`: the `Host` header of
  the call over HTTP, and `127.0.0.1:<HORUS_API_PORT>` over stdio. On the
  direct path it is `null`.
- With `HORUS_API_TOKEN` empty, the download route serves with no token.
  `/mcp` keeps its 401.
- `OUTPUT_EXISTS` goes out of the list of error codes.
- The fingerprint drops `out_path` and `overwrite`, and its version `v` is 2.

## Consequences

- A caller in another repo, in a sandbox or on another device gets each file
  in the same way: one `GET`.
- A caller that wants the file at a place of its own copies or moves it after
  the download.
- This is a breaking change of the schema. An agent that sends `out_path`
  gets `INVALID_ARGUMENT` and must call again with no path.
- The rows `out-path-mapping` of `goals/2026-11-19-job-queue` and the check
  of the argument names of `goals/2026-11-20-text-to-speech` become false.
  Those suites are frozen.
- A stack with no token serves each file of a job to each device that
  reaches the listener and knows the job id.
- To reverse this decision, put `out_path` and `overwrite` back in the schema
  and in the fingerprint. `download_url` can stay.
