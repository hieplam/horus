# horus as an MCP server

The horus MCP server lets any AI agent on this PC make an image, speech or
music, or edit an image, with a named workflow. The agent calls eight tools. It does not need to know ComfyUI,
the model files, the graph, the GPU, the speech model, Python or ffmpeg.

Terms:

- **MCP (Model Context Protocol):** the standard way for an agent to call the tools of another program.
- **stdio:** the agent harness starts the server as a child process and sends messages through its standard input and output. Nothing listens on the network.
- **Workflow:** one model and what it makes, a folder under `workflows/`. A workflow has a kind: `image` (a model and its ComfyUI graph), `speech`, `image-edit` (a model and its ComfyUI graph that takes an input image), or `music` (a model and its ComfyUI graph that makes an audio file). A workflow has no style of its own. The server offers each folder that has a `manifest.json`.
- **Envelope:** the one result shape that every tool returns (below).

The server is one process: `horus mcp`. It starts no other horus process.
Inside this one process, the code has three layers. A **handler**
(`internal/mcpserver`) receives the tool call. A **service** does the job. An
**adapter** talks to one outside thing. The handler calls a service. The service
calls an adapter through an interface that the service declares. No call goes
the other way. The spec
[`docs/specs/2026-11-11-restructure.md`](specs/2026-11-11-restructure.md) gives
the full rules, and `go test ./internal/archtest` enforces them.

These parts take part in the diagrams below.

- The **agent** calls the tools.
- **`horus mcp`** is the handler. It answers the agent.
- The **provision service** (`internal/provision`) sets up the model files of a workflow. It lists, checks, installs and removes them.
- The **generate service** (`internal/generate`) makes one image.
- **ComfyUI** is the program that makes the picture.
- The **speak service** (`internal/speak`) makes one speech file.
- The **speech worker** is the Python process that holds the speech model and the speech recognition model in memory ([ADR 0022](adr/0022-speech-runs-in-a-python-speech-worker.md)). `horus mcp` starts it with the Python of the speech venv.

The adapters are `internal/modelfiles` (the model files on the disk),
`internal/download` (the download from huggingface.co), `internal/comfy` (the
ComfyUI client), `internal/backend` (the install of ComfyUI) and
`internal/speechworker` (the speech worker process and its JSON lines).

Each diagram below is one thing that an agent asks for, in order from top to
bottom. A line is an action, named by what it does.

### 1. The agent asks what horus can do (`list_workflows`, `describe_workflow`)

```mermaid
sequenceDiagram
  participant A as Agent
  participant S as horus mcp
  participant P as provision service
  participant D as Model files on disk
  participant G as generate service
  participant C as ComfyUI (127.0.0.1:8188)
  A->>S: call list_workflows
  S->>S: read manifest.json of each folder in the workflows folder (title, summary, sizes)
  S->>P: list the workflows
  P->>D: check the size of each model file
  P-->>S: return the install state of each workflow
  S->>G: is ComfyUI running?
  G->>C: ask GET /system_stats
  G-->>S: return yes or no, or BACKEND_UNAVAILABLE when ComfyUI answers with an HTTP error
  S-->>A: return the list (installed or not, for each workflow) and backend_running
  A->>S: call describe_workflow
  S->>S: read manifest.json of the workflow
  S->>P: check the model files of one workflow (size only)
  P->>D: check the size of each model file
  P-->>S: return the state of each model file
  S-->>A: return the manifest and the state of each file
```

### 2. The agent installs the model files (`install_workflow`)

```mermaid
sequenceDiagram
  participant U as User
  participant A as Agent
  participant S as horus mcp
  participant P as provision service
  participant H as huggingface.co
  participant D as Model files on disk
  A->>S: call install_workflow
  S->>P: read the plan (changes nothing)
  Note over S,P: A plan with a step that is not a model file goes to the next diagram.
  S->>P: check the model files (size only)
  alt every model file is present
    S-->>A: return installed, already_installed=true
  else a model file is missing
    S-->>A: LICENSE_CONFIRMATION_REQUIRED, with the license, the size, the files and the steps of the plan
    A->>U: show the license and the size
    U-->>A: agree
    A->>S: call again with accept_license=true
    S->>P: install the model files of the workflow
    P->>H: download each file (the token goes only in a header)
    P->>D: write file.part, check size and SHA-256, rename to the final name
    S-->>A: send a progress message every 5 s while P runs
    P-->>S: return the result of each file
    S-->>A: return installed, or an error code
  end
  Note over S,P: If the agent cancels, the context ends the download. The .part file stays and the next install resumes it.
```

On a machine without ComfyUI, `install_workflow` first runs the plan of
`horus setup` (the spec
[`2026-11-15-release-install.md`](specs/2026-11-15-release-install.md),
"Setup through MCP"). The plan can have a system package step (7-Zip with
`winget` on Windows, Python 3.12 with `brew` on macOS and with `uv` on Linux), a comfy-cli step
(macOS and Linux), a ComfyUI step and the model files. The tool asks two consents, in
this order, and changes nothing before both:

```mermaid
sequenceDiagram
  participant U as User
  participant A as Agent
  participant S as horus mcp
  participant P as provision service
  A->>S: call install_workflow
  S->>P: read the plan (changes nothing)
  S-->>A: SETUP_CONFIRMATION_REQUIRED, details.steps
  A->>U: show each step of details.steps
  U-->>A: agree
  A->>S: call again with accept_setup=true
  S-->>A: LICENSE_CONFIRMATION_REQUIRED (only when the plan downloads model files)
  A->>U: show the license and the size
  U-->>A: agree
  A->>S: call again with accept_setup=true and accept_license=true
  S->>P: run the steps in order: package, comfy-cli, ComfyUI, model files
  S-->>A: a progress message that names each setup step, then every 5 s
  S-->>A: return installed, or an error code
```

- `details.steps` lists each step of the plan: `kind` (`package`, `comfy-cli`, `backend`, `speech-venv` or `file`), `name` (what the step installs), `command` (the program and its arguments of a package step, the pip install of a `speech-venv` step, else `null`) and `dir` (the folder that the step writes to).
- One setup consent covers each step of `details.steps`, also the package steps.
- When the package manager is not found, a person must install the package. The tool then answers `BACKEND_NOT_INSTALLED`, and its `next_step` names the package and where to get it. It changes nothing.
- When a setup step fails, the tool answers `BACKEND_NOT_INSTALLED` with the failed step in `details.step` and the last lines of its output in `details.output_tail`. The next steps do not run.
- On a machine where ComfyUI is installed, the plan of an image workflow has only model files, and the tool asks only the license consent. `accept_setup` changes nothing there.

A speech workflow needs no ComfyUI, so its plan has no ComfyUI step (the spec
[`2026-11-20-text-to-speech.md`](specs/2026-11-20-text-to-speech.md),
"Install and uninstall"). Its steps, in order:

1. A package step for Python 3.12, only when the speech venv must be made and no Python 3.12 is found (`winget` on Windows, `brew` on macOS, `uv` on Linux).
2. A package step for FFmpeg, only when `ffmpeg` or `ffprobe` is not on the PATH.
3. The `speech-venv` step: Python 3.12 makes the speech venv in the speech folder, then pip installs the pinned packages `vieneu==3.8.7` and `faster-whisper==1.2.1`.
4. A `file` step for each missing model file: it goes to `<speech folder>/models/<folder>/<file>`.

The same two consents come first, and the tool changes nothing before both:

```mermaid
sequenceDiagram
  participant U as User
  participant A as Agent
  participant S as horus mcp
  participant P as provision service
  participant M as winget or brew
  participant V as Speech venv
  participant H as huggingface.co
  A->>S: call install_workflow (a speech workflow)
  S->>P: read the plan (changes nothing)
  S-->>A: SETUP_CONFIRMATION_REQUIRED, details.steps
  A->>U: show each step of details.steps
  U-->>A: agree
  A->>S: call again with accept_setup=true
  S-->>A: LICENSE_CONFIRMATION_REQUIRED (only when the plan downloads model files)
  A->>U: show the license and the size
  U-->>A: agree
  A->>S: call again with accept_setup=true and accept_license=true
  P->>M: install Python 3.12 (only when it is missing)
  P->>M: install FFmpeg (only when ffmpeg or ffprobe is missing)
  Note over P: P puts the folder of FFmpeg first on the PATH of horus mcp.
  P->>V: Python 3.12 -m venv, then write horus-install.json
  P->>V: pip install vieneu==3.8.7 faster-whisper==1.2.1
  P->>V: write horus-install.json again, with the packages
  P->>H: download each missing model file into the speech folder
  P->>P: check each part: the speech venv, ffmpeg, ffprobe, each model file
  S-->>A: return installed, or an error code
```

- The install record `horus-install.json` of the speech venv has the kind `speech-venv`. horus writes it before the pip install, so `horus uninstall` can remove a venv whose pip install did not end. After the pip install, the record also lists the packages. A venv whose record does not list the pinned packages is not ready: the plan has the `speech-venv` step again. ([ADR 0035](adr/0035-the-install-record-of-the-speech-venv-lists-its-packages.md))
- The tool answers `installed` only when each part of the speech setup is there, the same check that `generate_speech` does before each call.
- A program that a package step installs is not on the PATH of a process that started before the install. horus puts the folder of FFmpeg first on the PATH of its own process, so `generate_speech` of the same `horus mcp` finds it. Another program finds it after a restart: open a new terminal, and restart the agent program.
- A machine where each part is there gets no setup step: the tool answers `already_installed`.

`uninstall_workflow` works the same way: the provision service refuses a file
that another workflow of the same kind lists, then the model files adapter
deletes the files. The files of a speech workflow are in the speech folder. Before
it deletes them, the server ends its speech worker, because Windows does not
delete a file that a process holds open. The next `generate_speech` starts a new
speech worker. `uninstall_workflow` deletes only model files: the speech venv and
`worker.py` stay until `horus uninstall -yes`.

### 3. The agent makes a picture (`generate_image`)

```mermaid
sequenceDiagram
  participant A as Agent
  participant S as horus mcp
  participant G as generate service
  participant B as backend (install of ComfyUI)
  participant C as ComfyUI (127.0.0.1:8188)
  participant F as Output folder
  A->>S: call generate_image with a subject
  S->>G: make one image
  G->>C: ask GET /system_stats: are you running?
  opt ComfyUI does not answer and HORUS_AUTOSTART is not 0
    G->>B: start ComfyUI
    B->>C: start the process and wait until it answers
  end
  G->>C: ask GET /object_info: do you list the model files of this workflow?
  G->>C: open the WebSocket /ws of the job, then send the graph with POST /prompt
  loop every 2 s until the job ends
    G->>C: ask GET /history/<id>: done yet?
    C-->>G: on the WebSocket: the step of the sampler node
    S-->>A: send a progress message every 10 s, and at each new step
  end
  alt the job ends with an image
    G->>C: fetch the image with GET /view
    G->>F: save the PNG
    G-->>S: return the path and the seed
    S-->>A: return the path of the PNG
  else the job runs longer than HORUS_GENERATE_TIMEOUT, or the agent cancels
    G->>C: remove the job: POST /interrupt (running) or POST /queue delete (waiting)
    S-->>A: return GENERATION_TIMEOUT, or end the call (cancel)
  end
```

In this diagram the generate service never calls the provision service: a
picture needs the model files to be installed already. If ComfyUI does not list
them, the call returns `WORKFLOW_NOT_INSTALLED`, which tells the agent to run
`install_workflow` first. The backend starts ComfyUI so that it keeps running
after `horus mcp` ends. `horus stop-comfyui` stops it.

#### The step of a running job

While ComfyUI runs the sampler node of the graph (`KSampler`), the progress
text of `generate_image` names the step: `rendering, step 9 of 15, 42 s`.
Before the first step (ComfyUI loads the models) and after the last one, the
text has no step: `rendering, 42 s`.

- ComfyUI gives the step of a node only on its WebSocket `/ws?clientId=<id>`,
  in the messages of the type `progress`, and only to the client id of the
  job. No REST route gives it
  ([ADR 0044](adr/0044-horus-reads-the-step-of-a-job-from-the-websocket-of-comfyui.md)).
- horus opens one WebSocket for each job, before it sends the graph. It closes
  the WebSocket when the job ends.
- When ComfyUI refuses the WebSocket, or when the WebSocket ends while the job
  runs, the job runs on and the text has no step. horus does not open the
  WebSocket of a job again.
- A workflow without a `KSampler` node has no step.

### 4. The agent makes speech (`generate_speech`)

```mermaid
sequenceDiagram
  participant A as Agent
  participant S as horus mcp
  participant K as speak service
  participant D as Speech folder on disk
  participant W as speech worker (Python)
  participant F as Output folder
  A->>S: call generate_speech with a text and a voice
  S->>K: make one speech file
  K->>K: check the text, the [tag] markers and the voice against manifest.json
  K->>D: are the Python of the speech venv, ffmpeg, ffprobe and each model file there?
  alt a part is missing
    K-->>S: WORKFLOW_NOT_INSTALLED, details.missing names the parts
    S-->>A: return the error
  else each part is there
    opt the first call of this horus mcp
      K->>W: write worker.py, then start it with the Python of the speech venv
      W->>D: load the speech model and the speech recognition model one time
      W-->>K: the first line: ready
    end
    K->>W: one JSON line: speak the text with the voice into the path of the plan
    S-->>A: send a progress message every 10 s
    W->>F: write the audio file at -18 LUFS (ffmpeg)
    W->>W: read the file back with the speech recognition model: the transcript
    W-->>K: one JSON line: the file, its length and the transcript
    K-->>S: return the path and the transcript
    S-->>A: return the result
  end
  Note over S,W: The worker stays for the next call. It ends when horus mcp ends.
```

The speak service never calls the provision service. A speech file needs the
speech setup to be there already. If a part is missing, the call returns
`WORKFLOW_NOT_INSTALLED`, and its `next_step` tells the agent to run
`install_workflow` first. One worker makes one file at a time, so a second call
waits. If the worker stops or answers with an error, the call returns
`GENERATION_FAILED`, and the next call starts a new worker. A call that runs
longer than `HORUS_GENERATE_TIMEOUT` returns `GENERATION_TIMEOUT`, and horus
stops the worker.

## Install and connect

