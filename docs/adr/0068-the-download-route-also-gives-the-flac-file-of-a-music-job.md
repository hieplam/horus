# 0068. The download route also gives the FLAC file of a music job

- **Status:** Accepted
- **Date:** 2026-12-25
- **Deciders:** the owner, at the ratification of the spec `2026-12-25-generate-music`

## Context

The spec: [`2026-12-25-generate-music.md`](../specs/2026-12-25-generate-music.md),
the goal row `music-in-the-stack`.

- [ADR 0049](0049-the-download-route-also-gives-the-audio-file-of-a-speech-job.md)
  gives the download route a closed list of ends: `.png`, `.wav` and `.mp3`. A
  file with another end gets 404.
- [ADR 0066](0066-the-kind-music-and-the-tool-generate-music.md) decided that
  `generate_music` returns a FLAC file. In the stack, an agent on another
  device cannot open its host path.

## Decision

- `GET /files/<job id>` also gives the file of a job of the tool
  `generate_music` in the state `succeeded`.
- The list of ends gets `.flac`, with the `Content-Type` `audio/flac`. The list
  stays closed.
- The result of `generate_music` has `download_url` in the stack, by the rules
  of `generate_image`, and `null` on the direct path.
- Each other rule of ADR 0046 and ADR 0049 stays.

## Consequences

- An agent on another device gets a song in the same way as a PNG.
- A new tool that makes a file adds its name to the check of the route, and its
  end to the list with a `Content-Type`.
- To reverse this decision, refuse a job of `generate_music` again, and give
  `null` as its `download_url`.
