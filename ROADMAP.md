# Roadmap

horus starts as a repo that an agent reads. The goal is a tool that any agent
can call when it needs an image.

## Now: v0, the starter kit

- Flow 1: [a fresh Windows PC or Mac to a working setup](docs/setup.md).
  On macOS, `horus` installs, starts and stops ComfyUI through comfy-cli
  (Phase 3 of [issue #4](https://github.com/hieplam/horus/issues/4)). The real
  run of the release on a Mac is [issue #168](https://github.com/hieplam/horus/issues/168).
- Flow 2: [a style description to a tested workflow](docs/style-to-workflow.md).
- One example workflow: [`it-illustration`](workflows/it-illustration/README.md).
- **A release and one install line** (Phase 4 of [issue #4](https://github.com/hieplam/horus/issues/4)).
  The first release is 0.1.0 (2026-11-16). Each release has the `horus` program for Windows and macOS and a list of
  SHA-256 hashes. One line installs it and puts it on the PATH. The program holds
  the default workflows, so a user needs no clone. `horus setup <workflow> -yes`
  does every step of the setup, and it installs a system package only with
  `-with-packages`. `horus register -client codex` adds the server to Codex.
  `horus uninstall` removes what horus installed. See the [README](README.md#install-horus).

## Next

- **More example workflows.** Each one has a `models.json`, a verified run and
  example images. Candidate: a photo-style workflow.
- **A Linux program in the release.** `horus` sets up and runs on Linux
  ([what differs](docs/setup.md#linux-what-differs)), but only from a build in a
  clone: the release and `install.sh` have no Linux program.
- **Video.** Short text-to-video and image-to-video clips on consumer GPUs.

## Now: v0.1, horus as an MCP server

An agent that needs an image does not read docs. It calls a tool.
[`docs/mcp.md`](docs/mcp.md) describes the server.

- `list_workflows` and `describe_workflow` show the styles, what each is good
  for, its size limits and how to write the subject.
- `install_workflow` and `uninstall_workflow` manage the model files, with a
  license confirmation and a delete confirmation. On a machine without ComfyUI,
  `install_workflow` also runs the setup, after a setup confirmation.
- `generate_image(workflow, subject, ...)` waits until the PNG is on disk.
- `generate_speech(workflow, text, voice, ...)` waits until the audio file is
  on disk, and returns its transcript. A speech workflow runs on the CPU in a
  Python speech worker that `horus mcp` starts at the first call and keeps
  ([epic #181](https://github.com/hieplam/horus/issues/181), spec
  [`2026-11-20-text-to-speech.md`](docs/specs/2026-11-20-text-to-speech.md)).
  `install_workflow`, `uninstall_workflow`, `horus setup` and `horus doctor`
  also handle a speech workflow.
- Every result is one envelope with typed errors (`code`, `retryable`,
  `action_by`, `next_step`).

## Now: the job queue, horus as a Docker stack

[Epic #180](https://github.com/hieplam/horus/issues/180), spec
[`2026-11-19-job-queue.md`](docs/specs/2026-11-19-job-queue.md). horus can run
as a Docker stack of 3 containers next to the ComfyUI of the host: `horus-api`,
`horus-worker` and `horus-db`
([how to start it](docs/setup.md#run-horus-as-a-stack)). All agents share one
queue and one worker, so ComfyUI never gets more jobs than the worker has
slots. horus serves only when its 4 dependencies are up. Agents connect over
stdio or over HTTP. A read-only page, the Horus UI, shows the queue.

## Now: horus serves the home network

[Epic #277](https://github.com/hieplam/horus/issues/277), spec
[`2026-12-03-home-network.md`](docs/specs/2026-12-03-home-network.md). An agent
on another device of the home network, for example a Mac that is too weak to
make images, uses horus on the PC
([how to set it up](docs/setup.md#serve-the-home-network)).

- `horus api` has a second listener, the LAN listener, on port 8191. It serves
  only `/mcp` and the download route, never the Horus UI. It accepts only the
  host names of `HORUS_API_HOSTS` and the bearer token of `HORUS_API_TOKEN`.
  `compose.yaml` publishes it on `127.0.0.1` until `HORUS_API_LAN_BIND=0.0.0.0`
  opens it.
- The result of `generate_image` has `download_url`. The agent downloads the
  PNG from `GET /files/<job id>` to its own disk.
- `horus register -http -url http://<LAN address of the PC>:8191/mcp` adds
  horus at the LAN address to Claude Code or Codex.

## Now: speech in the stack

[Epic #235](https://github.com/hieplam/horus/issues/235), spec
[`2026-12-04-speech-in-the-stack.md`](docs/specs/2026-12-04-speech-in-the-stack.md).
`generate_speech` goes through the job queue of the stack, as
`generate_image` does. `horus-worker` runs each speech job in a speech slot,
and writes the audio file into a shared folder of the host. The result gives
the host path and the horus job id.

Verified on the real stack from `main` at 2dddd90 (2026-12-04, task
[#314](https://github.com/hieplam/horus/issues/314)): the 4 rows of the spec
pass (`speech-in-stack`, `speech-to-client`, `speech-beside-image`,
`speech-setup-in-stack`), and the frozen suites of text to speech, the job
queue and the home network still pass. On the same day, an agent acceptance
found no open defect (task [#315](https://github.com/hieplam/horus/issues/315)):
3 real agent sessions, over stdio, over HTTP and over the LAN address, each
got an audio file with a right transcript. The owner's test on the Mac is a
follow-up outside the epic.

## Now: edit an image by instruction

[Issue #365](https://github.com/hieplam/horus/issues/365), spec
[`2026-12-22-edit-image.md`](docs/specs/2026-12-22-edit-image.md). The tool
`edit_image` takes an image and an instruction and makes one PNG, with the
workflow [`image-edit`](workflows/image-edit/README.md). Its first use is to
clean a scanned page. The image gets in as a file path on the direct path,
and in the stack as an upload id (`POST /uploads`, also from another device of
the home network) or as the job id of an earlier image.

For text that must stay right, the caller gives `regions`: horus tells the
model the box and the text of each one, and `text_check` of the result names
the words that a reader (`HORUS_READER=claude`) read differently.

Not built: a change of the language of the text in the picture. A region with
another text than the input kept the text of the input in 2 runs.

## Now: make music

[Issue #378](https://github.com/hieplam/horus/issues/378), spec
[`2026-12-25-generate-music.md`](docs/specs/2026-12-25-generate-music.md). The
tool `generate_music` makes a song from a style, a theme and lyrics, with the
workflows [`music-fast`](workflows/music-fast/README.md) and
[`music-clear-voice`](workflows/music-clear-voice/README.md). It runs on the
direct path, and in the stack through the job queue. A client on another device
gets the FLAC file from `download_url`.

Not built: a reference song as an input
([issue #377](https://github.com/hieplam/horus/issues/377)).

## Later

- **MCP tasks for long calls.** Claude Code moves a long MCP call to the
  background after 2 minutes, so a direct call works today. Claude Code also
  supports MCP tasks (protocol revision 2026-07-28): the server returns a task
  id at once and the client polls it. That removes the 30-minute idle limit for
  long installs. Not built: it needs an SDK and harnesses that speak that
  revision.
- **`add_style(description)`**: run Flow 2 from the server and save the new workflow.
- **A faster FLUX 3, and a LoRA with the owner's drawing style**, for pictures
  of children's comics. The spec is a draft, with the first measurements on
  the PC:
  [`2026-12-24-faster-flux3-and-style-lora.md`](docs/specs/2026-12-24-faster-flux3-and-style-lora.md).
  The owner judges the pictures of the blind test, and then ratifies the goal
  rows.

Ideas and pull requests are welcome.
