# Spec: generate_music, make music from a description and lyrics

Date: 2026-12-25 (the ratification). The task:
[issue #378](https://github.com/hieplam/horus/issues/378). The owner ratified
the 7 goal rows in the session of the issue, on 2026-12-25.

> **Record of a finished phase.** The 7 goal rows passed on 2026-12-25, on
> Linux with an AMD GPU (32 GB of VRAM) and ComfyUI 0.50.0, on the branch of
> the pull request of part 3: `Goal rows pass: 7 of 7`, in 378 s. The real
> song of 60 seconds took 35 s with `music-fast` (60.00 s, -15.6 dB) and 88 s
> with `music-clear-voice` (59.99 s, -17.0 dB). The rows of the stack ran on
> a test stack in Docker with a fake ComfyUI: no real song ran in the stack.
> There, the count of requests of a refused call leaves out
> `GET /system_stats`, which is the readiness check of each call. MiniMax
> Music 3 can still give a broken file of the full length:
> [issue #381](https://github.com/hieplam/horus/issues/381).

## What this work delivers

Before this work, horus makes an image, edits an image and makes speech. No
tool makes music.

After this work, an agent calls `generate_music` with a style, a theme and
lyrics, and gets one audio file. The agent does not need to know a model.

1. A workflow of the new kind `music`, the tool `generate_music` and the
   command `horus generate-music`
   ([ADR 0066](../adr/0066-the-kind-music-and-the-tool-generate-music.md)).
2. Two music workflows. `music-fast` gives a song in less than a minute, and
   its music drives harder. `music-clear-voice` sings the words more clearly
   and takes minutes.
3. A check of the result: a file that is much shorter than the request is an
   error, not a result.
4. One rule for each tool of horus: a call over a limit stops before any work,
   and the caller gets the error in the envelope
   ([ADR 0067](../adr/0067-a-call-over-a-limit-stops-before-any-work.md)).

Out of scope:

- A reference song as an input:
  [issue #377](https://github.com/hieplam/horus/issues/377).
- A check that the voice is not covered by the music. It needs a measurement
  and a limit of the owner.
- A verdict on the music. The caller listens and judges.

## Terms

- **Style:** the caller's words for the sound: the genre, the instruments, the
  voice, the tempo.
- **Theme:** the caller's words for the mood and the story, for example
  "gothic and frightening" or "strong and heroic, a march of the First World
  War".
- **Lyrics:** the words of the song, with section tags such as `[Verse]` and
  `[Chorus]`. Empty lyrics give music with no voice.
- **Refusal:** an answer with `ok: false` and `error.code`
  `INVALID_ARGUMENT` for a call that horus does not run.
- **Work:** a request to ComfyUI, a row in the table of jobs, or a new file in
  the output folder.

## Ratified goal (owner, 2026-12-25)

| Row | What the caller sees | Oracle | The stub that must fail | Ratchet |
|---|---|---|---|---|
| `music-by-description` | `generate_music` with a style, a theme, lyrics and 60 seconds returns one audio file of that length, with each of the 2 workflows | `horus generate-music` on the GPU machine, then `tests/music/audio.py --check` on the file: its length and its mean volume against "The limits of the audio check" | a tool that returns a silent file; a tool that returns a file of 2 seconds | none (new behaviour) |
| `short-file-is-an-error` | A file shorter than 80 % of the request is not a result: `ok` is `false`, and the error says to call again | the tool with a fake ComfyUI that gives a file of 2 seconds for a request of 60 | a tool that returns the short file with `ok: true` | none (new behaviour) |
| `text-as-written` | horus sends the style, the theme and the lyrics as written, and no workflow has a style of its own | `tests/mcp_contract.py`: the inputs that the fake ComfyUI gets hold the three texts byte for byte, and no other style word | a tool that adds a word; a tool that drops the theme | none (new behaviour) |
| `refusal-stops-before-work` | Each row of "What generate_music refuses" gives `INVALID_ARGUMENT` with the field, the value and the limit. horus does no work for the call | for each row, one MCP call against a fake ComfyUI that counts its requests: the count stays 0 and the output folder has no new file. In the stack, the table of jobs has no new row | a tool that cuts 480 seconds to 300 and runs; a tool that checks after the run; a tool that ignores an unknown argument | none (new behaviour) |
| `music-in-the-stack` | In the stack, the job goes through the queue, and `download_url` gives the audio file with its content type | the contract test on a test stack | a tool that works only on the direct path | none (new behaviour) |
| `describe-says-how-to-write` | `describe_workflow` of a music workflow gives the rules and the examples for the style, the theme and the lyrics, the languages, each limit and the measured time | `tests/mcp_contract.py` on the manifest of each music workflow | a manifest with no rules; a manifest with no limits | none (new behaviour) |
| `each-tool-refuses-in-the-envelope` | For each tool of horus: an argument that the tool does not have, a value of a wrong type, a missing required argument and an `idempotency_key` over its length give the envelope with `INVALID_ARGUMENT`, and horus does no work | one MCP call for each tool and each case, against a fake ComfyUI that counts its requests | a server that ignores an unknown argument; a server that answers a wrong type with a text and no envelope | none (new behaviour) |

## What generate_music refuses

horus checks each argument before any work. It never changes a value to make
it fit: a request of 480 seconds is not cut to 300.

| Argument | Limit | A call that is refused |
|---|---|---|
| `workflow` | A name of `list_workflows`, of the kind `music` | `it-illustration`: the error names `generate_image` |
| `style` | Required. Characters from `style.min_chars` to `style.max_chars` | an empty style |
| `theme` | Optional. At most `theme.max_chars` characters | a theme of 5,000 characters |
| `lyrics` | Optional. At most `lyrics.max_chars` characters | lyrics of 20,000 characters |
| `duration_seconds` | From `output.min_seconds` to `output.max_seconds`. The most of each workflow is 300 | 480 |
| `language` | One of `languages` | `xx` |
| `bpm` | Optional. An integer from `bpm.min` to `bpm.max` | 900 |
| `key` | Optional. One of `keys` | `H minor` |
| `seed` | An integer from 0 to 2^64-1 | -1 |
| an argument that the tool does not have | Refused. The error names the arguments of the tool | `duration: 120` |
| a value of a wrong type, a missing required argument | Refused | `duration_seconds: "two minutes"` |

Each name with a dot is a field of the manifest of the workflow, so
`describe_workflow` shows the number. The first pull request of the tool
measures each number and writes it.

A refusal has:

- `error.code`: `INVALID_ARGUMENT`, and `error.action_by`: `caller`.
- `error.message`: the argument, the value that came and the limit.
- `error.details`: `field`, `got`, and `min` and `max`, or `allowed`.
- `error.next_step`: what to change, then to call the tool again.

## The proof is mechanical

Each number below comes from a committed command. No step asks a person or a
model if a song "sounds right".

1. **The length needs no listener.** `tests/music/audio.py <file>` prints the
   length in seconds and the mean volume in dB of an audio file, with
   `ffprobe` and `ffmpeg`. `--check <seconds>` compares them with the limits
   below.
2. **A fake ComfyUI counts.** In `go test ./...` and in
   `tests/mcp_contract.py`, the fake ComfyUI counts each request. A refusal
   is proved by a count of 0, not by the text of the error alone.
3. **A short file is made, not waited for.** The fake ComfyUI gives a file of
   2 seconds, so the row `short-file-is-an-error` needs no GPU.
4. **No test runs a song of 300 seconds.** The limit is tested by its
   refusal: 301 seconds is refused, and 300 seconds passes the check of the
   arguments against the fake ComfyUI.

### Measured (2026-12-25, Linux PC, AMD GPU with 32 GB VRAM, ComfyUI 0.50.0)

Each song had Vietnamese lyrics and a request of 90 seconds. The same lyrics
and the same seed went to both models.

| | ACE-Step 1.5 Turbo (`music-fast`) | MiniMax Music 3, int8 (`music-clear-voice`) |
|---|---|---|
| Files of 6 with the full length | 6 | 2 |
| Length of a file with the full length | 90.0 s | 84.7 s and 89.9 s |
| Length of the other files | none | 2.3 s, 18.4 s, 31.5 s and 43.1 s |
| Time for one song | 21 to 23 s, 45 s with the load of the model | 8.4 to 9.5 minutes for a song of full length |
| Mean volume of a file with the full length | -14.0 dB | -17.5 dB and -16.4 dB |

MiniMax Music 3 ended 4 of 6 songs early. The log of ComfyUI has no error:
the planning stage of the model ends by itself, and the file is as long as
the plan. The length of the request is an upper limit for this model. The
cause is not known. The first pull request of the tool measures it. If
`music-clear-voice` cannot give a full song often enough, the owner decides
if it ships.

### The limits of the audio check

Each limit is `assumed`: it stands between the numbers of the good files and
the numbers of the broken files above, and no other source gives it.

| Check | Pass | Fail |
|---|---|---|
| Length against the request, the lower limit | `80.0 % -> pass, assumed` | `79.9 % -> fail, assumed` |
| Length against the request, the upper limit | `105.0 % -> pass, assumed` | `105.1 % -> fail, assumed` |
| Mean volume, the lower limit | `-30.0 dB -> pass, assumed` | `-30.1 dB -> fail, assumed` |
| Mean volume, the upper limit | `-6.0 dB -> pass, assumed` | `-5.9 dB -> fail, assumed` |

horus itself checks only the lower limit of the length. The volume is a check
of the oracle, because it needs `ffmpeg`, and an install for images has none.

## The design

- **The tool** is `generate_music(workflow, style, theme, lyrics,
  duration_seconds, language, bpm, key, seed, idempotency_key)`.
- **The graphs** come from the ComfyUI templates `audio_ace_step_1_5_checkpoint`
  and `audio_minimax_music_3`. Each one has only nodes of ComfyUI 0.50.0. The
  committed graph has empty texts: no style, no theme and no lyrics.
- **The texts go in as written.** `music-fast` has one input for the style
  text and inputs for the BPM, the key and the language. `music-clear-voice`
  has one caption of three paragraphs. The manifest names the input of each
  text. horus joins the texts of the caller with the fixed labels of the
  model, and adds no other word.
- **The result is one FLAC file.** horus reads its length from the header of
  the file, in Go, with no other program. The result has `duration_seconds`
  and `requested_seconds`.
- **A short file** gives `GENERATION_FAILED` with `action_by: retry`. The
  details have the length that came and the length of the request. horus keeps
  no short file as a result.
- **A music job** runs in an image slot of the worker, because it uses ComfyUI.
- **The model files** are in `models.json` of each workflow and in
  `docs/models.md`: one file of 10,025,478,736 bytes for `music-fast`, and 3
  files of 11,915,469,696 bytes for `music-clear-voice`. Both models have the
  license Apache-2.0.
- **The other tools.** The server refuses an argument that a tool does not
  have, and answers a wrong type or a missing argument with the envelope.
  `idempotency_key` has a limit of its length.

## The order of the work

Three pull requests, each one alone on `main`:

1. The rule of each tool: `each-tool-refuses-in-the-envelope`.
2. The kind, the tool on the direct path, the tool command, the two workflow
   folders, the check of the length and the audio script:
   `music-by-description`, `short-file-is-an-error`, `text-as-written`,
   `refusal-stops-before-work` on the direct path and
   `describe-says-how-to-write`.
3. The queue, the worker and the download route: `music-in-the-stack`, and
   `refusal-stops-before-work` in the stack.

**Done** means:

1. Each row passes from `go test -tags goal -count=1 -timeout 60m -v ./goals/2026-12-25-generate-music`.
2. `scripts/check.sh fast` and `scripts/check.sh journey` end with `CHECK PASS`.
