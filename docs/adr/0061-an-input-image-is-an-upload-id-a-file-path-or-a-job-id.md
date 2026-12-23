# 0061. An input image gets in as an upload id, a file path or a job id

- **Status:** Accepted
- **Date:** 2026-12-22
- **Deciders:** the owner, in the session of issue #365

## Context

The spec: [`2026-12-22-edit-image.md`](../specs/2026-12-22-edit-image.md),
the goal row `image-gets-in`.

- `edit_image` is the first tool that takes a file. A later `generate_video`
  (image to video) takes a file too, so this decision is for both.
- [ADR 0054](0054-the-caller-gives-no-file-path-and-downloads-the-file.md):
  the caller must not know where horus keeps its files. In the stack, a
  container reads only a mounted folder, and an agent on another device has
  no folder in common with horus.
- On the direct path, `horus mcp` runs on the disk of the agent and can read
  each file that the agent can read.
- The first use is a chain: clean a page, then make a video from the clean
  page. The clean page is the file of a horus job.
- The owner compared 3 ways on 2026-12-22: a path in a shared folder only; an
  upload route and a path; an upload route, a path and a job id.
- The owner chose the third way.

## Decision

- The argument `image` is one string, in one of 3 forms:
  - **An upload id.** `horus api` serves `POST /uploads` on the main listener
    and on the LAN listener, behind the checks of the download route (the
    `Host` header, the `Origin` header, the bearer token). The body is the
    bytes of one image. The answer is JSON with `id`, `bytes`, `sha256`,
    `width` and `height`. The id has the form of a job id.
  - **A job id** of a job of `generate_image` or `edit_image` that succeeded.
    horus reads the file of that job.
  - **An absolute file path**, only on the direct path. In the stack a path
    gets `INVALID_ARGUMENT`, and its `next_step` names `POST /uploads`.
- An upload is a PNG, a JPEG or a WebP file. horus reads the type from the
  bytes, never from a name. Another type gets 415.
- An upload has a size limit, `HORUS_UPLOAD_MAX_BYTES`. A larger body gets 413.
- horus keeps an upload in its output folder, under `uploads/`. The route
  takes no file name and no path. The deletion of old jobs also deletes an
  upload that is older than `HORUS_JOB_RETENTION_DAYS`.
- The fingerprint of a job holds the SHA-256 of the image, never its path or
  its id.
- The result of a tool names its file as before: `path` and `download_url`.

## Consequences

- An agent on another device sends one `POST` with a header, then calls the
  tool with the id.
- A chain of two tools needs no download and no upload.
- With `HORUS_API_TOKEN` empty, each device that reaches the listener can
  upload a file up to the size limit, as it can download each file of a job
  (ADR 0054).
- `generate_video` uses the same argument with the same 3 forms.
- To reverse this decision, remove the route and accept a path in a shared
  folder. Then each agent must know `HORUS_SHARED_DIRS`.
