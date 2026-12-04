# Spec: speech in the stack

Date: 2026-12-04 (the findings and the ratification). The epic:
[issue #235](https://github.com/hieplam/horus/issues/235). The decision records:
[ADR 0047](../adr/0047-the-speech-worker-of-the-stack-runs-in-horus-worker-from-a-second-image.md),
[ADR 0048](../adr/0048-speech-jobs-have-their-own-slots.md) and
[ADR 0049](../adr/0049-the-download-route-also-gives-the-audio-file-of-a-speech-job.md).
This work builds on the stack of
[`2026-11-19-job-queue.md`](2026-11-19-job-queue.md), the speech of
[`2026-11-20-text-to-speech.md`](2026-11-20-text-to-speech.md) and the home
network of [`2026-12-03-home-network.md`](2026-12-03-home-network.md). The
suites of the three specs are frozen.

> **Record of a finished phase.** All 4 goal rows passed on 2026-12-04 on
> `main` at commit 2dddd90, on the PC, with the real stack, the real ComfyUI
> and the real speech models
> ([pull request #327](https://github.com/hieplam/horus/pull/327)). The frozen
> suites of text to speech, the job queue and the home network still passed.
> On the same day and on the same build of the stack, the agent acceptance
> found no open defect
> ([issue #315](https://github.com/hieplam/horus/issues/315)): 3 real agent
> sessions, over stdio, over HTTP on the PC and over the LAN address of the PC,
> each got an audio file and its transcript. The shares of wrong words were
> 0.033, 0.088 and 0.138, below the limit 0.344. The session over the LAN
> address downloaded its file, with the same SHA-256 as the file on the PC.
> The sessions over HTTP and over the LAN address ran while an image job ran.
> The Horus UI showed the folder of each agent. 5 screenshots of that run are
> next to the reference: the files `speech-acceptance-*.png` in
> [`2026-11-19-job-queue-ui/`](2026-11-19-job-queue-ui/), for example
> [a speech job beside an image job](2026-11-19-job-queue-ui/speech-acceptance-2-beside-image.png).
> The acceptance does not prove the tone or the quality of the voice: no
> person listened. The test on the Mac is not done: the owner does it later,
> with the steps of [`docs/setup.md`](../setup.md#serve-the-home-network). The
> loop added no issue to the epic. Three follow-ups are outside the epic:
> [#323](https://github.com/hieplam/horus/issues/323),
> [#326](https://github.com/hieplam/horus/issues/326) and
> [#330](https://github.com/hieplam/horus/issues/330). The suite
> `goals/2026-12-04-speech-in-the-stack/` is frozen: nobody edits it. A change
> to this work gets a new spec and a new suite.

## What this work delivers

Today an agent of the stack cannot make speech:

- `generate_speech` answers `BACKEND_UNAVAILABLE` at once, with
  `details.stack` true (`internal/mcpserver/tool_generate_speech.go:31`).
- `install_workflow` and `uninstall_workflow` of a speech workflow refuse in
  the stack (`internal/mcpserver/models.go:72`).
- The image `horus:local` is Alpine with only the Go program (52 MB). It has
  no Python, no FFmpeg and no speech venv.

After this work, an agent of the stack calls `generate_speech` and gets the
audio file and its transcript, as an agent of the host does. This is true
over stdio, over HTTP on the PC, and over HTTP from another device of the home
network. A speech job does not wait for a running image job. `horus mcp` on
the host keeps its behaviour.

## Terms

- **Speech job:** a job of the tool `generate_speech` in the job store, on the work queue `jobs.speech`.
- **Image job:** a job of the tool `generate_image`, on the work queue `jobs.comfyui`.
- **Speech worker:** the Python process `worker.py` that holds VieNeu-TTS and Whisper small ([ADR 0022](../adr/0022-speech-runs-in-a-python-speech-worker.md)). It runs on the CPU.
- **Speech folder:** the folder of the speech setup: `venv/`, `models/` and `worker.py` ([ADR 0032](../adr/0032-the-speech-setup-is-one-folder-in-the-user-folder.md)). On the host it is `HORUS_SPEECH_DIR`, default `<home>/horus/speech`.
- **Speech models folder:** `models/` of the speech folder of the host: the folders `vieneu`, `codec` and `whisper-small` (1.1 GB on the PC).
- **Worker image:** the second image of the stack, for `horus-worker` only. It holds the Go program `horus`, Python 3.12, FFmpeg and the speech venv.
- **Speech slot:** a place in `horus worker` for one running speech job. `HORUS_SPEECH_CONCURRENCY` gives the count.
- **Share of wrong words:** the word error rate of a transcript against its text, by the rule of the row `speech-real` of [`2026-11-20-text-to-speech.md`](2026-11-20-text-to-speech.md).
- **Real stack:** the stack `horus` of the owner on the PC, with the owner's ComfyUI on port 8188 and the speech models folder of the PC. The goal suite tests the real stack.

## Facts found

- The speech worker runs on the CPU. VieNeu v3 Turbo runs on ONNX Runtime,
  and Whisper has `device="cpu"` (`internal/speechworker/worker.py:139` and
  `:152`). So speech in the stack needs no GPU.
- The packages `onnxruntime` and `ctranslate2` of the speech venv publish
  Linux wheels for glibc. Not verified: that no wheel for musl exists. So the
  worker image uses a Debian base.
- The speech venv of the host is a Windows venv on the PC. A Linux container
  cannot use it. The model files are ONNX and CTranslate2 files, the same on
  each OS, so a container can read the speech models folder of the host
  through a mount.
- [ADR 0025](../adr/0025-run-each-job-through-a-broker-and-one-worker.md):
  `HORUS_WORKER_CONCURRENCY` (default 1) counts the jobs of all backends
  together. With 1 slot, a speech job of 5 s waits until the running image job
  ends (3 to 8 min).
- [ADR 0046](../adr/0046-give-a-png-to-a-client-on-another-device-through-a-download-route.md):
  the download route gives only the PNG of a job of `generate_image`.

## Ratified goal (owner, 2026-12-04)

| Row | Outcome | Oracle | Threshold | Ratchet |
|---|---|---|---|---|
| `speech-in-stack` | An agent of the stack calls `generate_speech` of `vi-speech` over stdio and over HTTP. It gets the audio file at a host path in a shared folder, with its transcript. The Horus UI lists the speech job. | End-to-end run on the real stack with the real speech models: one call over stdio (`docker exec -i horus-api horus mcp`) and one over `/mcp` of the main listener. Then the suite reads the file on the host, the job row in `horus-db` and `/api/summary`. | `ok` is true on both calls. The file is at the host path of the result, and it is a WAV file. The share of wrong words of each transcript is at most 0.344. Each job row has the tool `generate_speech` and the work queue `jobs.speech`. `/api/summary` lists both jobs. | Speech calls in the stack that end with an audio file: 0 → 2 |
| `speech-to-client` | An agent on another device gets the audio file on its own disk, byte for byte the file that horus wrote on the PC. | End-to-end run on the real stack: `generate_speech` over the LAN listener, then `GET download_url` with the token into a scratch folder, then the SHA-256 of both files. | The same SHA-256. The answer has `Content-Type: audio/wav`. | Audio files that reach a client through the download route: 0 → 1 |
| `speech-beside-image` | A speech call does not wait for a running image job. | End-to-end run on the real stack with the real ComfyUI: the suite starts `generate_image`, waits until its job is `running`, then sends `generate_speech` of one sentence. | The speech call ends while the image job still runs, in at most 60 s from its start. | Speech calls that end while an image job runs: 0 → 1 |
| `speech-setup-in-stack` | In the stack, `list_workflows` shows `vi-speech` as installed when its model files are in the speech models folder. `install_workflow` of `vi-speech` in the stack downloads only those model files. | `list_workflows` on the real stack. A Go test of `install_workflow` in the stack with a fake download server and a temporary speech models folder. | `list_workflows` gives `vi-speech` the `install_state` `installed` on the real stack. The test downloads the files of `workflows/vi-speech/models.json` and changes no other folder. | Speech workflows that the stack shows as installed: 0 → 1 |

The suite tests the real stack of the PC from the outside, as the suite of
[`2026-12-03-home-network.md`](2026-12-03-home-network.md) does:

- It reads the token with `docker exec horus-api printenv HORUS_API_TOKEN`, and it never prints the token.
- It reaches the LAN listener at the LAN address of the PC from the PC itself.
- The row `speech-beside-image` needs the ComfyUI on port 8188. When that ComfyUI does not answer, the suite starts it with `horus start-comfyui`, and stops it with `horus stop-comfyui` at the end.
- The suite reads the limit 0.344 from the row `speech-real` of the text-to-speech spec, so the two rows keep one limit.

**Done** means:

1. The 4 rows pass from `go test -tags goal -v ./goals/2026-12-04-speech-in-the-stack` on `main`, on the PC.
2. The frozen suites `goals/2026-11-20-text-to-speech`, `goals/2026-11-19-job-queue` and `goals/2026-12-03-home-network` still pass on `main`, so the host path, the job queue and the home network keep their behaviour.
3. An agent acceptance finds 0 open defects: real `claude -p` sessions over stdio, over HTTP and over the LAN address make speech, and each agent compares the transcript with its text.

After this ratification, the owner is not asked to verify or decide
anything. A finding becomes an issue that blocks the task that it threatens.

## The design

### Where the speech worker runs

[ADR 0047](../adr/0047-the-speech-worker-of-the-stack-runs-in-horus-worker-from-a-second-image.md)
gives the decision.

| | `horus-api` | `horus-worker` |
|---|---|---|
| Image | `horus:local` from `docker/horus.Dockerfile`: Alpine and the Go program, as today | the worker image, from a second Dockerfile: Debian slim, the Go program, Python 3.12, FFmpeg and the speech venv with the packages of `speechsetup.Packages` |
| Starts a speech worker | never ([ADR 0025](../adr/0025-run-each-job-through-a-broker-and-one-worker.md)) | yes, for each speech slot |
| The speech models folder of the host | mounted, for `list_workflows` and `install_workflow` | mounted, for the speech worker |

- `horus stack-mounts` adds the speech models folder of the host to
  `compose.override.yaml`, at `models/` of the speech folder of each
  container. The stack uses the model files that the host setup installed, and
  makes no second copy.
- The venv of the worker image is in the speech folder of the container, so
  the speak service finds the speech setup with the same rules as on the host.
- The readiness keeps its 4 checks. Speech needs no process on the host.

### One speech call in the stack, step by step

```mermaid
sequenceDiagram
  participant A as Agent
  participant API as horus-api
  participant DB as horus-db
  participant W as horus-worker
  participant S as Speech worker (in horus-worker)
  participant D as Shared folder (host disk)
  A->>API: tools/call generate_speech (text, voice, out_path)
  API->>API: check the arguments (speak service), host path to container path
  API->>DB: insert the speech job on jobs.speech, NOTIFY horus_messages
  DB-->>W: NOTIFY
  W->>W: take a free speech slot
  W->>S: start the speech worker of the slot (first job only)
  W->>S: speak: text, voice, container path
  S->>D: write the audio file
  S-->>W: path, transcript, audio_seconds
  W->>DB: succeeded, NOTIFY horus_events
  API-->>A: result: path (host path), transcript, job_id, download_url
```

### The speech job

- The API process checks the arguments with the speak service: the
  workflow, the length of the text, the tags, the voice and the end of
  `out_path`. A bad argument gets `INVALID_ARGUMENT` before any job exists, as
  on the host.
- The API process changes `out_path` from a host path to the container path
  with the shared folders, as for an image
  ([ADR 0039](../adr/0039-generate-image-in-the-stack-uses-shared-folders-of-host-paths.md)).
  A path outside the shared folders gets `INVALID_ARGUMENT` with the list of
  the shared folders. Without `out_path`, the file is a new `.wav` file in
  `<output folder>/vi-speech/`, as on the host.
- The API process submits one speech job to the work queue `jobs.speech`. The
  fingerprint recipe gets the fields of `generate_speech` and its test vectors
  ([ADR 0027](../adr/0027-the-idempotency-key-and-the-idempotent-consumer.md)).
- The progress text is `waiting in the horus queue, position P of T` while
  the job waits, and `speaking, 3 s` while it runs.
- The result has the fields of `generate_speech` on the host, with the host
  path in `path`, and also `job_id` and `download_url`. `started_worker` is
  true when the job had to start the speech worker of its slot.
- A cancel of the call cancels the job, as for an image. A cancelled speech
  job leaves no audio file at `out_path`.
- An error of the speech worker comes to the call with its code, as on the
  host. Missing speech model files give `BACKEND_NOT_INSTALLED`, with
  `install_workflow` in `next_step`.

### The speech slots

[ADR 0048](../adr/0048-speech-jobs-have-their-own-slots.md) gives the
decision.

- `HORUS_WORKER_CONCURRENCY` (default 1) counts the image jobs only.
- `HORUS_SPEECH_CONCURRENCY` (default 1) counts the speech jobs. An image job
  and a speech job run at the same time.
- Each speech slot has its own speech worker, because one speech worker
  answers one request at a time. The worker starts the speech worker of a slot
  at the first speech job of that slot, and keeps it until the worker stops.
- The Horus UI shows both counts of slots.

### The download route for audio

[ADR 0049](../adr/0049-the-download-route-also-gives-the-audio-file-of-a-speech-job.md)
gives the decision. The rules of
[ADR 0046](../adr/0046-give-a-png-to-a-client-on-another-device-through-a-download-route.md)
stay, with these changes:

- The job is of the tool `generate_image` or `generate_speech`, in the state
  `succeeded`.
- The `Content-Type` comes from the end of the file name: `.png` gives
  `image/png`, `.wav` gives `audio/wav`, and `.mp3` gives `audio/mpeg`.
- The result of `generate_speech` gets `download_url`: the URL over HTTP, and
  `null` over stdio, as for an image.

### The setup of a speech workflow in the stack

- `list_workflows` in the stack gives a speech workflow the `install_state`
  `installed` when its model files are in the speech models folder with the
  sizes of `models.json`.
- `install_workflow` of a speech workflow in the stack downloads only the
  model files, into the speech models folder. It installs no Python, no
  FFmpeg and no venv: the worker image holds them. The consent rules of
  `install_workflow` stay.
- `uninstall_workflow` of a speech workflow in the stack removes only those
  model files.

### The Horus UI

The page shows a speech job as it shows an image job. The panel "Queue" and
the panel "Running" show the text in the place of the subject. The panel
"Running" shows no step bar for a speech job, and its line shows the run text.
The panel "Recent" shows the format (`WAV` or `MP3`) and the host path. The
task that changes the page also changes the reference
[`2026-11-19-job-queue-ui.html`](2026-11-19-job-queue-ui.html), and keeps the
11 `data-part` names.

### Settings

| Setting | Default | Who reads it |
|---|---|---|
| `HORUS_SPEECH_CONCURRENCY` | `1` | `horus worker`: the count of speech slots |
| `HORUS_SPEECH_DIR` | `<home>/horus/speech` on the host | `horus stack-mounts`: the speech models folder of the host is `models/` of it |

`.env.example` documents `HORUS_SPEECH_CONCURRENCY`.

## Scope

In the scope: the 4 rows, the docs of each change (`docs/mcp.md`,
`docs/setup.md`, `AGENTS.md`), and the tests of each change.

Outside the scope:

- Speech on the GPU.
- More voices than the 25 preset voices.
- `horus mcp` on the host: its speech path does not change.
- The test on the Mac. The owner does it later, with the steps of
  `docs/setup.md`. A problem that it finds becomes a new issue.

## Standing rules

- The honest behaviour of the code wins over a sample text or a sample image.
  The reference is corrected, and the pull request records it.
- A gap in the design: extend the design inside its own rules, record it in
  the `## Decisions` section of the pull request, and go on.
- A flaky test: fix the cause. Never add a retry, a longer sleep or a looser
  check.
- Never weaken or delete a test to make Green pass. Never edit a frozen suite.
- Only one task at a time uses the real stack. The coordinator updates the
  main checkout and rebuilds the real stack (`docker compose up -d --build
  --wait`) after a merge that changes the stack.
- Each task changes the docs of its behaviour in the same pull request.
