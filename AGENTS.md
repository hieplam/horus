# horus: rules for AI agents

You are an agent (Claude Code, Codex, or similar) in a clone of this repo. The
user describes an outcome. The user does not need to know ComfyUI. There are five
kinds of work:

- **Make an image.** Call the horus MCP server: `list_workflows`,
  `describe_workflow`, then `generate_image`. This is the only way to make an
  image, in a clone and outside it. Never run the graph of a workflow through
  the comfy MCP tools to make an image for the user.
- **Edit an image.** Call the horus MCP server: `list_workflows`,
  `describe_workflow` of a workflow of the kind `image-edit`, then
  `edit_image`. Look at each text that the instruction keeps: the model draws
  the whole picture again.
- **Make speech.** Call the horus MCP server: `list_workflows`,
  `describe_workflow` of a workflow of the kind `speech`, then
  `generate_speech`. Compare the `transcript` of the result with your text.
- **Make music.** Call the horus MCP server: `list_workflows`,
  `describe_workflow` of a workflow of the kind `music`, then
  `generate_music`. You cannot listen to the song: give the user the path.
- **Build or debug a workflow, or change horus.** Use the comfy MCP tools and
  the `horus` program of this repo.

## Read before you act

| Task | Read |
|---|---|
| Set up or repair a machine | [`docs/setup.md`](docs/setup.md) |
| `/mcp` shows `comfy-mcp` or `horus` as failed | Its program is not installed, or `horus` is not on the PATH. `.mcp.json` starts both servers through `horus` (`horus comfy-mcp` and `horus mcp`) on Windows, macOS and Linux. Run `horus doctor`, then the command that its FAIL line names (for `horus`: the install line of [step 0 of setup](docs/setup.md#step-0-install-the-horus-program), or `go install ./cmd/horus` in a clone, [how](docs/setup.md#build-horus)). Then ask the user to restart `claude`. |
| Install the horus program on a new machine | The install line of the [README](README.md#install-horus): `install.ps1` on Windows, `install.sh` on macOS. It checks the SHA-256 of the release asset. On Linux, build it in a clone ([how](docs/setup.md#linux-what-differs)). `horus version` prints the version. |
| Set up one workflow on a machine | `horus setup <workflow>` prints the plan and changes nothing. `horus setup <workflow> -yes` runs the plan: ComfyUI first, then the model files. A plan can start with a system package step (7-Zip with `winget`, Python 3.12 with `brew` or `uv`): it runs only with `-with-packages`. A speech workflow has no ComfyUI step: Python 3.12, FFmpeg, the speech venv, then the model files ([how](docs/setup.md#set-up-a-speech-workflow)). |
| Add horus to Claude Code or Codex | `horus register` (Claude Code) or `horus register -client codex`. For the stack: `horus register -docker` (stdio), or `horus register -http` (`/mcp` over HTTP, with the token of `HORUS_API_TOKEN` in the environment of the agent, [how](docs/mcp.md#mcp-over-http-mcp)). On another device, add `-url http://<LAN address of the PC>:8191/mcp` to `-http` ([how](docs/setup.md#serve-the-home-network)). |
| Run horus as a Docker stack, or check its readiness | [`docs/setup.md`](docs/setup.md#run-horus-as-a-stack), then [the stack and its readiness](docs/mcp.md#the-stack-and-its-readiness). `horus stack-mounts` writes the shared folders and the models folder of `HORUS_MODELS_DIR` (`compose.override.yaml`), then `docker compose up -d --wait`. After a change of the clone, `docker compose up -d --build --wait` builds the two images again ([update the stack](docs/setup.md#update-the-stack)). In the stack, `install_workflow` downloads only model files, into `HORUS_MODELS_DIR` ([how](docs/mcp.md#the-model-files-in-the-stack)). `docker exec horus-api horus ready` prints the 4 checks. A test stack uses `HORUS_STACK=horus_test`, `docker compose -p horus_test` and its own `COMPOSE_FILE`, never the stack `horus`. Next to the stack `horus` with its LAN listener, it also needs `HORUS_API_LAN_PORT=18191`. |
| Serve horus to another device of the home network (the LAN listener of `horus api`) | [`docs/setup.md`](docs/setup.md#serve-the-home-network): on the PC, `HORUS_API_LAN_BIND=0.0.0.0` and `HORUS_API_HOSTS=<LAN address>` in `.env`, then `docker compose up -d --wait` and the firewall rule. The LAN listener serves only `/mcp`, the download route `GET /files/<job id>` and the upload route `POST /uploads` on `HORUS_API_LAN_PORT` (8191), never the Horus UI ([the checks](docs/mcp.md#the-lan-listener)). An agent on another device downloads each PNG from the `download_url` of the result ([how](docs/mcp.md#the-download-route)). The goal suite `goals/2026-12-03-home-network` tests the real stack `horus`. |
| Change the Horus UI (`internal/webui`) | [The Horus UI](docs/mcp.md#the-horus-ui) and its reference [`docs/specs/2026-11-19-job-queue-ui.html`](docs/specs/2026-11-19-job-queue-ui.html). Keep the 11 `data-part` names. Format each clock time in the time zone of the request, and count "today" from its 00:00 ([the times](docs/mcp.md#the-times-of-the-horus-ui)). Run `TestHorusUI` and `TestRunningStep` of `cmd/horus` with `HORUS_TEST_DATABASE_URL`, and with `HORUS_UI_SHOTS` to look at the page next to the reference. |
| Remove what horus installed | `horus uninstall` prints the plan and changes nothing. `horus uninstall -yes` deletes the model files (also those of a speech workflow), the file of the speech worker, and a ComfyUI folder, a venv or the speech venv only when horus installed it (the file `horus-install.json`). It keeps `.env`, `outputs/` and each system package. **Never run `-yes` on a machine with data that you must keep, and never with the real home folder in a test: use a sandbox.** |
| Stop the ComfyUI that horus started | `horus stop-comfyui`. It refuses a ComfyUI that a person started. |
| Make an image with an existing workflow | The horus MCP server: `list_workflows`, `describe_workflow`, `generate_image` ([`docs/mcp.md`](docs/mcp.md)). `workflows/<name>/README.md` shows how to write the subject. |
| Edit an image by an instruction, for example clean a scanned page | The horus MCP server: `list_workflows`, `describe_workflow`, `edit_image` ([`docs/mcp.md`](docs/mcp.md#edit_image)). [`workflows/image-edit/README.md`](workflows/image-edit/README.md) shows how to write the instruction, and [`prompts/flux3-klein/clean-scanned-page.md`](prompts/flux3-klein/clean-scanned-page.md) is the saved prompt for a scanned page. On the direct path, `image` is the absolute path of the file. In the stack, first send the file to [the upload route](docs/mcp.md#the-upload-route) and give its id, or give the `job_id` of an earlier image. For text that must stay right, give `regions` (a box and its text), and read `text_check` of the result: the words that the reader read differently ([the regions](docs/mcp.md#the-regions-and-the-check-of-the-text)). `text_check` needs `HORUS_READER=claude` on the machine of horus. |
| Change the reader of the text of an image (`internal/textread`: its program, its model or its prompt) | [ADR 0063](docs/adr/0063-a-vision-model-reads-the-text-back-behind-controls.md). Run `python3 tests/edit/controls.py --horus <horus> <work folder>` with `HORUS_READER` set: the reader must qualify (8 of 8 and 8 of 8). Put the numbers in the pull request. |
| Make speech with an existing speech workflow | The horus MCP server: `list_workflows`, `describe_workflow`, `generate_speech` ([`docs/mcp.md`](docs/mcp.md#generate_speech)). The result has the path of the audio file and its transcript. |
| Make music with an existing music workflow | The horus MCP server: `list_workflows`, `describe_workflow`, `generate_music` ([`docs/mcp.md`](docs/mcp.md#generate_music)). [`workflows/music-fast/README.md`](workflows/music-fast/README.md) and [`workflows/music-clear-voice/README.md`](workflows/music-clear-voice/README.md) show how to write the style, the theme and the lyrics. In the stack, get the FLAC file from `download_url` ([how](docs/mcp.md#the-download-route)). |
| Change `generate_music`, a music workflow or its limits | [ADR 0066](docs/adr/0066-the-kind-music-and-the-tool-generate-music.md) and [ADR 0067](docs/adr/0067-a-call-over-a-limit-stops-before-any-work.md). With the model files on the machine, also run `HORUS_MUSIC_REAL=1 go test -tags goal -count=1 -timeout 60m -run TestMusicByDescription -v ./goals/2026-12-25-generate-music`. |
| Make an image, speech or music, or edit an image, from a script, which has no agent | The 6 tool commands: `horus list-workflows`, `horus describe-workflow <workflow>`, `horus generate-image`, `horus generate-speech`, `horus edit-image` and `horus generate-music`. Each one prints the envelope of the MCP tool with the same name as one JSON document on the standard output, and its exit code is 0 only when `ok` is `true`. `-docker` calls horus in the stack ([the tool commands](docs/mcp.md#the-tool-commands)). A change of the arguments of one of these 6 tools also changes the flags of its command (`internal/cli/tools.go`). |
| A new style, a new model, a new workflow | [`docs/style-to-workflow.md`](docs/style-to-workflow.md) |
| `generate_image`, `generate_speech` or another horus tool fails | Read `error.code`, `error.action_by` and `error.next_step`. The codes: [`docs/mcp.md`](docs/mcp.md#error-codes) |
| A comfy MCP run fails while you build a workflow | [`docs/running-workflows.md`](docs/running-workflows.md) |
| Which model pairs with which | [`docs/models.md`](docs/models.md) |
| Why this model, and GPU traps | [`docs/why-flux3-klein.md`](docs/why-flux3-klein.md) |
| A term you must explain to the user | [`docs/concepts.md`](docs/concepts.md) |
| Change the job store, the broker or the worker (`internal/postgres`, `internal/brokertest`, `internal/worker`) | The spec [`docs/specs/2026-11-19-job-queue.md`](docs/specs/2026-11-19-job-queue.md), then [the worker](docs/mcp.md#the-worker) and [the Postgres tests](docs/mcp.md#the-postgres-tests) |
| Change the horus MCP server, its tools or its errors | [`docs/mcp.md`](docs/mcp.md), then run `go test ./...` and `tests/mcp_contract.py` |
| Change the speech worker (`internal/speechworker/worker.py`) | The docstring of `worker.py` gives the protocol. The Go tests use a fake worker, so also run `tests/speech/worker_real.py` with the real models, on the PC and in the container `horus-worker` (its ffmpeg is another version): its docstring gives both commands ([ADR 0022](docs/adr/0022-speech-runs-in-a-python-speech-worker.md)) |
| The flags of a `horus` command | `horus <command> -h` |
| Why horus does something in a specific way, or the history of a rule | The decision records: [`docs/adr/README.md`](docs/adr/README.md). Do not undo a decision without a new record. |
| Check a change before a pull request | `scripts/check.sh fast`, and `scripts/check.sh journey` for a change of code ([Before a pull request](#before-a-pull-request)) |
| Start feature work, or record a decision, a plan or a proof | [Feature work](#feature-work-one-place-for-each-record) below |
| Write or run the oracle of a goal row of a spec | [Goal suites](#goal-suites) below |
| The speech workflow `vi-speech`: its voices, text limits and tags | [`workflows/vi-speech/README.md`](workflows/vi-speech/README.md), then [`docs/specs/2026-11-20-text-to-speech.md`](docs/specs/2026-11-20-text-to-speech.md) |
| Offer a workflow to other agents | Add `workflows/<name>/manifest.json` ([fields](docs/mcp.md#add-a-workflow-to-the-server)) |

[`workflows/it-illustration`](workflows/it-illustration/README.md) is a general
text-to-image workflow. Its name does not mean a style. Its README tells you
how to write the subject.

**Two MCP servers.** The horus MCP server (`horus`, [`docs/mcp.md`](docs/mcp.md))
is the product. Every agent makes images, speech and music with it: it calls `list_workflows`,
`describe_workflow`, `generate_image`, `generate_speech` and `generate_music`, and never sees ComfyUI or the speech worker. The comfy MCP
server (`comfy-mcp`) is the low-level tool for work on this repo only: build,
check and debug a workflow. A user's agent never gets it: `horus register` adds only `horus`. When you change a workflow, keep its `manifest.json` true, because the
horus server shows it to every caller.

## Rules

Rules 1 to 4 and 8 are for the comfy MCP tools.

1. **Call `server_info` first**, before any other comfy MCP call.
2. **Call `validate_workflow` before every `run_workflow`.** Read `valid`. Also
   check that `converted_node_count` equals the node count of the graph. A stale
   UI export can check zero nodes and still report `valid: true`.
3. **Run async.** `run_workflow(wait=False)`, then `job(action="wait")`, then
   `fetch_outputs`. A cold model load can take longer than a blocking call allows.
4. **Never hand-edit `workflow.json`.** Use `list_workflow_slots` and
   `set_workflow_slot` on a copy in a scratch folder. Hand edits break the link
   table without an error.
5. **Never commit model files.** Record each model in `docs/models.md` and in the
   workflow's `models.json` with its byte size and SHA-256.
6. **A workflow is not done until it has run.** Validation is not proof. Run it,
   look at the image, then write the evidence in the workflow README.
7. **Save every prompt worth reusing** under `prompts/<family>/`. Prompts do not
   transfer between model families.
8. **Get node names from the live server** with the `nodes` tool. Do not trust
   your memory: node names change between ComfyUI versions.
9. **The user approves a new model** before you download it. Show the model, its
   license and its size first.
10. **Never put a token in a URL, a command line or a log.** Tokens live in `.env`.
11. **A workflow has no style.** horus sends the caller's subject to the model as
    written. Do not add a theme, a palette, a house style or style words to a
    `manifest.json`, a `workflow.json` default or the server. The caller owns the
    look. `tests/mcp_contract.py` fails when a workflow adds a style.

## Explaining to the user

Name the item, say what it does, and say what breaks if it is wrong. Good:
"The VAE must be `flux2-vae` because FLUX 3 uses the FLUX.2 latent space. A
different VAE decodes to coloured noise." Bad: "Configure the VAE."

## Design rules

1. **Simple.** Add no design pattern that hides no complexity.
2. **Deep modules.** A package hides its work behind a small interface.
3. **Pure functions first.** Code that does no input and no output gets no interface.
4. **Interfaces only at input and output.** The service declares the interface that it needs. A test gives it a fake.
5. **One direction.** A handler calls a service. A service calls an adapter through an interface. No call goes back.

`go test ./internal/archtest` enforces the direction, the OS boundary (OS-specific code lives only in `internal/platform` and `internal/backend`) and the token rule (only `internal/download` reads `HF_TOKEN`). The test has no allow list. Fix the code, not the test.

## Layout

```
README.md                         entry point for people: the install line, setup, uninstall
install.ps1, install.sh           the install scripts (the install line downloads them from main)
compose.yaml, docker/, .dockerignore    the stack: horus-db, horus-worker and horus-api, their health checks and their start order; docker/horus.Dockerfile is the image of horus-api and docker/horus-worker.Dockerfile is the image of horus-worker (Python, FFmpeg and the speech venv)
release-please-config.json        the release tool; .github/workflows/release.yml builds and uploads the 3 release assets
AGENTS.md                         this file
.claude/settings.json, .claude/hooks/    the Claude Code hooks: one refuses an edit of a frozen goal suite, one checks docs/adr after each Write or Edit
.claude/check.json                the two check commands for tools (fast and journey), and allowSkips: the tests that may skip in the journey tier
.claude/protected-paths           one glob for each line: the oracle files that a tool must not let an agent change
.mcp.json                         the two MCP servers of an agent in a clone: comfy-mcp and horus
ROADMAP.md                        what comes next
docs/                             setup, style-to-workflow, concepts, running, models, mcp
docs/adr/                         the decision records (ADRs): one file for one decision, README.md is the index
docs/specs/                       the spec of each piece of work: the ratified goal rows and the design
goals/<spec stem>/                the goal suite of one spec: one test function for each goal row (go test -tags goal)
goals/link_test.go                the link check: each suite has a spec, each goal row has a function, each ratchet has an entry in the baseline file of its suite
cmd/horus/                        wiring: main.go (the command table), wiring.go (creates the adapters and gives them to the services) and toolcall.go (the MCP client of the 6 tool commands)
internal/cli/                     handler: one file for each command group (flags in, text out)
internal/mcpserver/               handler: the 8 MCP tools, the envelope, the progress notifications, the readiness of the stack (the 4 checks) and the NOT_READY gate, /mcp over Streamable HTTP (http.go), the download route (files.go) and the upload route (uploads.go)
internal/webui/                   handler: the HTTP routes of horus api that are not MCP: the Horus UI (the page with go:embed, /api/summary, /api/events), /readyz and /livez; webui/uifixture holds the two fixtures of the page
internal/worker/                  handler: the loop of horus worker: the image slots and the speech slots (each speech slot has its own speech worker), the gate of ComfyUI, the heartbeat, the worker lock, the sweep, the deletion of old jobs
internal/generate/                service: make one image, edit one image by an instruction (edit.go), keep the input images that a caller uploads (input.go), the regions of an edit: the layout table and the words of two texts that differ (regions.go, pure), the check of the text of a result with the reader (textcheck.go), and make one song: the limits, the join of the texts and the check of the length (music.go), with the length of a FLAC file (flac.go, pure)
internal/speak/                   service: make one speech file (the checks of generate_speech and the plan of a speech job, the speech worker)
internal/provision/               service: set up a machine (backend, model files, comfy-mcp and `horus comfy-mcp`, register, the plan of `horus setup`, the plan of `horus uninstall`)
internal/doctor/                  service: the checks of `horus doctor`
internal/devtools/                service: new-workflow and sync-workflows
internal/jobs/                    service: the job queue: the moves of a job, the recipe of the idempotency key, submit and wait, the delivery loop of the worker, the host paths and the container paths of the shared folders (Paths); it declares Broker and Store
internal/comfy/                   adapter: the ComfyUI client: the REST routes, and the WebSocket that gives the step of a running job (comfy/comfytest is the fake ComfyUI for tests)
internal/download/                adapter: download with resume, size and SHA-256 check; the only code that reads HF_TOKEN
internal/modelfiles/              adapter: find, check and remove model files, extra_model_paths.yaml
internal/backend/                 adapter: Install, Start, Stop and Installed of a ComfyUI install (the Windows portable build; comfy-cli on macOS and Linux; backend/comfyclitest is the fake comfy for tests)
internal/postgres/                adapter: the job store and the Postgres broker (pgx); the schema horus in schema/*.sql, which Migrate applies; postgres/pgtest gives each test its own database
internal/textread/                adapter: the reader of the text of an image: start the agent program of the machine (claude -p), give it the crops, read its answer (ADR 0063)
internal/speechworker/            adapter: start the Python speech worker (worker.py, go:embed), send a request, read the answer, stop it; speechworker/fakeworker is the fake worker for tests
internal/catalog/, graph/, herr/, httpguard/, jobdata/, settings/, platform/, version/    base: manifests, graph conversion, error codes, the checks of a request to horus api (the Host header, the Origin header, the bearer token), the data of a job and the readiness report, settings, processes and OS facts, the program version
internal/speechsetup/             base: where the speech setup is (the speech folder: venv/, models/, worker.py) and which parts a speech workflow needs
internal/archtest/                the test of the design rules
internal/brokertest/              the contract suite of a broker and the store contract of a job store (each one passes its suite), the in-memory broker and the in-memory job store of the tests
scripts/                          check.sh (the check command: the fast tier and the journey tier), stack-contract.sh (the contract test on a test stack; the journey tier runs it), lint-public.py (a Python check before a pull request: private data, dead links, the ADR folder), frozen-suites.py (refuses a change to a frozen goal suite), pr-verify.py (fails a pull request whose body has no Verify section with Red, Green and Stub check), ratified-goals.py (fails a pull request that changes the ratified goal of a merged spec), build-release.sh (builds the 3 release assets)
tests/                            mcp_contract.py (the contract test of the MCP server, fake ComfyUI, no GPU), stack-sandbox.yaml (the workflows folder of a test stack), peak_load.py (the peak tool: many agents at once), workflow_parity.py, requirements.txt
tests/speech/                     the tests with the real speech models (not in CI): baseline.py, voices.py (measures each voice for voice_details of the manifest), worker_real.py (it runs only with HORUS_SPEECH_REAL=1), real_run.py and sentences.json (the real run of the goal suite), word_times.py (it measures the error of the field words of generate_speech)
tests/edit/                       the tools of the mechanical proof of edit_image (not in CI): make_fixture.py and fixture/ (the synthetic scanned spread, its regions, the two instructions and regions.json: the argument regions of its 8 kept texts), controls.json (8 texts with one changed character), pixels.py (the pixel numbers of an edit; --check compares them with the limits of the spec), crops.py, blind.py (the blind set of the reader), score.py (the numbers of a reader; --check tells if it qualifies), controls.py (the 16 controls through horus read-text)
tests/music/                      audio.py (the length and the mean volume of an audio file; --check compares them with the limits of the spec, --selftest runs its controls) and song/ (the style, the theme and the lyrics of the real run of the goal suite)
tests/quality/                    blind_pairs.py: the blind test of two sets of pictures by a person (not in CI). `make` writes the page with the pairs in a random order, `check` applies the rule of the spec to the answers, `selftest` runs its controls
workflows/embed.go                the go:embed line: the program holds each workflow folder (add a new folder there)
workflows/<name>/                 an image workflow: manifest.json, workflow.json, models.json, README.md, examples/
workflows/image-edit/             the image-edit workflow (kind image-edit): the same files as an image workflow; its graph takes an input image
workflows/music-fast/, workflows/music-clear-voice/    the music workflows (kind music): the same files as an image workflow; examples/ holds short audio files
workflows/vi-speech/              the speech workflow (kind speech): manifest.json, models.json, README.md, examples/ (two example audio files). No graph
workflows/_template/README.md     template for a new workflow README
prompts/<family>/<name>.md        one saved prompt each, with its result
```

## Before a pull request

horus has one check command with two tiers ([ADR 0058](docs/adr/0058-one-check-command-with-a-fast-tier-and-a-journey-tier.md)).
Exit code 0 means pass. The last line is `CHECK PASS <tier> <n>s` or
`CHECK FAIL <tier> <step>: <first failing line>`.

| Tier | Command | What it runs | It needs |
|---|---|---|---|
| fast | `scripts/check.sh fast` | `scripts/lint-public.py` (this repo is public), `gofmt -l .`, `go vet` (also each goal suite) and `go test ./...` | Go and Python 3 |
| journey | `scripts/check.sh journey` | A throwaway Postgres 18.6 container, each Go test with `HORUS_TEST_DATABASE_URL` ([the Postgres tests](docs/mcp.md#the-postgres-tests)), then `scripts/stack-contract.sh`: the contract test on a test stack, over stdio and over HTTP | Also Docker with compose. It builds the two images of the stack, so the first run takes minutes |

- **Each pull request:** run `scripts/check.sh fast`.
- **A change to `cmd/horus/`, `internal/`, `compose.yaml`, `docker/`, `tests/` or `scripts/`:** also run `scripts/check.sh journey`.
- **A skipped test is not a pass.** Each tier prints `SKIP <name>: <reason>`
  for a skipped test. In the journey tier a skip fails the tier, unless
  `allowSkips` of `.claude/check.json` names the test. That list is only for
  a test that needs the GPU machine or a paid service.
- **Do not change `scripts/check.sh`, `scripts/pr-verify.py` or a
  `baseline.json` to make a check pass.** `.claude/protected-paths` names
  them. Propose the change to the owner with the measurement.

A change to `cmd/horus/`, `internal/` or a `manifest.json` also
needs `tests/mcp_contract.py` to end with all checks passed. A change to
`compose.yaml`, `docker/` or the readiness also needs
`go test -tags goal -count=1 -run "TestStackStartsTogether|TestReadyWhenFourUp" -v ./goals/2026-11-19-job-queue`
with Docker Desktop running ([how](docs/mcp.md#the-stack-and-its-readiness)). The test tools need
Python 3.12 with `pip install -r tests/requirements.txt` ([how](docs/mcp.md#test-the-server)).

## Feature work: one place for each record

| Record | Its one place |
|---|---|
| A decision that later work must follow | An Architecture Decision Record (ADR): one short file in `docs/adr/`, added in the pull request of the work that it decides ([rules](docs/adr/README.md#rules)) |
| The goal of a phase: the terms, the ratified goal rows, the design, the standing rules | A spec, `docs/specs/<date>-<topic>.md`, merged before the issues. It has no task list and no decision table: it links the ADRs |
| The oracle of each goal row | A goal suite, `goals/<spec stem>/`, added in the pull request of the spec ([rules](#goal-suites)) |
| The plan: the tasks, their order and the Verify block of each task | GitHub issues: the epic and one issue for each task |
| The proof of a task: Red, Green and Stub check with the literal output | The `## Verify` section of the pull request that closes the task |
| A decision of one task (a design gap, a standing rule) | A `## Decisions` section in the body of that pull request |

- **Write no plan file and no evidence log.** With the epic-loop skill, write
  each task body to a file in a scratch folder and give it to `epic.mjs create`
  as `"body"`. The manifest has no `plan` and no `evidence` entry. Run
  `epic.mjs check <task>` without `--evidence`.
- **A task that changes behaviour also changes the docs for that behaviour**, in
  the same pull request. Make a docs-only task only for a document with no code
  change, for example a page in `docs/`.
- **Work that fits in one pull request needs no spec and no epic.** Its pull
  request still has a `## Verify` section. When the owner ratifies goal rows
  for such work, rule 8 of the goal suites applies.
- **Each pull request has a `## Verify` section that names Red, Green and Stub
  check**, each as a list item, a bold label or a `###` heading. For a change
  with no code to fail, Red is "not applicable" and the reason. The CI job
  `pr-verify` (`scripts/pr-verify.py`) fails a pull request without the three
  parts. It does not check a pull request of release-please.
- **A ratchet is only for work that changes what exists**: a refactor, a
  migration, a clean-up, a performance improvement. A ratchet is a number that
  the code of today has, and that can get worse while the tests still pass.
  Examples: the seconds for the same prompt on the same workflow, the length of
  an allow list. The `## Verify` section of such work has a fourth part,
  **Ratchet**: the committed command, the number before and after from that
  command with the same input, and the change in percent
  ("400 s → 250 s, 37.5 % less"). Work that adds behaviour writes
  `Ratchet: none (new behaviour)`. Never use a count of test cases, of files or
  of goal rows that pass as a ratchet.

## Goal suites

A goal suite holds the oracle of each goal row of one spec. `go test` runs it.
[`goals/2026-11-18-goal-suites`](goals/2026-11-18-goal-suites/suite_test.go)
is an example.

1. **A spec with a `## Ratified goal` table has a suite**, the folder
   `goals/<spec stem>/`, added in the pull request of the spec. The spec stem
   is the file name of the spec without `.md`.
2. **One test function for each row.** The row `same-behaviour` is
   `TestSameBehaviour`. Each file starts with `//go:build goal`.
3. **A row that is not built yet fails**: `t.Fatal("not built: <what is missing>")`.
   A part that needs the GPU machine calls `t.Skip` and says what it needs.
4. **A suite tests horus from the outside.** It imports only the Go standard
   library. It starts programs (`horus`, `go test -run`, `gh`, the Python
   tests) and reads files.
5. **Run only the suite of your spec**:
   `go test -tags goal -v ./goals/<spec stem>`. Put the output in the
   `## Verify` section, with the line `Goal rows pass: k of N` before and
   after. The number k is the count of `--- PASS` lines, and it can only rise.
   This line is the progress of the work. It is not a ratchet, and no issue
   gives its numbers before the run.
6. **The last pull request of the work** shows each row as PASS and adds the
   block `> **Record of a finished phase.**` to the spec, as its last change.
   The suite is then frozen. The body of that pull request starts with the
   result table for the owner, one line for each goal row, with these columns:
   the goal row, what the user sees, what the oracle ran on (the real stack or
   a fake), the stub that the row function failed on, and the ratchet (before
   and after, or `none`). The table fits one screen, and the run output comes
   after it.
7. **Never edit a frozen suite.** A change to a finished feature gets a new
   spec and a new suite.
8. **Work that fits in one pull request** gets a suite only when the owner
   ratifies goal rows for it. Then the pull request also adds a short spec
   with the goal table.
9. **The cell `Ratchet` of a goal row is `none (new behaviour)`, or it names a
   number of the code of today.** A row has a ratchet only when it changes what
   exists ([Feature work](#feature-work-one-place-for-each-record)). Then
   `goals/<spec stem>/baseline.json` has an entry with the name of the row:
   `command` (the committed command that prints the number), `unit`, `better`
   (`lower` or `higher`), `before` and `runs`. `before` is `null` in the pull
   request of the spec. The first task runs the command on `main` before the
   build, `runs` times, and writes the number. The row function runs the same
   command and fails while `before` is `null`, and when the new number is not
   better than `before`. When CI can run the command, a test of `go test ./...`
   or a CI step keeps the number after the phase.
10. **Only the owner changes the section `## Ratified goal` of a merged spec.**
    When a measurement shows that a row or a threshold is wrong, write the
    measurement and the row that you propose in an issue, and wait for the
    owner. The owner adds the label `owner-ratified` to the pull request that
    changes the section. Never add that label yourself.

`go test ./goals` checks rules 1, 2 and 4 and the baseline entry of rule 9 on
each pull request, and CI compiles each suite with
`go vet -tags goal ./goals/...`. For rule 7, a hook refuses a Write or an Edit
of a file of a frozen suite, and the CI step `scripts/frozen-suites.py --base`
fails a pull request that changes one. For rule 10, the CI job
`ratified-goals` (`scripts/ratified-goals.py --base`) fails a pull request
that changes the section without the label.

## Pages that agents read

These rules are for `AGENTS.md`, each README and each page in `docs/` that
tells an agent what to do.

1. **Give only the rule of today.** Write the page as if the rule was always
   there. Do not write what the rule was before, when it changed, or which
   record made it. An agent follows what a page says, so a line about the old
   way can send it to the old way. The history of a rule goes in its ADR.
2. **Put a check in a hook, not in a sentence.** If an agent must run a command
   after it changes a file, add a hook in `.claude/settings.json` that runs the
   command. Give the script a flag for that one part, as
   `scripts/lint-public.py --adr` does. CI stays the gate, because a hook does
   not run for a file that a shell command writes, and it does not run in each
   agent program.

## Pull request titles and merges

The title of a pull request follows the Conventional Commits format:
`<type>(<scope>): <subject>`, for example `feat(backend): add the Windows
portable backend (#62)`. The types are `feat`, `fix`, `docs`, `refactor`,
`test`, `chore`, `ci`, `build` and `perf`. The scope is optional. Put `!` before
the colon when the change breaks a caller. The CI job `pr-title` checks the
title.

Merge a pull request with squash (`gh pr merge <n> --squash`). The title then
becomes the one commit on `main`. The release tool (release-please) reads those
commits. Versions stay `0.x`, and before 1.0 a `feat` and a `fix` both raise
the patch version (`bump-patch-for-minor-pre-major`). A breaking change (`!`)
raises the minor version (`bump-minor-pre-major`). The other types make no
release. The commits inside a branch can have any subject.
