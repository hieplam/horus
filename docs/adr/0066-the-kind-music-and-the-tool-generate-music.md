# 0066. The kind `music` has the tool `generate_music`

- **Status:** Accepted
- **Date:** 2026-12-25
- **Deciders:** the owner, in the session of issue #378

## Context

The spec: [`2026-12-25-generate-music.md`](../specs/2026-12-25-generate-music.md).

- [ADR 0023](0023-a-workflow-has-a-kind-and-each-kind-has-its-tool.md): a new
  kind adds one value of `kind` and one tool.
- ComfyUI 0.50.0 runs two music models with its own nodes: ACE-Step 1.5 Turbo
  and MiniMax Music 3. Both have the license Apache-2.0.
- Measured on 2026-12-25 with Vietnamese lyrics: ACE-Step makes a song of 90
  seconds in 21 to 23 seconds. MiniMax Music 3 takes 8 to 10 minutes. The owner
  heard both: the music of ACE-Step drives harder, and the voice of MiniMax
  Music 3 is clearer.
- The two models take their text in different forms: one style text with
  fields for the BPM and the key, or one caption of three paragraphs.
- The owner wants a caller that does not need to know a model.

## Decision

- `manifest.json` has a fourth value of `kind`: `music`.
- The tool of the kind is `generate_music(workflow, style, theme, lyrics,
  duration_seconds, language, bpm, key, seed, idempotency_key)`. It returns one
  FLAC file. The script command is `horus generate-music`.
- The name of a music workflow says what it is good for, not which model it
  uses: `music-fast` and `music-clear-voice`.
- `style` and `theme` are two arguments. The caller writes both. horus puts
  them into the inputs of the model as written, with the fixed labels that the
  model needs, and adds no other word.
- Empty lyrics give music with no voice.
- The longest song is 300 seconds.
- horus checks the length of the result. A file shorter than 80 % of the
  request is `GENERATION_FAILED` with `action_by: retry`. horus gives no
  verdict on the music.
- The caller gives no reference song. A caller that wants the sound of a band
  describes the sound.

## Consequences

- `horus register` does not change: an agent that has horus has
  `generate_music`.
- An agent chooses between the two workflows by `summary`, `good_for` and
  `typical_seconds` of `list_workflows`.
- Code that reads a manifest reads `kind` first. A `music` manifest has
  `style`, `theme` and `lyrics` in place of `subject`, and `output` has
  seconds in place of a width and a height.
- A music job runs in an image slot of the worker, because it uses ComfyUI.
- The server has 8 tools. A frozen suite that checks "the 7 tools" has a
  check that becomes false.
- A third music model needs only a workflow folder, when its inputs fit the
  arguments of the tool.
- To reverse this decision, remove the kind, the tool and the two workflow
  folders. The model files of the two workflows are used by nothing else.