Install the program with the install line of the [README](../README.md#install-horus) or of [step 0 of `setup.md`](setup.md#step-0-install-the-horus-program). Then run:

```
horus register
```

- `horus register -client codex` registers the server with Codex instead of Claude Code.
- A developer of this repo builds the program with `go install ./cmd/horus`. The Go bin folder must be on the PATH: see [`setup.md`](setup.md#build-horus). After a `git pull`, run `go install ./cmd/horus` again.
- In this repo, `.mcp.json` names the server as the command `horus` with the argument `mcp`, so an agent here finds it without `horus register`.
- The same `.mcp.json` starts the comfy MCP server as `horus comfy-mcp`, on Windows and on macOS. `horus comfy-mcp` runs the program `comfy-mcp` of the venv of `horus install-comfy-mcp` (`<home>/.venvs/comfy-mcp`), else the `comfy-mcp` of the PATH, over the same standard input and output. It sets `PYTHONUTF8=1` and `PYTHONIOENCODING=utf-8`, and `COMFY_BIN` to the `comfy` next to comfy-mcp when that program exists and `COMFY_BIN` is not set. Its exit code is the exit code of comfy-mcp. When it finds no comfy-mcp, it writes `comfy-mcp was not found in ... Fix: horus install-comfy-mcp` to the standard error and exits 1.
- `horus register` adds the server `horus` to Claude Code. It runs `claude mcp add --scope user horus -- <path of horus> mcp`. In a clone it also passes `-e HORUS_ROOT=<clone>`. Then agents in every folder of this PC see the tools. Start a new Claude Code session after it.
- `horus register -client codex` adds the server to Codex. It runs `codex mcp get horus`. When that exits 0, it prints a `SKIP` line. Else it runs `codex mcp add horus -- <path of horus> mcp`, with `--env HORUS_ROOT=<clone>` in a clone. `-client claude` is the default. Another client name exits 2 and lists `claude, codex`.
- `horus register -docker` adds horus in the stack: `claude mcp add --scope user horus -- <path of docker> exec -i horus-api horus mcp`, with no `HORUS_ROOT`. `-stack <name>` names another stack (the container `<name>-api`). `-client codex` works the same way. Remove an older entry first (`claude mcp remove horus`), because register skips a client that already knows a server named horus. See [the stack and its readiness](#the-stack-and-its-readiness).
- `horus register -http` adds horus in the stack over HTTP: the URL `http://127.0.0.1:<HORUS_API_PORT>/mcp`, with a header that names the variable `HORUS_API_TOKEN` and not the token. `-client codex` works the same way. `-docker` and `-http` together exit 2. `-http -url <url>` registers the URL of a PC on the home network, for example `http://192.168.1.20:8191/mcp`: the URL must be absolute, `http` or `https`, with a host, and no user part, no query and no fragment (exit 2 names the part). `-url` without `-http` exits 2. See [MCP over HTTP](#mcp-over-http-mcp) and [serve the home network](setup.md#serve-the-home-network).
- `<repo root>` is the absolute path of the horus clone that holds the current folder, or the folder of `-root <repo folder>` (it must have `workflows/`). With no clone and no `-root`, the program has no repo root: `horus register` still works and passes no `HORUS_ROOT`. Use `-horus-path <path>` to register another `horus` program.
- Another harness (an IDE) needs one stdio server entry: command `horus` (or its full path), argument `mcp`, and `HORUS_ROOT` when it starts outside this repo.

The server finds the repo through `HORUS_ROOT`, then the nearest folder at or
above the current folder that is a horus clone (a folder with
`workflows/_template/README.md`). Without a clone, the program uses its
built-in workflows: the build puts the workflow folders into the program, and
the program copies them to `<user folder>/builtin-workflows`. The user folder
is `HORUS_HOME`, default `<home>/horus`. It holds `.env` and `outputs/` when
there is no repo. It needs ComfyUI and the setup of [`setup.md`](setup.md). When ComfyUI
does not answer, `generate_image` starts it in the same way as `horus start-comfyui`
(the backend of `internal/backend`, in the process of the server).
`horus stop-comfyui` stops a ComfyUI that horus started, and no other one. The
backend writes the file `horus-comfyui.state.json` in the install folder when
it starts ComfyUI, and `horus stop-comfyui` reads it.

## The tools

| Tool | Does | Changes the PC |
|---|---|---|
| `list_workflows` | Lists the workflows: name, `kind` (`image`, `speech`, `image-edit` or `music`), summary, `good_for`, `not_good_for`, default size, measured time, `install_state`. | No |
| `describe_workflow(workflow)` | One workflow in full, with its `kind`. An image workflow shows size limits and how to write the subject (rules and examples). A speech workflow shows `text` (limits), `voices`, `voice_details` (the gender, the accent, the style and the measured pitch of each voice), `default_voice`, `tags`, `formats` and `word_times` (the measured error of the field `words` of `generate_speech`), and no graph. An image-edit workflow shows `output` (the megapixels of the result) and `instruction` (limits, rules and examples with the input image and the result). A music workflow shows `style`, `theme` and `lyrics` (limits, rules and examples of each text), `output` (the seconds), `languages`, `bpm`, `keys` and `examples` (whole calls with their audio). Each kind shows the license and the state of each model file. | No |
| `install_workflow(workflow, accept_license=false, accept_setup=false)` | Downloads and verifies the model files. Without `accept_license=true` it returns `LICENSE_CONFIRMATION_REQUIRED` with the license, the size and the steps of the plan (`details.steps`: one step for each model file to download, with its folder). When the machine needs a setup step (ComfyUI for an image workflow; Python 3.12, FFmpeg or the speech venv for a speech workflow), it first runs the setup plan: without `accept_setup=true` it returns `SETUP_CONFIRMATION_REQUIRED` with the steps. In the stack, the plan holds only model files: in `HORUS_MODELS_DIR` for an image workflow, in the speech models folder for a speech workflow ([the model files in the stack](#the-model-files-in-the-stack)). | Yes: downloads GB, installs ComfyUI, a venv and a system package |
| `uninstall_workflow(workflow, confirm=false, remove_shared=false)` | Deletes the model files of an image workflow or a speech workflow. Without `confirm=true` it returns `CONFIRMATION_REQUIRED` with the plan. A file that another workflow of the same kind lists is kept unless `remove_shared=true`. In the stack, it deletes only model files: in `HORUS_MODELS_DIR` for an image workflow, in the speech models folder for a speech workflow. | Yes: deletes files |
| `generate_image(workflow, subject, seed?, width?, height?, idempotency_key?)` | Makes one PNG and waits until it is on disk. horus writes it into its output folder: the caller gives no file path ([ADR 0054](adr/0054-the-caller-gives-no-file-path-and-downloads-the-file.md)). Returns the absolute path, the seed, `job_id`, `backend_job_id`, `queue_seconds` and `download_url`. | Writes one PNG |
| `generate_speech(workflow, text, voice?)` | Makes one audio file and waits until it is on disk. horus writes it into its output folder. Returns the absolute path, the transcript, `job_id` in the stack, and `download_url`. | Writes one audio file |
| `edit_image(workflow, image, instruction, megapixels?, seed?, idempotency_key?)` | Edits one image by an instruction, and waits until the PNG is on disk. horus writes it into its output folder. Returns the absolute path, the size, the seed and the megapixels ([`edit_image`](#edit_image)). | Writes one PNG |
| `generate_music(workflow, style, theme?, lyrics?, duration_seconds?, language?, bpm?, key?, seed?, idempotency_key?)` | Makes one song or one piece of music, and waits until the FLAC file is on disk. horus writes it into its output folder. Returns the absolute path, the measured length, the seed and `download_url` ([`generate_music`](#generate_music)). | Writes one FLAC file |

The install state (`install_state`: `installed`, `partially_installed` or `not_installed`) counts the parts that the workflow needs. An image workflow, an image-edit workflow and a music workflow have their model files in the model folders of ComfyUI. A speech workflow has its parts in the speech folder (ADR 0032): the speech venv, each model file of `models.json` at `<speech folder>/models/<folder>/<file>` with its size, and the programs `ffmpeg` and `ffprobe` on the PATH. `install_state` is `installed` only when `generate_speech` finds each part. `describe_workflow` shows each model file as `present`, `missing` or `wrong_size`.

Each kind has its tool: `generate_image` for `image`, `generate_speech` for `speech`, `edit_image` for `image-edit` and `generate_music` for `music`. A tool that gets a workflow of another kind answers `INVALID_ARGUMENT`, and `next_step` names the tool of the kind of that workflow.

The subject is the whole prompt. The server sends it to the model exactly as
written and adds nothing. The caller owns the look: style, palette, light,
composition and design system. A workflow never adds a style. The server
refuses a `manifest.json` that has `caption`, or `theme` in a kind other than
`music`, and `tests/mcp_contract.py` checks that the caption equals the
subject. In a music manifest, `theme` says how the caller writes the argument
`theme`. It holds no theme of its own: the server refuses each other field.

The caller gives no file path. horus writes the PNG into `HORUS_OUTPUT_DIR`
(default `.scratch/outputs/<workflow>/` in this repo, or
`<user folder>/outputs/<workflow>/` without a repo). A name that is taken gets
a random part, so no call replaces a file. A call with `out_path` or
`overwrite` gets `INVALID_ARGUMENT` that names the argument
([ADR 0054](adr/0054-the-caller-gives-no-file-path-and-downloads-the-file.md)).
In the stack, the file goes to the first shared folder: see
[`generate_image` in the stack](#generate_image-in-the-stack).

The result of `generate_image` has `workflow`, `path`, `bytes`, `width`,
`height`, `seed`, `seconds`, `backend_seconds`, `started_backend`, `job_id`,
`backend_job_id`, `queue_seconds` and `download_url`. `backend_job_id` is the id of the job in
ComfyUI. On this machine without the stack, `job_id` is that id too, and
`queue_seconds` is `null`. In the stack, `job_id` is the horus job id, and
`queue_seconds` is the wait in the horus queue. `idempotency_key` is an
optional key of the request: in the stack, horus keeps it with the job. Each
call makes a new image, also with the same key.

`path` is a path of the machine of horus. In the stack, `download_url` is the
URL of the PNG. Over HTTP it is `http://<Host header of the call>/files/<job_id>`,
on the main listener and on [the LAN listener](#the-lan-listener). Over stdio it
is `http://127.0.0.1:<HORUS_API_PORT>/files/<job_id>`: the stdio session runs in
the container of `horus api`, and the stack publishes that port on 127.0.0.1 of
the PC. On the direct path (this machine without the stack), `download_url` is
`null`, and `path` is on the disk of the agent. An agent whose machine does not
have `path` (an agent on another device) sends `GET download_url` with the header
`Authorization: Bearer <HORUS_API_TOKEN>`, and writes the answer to a file of its
own disk ([the download route](#the-download-route)).

### `edit_image`

`edit_image` takes one image and an instruction, and makes one PNG
([ADR 0060](adr/0060-the-kind-image-edit-and-the-tool-edit-image.md)). The
first use is to clean a scanned or photographed page: remove the fold, the
edges of other pages, the glare and the printed text that is not a part of
the picture. The saved prompt
[`prompts/flux3-klein/clean-scanned-page.md`](../prompts/flux3-klein/clean-scanned-page.md)
shows how.

| Argument | What it is |
|---|---|
| `workflow` | A workflow of the kind `image-edit`, for example `image-edit`. |
| `image` | The input image, a PNG, a JPEG or a WebP file, in one of 3 forms ([ADR 0061](adr/0061-an-input-image-is-an-upload-id-a-file-path-or-a-job-id.md)). **A file path**, on the direct path: the absolute path of the file on the machine of horus. **An upload id**, in the stack: the id that [the upload route](#the-upload-route) gave for the bytes of the file. **A job id**, in the stack: the `job_id` of an earlier `generate_image` or `edit_image`, to use its PNG. horus reads the type from the bytes of the file, not from its name. A file above `HORUS_UPLOAD_MAX_BYTES` is refused. |
| `instruction` | The whole caption of the wanted result, with the edit in it. horus sends it to the model exactly as written, with each space and each line end, and adds nothing. |
| `megapixels` | The size of the result: 1.0 is about 1024 x 1024 pixels. The default and the limits are in `output` of `describe_workflow`. The default of `image-edit` is 4.0. |
| `seed` | An integer for a repeatable result. Default: a random seed. |
| `regions` | Optional. The boxes of the input image whose text must be right in the result ([the regions](#the-regions-and-the-check-of-the-text)). |

The result has the aspect ratio of the input. The caller gives no width and no
height: `width` and `height` of the result are those of the PNG. A 2.2:1
input at 4.0 megapixels gives 3024x1376.

The model draws the whole picture again, also the parts that the instruction
keeps. So small text can come back with wrong letters, tone marks or digits.
More megapixels help: on a scanned page, the kept text had many wrong letters
at 2.0 megapixels, and about 2 errors in 45 words at 4.0 megapixels. The
caller looks at each kept text of the result.

horus gives the image to ComfyUI as a file `horus/horus-<first 16 characters of
its SHA-256>.<ending>` of the input folder of ComfyUI. The same image is the
same file, and the file stays there.

The result has the fields of `generate_image`, then `megapixels`,
`text_check` and `text_check_note`.

In the stack, a container cannot read a file path of the caller. A call with
a path as `image` gets `INVALID_ARGUMENT`, and `next_step` names the upload
route at the address of the call. The edit job runs in an image slot of
`horus worker`, in the work queue `jobs.comfyui`. A chain of two tools needs
no download and no upload: give the `job_id` of the first result as the
`image` of the second call.

#### The regions and the check of the text

A region is a box of the input image and the text that the result must show
in it ([ADR 0062](adr/0062-the-caller-gives-regions-with-text-and-horus-adds-only-the-layout-table.md),
[ADR 0063](adr/0063-a-vision-model-reads-the-text-back-behind-controls.md)).
Give regions for text that must stay right, for example the lines of a
newspaper in a scanned page.

| Field of a region | What it is |
|---|---|
| `box` | `[x0, y0, x1, y1]` in pixels of the input image. It must be inside the image. |
| `text` | The text that the result must show in the box. Without it, the reader reads the text in the box of the input image, before the run. With no reader, a region needs its `text`. |
| `description` | Optional: your words about the region, for example `printed black text`. |

- **horus adds one layout table after the instruction, and nothing else.** The prompt is the instruction as written, one space, and a JSON list with one row for each region: `{"id": "obj_N", "bbox": [ymin, xmin, ymax, xmax], "desc": "<description> \"<text>\""}`, with the box on a grid of 0 to 1000. It is the table that the ComfyUI node `Flux3LayoutPrompt` writes. Each word of it comes from the arguments. Cite the region N in the instruction as `<obj_N>`.
- **`text_check`** names what a reader read in each box of the result: `reader`, `regions` (for each one `box`, `text`, `read` and `differ`: the pairs `want` and `got` of the words that differ), `words` and `words_that_differ`. Two texts are compared word by word, in the Unicode form NFC: case, tone marks, digits and punctuation count.
- **horus gives no verdict.** `ok` stays `true`. Read the pairs, and look at that part of the PNG: a pair is an error of the model or an error of the reader.
- **The reader** is an agent program of the machine of horus, which uses the sign-in of the user: `HORUS_READER=claude` starts `claude -p` with the model `sonnet` and only the tool `Read`. horus gives it only the crop of each region, never the whole image. The crops go to the service of that program. With no reader, `text_check` is `null`, and `text_check_note` says why. The containers of the stack have no agent program, so the stack has no reader.
- **Measure a reader before you trust it.** `python3 tests/edit/controls.py --horus <horus> <work folder>` gives the 16 controls to `horus read-text`: 8 crops with a known text and 8 with one changed character. A reader qualifies with 8 of 8 known texts and 8 of 8 changed words. Claude Sonnet 5.6 qualified. Claude Haiku 5.5 did not: it wrote the right word for 3 of the 8 changed words.

On a real scan at 4.0 megapixels, a reader did not find 13 of the 75 words of
the kept text with no regions, and 2 of 75 with regions. A region does not
change the text of a part: in 2 runs, a row with another text than the input
image kept the text of the input image.

### `generate_speech`

The caller gives only a text and a voice. No argument names the speech model,
Python, ffmpeg or the loudness ([ADR 0023](adr/0023-a-workflow-has-a-kind-and-each-kind-has-its-tool.md)).

| Argument | What it is |
|---|---|
| `workflow` | A workflow of the kind `speech` from `list_workflows`. |
| `text` | The text to speak. horus sends it to the speech worker as written: it adds no words and removes no words. Its length must be in `text.min_chars` to `text.max_chars` of `describe_workflow`. A `[tag]` in the text must be one of `tags` of `describe_workflow`, because the speech model reads any other `[tag]` aloud. |
| `voice` | A name from `voices` of `describe_workflow`. Default: `default_voice`. `voice_details` of `describe_workflow` gives the gender, the accent, the style and the measured pitch of each voice. |

The result has `workflow`, `voice`, `path`, `bytes`, `format`, `audio_seconds`,
`transcript`, `wrong_word_share`, `words`, `seconds`, `started_worker`, `job_id` and `download_url`. `job_id`
is the horus job id of the speech job in the stack. On this machine without
the stack, `job_id` is `null`. `download_url` is the URL of the audio file for
a call over HTTP, as for a PNG: `http://<Host header of the call>/files/<job_id>`.
In the stack, over stdio it is `http://127.0.0.1:<HORUS_API_PORT>/files/<job_id>`,
as for a PNG. On the direct path it is `null`, and `path` is on the disk of the
agent. An agent on another device sends `GET download_url` with the header
`Authorization: Bearer <HORUS_API_TOKEN>` ([the download route](#the-download-route)). `.wav` is 48 kHz, 16-bit, mono.
`.mp3` is 44.1 kHz, 128 kbps, mono. The loudness of each file is -18 LUFS
(Loudness Units relative to Full Scale), and the caller cannot change it.

The `transcript` is the words that the speech recognition model reads from the
audio file. An agent cannot listen to the file, so it checks the transcript
and decides ([ADR 0024](adr/0024-generate-speech-returns-a-transcript.md)).
`wrong_word_share` is the words of the text that the transcript does not have,
divided by the words of the text: 0 when the transcript has each word, 1 when
it has none. horus counts the words without each `[tag]`, in lower case, and
each run of letters and digits is one word. horus gives no verdict
([ADR 0050](adr/0050-generate-speech-returns-the-share-of-wrong-words.md)).
A transcript can differ from the text in a few words while the audio can be
right: the speech recognition model can write a word with another tone or
another letter that sounds almost the same. `text.rules` of
`describe_workflow` gives the `wrong_word_share` that the workflow measured
for a right file and for a wrong file.
`words` is the time of each word of the text in the audio file
([ADR 0055](adr/0055-generate-speech-returns-the-time-of-each-word-of-the-text.md)):

```json
"words": [
  {"word": "Xin", "start": 0, "end": 0.26, "aligned": true},
  {"word": "chào", "start": 0.26, "end": 0.52, "aligned": true}
]
```

- The list has one entry for each word of the text, in the order of the text.
  The words are those that `wrong_word_share` counts, so a `[tag]` has no
  entry. A caller finds the entry of a word of its text by the index.
- `word` is the word as the text writes it. `start` and `end` are seconds
  from the start of the audio file.
- The times never go back: each `start` is at or after the `end` before it,
  and the last `end` is at most `audio_seconds`.
- `aligned` is `true` when the transcript has the word at that place. The
  times are then those that the speech recognition model gave. `aligned` is
  `false` when the transcript has another word or no word there. horus then
  calculates the times from the heard words around the place and from the
  pauses of the file: the word starts and ends in sound, not in a pause of
  0.12 s or longer. A word with no sound at its place has `start` equal to
  `end`. The entry stays in the list
  ([ADR 0059](adr/0059-a-pause-is-between-two-words-of-the-text.md)).
- `word_times` of `describe_workflow` gives the measured error of the times.

`started_worker` is `true` when the call had to start the speech worker first:
the first call of a `horus mcp` process also loads the models (5 to 20 s).

Before the speech worker runs, the speak service checks the speech setup in the
speech folder (`HORUS_SPEECH_DIR`, default `<user folder>/speech`,
[ADR 0032](adr/0032-the-speech-setup-is-one-folder-in-the-user-folder.md)):

- `venv/`: the speech venv. Its Python runs the speech worker.
- `models/`: the model files of `models.json`, each in its `folder`, with its byte size.
- `worker.py`: the file of the speech worker. horus writes it before each start.
- The programs `ffmpeg` and `ffprobe` on the PATH.

A part that is not there gives `WORKFLOW_NOT_INSTALLED`, and `details.missing`
names each missing part.

### `generate_music`

`generate_music` makes one song, or one piece of music with no voice, as a
FLAC file ([ADR 0066](adr/0066-the-kind-music-and-the-tool-generate-music.md)).
Two workflows have the kind `music`:

- [`music-fast`](../workflows/music-fast/README.md) takes less than a minute.
- [`music-clear-voice`](../workflows/music-clear-voice/README.md) sings words
  that are easy to understand, and takes minutes.

| Argument | What it is |
|---|---|
| `workflow` | A workflow of the kind `music`. |
| `style` | How the song sounds: the genre, the instruments, the voice, the production. |
| `theme` | Optional. The mood and the story of the song. |
| `lyrics` | Optional. The words, with the section tags of the workflow, for example `[Verse]` and `[Chorus]`. No lyrics: music with no voice. |
| `duration_seconds` | The length of the song. The limits and the default are in `output` of `describe_workflow`. |
| `language` | The language of the lyrics, for a workflow whose `languages` is not empty. |
| `bpm`, `key` | The tempo and the key, for example 96 and `G major`. The limits are in `bpm` and `keys` of `describe_workflow`. |
| `seed` | An integer for a repeatable result. Default: a random seed. |

**The texts.** horus sends the style, the theme and the lyrics to the model as
written, with each space and each line end. A model takes the style and the
theme as one text, so horus joins them, and adds only the fixed labels that
the model needs, for example `96 BPM`. `graph.style_text` of the manifest
holds the order and the labels. With no lyrics, the model gets the tag
`[Instrumental]`.

**The limits.** `describe_workflow` shows each limit before the call. A value
over a limit gets `INVALID_ARGUMENT`, and horus does nothing for the call
([a call that horus refuses](#a-call-that-horus-refuses)).

**The result** has `workflow`, `path`, `bytes`, `duration_seconds` (measured in
the file), `requested_seconds`, `seed`, `language`, `bpm`, `key`, `seconds`,
`backend_seconds`, `started_backend`, `job_id`, `backend_job_id`,
`queue_seconds` and `download_url`. A value of `null` in `language`, `bpm` or
`key` means that the model chose it.

**A song that ends too early.** A model can end a song before the length of the
request. horus reads the length in the header of the FLAC file. A file shorter
than 80 % of the request is `GENERATION_FAILED` with `action_by` `retry`, and
`details` has `duration_seconds` and `requested_seconds`. horus keeps no file.
A new call has a new random seed; with a fixed `seed`, give another one.

**In the stack**, the song runs as a job of the queue, and `download_url` gives
the FLAC file ([`generate_music` in the stack](#generate_music-in-the-stack)).
On the direct path, `queue_seconds` and `download_url` are `null`.

## The tool commands

A script has no MCP client. It runs one of 6 commands of the horus program,
and each command calls the MCP tool with the same name
([ADR 0056](adr/0056-a-script-calls-a-tool-through-a-command-that-is-an-mcp-client.md)).

| Command | Tool | Flags of the arguments |
|---|---|---|
| `horus list-workflows` | `list_workflows` | none |
| `horus describe-workflow <workflow>` | `describe_workflow` | the name as the first argument, or `-workflow <name>` |
| `horus generate-image` | `generate_image` | `-workflow <name>`, `-subject <text>` or `-subject-file <file>`, `-seed <n>`, `-width <n>`, `-height <n>`, `-idempotency-key <key>` |
| `horus generate-speech` | `generate_speech` | `-workflow <name>`, `-text <text>` or `-text-file <file>`, `-voice <name>` |
| `horus edit-image` | `edit_image` | `-workflow <name>`, `-image <file>`, `-instruction <text>` or `-instruction-file <file>`, `-regions-file <file>` (a JSON list of regions), `-megapixels <n>`, `-seed <n>`, `-idempotency-key <key>`. `-image` takes a path of the folder of the script: the command gives the tool the absolute path. An upload id or a job id stays as it is. |
| `horus generate-music` | `generate_music` | `-workflow <name>`, `-style <text>` or `-style-file <file>`, `-theme <text>` or `-theme-file <file>`, `-lyrics <text>` or `-lyrics-file <file>`, `-duration-seconds <n>`, `-language <code>`, `-bpm <n>`, `-key <key>`, `-seed <n>`, `-idempotency-key <key>` |

**The output.** The standard output is one JSON document on one line:
[the envelope](#the-envelope) of the tool, with the same fields as the tool
gives to an agent. Progress and the log of the server go to the standard
error. A command asks nothing on the terminal.

| Exit code | Meaning | Standard output |
|---|---|---|
| 0 | `ok` is `true` | the envelope with `result` |
| 1 | `ok` is `false` | the envelope with `error.code`, `error.action_by` and `error.next_step` |
| 2 | a flag that does not parse, or a flag that is missing | empty; the reason is on the standard error |

**The text.** Give `text`, `subject`, `instruction`, `style`, `theme` and `lyrics` in a UTF-8 file (`-text-file`,
`-subject-file`, `-instruction-file`, `-style-file`, `-theme-file`, `-lyrics-file`), because a Windows command line can lose the characters of
a Vietnamese text. `-` in the place of the file is the standard input. The
command removes a UTF-8 byte order mark at the start of the file and the line
ends at the end of the file. It sends each other character as written.

**The route.** A route flag names the horus MCP server that runs the tool:

| Route flag | The server | Use it when |
|---|---|---|
| none | The tools in the process of the command: the direct path. With `HORUS_DATABASE_URL` (in a container of the stack) it is the job queue. | horus runs on this machine without the stack |
| `-docker` | `docker exec -i <stack>-api horus mcp`. `-stack <name>` names another stack (default: `HORUS_STACK`, then `horus`). | horus runs in the stack on this machine |
| `-http` | `http://127.0.0.1:<HORUS_API_PORT>/mcp`, with the bearer token of `HORUS_API_TOKEN` from the environment or `.env`. `-url <url>` names `/mcp` of another device. | horus runs in the stack on another device of the home network |

When the server of the route does not answer (Docker is not running, the
container is not there, `/mcp` refuses the token), the command prints an
envelope with the code `NOT_READY`, and `details.down` names the container
or the URL. Its exit code is 1.

**The file.** `result.path` is the file on the machine of horus. With no
route flag and with `-docker`, the script runs on that machine, so it reads
`result.path`: in the stack this is the host path of a shared folder. With
`-http -url` on another device, the script downloads the file from
`result.download_url` ([the download route](#the-download-route)). The
commands have no flag for an output path
([ADR 0054](adr/0054-the-caller-gives-no-file-path-and-downloads-the-file.md)):
a script copies the file after the call.

**Many calls.** With no route flag, each run of `horus generate-speech`
starts a speech worker and loads the models (5 to 20 s). In the stack, horus
worker keeps the speech worker between the calls. A script with many calls
uses `-docker`.

An example in the stack, from Git Bash on Windows:

```
$ horus generate-speech -docker -workflow vi-speech -voice "Hải Đăng" -text-file text.txt
{"ok":true,"result":{"workflow":"vi-speech","voice":"Hải Đăng","path":"D:\\horus-shared\\vi-speech\\20261209T103133Z-a8d42c39.wav","bytes":284238,"format":"wav","audio_seconds":2.96,"transcript":"Xin chào các bạn, hôm nay chúng ta nói về hẳn đợi tình nhắn.","wrong_word_share":0.143,"seconds":28.3,"started_worker":false,"job_id":"01a25a5b-c633-7f57-bdc1-34785ac8b61f","download_url":"http://127.0.0.1:8190/files/01a25a5b-c633-7f57-bdc1-34785ac8b61f"},"error":null}
$ echo $?
0
$ horus generate-speech -docker -workflow vi-speech -voice Nobody -text-file text.txt
{"ok":false,"result":null,"error":{"code":"INVALID_ARGUMENT","message":"voice 'Nobody' is not a voice of workflow 'vi-speech'","retryable":false,"action_by":"caller","next_step":"Fix the argument named in details.field, then call again.","details":{"field":"voice","got":"Nobody","known":["Adam bựa","..."]}}}
$ echo $?
1
```

## The envelope

Every tool returns the same shape, in `structuredContent` and as JSON text in
`content`. A failed call also sets `isError`.

```json
{"ok": true, "result": {"path": "D:\\out\\cover.png", "seed": 7, "seconds": 241.3, "...": "..."}, "error": null}
```

```json
{"ok": false, "result": null, "error": {
  "code": "WORKFLOW_NOT_INSTALLED",
  "message": "the backend does not list model files of this workflow",
  "retryable": false,
  "action_by": "caller",
  "next_step": "Call install_workflow with workflow='it-illustration', then call generate_image again.",
  "details": {"missing": ["flux2-vae.safetensors"]}}}
```

A caller decides from three fields:

- `retryable`: `true` means that the same call can pass when it is sent again.
- `action_by`: `retry` (send the same call again), `caller` (change the arguments), `human` (the user must act first).
- `next_step`: one sentence that names the next action.

### A call that horus refuses

A tool checks each argument before any work: before a request to ComfyUI or to
the speech worker, before a row in the table of jobs, and before a new file
([ADR 0067](adr/0067-a-call-over-a-limit-stops-before-any-work.md)). A call
that fails the check gets `INVALID_ARGUMENT` in the envelope, and horus does
nothing else for it. horus never changes a value to make it fit a limit.

| The call has | `error.details` |
|---|---|
| An argument that the tool does not have | `field` (the first one), `unknown` (each one) and `arguments` (the names of the arguments of the tool) |
| No value for a required argument, or a value of a wrong type | `field` (the first one) and `problems`: for each argument, `field` and `problem` |
| An `idempotency_key` of more than 200 characters | `field` and `problems` |
| A value outside a limit of the workflow | `field`, and the limit: `min` and `max`, `min_chars` and `max_chars`, or the list of the known values |

```json
{"ok": false, "result": null, "error": {
  "code": "INVALID_ARGUMENT",
  "message": "size is not an argument of this tool",
  "retryable": false,
  "action_by": "caller",
  "next_step": "Use only these arguments: workflow, subject, seed, width, height, idempotency_key. Then call the tool again.",
  "details": {"field": "size", "unknown": ["size"], "arguments": ["workflow", "subject", "seed", "width", "height", "idempotency_key"]}}}
```

## Error codes

The single source is the Go package `internal/herr`. It has 25 codes. `horus errors` prints the table, and `horus errors -json` prints it as JSON. The contract test reads `horus errors -json` and fails when this table misses a code.

| Code | Retryable | Action by | Next step |
|---|---|---|---|
| `INVALID_ARGUMENT` | no | caller | Fix the argument named in `details.field`, then call again. `details` gives the limits. |
| `WORKFLOW_NOT_FOUND` | no | caller | Call `list_workflows` and use one of the names in `details.known`. |
| `WORKFLOW_NOT_INSTALLED` | no | caller | Call `install_workflow` for this workflow, then call the tool of its kind again. For speech, `details.missing` names the missing parts: `speech venv`, `ffmpeg`, `ffprobe` or a model file. |
| `LICENSE_CONFIRMATION_REQUIRED` | no | human | Show the license and the download size to the user. When the user agrees, call `install_workflow` again with `accept_license=true`. |
| `SETUP_CONFIRMATION_REQUIRED` | no | human | Show each step in `details.steps` to the user. When the user agrees, call `install_workflow` again with `accept_setup=true`. |
| `CONFIRMATION_REQUIRED` | no | human | Show the plan in `details.files` to the user. When the user agrees, call again with `confirm=true`. |
| `BACKEND_UNAVAILABLE` | yes | human | ComfyUI does not answer and horus could not start it. The user runs `horus start-comfyui`, then the caller calls again. When ComfyUI answers `GET /system_stats` with an HTTP error, it runs and it is broken: `details.http_status` is the status, and `next_step` says that the user restarts ComfyUI. `list_workflows` and `generate_image` give this error, and horus starts no second ComfyUI. |
| `BACKEND_NOT_INSTALLED` | no | human | The caller calls `install_workflow`, which shows the setup steps and asks the user for consent. Or the user runs `horus setup <workflow> -yes`. |
| `BACKEND_RESTART_REQUIRED` | yes | human | ComfyUI must restart to see new model files. The user restarts it, then the caller calls again. |
| `NODE_PACK_MISSING` | no | human | ComfyUI lacks a custom node pack that the workflow needs (`details.missing`). The user installs it. |
| `HF_TOKEN_INVALID` | no | human | Hugging Face answered HTTP 401. The user puts a valid Read token in `HF_TOKEN` in `<home>/horus/.env` (`<home>` is `%USERPROFILE%` on Windows and `~` on macOS), or in the `.env` of the repo when horus runs in a clone. |
| `LICENSE_NOT_ACCEPTED` | no | human | Hugging Face answered HTTP 403. The user opens `details.license_url` and accepts the license. |
| `DISK_FULL` | no | human | Not enough free disk space. The user frees space. |
| `FILE_CONFLICT` | no | human | A different file with the same name is on disk (`details.path`). horus never overwrites or deletes it. The user moves or deletes it. |
| `FILE_IN_USE` | yes | human | Windows does not let horus delete a model file that ComfyUI has open. The user stops ComfyUI, then the caller calls again. |
| `DOWNLOAD_FAILED` | yes | retry | Call `install_workflow` again. It resumes the partial download. |
| `OUT_OF_MEMORY` | yes | caller | The GPU ran out of memory. Call again. If it fails again, use a smaller width and height. |
| `GENERATION_FAILED` | yes | retry | Call again with the same arguments. If it fails twice, report `details.backend_message` to the user. Some causes are not retryable; then `retryable` is `false` and `next_step` says why. For speech, the speech worker stopped or answered with an error: report `details.worker_message`. The next call starts a new speech worker. For music, the song ended too early (`details.duration_seconds`), or the file is no FLAC file. |
| `GENERATION_TIMEOUT` | yes | retry | The job ran longer than `HORUS_GENERATE_TIMEOUT` (default 1800 s). horus removed it from the ComfyUI queue, or stopped the speech worker. Call again later. In the stack, `details.phase` is `running` (the run took too long) or `queued` (the job waited longer than `HORUS_QUEUE_TIMEOUT` and never started). |
| `CANCELLED` | yes | retry | Someone cancelled the job in ComfyUI. Call again if the image is still needed. |
| `NOT_READY` | yes | human | horus runs in the stack, and a dependency of horus is down: `details.down` names it, and `details.checks` gives each of the 4 checks. Tell the user, with `next_step`. The user starts it, then the caller calls again in the same session. See [the stack and its readiness](#the-stack-and-its-readiness). |
| `QUEUE_FULL` | yes | retry | In the stack: the horus queue holds `HORUS_QUEUE_MAX` jobs, or the estimated start of the job is after its deadline. Call again after `details.retry_after_seconds`. `details.reason` is `count` or `deadline`. |
| `WORKER_LOST` | yes | retry | In the stack: the worker stopped while it ran the job. Call again. |
| `INTERNAL` | no | human | A defect in horus or in a workflow. Report `details` to the user. |

## Long calls

`generate_image` is a direct call: it returns when the PNG is on disk. One
image takes 3 to 8 minutes on a 6 GB GPU, and longer when ComfyUI must start
and load 11 GB of model files first. `generate_speech` is a direct call too: a
sentence takes 5 to 9 s on the CPU, a text of 4,000 characters about 4.5
minutes. `generate_music` takes less than a minute with `music-fast`, and
minutes with `music-clear-voice`. `install_workflow` can take an hour.

What the harness does with a long call (Claude Code docs, read 2026-11-06,
https://code.claude.com/docs/en/mcp.md):

- A call in the main conversation that runs longer than 2 minutes moves to a background task. The agent gets a task id at once, continues with other work, and gets the result as a notification. `CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS` changes the 2 minutes.
- The default tool-call time limit is about 28 hours (`MCP_TOOL_TIMEOUT`).
- A stdio call that sends no result and no progress for 30 minutes is stopped (`CLAUDE_CODE_MCP_TOOL_IDLE_TIMEOUT`). horus sends a progress notification every 10 s while it waits for an image, a song or a speech file, and every 5 s while it downloads. A progress notification needs a `progressToken` from the caller.
- Measured 2026-11-10: headless Claude Code 2.1.322 (`claude -p --mcp-config <file> --strict-mcp-config`) sends a `progressToken` in `tools/call`. The server log shows `call generate_image progress_token=2`, then one `progress` line every 10 s for 211 s. An older measurement (2026-11-06, Claude Code 2.1.318) showed `progress_token=None`, so update an older Claude Code. An interactive session is not measured.
- Not verified: that a progress notification resets the 30-minute idle timer of 2.1.322. The docs say only that a call stops after 30 minutes with "no response and no progress notification". No `install_workflow` run of more than 30 minutes is measured. So for a long install, keep `CLAUDE_CODE_MCP_TOOL_IDLE_TIMEOUT=0`, or run `horus workflow install <name>` once by hand.
- In `claude -p` (headless), a backgrounded call loses its result when the run ends. A headless caller must wait for the call.

Because of the automatic background move, a synchronous tool does not block a
Claude Code agent. MCP tasks (a server-side job id with polling) are a later
step; see [`ROADMAP.md`](../ROADMAP.md).

## Add a workflow to the server

The server offers a workflow when its folder has `manifest.json`. Copy
[`workflows/it-illustration/manifest.json`](../workflows/it-illustration/manifest.json)
and change every field. The fields:

| Field | What it is |
|---|---|
| `name` | Must equal the folder name. |
| `kind` | `image`, `speech`, `image-edit` or `music`. Without it the kind is `image`. Any other value is refused. |
| `title`, `summary`, `good_for`, `not_good_for` | What the caller reads to choose a workflow. Write what the model can and cannot draw. Do not describe a look: the caller owns the look. |
| `output` | `default_width`, `default_height`, `min_side`, `max_side`, `multiple_of`. Set `max_side` to a size that you ran on the target GPU. |
| `subject` | `min_chars`, `max_chars`, `how_to_write`, `rules`, `examples` (subject, image, seed). The caller writes the subject from these. |
| `timing` | Measured seconds per image and the hardware. |
| `graph.file`, `graph.node_count` | The UI-format graph and its node count. A different count after conversion stops the run. |
| `graph.inputs` | For each of `caption`, `seed`, `width`, `height`, `filename_prefix`: the node class and the input name that horus sets. Exactly one node of that class must exist. |

The caller never sees `graph`: `describe_workflow` leaves it out.

A manifest of the kind `image-edit` is an image manifest with three
differences. Copy
[`workflows/image-edit/manifest.json`](../workflows/image-edit/manifest.json).

| Field | What it is |
|---|---|
| `output` | `format`, `default_megapixels`, `min_megapixels`, `max_megapixels`. Set `max_megapixels` to a size that you ran on the target GPU. |
| `instruction` | In place of `subject`: `min_chars`, `max_chars`, `how_to_write`, `rules`, `examples` (instruction, `image`: the input image, `result`: the result, megapixels, seed). |
| `graph.inputs` | For each of `caption`, `seed`, `megapixels`, `image`, `filename_prefix`: the node class and the input name that horus sets. An input of a dynamic combo has the name of the combo, a dot and its own name, for example `resolution.megapixels`. |

Write in `not_good_for` what the model does badly with a part that the
caller keeps. `tests/mcp_contract.py` fails when the manifest of
`image-edit` does not say that the model draws the whole picture again.

A manifest of the kind `music` has `name`, `title`, `summary`, `good_for`,
`not_good_for`, `timing` and `graph` as an image manifest, and these fields.
Copy [`workflows/music-fast/manifest.json`](../workflows/music-fast/manifest.json).

| Field | What it is |
|---|---|
| `style`, `theme`, `lyrics` | How the caller writes each text: `min_chars`, `max_chars`, `how_to_write`, `rules`, `examples`. No other field: a workflow holds no style, no theme and no lyrics of its own. |
| `output` | `format` (`flac`), `min_seconds`, `max_seconds`, `default_seconds`. |
| `languages`, `default_language`, `language_note` | The values of the argument `language`. An empty list: the workflow takes no language. |
| `bpm` | `min`, `max`, and `default` when the graph needs a value. |
| `keys`, `default_key` | The values of the argument `key`. |
| `examples` | Whole calls, each with `audio`: its file in `examples/`. |
| `limit_sources` | The source of each limit: a document, a measurement, or the word "assumed". The caller does not see it. |
| `graph.inputs` | For each argument that the graph takes: the node class and the input name that horus sets, or a list of them when one value goes to two nodes. |
| `graph.style_text` | How the style, the theme and the numbers become one text: a list of parts, each with `arg` and the fixed text `before` and `after` it. Only the labels that `internal/catalog` lists pass. |
| `graph.no_lyrics` | The tag that the model gets for a call with no lyrics. |
| `graph.free_memory_first` | Optional. `true`: horus unloads the models of ComfyUI (`POST /free`) before each run. Use it for a model whose second run after a load gives a broken file. |

A manifest of the kind `speech` has no `graph`, no `subject` and no `output`: the server refuses a speech manifest that has one. It has these fields instead:

| Field | What it is |
|---|---|
| `name`, `title`, `summary` | As for an image manifest. `good_for`, `not_good_for` and `timing` are optional. |
| `text` | The limits of the text: `min_chars`, `max_chars`, and how to write it. |
| `voices`, `default_voice` | The voice names, not empty. `default_voice` is one of them. |
| `voice_details` | Optional. One entry for each name of `voices`, so that a caller chooses a voice without listening: `name`, and the facts that are known. `gender` is `male` or `female`. `region` is the accent: `north`, `central` or `south`. `style` is one word of the model card. `median_pitch_hz` is a measured number above 0: a smaller number is a lower voice. `wrong_word_share` is the measured median for the voice. Write only a fact from the model card or from a measurement, never a guess from the name. The server refuses a list that lacks a voice, or has a voice two times. |
| `tags` | The `[tag]` markers that the model performs. |
| `formats` | The audio formats of the result. |
| `word_times` | Optional. How exact the field `words` of `generate_speech` is: how to use the field, and the error that the workflow measured. `describe_workflow` shows it as written, or `null`. |

Also add the folder name to the `go:embed` line of
[`workflows/embed.go`](../workflows/embed.go). The release program holds only
the folders on that line. `go test ./workflows` fails when a folder with a
`manifest.json` is not on it.

## Settings

Each setting is an environment variable or a line in `.env`. The environment wins.
`.env` is `<repo root>/.env`, or `<user folder>/.env` when there is no repo root.

| Setting | Default | What it does |
|---|---|---|
| `HORUS_ROOT` | the nearest folder at or above the current folder with `workflows/_template/README.md`; none outside a clone | The repo root, where horus reads `workflows/` and `.env`. Set it when the server must use a repo but starts outside it. Only the environment sets it, not `.env`. |
| `HORUS_HOME` | `<home>/horus` | The user folder: `.env` and `outputs/` without a repo root, and the copy of the built-in workflows. Only the environment sets it, not `.env`. |
| `HORUS_COMFYUI_URL` | `http://127.0.0.1:8188` | The ComfyUI address. `horus doctor`, `horus start-comfyui` and `horus stop-comfyui` also use it when they get no `-server-url`. |
| `HORUS_COMFYUI_DIR` | Windows: `%USERPROFILE%\ComfyUI_windows_portable`. macOS and Linux: `~/horus`. | The install folder of ComfyUI. ComfyUI itself is in its subfolder `ComfyUI`. |
| `HORUS_OUTPUT_DIR` | `.scratch/outputs` in this repo, else `<user folder>/outputs` | Where a PNG or an audio file goes. The caller gives no path. |
| `HORUS_AUTOSTART` | `1` | `0`: never start ComfyUI; return `BACKEND_UNAVAILABLE`. |
| `HORUS_GENERATE_TIMEOUT` | `1800` | Seconds before horus cancels a job, or stops the speech worker, and returns `GENERATION_TIMEOUT`. In the stack, they count from the start of the run of the job. |
| `HORUS_UPLOAD_MAX_BYTES` | `52428800` (50 MiB) | The most bytes of the input image of `edit_image`. A larger file gets `INVALID_ARGUMENT`, and a larger body of [the upload route](#the-upload-route) gets 413. The containers of the stack use the default. |
| `HORUS_READER` | none | The reader of the text of an image, for `regions` of `edit_image` ([the regions](#the-regions-and-the-check-of-the-text)): `claude`, or `claude:<model>`. It starts the program `claude` of the PATH, with the sign-in of the user. horus holds no key of it. Empty: no reader, and `text_check` is `null`. |
| `HORUS_SPEECH_DIR` | `<user folder>/speech` | The speech folder: the speech venv (`venv/`), the model files of the speech workflows (`models/`) and the file of the speech worker (`worker.py`). |
| `HORUS_WORKFLOWS_DIR` | `workflows` in this repo, else the copy of the built-in workflows | Another workflows folder (tests use it). It replaces the built-in workflows. `horus workflow`, `horus setup` and `horus doctor -workflow` also use it. |
| `HORUS_LOG_FILE` | none | Also write the server log to this file. Each call logs its tool name and its `progressToken`. |
| `HORUS_DATABASE_URL` | none | The Postgres database of the job queue: the job store and the broker. [`horus worker`](#the-worker) and `horus api` need it. With it, `horus mcp` runs as in the stack: it writes the readiness report to its standard error at its start. The password can come from `PGPASSWORD`, so the URL needs none. horus never writes the password to a log. |
| `HORUS_WORKER_CONCURRENCY` | `1` | The image slots of `horus worker`: the count of image jobs (the work queue `jobs.comfyui`) that it runs at the same time. |
| `HORUS_SPEECH_CONCURRENCY` | `1` | The speech slots of `horus worker`: the count of speech jobs (the work queue `jobs.speech`) that it runs at the same time. Each speech slot has its own speech worker, of about 2 GB of memory. An image job and a speech job run at the same time ([the speech jobs](#the-speech-jobs)). |
| `HORUS_JOB_RETENTION_DAYS` | `30` | `horus worker` deletes a job and its events this many days after the job ended. |
| `HORUS_API_PORT` | `8190` | The port of `horus api` on 127.0.0.1: [`/mcp`](#mcp-over-http-mcp), the [Horus UI](#the-horus-ui), `/readyz` and `/livez`. In the stack, `horus api` listens on this port in the container, and `compose.yaml` publishes the same port only on 127.0.0.1 of the host. `/mcp` and the Horus UI answer only to a `Host` header with this port. |
| `HORUS_API_TOKEN` | none | The bearer token of [`/mcp`](#mcp-over-http-mcp). Put it in the `.env` of the stack: `compose.yaml` gives it only to `horus-api`. An agent over HTTP gets the same value in its environment. Without it, `/mcp` refuses each request. horus never writes it to a log, a URL or a command line. |
| `HORUS_API_LAN_PORT` | `8191` | The port of [the LAN listener](#the-lan-listener) of `horus api`: in the container, and on the host. The `Host` header of a request to the LAN listener names this port. Only `horus-api` gets it. |
| `HORUS_API_HOSTS` | none | The listed hosts of [the LAN listener](#the-lan-listener): the names that a device of the home network uses for the PC, for example its LAN address, with `,` between two names. Only `horus-api` gets it. Without it, the LAN listener refuses each request with 403. |
| `HORUS_API_LAN_BIND` | `127.0.0.1` | Only for `docker compose`: the host address of the published LAN port. `127.0.0.1` keeps the LAN listener on the PC. `0.0.0.0` opens it to the home network. |
| `HORUS_STACK` | `horus` | The name of the stack in `compose.yaml`: its containers are `<name>-api`, `<name>-worker` and `<name>-db`, its volume `<name>-db-data`, its image `<name>:local`. `horus register -docker` uses it for the name of the container. |
| `HORUS_DB_PASSWORD` | none | Only for `docker compose`: the password of the database in `horus-db`. `compose.yaml` gives it to the containers as `PGPASSWORD`. |
| `HORUS_QUEUE_MAX` | `20` | In the stack: the count of queued jobs at which a new call gets `QUEUE_FULL`. |
| `HORUS_QUEUE_TIMEOUT` | `7200` | In the stack: the most seconds that a job waits in the queue. The deadline of a job is its insert time plus this time. A job after its deadline never starts. |
| `HORUS_RUN_ESTIMATE` | `240` | In the stack: the seconds of one run that the estimated start of a queued job uses until a job of its work queue succeeded. Then the mean run time of the last 10 succeeded jobs of that work queue counts. |
| `HORUS_SHARED_DIRS` | the output folder of horus and `/shared/outputs` | The shared folders of the stack: pairs `<host folder>=<container folder>`, with `;` between two pairs, for example `C:\Users\you\Pictures\horus=/shared/pictures`. Each container folder is one folder under `/shared/`. `horus stack-mounts` reads it on the host. |
| `HORUS_HOST_OS` | set by `horus stack-mounts` | In the stack: the system of the host (`windows`, `darwin` or `linux`). It gives the rules of a host path. |
| `HORUS_MODELS_DIR` | `<HORUS_COMFYUI_DIR>/ComfyUI/models` on this machine; none in the stack | The folder of the model files, with one subfolder for each kind of file. On this machine, horus looks for a model file there first, and a new download goes there. For the stack, it is the host folder of the model files that ComfyUI reads: `horus stack-mounts` mounts it into `horus-api` at `/models` and sets `HORUS_MODELS_DIR=/models` there ([the model files in the stack](#the-model-files-in-the-stack)). |
| `HORUS_MODELS_HOST_DIR` | set by `horus stack-mounts` | In `horus-api`: the host folder of `HORUS_MODELS_DIR`. The model tools show the host path of each model file. |

Only the code of `internal/download` reads `HF_TOKEN`, and `go test ./internal/archtest`
enforces that. It reads the environment variable first, then the line in the `.env` file of the
repo root. It sends the token only to `huggingface.co` hosts. The server runs the download in its own
process, so the token is in the memory of `horus mcp` while an install runs. The server starts no program that gets the token.

## The worker

`horus worker` runs the jobs of the job queue (the spec
[`2026-11-19-job-queue.md`](specs/2026-11-19-job-queue.md)). It is the main
process of the container `horus-worker`. An API process checks the arguments
of a call at once (`generate.Check` for an image, `generate.CheckEdit` for an
edit, `generate.CheckMusic` for a song, `speak.Check` for speech), writes the
job to the job store and publishes one message. The worker takes the message
and runs the job later (`generate.Run`, `RunEdit` or `RunMusic`, or `speak.Run`).

Terms:

- **Job store:** the tables of the jobs in Postgres: `horus.jobs`, `horus.job_events` and `horus.workers`. The worker row holds `slots` (the image slots) and `speech_slots` (the speech slots; schema version 2).
- **Broker:** the part that moves the messages to the worker. The Postgres broker uses the table `horus.messages`.
- **Delivery:** the broker gives one message to the worker. The worker sends an ack when the job ends, and the broker deletes the message.
- **Slot:** a place in the worker for one running job.
- **Image job:** a job that runs on ComfyUI, on the work queue `jobs.comfyui`: a job of `generate_image`, `edit_image` or `generate_music`. All of them share the image slots.
- **Speech job:** a job of `generate_speech`, on the work queue `jobs.speech`.

| Part | What the worker does |
|---|---|
| Slots | It has two counts of slots. It runs `HORUS_WORKER_CONCURRENCY` image jobs and `HORUS_SPEECH_CONCURRENCY` speech jobs at the same time, so a speech job does not wait for a running image job. Each count is also the prefetch of its work queue: the broker gives at most that many deliveries without an ack. |
| Gate | No image job starts while ComfyUI does not answer at `HORUS_COMFYUI_URL`, and no job starts while the worker does not hold the worker lock. The queued jobs keep their place. The worker asks ComfyUI again every 2 s. It never starts ComfyUI. A speech job does not wait for ComfyUI. |
| Idempotent consumer | A delivery runs only when the job store moves its job from `queued` to `running`. Else the worker sends the ack and does nothing. A second delivery of a job that runs on a worker that is gone ends the job with the error `WORKER_LOST`. |
| Run | For an image job, the worker saves `backend_job_id` (the id of the job in ComfyUI) before it waits. It writes the PNG or the FLAC file as `<file>.part`, then renames it. For a speech job, the speech worker of the slot makes the audio file ([the speech jobs](#the-speech-jobs)). `HORUS_GENERATE_TIMEOUT` counts from the start of the run. |
| Progress | The worker writes the progress of a running job to its job row every 10 s, and at each new [step of the sampler node](#the-step-of-a-running-job) that ComfyUI reports. With a step, the row holds the step and the total (`"value": 9, "total": 15`) and the text `rendering, step 9 of 15, 42 s`. Without a step, the total is 0. |
| Heartbeat | Every 5 s, the worker checks its worker lock. Then the row of the worker in `horus.workers` gets a new `heartbeat_at`. A worker without the lock writes no heartbeat. |
| Worker lock | Only one worker runs. A second `horus worker` prints the first one and exits with 1. The lock is a session lock in Postgres, so a restart of `horus-db` releases it. The worker finds this at its next heartbeat. Then it starts no new delivery, and it takes the lock again on a new session every 2 s. When another worker took the lock first, the worker stops its jobs and exits with 1. |
| Sweep | Every 30 s, and at each delivery: a queued job after its deadline becomes `expired`, and a queued job with no waiter for 60 s becomes `abandoned`. |
| Retention | At its start and one time each day, the worker deletes the jobs that ended more than `HORUS_JOB_RETENTION_DAYS` days ago, with their events. |

At its start, the worker applies the schema `horus` to the database, under an
advisory lock. Each start gets a new worker id. The worker writes one log line
for each start, each delivery, each change of the gate and each failed step to
its standard output. Ctrl+C, or the signal SIGTERM of `docker stop`, stops it.
A job that runs at the stop gets no ack, and the worker removes the job from
ComfyUI. The broker then gives the message again, and the next worker ends the
job with `WORKER_LOST`.

### The speech jobs

The worker runs each speech job in a speech slot
([ADR 0048](adr/0048-speech-jobs-have-their-own-slots.md)). Each speech slot
has its own speech worker: the Python process `worker.py` of the speech setup
of `HORUS_SPEECH_DIR`, which holds the speech models in memory. The worker
starts the speech worker of a slot at the first speech job of that slot, and
keeps it for the next jobs until `horus worker` stops. A free slot whose
speech worker runs takes the next job first, so one job at a time starts one
speech worker only.

The job row of a speech job:

| Field | Value |
|---|---|
| `tool` | `generate_speech` |
| `backend` | `speech` |
| `work_queue` | `jobs.speech` |
| `payload` | the JSON of `speak.Plan`, from `speak.Check` in the API process |
| `result` | the JSON of `speak.Result`: the fields of the result of `generate_speech` on the host, with the container path in `path` |

The payload of a speech job (`speak.Plan`):

```json
{"workflow": "vi-speech", "text": "Xin chào các bạn.", "voice": "Hải Đăng", "format": "wav",
 "path": "/shared/outputs/vi-speech/20261204T101500Z-1a2b3c4d.wav"}
```

- `text` is the text of the caller as written. `voice` is the voice after the default of the workflow. `format` is `wav` or `mp3`, from the end of `path`.
- `path` is the absolute container path of the audio file. `speak.Check` fixes the default path, so the run writes the file that the check named.

The run of a speech job is `speak.Run` with the plan:

- It checks the speech setup of the container first: the Python of the speech venv, `ffmpeg`, `ffprobe` and each model file. A missing part gives `BACKEND_NOT_INSTALLED` with `details.missing`, as for an image in the stack: its next step names `install_workflow`. On the host, the same check gives `WORKFLOW_NOT_INSTALLED`.
- `HORUS_GENERATE_TIMEOUT` limits the run. Over the limit, the job fails with `GENERATION_TIMEOUT`, and the speech worker of the slot ends.
- The progress text of the job row is `speaking, 0 s` at the start, then `speaking, 10 s` every 10 s, with the seconds since the start of the run. When the job starts the speech worker of its slot, the first text is `speaking, 0 s, starting the speech worker: the first job of a speech slot loads the models (5 to 20 s)`.
- An error of the speech worker keeps its code in the job row, for example `GENERATION_FAILED` with `details.worker_message`.
- A cancel of a running speech job ends the speech worker of the slot, because it cannot stop a request half way. The job becomes `cancelled`, and no file of the run stays at `path`: a file that was there before the run stays. The next job of the slot starts a new speech worker.
- `started_worker` in the result is true when the job started the speech worker of its slot.

## The stack and its readiness

horus can run as a Docker stack next to the ComfyUI of the host (the spec
[`2026-11-19-job-queue.md`](specs/2026-11-19-job-queue.md),
[ADR 0029](adr/0029-horus-runs-as-a-stack-of-three-containers.md)).
[`setup.md`](setup.md#run-horus-as-a-stack) tells how to start it, and how to
[update it](setup.md#update-the-stack) after a change of the clone.

Terms:

- **Stack:** the 3 containers of `compose.yaml`: `horus-db` (Postgres 18.6), `horus-worker` (`horus worker`) and `horus-api` (`horus api`). The names start with `HORUS_STACK` (default `horus`).
- **Dependency:** one of the 4 parts that horus needs: the 3 containers and ComfyUI.
- **Ready:** the checks of the 4 dependencies pass.

| Dependency | Check (2 s at most) | Health check of the container | Starts after |
|---|---|---|---|
| `horus-db` | The database answers, and its schema `horus` has the version of the program | `pg_isready -h 127.0.0.1`: the database accepts a connection over TCP | nothing |
| `comfyui` | `GET <HORUS_COMFYUI_URL>/system_stats` answers 200 | none: the owner starts ComfyUI on the host | the owner starts it |
| `horus-worker` | The newest row in `horus.workers` has a heartbeat newer than 15 s, and a worker holds the worker lock. The detail names both counts of the row, for example `the worker <id>, 1 image slot and 1 speech slot, heartbeat 4s ago` (a worker without speech writes `no speech slot`) | `horus ready -only horus-worker` | `horus-db` is healthy |
| `horus-api` | `horus api` answers `GET http://127.0.0.1:<HORUS_API_PORT>/livez` with 200 | `horus ready`: all 4 checks | `horus-db` and `horus-worker` are healthy |

Docker runs each health check every 5 s, and every 1 s in the first 60 s
after a start. Each container has `restart: unless-stopped`.

The health check of `horus-db` asks over TCP (`-h 127.0.0.1`), because
`horus worker` and `horus api` connect over TCP
([ADR 0042](adr/0042-the-health-check-of-horus-db-asks-over-tcp.md)). On a
new volume, the image of Postgres first runs a temporary server that listens
only on the Unix socket. A `pg_isready` without `-h` asks the Unix socket, so
`horus-db` is healthy while it refuses TCP, `horus-worker` starts too early,
and `docker compose up -d --wait` can end with exit code 1.

- `horus ready` runs the 4 checks and prints one `ok` or `FAIL` line for each. Its exit code is 0 only when all pass. It needs `HORUS_DATABASE_URL`, so run it in the stack: `docker exec horus-api horus ready`. `-only <dependency>` runs one check.
- `horus api` is the main process of `horus-api`. It serves [`/mcp`](#mcp-over-http-mcp): the tools over HTTP, and [the download route](#the-download-route) `GET /files/<job id>`. With `-lan-listen`, it also serves [the LAN listener](#the-lan-listener): only `/mcp` and the download route, for the home network. It serves `GET /readyz`: the report as JSON, with 200 when horus is ready, else 503. It serves `GET /livez`: 200 while it runs. It serves [the Horus UI](#the-horus-ui) at `/`. It writes the report to its log when the readiness changes (`docker logs horus-api`).
- `horus mcp` with `HORUS_DATABASE_URL` runs the 4 checks at its start. In the stack, the agent starts it with `docker exec -i horus-api horus mcp`. When a check fails, `horus mcp` writes the report to the standard error and serves the session anyway ([ADR 0053](adr/0053-a-session-starts-when-a-dependency-is-down.md)). `/mcp` starts a session with no check. `/readyz` keeps its 503.
- In an open session, each call runs the 4 checks first. `generate_image`, `edit_image`, `generate_speech`, `generate_music`, `install_workflow` and `uninstall_workflow` get `NOT_READY` while a dependency is down, with the names of the dependencies that are down in `details.down`. The `next_step` names the action for each one: `horus start-comfyui` on the PC for `comfyui`, `docker compose up -d --wait` in the horus clone for a container. `list_workflows` and `describe_workflow` have no gate. `list_workflows` gives `ready` with the 4 checks, and `queue` is `null` while `horus-db` is down. When the dependency is up again, the next call of the same session runs. horus needs no action.
- On the host without `HORUS_DATABASE_URL`, `horus mcp` makes no readiness check (the direct path).
- Each tool that makes a file goes through the job queue: see [`generate_image` in the stack](#generate_image-in-the-stack).

```mermaid
sequenceDiagram
  participant O as Owner
  participant D as Docker Compose
  participant DB as horus-db
  participant W as horus-worker
  participant API as horus-api
  participant C as ComfyUI (host)
  participant A as Agent
  O->>C: start ComfyUI
  O->>D: docker compose up -d --wait
  D->>DB: start
  D->>W: start, after horus-db is healthy (pg_isready over TCP)
  W->>DB: apply the schema, take the worker lock, heartbeat every 5 s
  D->>API: start, after horus-worker is healthy (horus ready -only horus-worker)
  API->>C: GET /system_stats
  API->>API: horus ready: 4 of 4, so horus-api is healthy
  A->>API: docker exec -i horus-api horus mcp
  API->>API: the session starts (also when a check fails)
  Note over C: ComfyUI stops
  A->>API: generate_image
  API-->>A: NOT_READY, details.down = [comfyui]
  O->>C: start ComfyUI again
  A->>API: the next call
  API->>API: 4 of 4, so the call runs
```

What an agent sees:

| State | Over stdio (`docker exec -i horus-api horus mcp`) | Over HTTP (`/mcp`) |
|---|---|---|
| Docker is down, or `horus-api` is stopped | `docker exec` fails with `container <id> is not running`. The harness shows horus as failed. | The port does not answer. The harness shows horus as failed. |
| A new session while a dependency is down | The session starts. `horus mcp` writes `horus ready: 3 of 4` and a `FAIL <dependency>: <cause>` line to its standard error. | The session starts. `/mcp` runs no readiness check. |
| `list_workflows` while a dependency is down | `ok`, with `ready` false and the dependency in `ready.down`. `queue` is `null` while `horus-db` is down. | The same. |
| `generate_image`, `edit_image`, `generate_speech`, `generate_music`, `install_workflow` or `uninstall_workflow` while a dependency is down | `NOT_READY`, `action_by` human, with `details.down` and a `next_step` for each dependency. | The same. |
| The dependency is up again | The next call of the same session works. | The same. |

### MCP over HTTP (`/mcp`)

`horus api` serves the same 8 tools, the same envelope and the same readiness
gate at `/mcp`, over the Streamable HTTP transport of MCP
([ADR 0030](adr/0030-horus-api-serves-mcp-over-stdio-and-http.md),
[ADR 0040](adr/0040-mcp-over-http-checks-the-host-the-origin-the-token-and-the-readiness.md)).
An agent harness that cannot start a program can use horus this way.

Terms:

- **Streamable HTTP:** the HTTP transport of MCP. The agent sends each message in a `POST` to one URL. The answer is one JSON object, or a stream of Server-Sent Events with the progress messages and then the result. The header `Mcp-Session-Id` names the session after `initialize`. A `DELETE` ends the session.
- **Bearer token:** a secret value that the agent sends in the header `Authorization: Bearer <token>`. For `/mcp`, it is `HORUS_API_TOKEN` of the `.env` of the stack.
- **Origin header:** the header that a web browser adds to a request of a web page: the scheme, the host and the port of the page. An agent harness sends none.

`/mcp` runs 3 checks in front of the tools, in this order. The first check
that fails gives the answer:

| Order | Check | Answer when it fails |
|---|---|---|
| 1 | The `Host` header is `127.0.0.1:<port>` or `localhost:<port>`, for the port of `HORUS_API_PORT` or of `-listen` | 403 |
| 2 | No `Origin` header, or the origin of horus api itself (`http://127.0.0.1:<port>` or `http://localhost:<port>`) | 403 |
| 3 | `Authorization: Bearer <token>` with the token of `HORUS_API_TOKEN`. The compare takes the same time for each token. | 401, with `WWW-Authenticate: Bearer` |

- The checks 1 and 2 stop a web page in a browser: through DNS rebinding, a page of another domain can send a request to 127.0.0.1, but its browser sends the name of that domain in the `Host` header and the origin of the page in the `Origin` header. The Horus UI uses the same check of the `Host` header.
- Without `HORUS_API_TOKEN` in the stack, `/mcp` refuses each request with 401, and `horus api` writes one log line that says why at its start. Stdio works without the token.
- `/mcp` removes the header `Authorization` before the tools. horus never writes the token to a log, a URL or a command line.
- `/mcp` starts a session with no readiness check, also when a dependency is down. A call of a tool that needs the dependency runs the readiness gate of each call, as over stdio.
- A long call holds its `POST` open: `generate_image` sends a progress message every 5 s until the PNG is on disk. The server has no time limit for an answer.
- When the agent goes away, its call ends and its job is cancelled, as when a stdio session ends. The agent goes away when it closes the connection of the `POST` of the call, or when it ends the session (`DELETE`).
- A session has no idle time limit. It ends at its `DELETE`, or when `horus api` stops.

```mermaid
sequenceDiagram
  participant A as Agent
  participant H as /mcp of horus api
  participant T as The tools (the same as stdio)
  A->>H: POST initialize, Host 127.0.0.1:8190, Authorization: Bearer token
  H->>H: 1 Host, 2 Origin, 3 token
  H-->>A: 200, Mcp-Session-Id
  A->>H: POST tools/call generate_image, Mcp-Session-Id
  H->>H: 1 Host, 2 Origin, 3 token
  H->>T: the call, with the readiness gate of each call
  loop every 5 s while the job waits or runs
    T-->>A: a progress message on the stream of the POST
  end
  T-->>A: the envelope with the host path of the PNG
  A->>H: DELETE, Mcp-Session-Id
  H-->>A: 204, the session ends
```

Connect an agent with `horus register -http`
([setup](setup.md#run-horus-as-a-stack)). The config of the client names the
variable `HORUS_API_TOKEN`, never the token. The agent reads the variable from
its own environment when it connects:

| Client | What `horus register -http` runs | How the client sends the token |
|---|---|---|
| Claude Code | `claude mcp add --scope user --transport http horus http://127.0.0.1:8190/mcp --header "Authorization: Bearer ${HORUS_API_TOKEN}"` | Claude Code puts the value of the variable in place of `${HORUS_API_TOKEN}` when it connects. |
| Codex | `codex mcp add horus --url http://127.0.0.1:8190/mcp --bearer-token-env-var HORUS_API_TOKEN` | Codex reads the variable that `bearer_token_env_var` names, and sends `Authorization: Bearer <value>`. |

Another harness needs a Streamable HTTP server entry with the URL and the
header `Authorization: Bearer <HORUS_API_TOKEN>`. Use the way of that harness
to read the token from a variable, so that no config file holds the token.

### The LAN listener

`horus api` serves a second HTTP listener for the home network, the LAN
listener ([ADR 0045](adr/0045-serve-the-home-network-on-a-second-listener-without-the-horus-ui.md),
the spec [`2026-12-03-home-network.md`](specs/2026-12-03-home-network.md)).
An agent on another device uses horus at
`http://<LAN address of the PC>:<HORUS_API_LAN_PORT>/mcp`. The GPU of the PC
makes the image. [setup](setup.md#serve-the-home-network) tells how to open it.

Terms:

- **Home network:** the devices behind one router, for example the PC and a Mac on one Wi-Fi.
- **LAN address:** the IPv4 address of the PC on the home network, for example `192.168.1.20`.
- **Main listener:** the listener of `horus api` on `HORUS_API_PORT` (`-listen`). It serves `/mcp`, the download route, the Horus UI, `/readyz` and `/livez`.
- **LAN listener:** the listener of `horus api` on `HORUS_API_LAN_PORT` (`-lan-listen`). It serves only `/mcp`, the download route and [the upload route](#the-upload-route).
- **Download route:** `GET /files/<job id>` on both listeners. It sends the file of one job that succeeded: a PNG or an audio file.
- **Listed host:** a name in `HORUS_API_HOSTS`, for example the LAN address of the PC.

| | Main listener | LAN listener |
|---|---|---|
| Port in the container and on the host | `HORUS_API_PORT` (8190) | `HORUS_API_LAN_PORT` (8191) |
| `compose.yaml` publishes it on | `127.0.0.1`, always | `HORUS_API_LAN_BIND`: `127.0.0.1` by default, `0.0.0.0` to open it |
| Routes | `/mcp`, `/files/<job id>`, `/uploads`, the Horus UI, `/api/summary`, `/api/events`, `/readyz`, `/livez` | `/mcp`, `/files/<job id>` and `/uploads` only. Each other path gets 404. |
| `Host` header | `127.0.0.1:<port>` or `localhost:<port>` | `<listed host>:<HORUS_API_LAN_PORT>` |
| `Origin` header | absent, or the origin of the main listener | absent, or `http://<listed host>:<HORUS_API_LAN_PORT>` |
| Bearer token | `HORUS_API_TOKEN` | the same `HORUS_API_TOKEN` |
| Readiness check of a new session | no | no |

`/mcp` of the LAN listener runs the 3 checks of `/mcp` in the same order:
`Host` (403), `Origin` (403) and the token (401). The tools, the envelope and the results are the same as on
the main listener.

- A client on the home network can send any `Host` header, also `127.0.0.1:8190`. So the LAN listener has no route to the Horus UI: no header can reach the page from the home network. The Horus UI stays on the PC.
- With an empty `HORUS_API_HOSTS`, the LAN listener refuses each request with 403, and the text names the setting. With an empty `HORUS_API_TOKEN`, it refuses each request with 401.
- A listed host compares without case. Give each name that a device uses for the PC: an address, or a name of the router.
- At its start, `horus api` writes one log line with the state of the LAN listener: its address, its listed hosts and its port, and whether the token is set. It never writes the token. Read it with `docker logs horus-api`.
- The token goes over the home network without encryption (no HTTPS). Open the LAN listener only on a home network that you trust.
- `compose.yaml` publishes the LAN listener on `127.0.0.1` when `HORUS_API_LAN_BIND` is not set. Then a device of the home network gets no answer, as before.
- The Windows firewall must allow TCP on `HORUS_API_LAN_PORT` for the Private profile. A request from the PC itself to its LAN address does not need the rule.

```mermaid
sequenceDiagram
  participant M as Agent (other device)
  participant L as LAN listener of horus api (:8191)
  participant T as The tools (the same as stdio)
  M->>L: POST /mcp initialize, Host 192.168.1.20:8191, Authorization: Bearer token
  L->>L: 1 listed Host, 2 Origin, 3 token
  L-->>M: 200, Mcp-Session-Id
  M->>L: POST /mcp tools/call list_workflows, Mcp-Session-Id
  L->>T: the call
  T-->>M: the envelope, the same as on the main listener
  M->>L: GET /, any Host header
  L-->>M: 404: the LAN listener has no Horus UI
```

### The download route

`GET /files/<job id>` sends the file of one job of `generate_image`,
`edit_image`, `generate_speech` or `generate_music`, so that an agent on
another device gets the PNG or the audio file on its own disk
([ADR 0046](adr/0046-give-a-png-to-a-client-on-another-device-through-a-download-route.md),
[ADR 0049](adr/0049-the-download-route-also-gives-the-audio-file-of-a-speech-job.md),
[ADR 0068](adr/0068-the-download-route-also-gives-the-flac-file-of-a-music-job.md)).
The `download_url` of the result names it. `horus api` serves it on the main
listener and on the LAN listener.

- **The checks of the listener first.** The route runs the checks of `/mcp` of its listener, in the same order: the `Host` header (403), the `Origin` header (403), the bearer token of `HORUS_API_TOKEN` (401, with `WWW-Authenticate: Bearer`). With `HORUS_API_TOKEN` empty, the route serves the file with no token, on both listeners: the stack serves only the home network ([ADR 0054](adr/0054-the-caller-gives-no-file-path-and-downloads-the-file.md)). `/mcp` keeps its 401. It has no readiness gate.
- **A job id, never a path.** The job id must have the form of a horus job id: a UUIDv7 in lower case. Each other value gets 404, and horus reads no file. The route never lists a folder.
- **The job.** The job must exist, be a job of `generate_image`, `edit_image`, `generate_speech` or `generate_music`, and be `succeeded`. Else 404, with a text that says which. A job that waits or runs gets 404 until it succeeds. `horus worker` deletes a job after `HORUS_JOB_RETENTION_DAYS`: then its route gets 404.
- **The path.** horus reads the container path from the result of the job. After the clean of the path, it must be in a shared folder of `HORUS_SHARED_DIRS`. Else 404, and horus reads no file. A file that is not on the disk gets 404. The end of the file name must be `.png`, `.wav`, `.mp3` or `.flac`. A file with another end gets 404, and horus reads no byte of it.
- **The job store.** When `horus-db` does not answer, the route gets 503.
- **The answer.** `200`, with the `Content-Type` of the end of the file name (`.png`: `image/png`, `.wav`: `audio/wav`, `.mp3`: `audio/mpeg`, `.flac`: `audio/flac`), `Content-Length`, `Cache-Control: no-store` and `Content-Disposition: attachment; filename="<file name>"`. The body is the file that the worker wrote, byte for byte.

An agent on another device downloads the PNG or the audio file with one
request, for example with `curl` in a shell. The token comes from the environment of the agent,
never from a command line:

```sh
# macOS or Linux, curl 8.3 or later: curl reads the token from the environment, so the token
# is not on the command line. Claude Code runs it with the permission rule Bash(curl:*) only.
curl -sf --variable %HORUS_API_TOKEN --expand-header "Authorization: Bearer {{HORUS_API_TOKEN}}" -o cover.png "<download_url>"
```

```powershell
# Windows PowerShell
Invoke-WebRequest -Uri "<download_url>" -Headers @{ Authorization = "Bearer $env:HORUS_API_TOKEN" } -OutFile cover.png
```

```mermaid
sequenceDiagram
  participant M as Agent (other device)
  participant L as LAN listener of horus api (:8191)
  participant S as Job store (horus-db)
  participant D as Shared folder (disk of the PC)
  M->>L: POST /mcp tools/call generate_image, Host 192.168.1.20:8191
  L-->>M: result: path (a host path of the PC), job_id, download_url
  M->>L: GET /files/<job id>, Authorization: Bearer token
  L->>L: 1 listed Host, 2 Origin, 3 token, 4 the form of the job id
  L->>S: read the job: generate_image, succeeded, the container path
  L->>L: the container path is in a shared folder
  L->>D: open the PNG
  L-->>M: 200, image/png, the bytes of the PNG
  M->>M: write the PNG to its own disk
```

### The upload route

`POST /uploads` takes the bytes of one image and gives an id for the argument
`image` of `edit_image`
([ADR 0061](adr/0061-an-input-image-is-an-upload-id-a-file-path-or-a-job-id.md)).
An agent of the stack, or an agent on another device, has no file in common
with horus, so it sends the file first. `horus api` serves the route on the
main listener and on the LAN listener, at the address of `/mcp` and of
`download_url`.

- **The checks of the listener first**, as for the download route: the `Host` header (403), the `Origin` header (403), the bearer token of `HORUS_API_TOKEN` (401). With `HORUS_API_TOKEN` empty, the route takes an upload with no token.
- **The body is the image itself**, not a form. horus reads the type from the bytes: a PNG, a JPEG or a WebP file. Another body gets 415. The route takes no file name and no path.
- **The size.** A body above `HORUS_UPLOAD_MAX_BYTES` (50 MiB) gets 413.
- **The answer.** `201`, with JSON: `id`, `bytes`, `sha256`, `width` and `height` (0 when horus cannot read the size). Compare `sha256` with the file to see that each byte arrived.
- **The file.** horus keeps the upload in the folder `uploads` of its output folder, which is in a shared folder, so that `horus worker` reads it. `horus worker` deletes an upload that is older than `HORUS_JOB_RETENTION_DAYS`.

```sh
# macOS or Linux, curl 8.3 or later: the token comes from the environment, not from the command line.
curl -sf --variable %HORUS_API_TOKEN --expand-header "Authorization: Bearer {{HORUS_API_TOKEN}}" --data-binary @page.jpg "http://127.0.0.1:8190/uploads"
```

```powershell
# Windows PowerShell
Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:8190/uploads" -Headers @{ Authorization = "Bearer $env:HORUS_API_TOKEN" } -InFile page.jpg
```

Then call `edit_image` with `image` set to the `id` of the answer.

### The home network suite

The goal suite `goals/2026-12-03-home-network` tests the real stack `horus` and
the real ComfyUI. When ComfyUI is down and the stack has no other fault, the
suite starts it with `horus start-comfyui`, and stops it at the end with
`horus stop-comfyui`.

- The suite runs both commands in the main checkout of the repo: the parent
  folder of `git rev-parse --path-format=absolute --git-common-dir`. `horus`
  reads the `.env` of that folder, which holds `HORUS_COMFYUI_DIR`. A git
  worktree (`.worktrees/<branch>`) has no `.env`, because `.env` is not in git,
  so it runs the suite with no setting.
- The suite never reads the `.env`: the file holds the token.
- A clean clone has no `.env`. Its main checkout is the clone itself. Set
  `HORUS_COMFYUI_DIR` to the install folder of ComfyUI in the environment of
  the run. Without it, `horus start-comfyui` looks in the default folder, and
  the failure text of the suite names `HORUS_COMFYUI_DIR`.

### `generate_image` in the stack

With `HORUS_DATABASE_URL`, the API process never calls ComfyUI for a job
([ADR 0025](adr/0025-run-each-job-through-a-broker-and-one-worker.md)). It puts
the job in the job queue, and the worker runs it.

Terms:

- **Host path:** a path of the machine of the agent, for example `C:\Users\you\Pictures\horus\cover.png`.
- **Container path:** the same file as the containers see it, for example `/shared/pictures/cover.png`.
- **Shared folder:** a host folder that the stack mounts into `horus-api` and `horus-worker`. `HORUS_SHARED_DIRS` gives each pair of a host folder and its container folder.
- **Deadline:** the insert time of the job plus `HORUS_QUEUE_TIMEOUT`.

```mermaid
sequenceDiagram
  participant A as Agent
  participant P as API process (horus mcp in horus-api)
  participant S as Job store (horus-db)
  participant W as Worker (horus-worker)
  participant C as ComfyUI (host)
  A->>P: call generate_image, with the subject and the seed (no file path)
  P->>P: the 4 checks, generate.Check (the PNG goes to the output folder)
  P->>P: the fingerprint and the key (recipe version 2)
  alt the queue holds HORUS_QUEUE_MAX jobs, or the start is after the deadline
    P-->>A: QUEUE_FULL, details.retry_after_seconds
  end
  P->>S: insert the job (queued), publish one message
  loop every 5 s while the job waits or runs
    P->>S: read the job, its place in the queue (waiter_seen_at every 10 s)
    P-->>A: progress: waiting in the horus queue, position 2 of 3, start in about 4 min
  end
  W->>S: move queued to running (only if queued)
  W->>C: open the WebSocket /ws of the job, POST /prompt, then GET /history until the job ends
  W->>W: write the PNG at the container path
  W->>S: move running to succeeded, with the result
  P->>S: read the result
  P-->>A: the host path of the PNG, job_id, backend_job_id, queue_seconds, download_url
```

- **The shared folders.** `HORUS_SHARED_DIRS` holds pairs `<host folder>=<container folder>`, with `;` between two pairs. Each container folder is one folder under `/shared/`. Without the setting, the one pair is the output folder of horus on the host and `/shared/outputs`. `horus stack-mounts`, in the clone, writes `compose.override.yaml` next to `compose.yaml`: one mount of each pair into `horus-api` and `horus-worker`, and the settings `HORUS_SHARED_DIRS`, `HORUS_OUTPUT_DIR` and `HORUS_HOST_OS` of the two containers. `docker compose up -d` reads that file ([ADR 0039](adr/0039-generate-image-in-the-stack-uses-shared-folders-of-host-paths.md)). After a change of `HORUS_SHARED_DIRS`, run `horus stack-mounts` again, then `docker compose up -d`.
- **The paths.** The PNG goes to the output folder of the stack, which is the first shared folder. The job row holds the container path, and the result gives the host path. Each call gives `download_url` (over HTTP at the Host header of the call, over stdio at `127.0.0.1:<HORUS_API_PORT>`). A stack without a shared folder gets `BACKEND_NOT_INSTALLED`, and `next_step` names `horus stack-mounts`.
- **The queue.** A call gets `QUEUE_FULL` at once when `HORUS_QUEUE_MAX` jobs wait (image jobs and speech jobs together), or when the estimated start of its job is after the deadline. The place of a job and its estimated start count only the jobs and the slots of its own work queue. A job waits up to `HORUS_QUEUE_TIMEOUT`. A job after its deadline never starts, and its call gets `GENERATION_TIMEOUT` with `details.phase` `queued`. `HORUS_GENERATE_TIMEOUT` counts from the start of the run: then `details.phase` is `running`.
- **Progress.** While the job waits, the progress text is `waiting in the horus queue, position P of T, start in about M min`. While it runs, the text is the text of the run: `rendering, step 9 of 15, 42 s` with the [step of the sampler node](#the-step-of-a-running-job) that ComfyUI reports, else `rendering, 42 s`. The first message is the place of the job at its insert, also when a free worker starts the job at once. Then the API process sends one message every 5 s.
- **Cancel.** A cancel of the call, or the end of the session (the agent leaves), cancels the job. A queued job moves to `cancelled` at once and never reaches ComfyUI. The worker stops a running job, and ComfyUI gets the cancel of the job. `horus mcp` writes one `INFO` log line for the cancel (`call <tool> cancelled: the client cancelled the call`). A panic, or an error that is not a cancel, stays an `ERROR` line with `crashed`.
- **The key.** Each job row holds `request_hash` (the request fingerprint) and `idempotency_key` of recipe version 2 ([ADR 0027](adr/0027-the-idempotency-key-and-the-idempotent-consumer.md), [ADR 0054](adr/0054-the-caller-gives-no-file-path-and-downloads-the-file.md)). The dedupe is off: two equal calls make two jobs. Two calls with the same `idempotency_key` have one key in their two rows, and two different values give two keys: the property test `TestIdempotencyKeyKeepsTheContract` of `internal/jobs` checks it with generated requests.
- **The agent and the models.** Each job row holds two more fields that the Horus UI shows. `caller` is the title of the MCP client (else its name), then ` · folder ` and the last element of the first root of the client (`roots/list`), for example `Claude Code · folder horus`. The API process asks for the roots one time for each session, at the first `generate_image` or `generate_speech` of the session. How it asks depends on the protocol version of the client ([the two ways](#the-roots-of-the-client)). A client that gives no root, that does not answer `roots/list` in 0.5 s, or that has no capability `roots` on the protocol version 2026-07-28, gives the name only. A client without a name gives an empty `caller`. `resource_key` is the SHA-256 of the sorted SHA-256 values of the model files of the workflow (`models.json`), as 64 hex characters. Two workflows with the same model files have the same key. A workflow without a model file has the SHA-256 of `workflow:<name>`. The worker writes `loaded_resource_key` in its row of `horus.workers` when a job reaches ComfyUI, and at once when the run ends: it is the `resource_key` of that job, the models that ComfyUI holds in memory. It is empty until the first job.
- **The errors of a job.** The error of a failed job comes to the call with its code, for example `WORKER_LOST`. When the run gave its own `next_step` or `retryable`, the job row keeps it, and the call gets it in the place of the one of the code. `details.job_id` is the horus job id, and `details.backend_job_id` is the id of the job in ComfyUI.
- **`list_workflows`.** In the stack, its result also has `ready` (the 4 dependencies and their state) and `queue` (`waiting`, `running` and `slots`). On this machine without the stack, both are `null`.
- **`generate_speech`.** It goes through the job queue too, with the same shared folders, progress, cancel and errors: [`generate_speech` in the stack](#generate_speech-in-the-stack).
- **`generate_music`.** It goes through the job queue too: [`generate_music` in the stack](#generate_music-in-the-stack).

#### The roots of the client

The roots of a client are the folders where the agent works. The API process
asks for them to write the folder in `caller`. The way to ask depends on the
protocol version of the client:

| Protocol version of the client | How the API process asks | Example |
|---|---|---|
| Before 2026-07-28 | It sends the request `roots/list` while the call runs, and waits 0.5 s at most. | Claude Code over HTTP (`/mcp`). `horus api` offers the versions up to 2025-11-25 only, so Claude Code starts the session with `initialize` on 2025-11-25. |
| 2026-07-28 or later, with the capability `roots` | A server cannot send `roots/list` while a call runs on this version. So the first `generate_image` or `generate_speech` of the session ends at once with an input request `roots/list` (`resultType` `input_required`, SEP-2322), and makes no job. The client calls again with the same arguments, its roots in `inputResponses` and the `requestState` of the input request. That call makes the job. | Claude Code over stdio (`horus mcp`, also through `docker exec -i horus-api horus mcp`). `horus mcp` offers 2026-07-28, so Claude Code takes it. |
| 2026-07-28 or later, without the capability `roots` | It does not ask. `caller` is the name only. | |

The input request is the one result of a horus tool without the envelope.
The client answers it, and the agent never sees it. The next calls of the
session get no input request.

```mermaid
sequenceDiagram
  participant A as Agent (Claude Code over stdio, 2026-07-28)
  participant P as API process (horus mcp)
  participant S as Job store (horus-db)
  A->>P: tools/call generate_image
  P->>P: the 4 checks, generate.Check, the fingerprint
  P-->>A: resultType input_required, inputRequests.roots = roots/list, requestState roots
  A->>A: roots/list: the folder of the agent, for example file:///C:/work/x
  A->>P: tools/call generate_image, the same arguments, inputResponses.roots, requestState roots
  P->>S: insert the job, caller = Claude Code · folder x
  P-->>A: progress, then the result
```

### `generate_speech` in the stack

With `HORUS_DATABASE_URL`, `generate_speech` also goes through the job queue
([ADR 0047](adr/0047-the-speech-worker-of-the-stack-runs-in-horus-worker-from-a-second-image.md)).
The API process never starts a speech worker. It puts a speech job on the
work queue `jobs.speech`, and `horus worker` runs the job in a speech slot
([the speech jobs](#the-speech-jobs)) with the speech setup of its image
([the speech worker in the stack](#the-speech-worker-in-the-stack)).

```mermaid
sequenceDiagram
  participant A as Agent
  participant P as API process (horus mcp in horus-api)
  participant S as Job store (horus-db)
  participant W as Worker (horus-worker)
  participant K as Speech worker (in horus-worker)
  participant D as Shared folder (host disk)
  A->>P: call generate_speech, with the text and the voice (no file path)
  P->>P: the 4 checks, speak.Check (the audio file goes to the output folder)
  P->>P: the fingerprint of generate_speech (recipe version 2, no key)
  P->>S: insert the speech job on jobs.speech (queued), publish one message
  loop every 5 s while the job waits or runs
    P->>S: read the job and its place in the queue
    P-->>A: progress: waiting in the horus queue, position 1 of 1, then speaking, 10 s
  end
  W->>S: move queued to running in a free speech slot
  W->>K: start the speech worker of the slot (first job of the slot only)
  W->>K: speak the text with the voice into the container path
  K->>D: write the audio file
  W->>S: move running to succeeded, with the result
  P->>S: read the result
  P-->>A: the host path of the audio file, the transcript, job_id, download_url (over HTTP)
```

- **The checks.** The API process checks the arguments with the speak service (`speak.Check`): the workflow, the length of the text, the tags and the voice. A call with `out_path` or `overwrite` gets `INVALID_ARGUMENT` that names it. A bad argument gets `INVALID_ARGUMENT` before any job exists, as on the host.
- **The paths.** The payload of the job holds the container path of the audio file in the output folder of the stack, the first shared folder. The result gives the host path. A stack without a shared folder gets `BACKEND_NOT_INSTALLED`, and `next_step` names `horus stack-mounts`.
- **The fingerprint.** The job row holds `request_hash`, the SHA-256 of the compact JSON of the fields `v` (2), `tool` (`generate_speech`), `workflow`, `workflow_rev`, `text` and `voice` ([ADR 0027](adr/0027-the-idempotency-key-and-the-idempotent-consumer.md), [ADR 0054](adr/0054-the-caller-gives-no-file-path-and-downloads-the-file.md)). `workflow_rev` is the SHA-256 of `manifest.json` and one 0 byte, because a speech workflow has no `workflow.json`. `text` has each run of white space as one space. `voice` is the voice after the default. `idempotency_key` is empty: `generate_speech` has no `idempotency_key` argument and no seed. The dedupe is off, so two equal calls make two jobs. The test vectors are `TestSpeechRecipeVectors` of `internal/jobs`.
- **Progress.** While the job waits, the progress text is `waiting in the horus queue, position P of T, start in about M min`. While it runs, the text is `speaking, 10 s` ([the speech jobs](#the-speech-jobs)).
- **Cancel.** A cancel of the call, or the end of the session, cancels the job. A queued job moves to `cancelled` at once and never reaches a speech worker. The worker stops a running job, and no audio file of the run stays at `out_path`.
- **The errors of a job.** The error of a failed job comes to the call with its code, as on the host, and `details.job_id` is the horus job id. Missing speech model files in the stack give `BACKEND_NOT_INSTALLED`, with `install_workflow` in `next_step`.
- **The agent and the models.** The job row holds `caller` and `resource_key`, as for an image. `resource_key` is the SHA-256 of the sorted SHA-256 values of the model files of the speech workflow (`models.json`).

### `generate_music` in the stack

With `HORUS_DATABASE_URL`, `generate_music` goes through the job queue in the
same way as [`generate_image`](#generate_image-in-the-stack): the same shared
folders, places in the queue, progress, cancel and errors. A music job runs on
ComfyUI, so it is on the work queue `jobs.comfyui` and takes an image slot. With
one image slot, an image job and a music job run one after the other.

- **The checks.** The API process checks the arguments with `generate.CheckMusic`. A refused call makes no job, no file and no request to ComfyUI. The readiness check of each call (`GET /system_stats`) runs before the arguments are read.
- **The payload.** The job row holds the JSON of `generate.MusicPlan`: the style, the theme and the lyrics as the caller wrote them, each other value after the defaults of the workflow, and the container path of the FLAC file.
- **The fingerprint.** `request_hash` is the SHA-256 of the compact JSON of the fields `v` (2), `tool` (`generate_music`), `workflow`, `workflow_rev`, `style`, `theme`, `lyrics`, `seed`, `duration_seconds`, `language`, `bpm` and `key`. The three texts are as written, because horus sends each space and each line end. `idempotency_key` follows the rule of `generate_image`: the key of the caller, else the fingerprint of a call with a seed, else empty. Two equal calls make two jobs.
- **A song that ends too early.** The worker checks the length. The job ends as `failed` with `GENERATION_FAILED`, and the call gets `action_by` `retry` and the same `next_step` as on the direct path. No file stays.
- **The result.** `path` is the host path, `job_id` is the horus job id, and `GET download_url` gives the FLAC file as `audio/flac` ([the download route](#the-download-route)).

### The speech worker in the stack

`horus-worker` runs from its own image, built from `docker/horus-worker.Dockerfile`
([ADR 0047](adr/0047-the-speech-worker-of-the-stack-runs-in-horus-worker-from-a-second-image.md)).
The image holds the Go program, Python 3.12, FFmpeg and the speech venv with
the packages of `speechsetup.Packages`, in the speech folder of the container
(`HORUS_SPEECH_DIR=/var/lib/horus/speech`). `horus-api` keeps `horus:local`: it
never runs Python. `horus stack-mounts` mounts `models/` of the speech folder
of the host at `/var/lib/horus/speech/models` in both containers, so the stack
uses the model files that the host setup installed. Check the setup in the
container:

```
docker exec -i horus-worker sh -c "/var/lib/horus/speech/venv/bin/python -I /var/lib/horus/speech/worker.py --models /var/lib/horus/speech/models"
```

Send `{"id": 1, "op": "voices"}` on its standard input. The first line of the
answer is `{"ready": true, "voices": 25, ...}`.

### The model files in the stack

In the stack, `install_workflow` downloads only model files, into
`HORUS_MODELS_DIR` ([ADR 0041](adr/0041-install-workflow-in-the-stack-changes-only-the-models-folder.md)).
ComfyUI runs on the host, and the owner sets it up there.

Terms:

- **Models folder:** the host folder of `HORUS_MODELS_DIR` in the `.env` of the stack: the model files that ComfyUI reads, with one subfolder for each kind of file (`diffusion_models`, `text_encoders`, `vae`). `horus stack-mounts` mounts it into `horus-api` at `/models`. `horus-worker` gets no models folder: it never reads a model file.

```mermaid
sequenceDiagram
  participant A as Agent
  participant P as API process (horus mcp in horus-api)
  participant M as Models folder (/models in horus-api)
  participant C as ComfyUI (host)
  A->>P: call install_workflow
  P->>M: read the plan: each model file of models.json, by its size
  Note over P: The plan has no ComfyUI step and no system package step.
  alt every model file is there
    P->>C: GET /object_info: ComfyUI lists each file
    P-->>A: installed, already_installed=true, the host path of each file
  else a model file is missing
    P-->>A: LICENSE_CONFIRMATION_REQUIRED, details.steps = one step for each missing file, in the host folder
    A->>P: call again with accept_license=true (after the consent of the user)
    P->>M: download each missing file, check its size and SHA-256
    P->>C: GET /object_info: ComfyUI lists each file
    P-->>A: installed, or BACKEND_RESTART_REQUIRED when ComfyUI does not list a new file yet
  end
```

- **The install state.** `list_workflows` and `describe_workflow` read the model files only in the models folder. A file of the right size counts as present. horus in the stack never reads the ComfyUI folder of the host or its `extra_model_paths.yaml`.
- **The plan.** It holds one step for each missing model file, and no other step. horus in the stack never installs ComfyUI or a system package. It never changes `extra_model_paths.yaml`: ComfyUI must already read the models folder.
- **The paths.** The answers give the host path of each model file and of each folder of a step, as `generate_image` gives the host path of a PNG.
- **`uninstall_workflow`.** It works as on this machine: without `confirm=true` it answers `CONFIRMATION_REQUIRED` with the plan. A file that another workflow lists stays unless `remove_shared=true`. A file of another size than `models.json` says is never deleted. It deletes only files in the models folder.
- **No models folder.** Without `HORUS_MODELS_DIR`, `list_workflows` shows each image workflow `not_installed`, and `install_workflow` and `uninstall_workflow` answer `BACKEND_NOT_INSTALLED`, action by human, with `details.setting` `HORUS_MODELS_DIR`. The `next_step` names the setting and `horus stack-mounts`.
- **A speech workflow.** Its model files are in the speech models folder: `models/` of the speech folder of the host, which `horus stack-mounts` mounts into `horus-api` at `$HORUS_SPEECH_DIR/models` (`/var/lib/horus/speech/models`). The speech workflow needs no `HORUS_MODELS_DIR`.
  - `list_workflows` and `describe_workflow` give a speech workflow the `install_state` `installed` when each model file of `models.json` is in the speech models folder with its size. The speech venv and the programs `ffmpeg` and `ffprobe` are not parts for `horus-api`: the worker image holds them.
  - `install_workflow` downloads only the missing model files into the speech models folder, after the license consent. Its plan has no Python, FFmpeg or venv step, so `accept_setup` is never needed. It changes no other folder.
  - `uninstall_workflow` deletes only those model files, with `confirm=true`.
  - The answers show the container path of each file, `/var/lib/horus/speech/models/...`, which is `models/` of the speech folder of the host.
  - The Go test `TestInstallSpeechWorkflowInStack` of `internal/mcpserver` checks this with a fake download server and a temporary speech folder.

The goal suite `goals/2026-11-19-job-queue` starts its own test stack
`horus_test` (`HORUS_STACK=horus_test`, host port 18190) with a fake ComfyUI
on 127.0.0.1 of the host, and removes the stack and its volume at the end. It
names its compose files with `COMPOSE_FILE`, so it never reads a
`compose.override.yaml` of the owner. Its LAN port is `HORUS_API_LAN_PORT` of
the environment of the test. When the stack `horus` runs with its LAN
listener, set `HORUS_API_LAN_PORT=18191` for the run: two stacks cannot
publish the same port, and the test stack does not start. It needs Docker Desktop: Docker Desktop
gives a container the loopback of the host at `host.docker.internal`. The rows
of `generate_image` in the stack also run the peak tool: they need the Python
of the test tools (`HORUS_TEST_PYTHON`, else `.scratch/test-venv` of the repo,
else `python3` or `python` with the package `mcp`). A run of the whole suite
takes about 25 minutes. The row `stack-starts-together` first measures the
health check of `horus-db` from `compose.yaml` in a container of its own on a
new volume, next to `pg_isready -h 127.0.0.1`: it fails when the health check
passes while the database refuses TCP. Run one row:

```
go test -tags goal -count=1 -run TestStackStartsTogether -v ./goals/2026-11-19-job-queue
```

## The Horus UI

The Horus UI is a read-only page of `horus api`
([ADR 0028](adr/0028-the-horus-ui-is-a-read-only-page-of-horus-api.md),
[ADR 0038](adr/0038-the-horus-ui-renders-on-the-server-and-checks-the-published-port.md),
[ADR 0043](adr/0043-the-horus-ui-shows-the-times-of-the-browser-and-host-paths.md)). It
shows the readiness, the queue, the running jobs, the recent results, the
worker and the workflows. Open `http://127.0.0.1:8190/` while the stack runs
(the port is `HORUS_API_PORT`). The reference of the page is
[`2026-11-19-job-queue-ui.html`](specs/2026-11-19-job-queue-ui.html). The page
has its 11 parts, with the same `data-part` names:

| Part | What it shows | Where the data comes from |
|---|---|---|
| `ready-strip` | `Ready: N of 4`, then `horus-db`, `horus-worker`, `horus-api` and `ComfyUI`, each `up` or `down`. The hover text gives the result of the check. | The readiness report of `horus ready` |
| `tile-waiting` | The jobs in the state `queued` | The job store |
| `tile-running` | The jobs in the state `running` (image jobs and speech jobs), and the slots: the image slots plus the speech slots. The hover text gives each count. | The job store, the image slots of the newest worker row (else `HORUS_WORKER_CONCURRENCY`), and `HORUS_SPEECH_CONCURRENCY` of `horus api` |
| `tile-succeeded` | The jobs that ended as `succeeded` (with a PNG or an audio file) since [00:00 of today](#the-times-of-the-horus-ui) | The job store |
| `tile-failed` | The jobs that ended as `failed` since 00:00 of today | The job store |
| `tile-workflows` | The workflows that `list_workflows` shows, and how many are installed | The workflows and their install state, as `list_workflows` gives them |
| `panel-running` | The note at the top gives the slots in use of each kind: `image: slot 1 of 1 · speech: slot 1 of 1`. Each running job: the workflow, the short job id (the last 8 characters of the job id, the random part of the UUIDv7: the first 8 characters are the same for jobs of the same 65 s; the hover text holds the whole id), the caller, the subject (the style of a music job) on one line that ends with `…` (the hover text holds the whole subject), the step that ComfyUI reports (`step 9 of 15`) with a bar of that part, the run time, the time in the queue, and the time that is left to `HORUS_GENERATE_TIMEOUT`. The bar counts the [steps of the sampler node](#the-step-of-a-running-job). While ComfyUI reports no step (it loads the models, or horus cannot read the steps of the job), the bar is empty, the line shows the text of the run (`rendering, 42 s`), and the hover text of the bar says so. A speech job shows its text in the place of the subject and has no bar: a speech job has no steps. Its line shows the text of the run that the worker writes (`speaking, 3 s`), and the hover text of the line says why it has no bar. | The job store: the worker writes the step and the total, or the text of the run, to the job row |
| `panel-queue` | Each queued job, oldest first: the place, the workflow, the caller, the subject (the text of a speech job, the style of a music job), the time in the queue, and the estimated start, rounded to 10 s. The place is the place of the job in its own work queue (`jobs.comfyui` or `jobs.speech`), as the progress text of the call gives it. The hover text of the place names the work queue. | The job store. The estimate counts the running jobs, the slots and the mean run time of the last 10 succeeded jobs of the work queue of the job, as the progress text of a waiting call does. |
| `panel-recent` | The last 10 ended jobs, newest first: the end time, the workflow, the result (`PNG`, `WAV`, `MP3` or `FLAC` with the path, the error code, `cancelled`, `expired` or `abandoned`), the time in the queue and the run time. The path of a file is its path on this machine, the path that the result of the tool gives: the last 3 parts in the cell, and the whole path in the hover text. The color of the result: green for a file, red for an error, grey for a job that ended without a file and without an error. The hover text of each result says what it means. | The job store. `WAV` or `MP3` is the format of the result of a speech job, and `FLAC` is that of a music job. In the stack, the job row holds the container path, and the page changes it to the host path with the pairs of `HORUS_SHARED_DIRS`. A path in no shared folder stays as it is. |
| `panel-worker` | The state of the worker, the slots (the image slots and the speech slots), the models in memory, the broker with the count of messages of each work queue (`jobs.comfyui` and `jobs.speech`) that wait for a delivery, the job store (host and database), ComfyUI (address and version), and the count of jobs of today with the same idempotency key. The state gives the start time of the worker. | The worker row (the image slots), `HORUS_SPEECH_CONCURRENCY` of `horus api` (the worker row holds the count of speech slots too, but the panel reads the setting, and `compose.yaml` gives the same value to `horus-api` and `horus-worker`), the broker (`Depth`), `HORUS_DATABASE_URL` without its password, `GET /system_stats` of ComfyUI, the job store |
| `panel-workflows` | Each workflow: its name, its backend (ComfyUI or the speech worker), if it is installed (green `yes`, grey `partly` or `no`, each with a hover text), and the count of its jobs that ended as `succeeded` or `failed` since 00:00 of today | The workflows, and the job store |

The routes of the page:

| Route | Answer |
|---|---|
| `GET /` | The page. `horus api` renders it from the data at each request. The query parameter `tz` gives the time zone of the browser. |
| `GET /api/summary` | The same data as JSON: the counts (`slots` is the image slots, `speech_slots` the speech slots), the lists with the job ids and the host path of each PNG and audio file, the readiness report and the errors of the reads. It takes the parameter `tz` too, and it gives `zone`, `zone_from` (`browser` or `horus api`) and `today_from`: the time zone of the counts, where it comes from, and the start of today. |
| `GET /api/events` | A stream of Server-Sent Events: one event `job` for each event of the broker (`Listen`), with the JSON of the event. When the broker cannot listen, the stream sends one event `down`, and the browser connects again after 5 s. |

- The page reads the page again at each event of the stream, and every 5 s.

### The times of the Horus UI

The page shows each clock time (the column "Ended", "running since") on the
clock of the person who looks at it, and "today" starts at 00:00 of that
clock. The containers of the stack run at UTC, so the page does not use the
clock of `horus api`:

- A script in the page reads the time zone of the browser, for example
  `Asia/Ho_Chi_Minh`, and loads the page with `?tz=<time zone>`.
- `horus api` formats each clock time in that zone. The tiles "succeeded
  today" and "failed today", the column "Today" and the row "Same key today"
  count from 00:00 of that zone.
- Without the parameter (a client that runs no script, for example `curl`),
  or with a name that horus does not know, `horus api` uses the time zone of
  its process. Then it puts the name of that zone after each clock time, for
  example `19:37 UTC`, and the hover text of each count of today names it.
- The stack needs no time zone setting.

- The page is read-only: no route changes a job. A `POST` gets 405.
- The page, the summary and the events refuse a request with 403 when its
  `Host` header is not `127.0.0.1:<port>` or `localhost:<port>`. So a web page
  of another domain cannot read the subjects of the jobs through DNS
  rebinding. `/readyz` and `/livez` answer to any `Host`, for the health
  checks of the containers.
- The page needs no token. It never shows the password of
  `HORUS_DATABASE_URL`.
- The page is in the program (`go:embed`), with no build step and no file
  from the internet.
- When a read fails (the job store, the broker or the workflows), the page
  shows the cause at the top, and the counts of that read are 0.

`TestHorusUI` of `cmd/horus` is the test of the page on Postgres
([the Postgres tests](#the-postgres-tests)). It runs `horus api` on a new test
database with each of two fixtures (`internal/webui/uifixture`): the example
data of the reference, and other numbers. Both fixtures have image jobs and
speech jobs. For each fixture, the page must have the 11 parts, and each count
of the page and of `/api/summary` must equal the count that SQL reads.
`TestSpeechJobsOnThePage` of `internal/webui` checks the speech job in the
panels "Running", "Queue" and "Recent", and the two counts of slots. `TestRunningStep` of `cmd/horus` is the test of the
step of a running job: `horus worker` and `horus api` on a new test database,
and a fake ComfyUI that reports a step only on its WebSocket, as ComfyUI does.
It reads `/api/summary` and the page two times, and the step and the bar of
the second read must be larger. The goal row `ui-matches-mockup` runs both
tests. With
`HORUS_UI_SHOTS=<folder>`, the test also takes screenshots at 1920 x 1080 with
a headless Edge or Chrome (`HORUS_BROWSER` names another browser): one of the
page of each fixture, and one of the reference. The screenshots of the
reference data and of the reference are
[`horus-ui-reference.png`](specs/2026-11-19-job-queue-ui/horus-ui-reference.png)
and [`reference.png`](specs/2026-11-19-job-queue-ui/reference.png).

## Test the server

The test tools are Python programs for developers. `horus` itself needs no
Python for an image. The contract test also needs Go: it builds the fake speech
worker. Make a Python virtual environment (venv) with Python 3.12 and the MCP
client, one time:

```
py -3.12 -m venv .scratch\test-venv
.scratch\test-venv\Scripts\python -m pip install -r tests\requirements.txt
```

On macOS and Linux, use `python3.12 -m venv .scratch/test-venv` and
`.scratch/test-venv/bin/python`. Then, with `horus` on the PATH (see
[`setup.md`](setup.md#build-horus)):

```
.scratch\test-venv\Scripts\python tests\mcp_contract.py
.scratch\test-venv\Scripts\python tests\mcp_contract.py --server-cmd bin\horus.exe mcp
```

The first command tests `horus mcp` from the PATH. The second tests another build.
The contract test starts the server over stdio with the official MCP client.
A fake ComfyUI in the test process answers, so it needs no GPU and no network.
It checks the tools, the schemas, the envelope, each main error code, the
caption, cancel on timeout, and install and uninstall on stand-in model files.
It also starts the server two more times on a machine without ComfyUI: once
without a package manager, and once with a fake package manager (`winget` on
Windows, `brew` on macOS, `uv` on Linux) that installs nothing. The PATH of the server then
holds only the fake programs and the folders of the OS, and the proxy settings
name a closed port, so no real package manager runs and no download leaves the
machine. These checks prove the setup consent: no change on disk before
`accept_setup=true`, the order of the two consents, and the package step with
the arguments of the spec.

The speech setup checks start the server one more time, on a machine without
Python 3.12, FFmpeg and the speech setup. The fake package manager puts a copy
of the fake speech worker where the real one puts Python 3.12, `ffmpeg` and
`ffprobe`. As Python 3.12, the fake worker makes a stand-in venv (`-m venv`)
and installs nothing (`-m pip`). The model file has an `http` address, which
the downloader refuses at once, so the download step runs and no byte leaves
the machine. Then the test puts the stand-in model file where a download puts
it. These checks prove the steps of a speech workflow in order, no change on
disk before both consents, a `generate_speech` call after the install, and a
second install with no step. Then `uninstall_workflow` of the speech workflow
names the model file in the speech folder, deletes it after `confirm=true`, and
ends the speech worker: the next `generate_speech` answers
`WORKFLOW_NOT_INSTALLED`, and with the file back it starts a new speech worker.

The speech checks use the fake speech worker
(`internal/speechworker/fakeworker`). The test builds it with `go build` as the
Python of a speech venv in its temporary folder, and puts a fake `ffmpeg` and
`ffprobe` on the PATH of the server. The fake worker loads no model. It writes
a short WAV file and answers with the text as the transcript. The checks read
the schema of `generate_speech`, make two files on one worker, and give one
check to each failure of the table "Failures" of the spec
[`2026-11-20-text-to-speech.md`](specs/2026-11-20-text-to-speech.md). For the
failure of the worker, the test starts the server two more times, with the
fake worker in the modes `die` and `error`.

It ends with `contract: N of M passed` and exits 0 only when all pass. The total
M is 44 server checks of the image tools, the kind and the code table, plus 14 speech checks,
plus 7 checks of the speech setup, the install and the uninstall, plus 7 checks of `edit_image`, plus 9 checks of `generate_music`, plus 2 for each shipped workflow (91 with the 5 shipped workflows). The second check of a workflow depends on its
kind: an image workflow and an image-edit workflow have no style words in their graph, a music workflow has empty texts in its graph and only the fixed labels of its model, and a speech workflow
has no graph, no subject and no output. `--report <file>` also writes each
check, and the answers of the server to the speech checks, as JSON. The goal
suite `goals/2026-11-20-text-to-speech` reads that file.

### The contract test on the stack

`--stack <name>` runs the contract test over stdio into the stack. The server
is `docker exec -i <name>-api horus mcp`, so the test talks to the program in
the container. The fake ComfyUI of the test is the ComfyUI of the stack. Start
the stack first. The setting `HORUS_COMFYUI_URL` of the stack must name the
port of the fake, `--port`. The setting `HORUS_GENERATE_TIMEOUT` of the stack
must be 12, because the check of the time limit needs a short limit.

```
.scratch\test-venv\Scripts\python tests\mcp_contract.py --stack horus_test --port 18188 --shared-dir <shared folder> --models-dir <models folder> --workflows-dir <workflows folder>
```

- `--shared-dir` is the host folder of one shared folder of the stack
  (`HORUS_SHARED_DIRS`). The test writes its PNG files there.
- `--models-dir` is the models folder of the stack (`HORUS_MODELS_DIR` of
  `horus stack-mounts`), and `--workflows-dir` is the workflows folder that
  [`tests/stack-sandbox.yaml`](../tests/stack-sandbox.yaml) mounts into the
  stack (`HORUS_TEST_WORKFLOWS_DIR`). Give two empty test folders, never the
  model files of the machine. At its start, the test writes the workflows
  `it-illustration` and `absent-style` there, with stand-in model files, as
  on the host. It refuses a models folder with a file that it did not
  write. Start the stack with `compose.yaml`, the file of
  `horus stack-mounts` and `tests/stack-sandbox.yaml`.
- `--port` is the port of the fake, and `--listen` is its address. The default
  is `127.0.0.1`: Docker Desktop gives a container the loopback of the host at
  `host.docker.internal`. Docker on Linux does not. There, a fake that listens
  only on `127.0.0.1` is not reachable from a container, so use `--listen 0.0.0.0`.
- The test waits up to `--ready-timeout` seconds (180) until `horus ready`
  exits 0 in `<name>-api`. It can start before the stack is up.
- `--http <url>` runs the same checks over Streamable HTTP to
  [`/mcp`](#mcp-over-http-mcp) of the stack, for example
  `--http http://127.0.0.1:18190/mcp`. It needs `--stack` too, because the
  checks read the job rows in `<name>-db`. The test reads the token from the
  environment variable `HORUS_API_TOKEN`, sends it in the header
  `Authorization`, and never prints it. The run over stdio writes
  `queue.png` and the run over HTTP writes `queue-http.png`, so the two runs
  can use one stack, one after the other.

The fake answers with HTTP/1.1, and keeps a connection open for the next
request. With HTTP/1.0, some requests that a container sends through
`host.docker.internal` hang until their time limit.

Each run on the stack has 45 checks, over stdio and over HTTP. Three of them
are the checks of `edit_image` in the stack: an upload reaches ComfyUI with
the same SHA-256, the `job_id` of an edit is the image of the next edit, and
a file path as the image is refused. Four of them are the checks of
`generate_music` in the stack: a job of each music workflow, whose three texts
reach ComfyUI byte for byte and whose `download_url` gives the FLAC file as
`audio/flac`; ten refused calls, which make no job row, no file and no request
to ComfyUI but the readiness check; and a file of 2 seconds, which is an
error. Two checks are only on the stack. **The stack ran the call**: the PNG of `generate_image` is at the
host path in the shared folder. The job row in `horus-db` is `succeeded`, it
has the id of a worker, and its `backend_job_id` is the id of the job that the
fake ComfyUI got. `job_id` is the horus job id, not the id of the job in
ComfyUI. A server that runs on the host, and not in the stack, has no job row
and fails this check. **The stack mounts the models folder of the test**: a
marker file that the test writes into `--models-dir` can be read in
`<name>-api` at `HORUS_MODELS_DIR`. Without it, the test deletes no model file
and fails the uninstall checks.

The check of `download_url` depends on the transport. Over HTTP (`--http`),
`download_url` must be `http://<host of --http>/files/<job_id>`, and a `GET`
with the token must give the PNG of the call, byte for byte (the same
SHA-256). Over stdio, in the stack, `download_url` must be
`http://127.0.0.1:<HORUS_API_PORT>/files/<job_id>`. On the direct path it is `null`.

The install and uninstall checks are the same on the host and on the stack.
One of them removes one stand-in model file: `list_workflows` then shows
`it-illustration` as `partially_installed`, and the plan of `install_workflow`
(the first call, before the consent) holds exactly that one model file step,
in the models folder, and no setup step. The test then writes the file again.
No check consents to a download.

The run on the stack leaves out the checks that need the sandbox of the host:

| Left out | Reason |
|---|---|
| The 9 checks of `generate_music` on the direct path | The stack has its own 4 checks of `generate_music`. |
| The speech checks and the speech worker checks | The stand-in speech workflow and the fake speech worker are files of the sandbox. The container has no speech setup. |
| `WORKFLOW_NOT_INSTALLED` for `absent-style` | `absent-style` is a copy in the sandbox. |
| The setup checks and the speech setup checks, with the 2 uninstall checks of the speech workflow | They run `install_workflow` with a fake package manager on the PATH of a server on the host. The stack has no speech venv: the stack installs only the speech model files. |
| The 2 style-neutral checks of each shipped workflow | They read the workflow files of the repo, not an answer of the server. The host run has them. |
| `BACKEND_UNAVAILABLE` when ComfyUI is down | The stack has no autostart. The same step checks `NOT_READY` with `details.down` that names `comfyui`. |

`scripts/stack-contract.sh` builds the two images, starts the stack `horus_test`,
runs this test over stdio and then over HTTP, and stops the stack. It runs
with `--listen 0.0.0.0`, and it makes the shared folder and the models folder
writable for the container user (uid 10001). It makes a new random `HORUS_API_TOKEN` for each
run. It refuses to start when the stack `horus_test` already has containers.
Without a Python that has the packages of `tests/requirements.txt`, it makes
the venv `.scratch/check-venv`. `scripts/check.sh journey` runs the script
after the Postgres tests, and the CI job `stack-contract` runs it with
`scripts/check.sh journey stack-contract`. The goal rows `same-contract` and `worker-lost` of
`go test -tags goal -v ./goals/2026-11-19-job-queue` start the stack themselves.
`worker-lost` sends SIGKILL to the worker process while a job runs: a container
with `--pid=host` runs `kill -9` on the host process id of the worker. Docker
sees a crash, so it restarts the worker. The waiting call gets `WORKER_LOST`
in 90 s or less, and the next call ends with a PNG. The command `docker kill`
is a stop that a person asks for: Docker 29.8 does not restart the container
after it, also with `restart: always`. After a `docker kill` of `horus-worker`,
run `docker compose start horus-worker`.

### The peak tool

`tests/peak_load.py` measures what happens when many agents call
`generate_image` at the same time. It starts one `horus mcp` process for each
call, and a fake ComfyUI in its own process answers. The fake runs one job at a
time (`--parallel`) and holds the others in its queue. It needs no GPU.

```
.scratch\test-venv\Scripts\python tests\peak_load.py --target host --server-cmd bin\horus.exe mcp --calls 12 --leave 3,6
```

- `--scale` (default 10) divides every time. One image takes 240 / scale
  seconds. The tool sets `HORUS_GENERATE_TIMEOUT`, `HORUS_QUEUE_TIMEOUT` and
  `HORUS_RUN_ESTIMATE` of each `horus mcp` to 1800 / scale, 7200 / scale and
  240 / scale.
- `--leave 3,6 --leave-at 60` ends the server process of the calls 3 and 6 at
  once, 60 / scale seconds after the calls start. This is an agent that leaves.
- `--target stack --stack <name>` starts `docker exec -i <name>-api horus mcp`.
  Start the stack with `HORUS_COMFYUI_URL=http://host.docker.internal:<port>`
  and give the same port to `--port`: the stack reaches the fake as its
  ComfyUI. The tool waits until `horus ready` in `<name>-api` exits 0
  (`--ready-timeout`, default 180 s). `--out-dir` must be a shared folder of
  the stack. Set `HORUS_GENERATE_TIMEOUT`, `HORUS_QUEUE_TIMEOUT` and
  `HORUS_RUN_ESTIMATE` of the stack to 1800, 7200 and 240 divided by the
  scale. `--listen 0.0.0.0` is for Docker on Linux.
- Call n sends its call (n - 1) x 0.1 s after call 1, so the number of a call
  is its order.
- The last line of stdout is one JSON line: `png`, `generation_timeout`,
  `queue_full`, `wait_for_error_seconds`, `gpu_seconds_for_nobody`,
  `max_jobs_in_comfyui`, `max_running`, `left` and `jobs_in_comfyui`. Seconds
  are wall-clock seconds. `left` holds the numbers of the calls whose agent
  left, sorted. `jobs_in_comfyui` is the number of jobs that reached the fake
  ComfyUI.
  `gpu_seconds_for_nobody` counts the seconds that the fake ran a job of a call
  that had left, from the time that the call left.
- The exit code is 0 when the run ended, whatever the numbers. `--log` names the
  file with one line for each request of the fake.

### The Postgres tests

The job store and the Postgres broker (`internal/postgres`) need a test
Postgres. These tests read its URL from `HORUS_TEST_DATABASE_URL`:

- the tests of `internal/postgres`;
- `TestPostgresBroker` and `TestPostgresStore` of `internal/brokertest`;
- `TestWorkerOnPostgres` of `cmd/horus`: `horus worker` on a new database, with the fake ComfyUI over HTTP;
- `TestWorkerTakesTheLockAgain` of `cmd/horus`: the test ends the session of the worker lock, then each session of the worker, with `pg_terminate_backend`. A session must hold the worker lock again in 10 s or less.
- `TestWorkerRunsASpeechJobBesideAnImageJob` of `cmd/horus`: an image job holds the image slot in the fake ComfyUI, and two speech jobs still succeed in the speech slot, with the adapter `internal/speechworker` and the fake speech worker program. The speech worker starts one time.
- `TestHorusUI` of `cmd/horus`: [the Horus UI](#the-horus-ui) with its two fixtures, against SQL counts.
- `TestRunningStep`, `TestReadinessOnPostgres`, `TestAPIServesMCP`, `TestAPIServesLAN`, `TestAPIServesFiles`, `TestStackSpeechOnPostgres`, `TestStackEditOnPostgres` and `TestStackMusicOnPostgres` of `cmd/horus`: the stack through the wiring of `cmd/horus`, on a new database.

Without the variable, they skip, and the goal rows `broker-contract` and
`ui-matches-mockup` fail.

`scripts/check.sh journey` runs all of them with one command. It starts a new
Postgres 18.6 container on a free port of `127.0.0.1`, sets the variable,
runs `go test -count=1 -v ./...` and removes the container. A test that
skips fails the run, unless `allowSkips` of `.claude/check.json` names it.
`scripts/check.sh journey postgres` runs only this part, without the
[contract test on the stack](#the-contract-test-on-the-stack). The CI job
`postgres` runs that command.

To run one test again and again, start a test Postgres in Docker one time, with a password that you choose and
a free port:

```
docker run -d --name horus_test_pg -e POSTGRES_PASSWORD=<password> -p 127.0.0.1:55433:5432 postgres:18.6
```

Set the variable in the shell, and run the tests. Do not put the URL in `.env`
or in a commit.

```
$env:HORUS_TEST_DATABASE_URL = 'postgres://postgres:<password>@127.0.0.1:55433/postgres?sslmode=disable'
go test -count=1 ./internal/postgres/... ./internal/brokertest/... ./cmd/horus
```

On macOS and Linux, use `export HORUS_TEST_DATABASE_URL=...`.

- Each test makes its own database with a name that ends in `_test`, and
  drops it at its end. A test never uses the database `horus`.
- One contract suite runs on each broker: `TestMemoryBroker` and
  `TestPostgresBroker`. One store contract runs on each job store:
  `TestMemoryStore` and `TestPostgresStore`. A new broker or job store passes
  its suite before it ships.
- The program hides a delivery for 60 s (the visibility time), and extends
  the time every 20 s while the delivery runs. In `TestPostgresBroker` the
  visibility time is 1 s, so that the check `long_delivery` (3 s) proves the
  extension.
- A test that ends a session (`pgtest.EndWorkerLock`, `pgtest.EndSessions`)
  ends only the sessions of its own database. Other tests use the same
  server at the same time.
- The CI job `postgres` runs the same tests on Linux, with a service container
  `postgres:18.6`.
