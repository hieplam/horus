# 0049. The download route also gives the audio file of a speech job

- **Status:** Accepted
- **Date:** 2026-12-04
- **Deciders:** the owner, at the ratification of the spec `2026-12-04-speech-in-the-stack`

## Context

The spec: [`2026-12-04-speech-in-the-stack.md`](../specs/2026-12-04-speech-in-the-stack.md),
the goal row `speech-to-client`.

- [ADR 0046](0046-give-a-png-to-a-client-on-another-device-through-a-download-route.md)
  decided that `GET /files/<job id>` gives the PNG of a job of the tool
  `generate_image` in the state `succeeded`, with `Content-Type: image/png`.
- An agent on another device of the home network cannot open a host path of
  the PC. After the spec, the stack also makes audio files.

## Decision

- `GET /files/<job id>` gives the file of a job of the tool `generate_image`
  or `generate_speech`, in the state `succeeded`.
- The `Content-Type` comes from the end of the file name: `.png` gives
  `image/png`, `.wav` gives `audio/wav`, and `.mp3` gives `audio/mpeg`. A
  file with another end gets 404, and horus reads no byte of it.
- The result of `generate_speech` has `download_url`, by the rules of ADR
  0046: the URL over HTTP, and `null` over stdio and on the direct path.
- Each other rule of ADR 0046 stays: the checks of the listener, the form of
  the job id, the shared folders, no folder lists, and no path from the
  client.

## Consequences

- An agent on another device gets the audio file in the same way as a PNG.
- The route gives a file of a closed list of ends only, so a job result can
  never send another kind of file.
- To reverse this decision, refuse a job of `generate_speech` again. The
  field `download_url` of a speech result is then `null`.
