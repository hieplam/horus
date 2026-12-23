# Spec: edit_image, edit an image by instruction

Date: 2026-12-23 (the ratification). The task:
[issue #365](https://github.com/hieplam/horus/issues/365). The owner ratified
the 6 goal rows in the session of the issue, on 2026-12-22 and 2026-12-23.

> **Record of a finished phase.** The 6 goal rows passed on 2026-12-23, on
> Linux with a Radeon AI PRO R9700 (32 GB of VRAM), ComfyUI 0.44.0, and the
> reader `claude -p` with Claude Sonnet 5.6, on the branch of the pull request
> of part 3: `Goal rows pass: 6 of 6`, in 581 s. The edit of the fixture took
> 219 s, and with the 8 regions 252 s with the read of the result. The reader
> qualified on the 16 controls: 8 of 8 and 8 of 8. Three readings of the same
> result with regions gave 1, 0 and 0 words of 44 that differ: the model drew
> `năm` with a pointed mark, and the reader named it one time of three. So a
> reading can miss a mark that differs by its shape only. A change of the
> text of a region to another text is not built: 2 runs kept the text of the
> input image. In the stack, `text_check` is `null`: a container has no
> reader.

## What this work delivers

Before this work, horus makes an image from text and speech from text. No tool
takes an image.

After this work, an agent calls `edit_image` with one image and an instruction,
and gets one PNG. The first use is to clean a scanned or photographed page
before other work: remove the fold, the edges, the glare and the printed text
that is not part of the picture, and keep the text that is.

1. A workflow of the new kind `image-edit`, with the 3 model files of
   `it-illustration` and the default of 4.0 megapixels
   ([ADR 0060](../adr/0060-the-kind-image-edit-and-the-tool-edit-image.md)).
2. One way for an image to get in, also for a later `generate_video`: an
   upload id, a job id, or a file path on the direct path
   ([ADR 0061](../adr/0061-an-input-image-is-an-upload-id-a-file-path-or-a-job-id.md)).
3. Regions with text: the caller names the boxes whose text must be right
   ([ADR 0062](../adr/0062-the-caller-gives-regions-with-text-and-horus-adds-only-the-layout-table.md)).
4. A check after the edit: horus reads each region of the result and names
   the words that differ
   ([ADR 0063](../adr/0063-a-vision-model-reads-the-text-back-behind-controls.md)).

Out of scope: a change of the language of the text in the picture. The
regions keep it possible. On 2026-12-22, 2 runs with a new text in a row of
the table kept the text of the input image.

## Terms

- **Instruction:** the caption of the wanted result, with the edit in it. The
  caller writes all of it.
- **Region:** a box of the input image, in pixels, and the text that the
  result must show in it.
- **Layout table:** the JSON list at the end of a FLUX 3 prompt that gives a
  box and a description to each `<obj_N>`.
- **Reader:** the agent program of the machine that reads text from a crop
  (ADR 0063).
- **Fixture:** `tests/edit/fixture/fixture.jpg`, a synthetic scanned spread
  that `tests/edit/make_fixture.py` draws. `fixture.json` holds each region:
  its box, its kind (`keep`, `remove`, `fold`, `edge`) and its text. It is the
  source of each expected value of this spec.
- **Control:** a crop of the fixture with a known text. 8 controls hold the
  text of the fixture. 8 controls hold one changed character each
  (`tests/edit/controls.json`).
- **Harbour spread:** a private scan of the owner, used by name only. Its
  files are not in this repo.

## Ratified goal (owner, 2026-12-23)

| Row | What the caller sees | Oracle | The stub that must fail | Ratchet |
|---|---|---|---|---|
| `edit-by-instruction` | `edit_image` with an image and an instruction returns a PNG of the edit, with the aspect ratio of the input, at 4.0 megapixels by default | `horus edit-image` on the fixture with the real GPU, then `tests/edit/pixels.py` on the PNG against the limits of "The limits of the pixel check" | a tool that returns the input image; a tool that returns a blank image | none (new behaviour) |
| `image-gets-in` | The image gets in as an upload id (in the stack and at the LAN address), as a job id, and as a file path on the direct path | the contract test on a test stack and on the direct path: for each form, the fake ComfyUI gets a file with the SHA-256 of the bytes that the caller sent | a tool that ignores `image`; a tool that loads one fixed file | none (new behaviour) |
| `wrong-kind-names-the-tool` | A workflow of another kind gets `INVALID_ARGUMENT`, and `next_step` names the right tool, for `edit_image` and for `generate_image` | 2 MCP calls, and the fields `error.code` and `error.next_step` | a tool with no check of the kind | none (new behaviour) |
| `region-text-drawn` | For each region, the result shows the text of the region in its box | the prompt that the fake ComfyUI gets is the instruction, one space and the layout table of the regions; then one real run that the reader reads one time, and the owner looks at the sheet of crops | a tool that drops `regions` | none (new behaviour) |
| `text-check-names-the-words` | With regions, the result names for each region the text that the reader read and the pairs of words that differ. horus gives no verdict | the property test of the compare function; the tool with a fake reader that changes one word; the 16 controls with the real reader | a check that always answers "no word differs"; a reader that corrects a wrong word | none (new behaviour) |
| `instruction-as-written` | horus sends the instruction as written, and `describe_workflow` gives the default of 4.0 megapixels and says that the model draws kept text again | `tests/mcp_contract.py`: the prompt of a call with no regions is the instruction, byte for byte; the manifest has the default and the limit text | a tool that adds a word; a manifest with no limits | none (new behaviour) |

## The proof is mechanical

Each number below comes from a committed command on a committed file. No step
asks a person or a model if a result "looks right", but one: the owner looks
at the sheet of `region-text-drawn`, by the owner's decision of 2026-12-23.

1. **The truth is made, not read.** `tests/edit/make_fixture.py` draws the
   fixture from a list of texts and writes the box of each text. So the
   expected text of a region is the text that the script drew.
2. **Pixels need no reader.** `tests/edit/pixels.py <fixture.json> <png>`
   prints the share of dark pixels of each text region, the drop of the
   brightness in the fold, and the step of the brightness at an edge.
3. **One pure function compares two texts** (ADR 0063). Its property test
   holds: a text against itself gives no pair; one changed word gives that
   pair and no other; the forms NFC and NFD of one text give no pair.
4. **The reader is measured before it is trusted.** `tests/edit/blind.py`
   copies the crops to names with no meaning, in an order from a fixed seed.
   The reader sees only those files. `tests/edit/score.py` gives two numbers
   for the controls: the known texts that the reader wrote exactly, of 8, and
   the changed words that it named and only those, of 8. A reader passes with
   8 of 8 and 8 of 8. With less, the real run is invalid.
5. **A fake reader proves the wiring.** In `go test ./...`, a fake reader
   returns a text with one changed word, and the result of the tool must name
   that word.

### Measured (2026-12-22 and 2026-12-23, Linux PC, AMD GPU with 32 GB VRAM, ComfyUI 0.44.0)

Each edit ran at 4.0 megapixels, 16 steps: 230 to 245 s, output 3024x1376.

| Number of `pixels.py` on the fixture | Input | 5 edits |
|---|---|---|
| Dark pixels of the 2 `remove` regions | 8.66 % and 13.87 % | 0.00 % each |
| Dark pixels of the 8 `keep` regions | 6.81 % to 14.65 % | 10.04 % to 16.50 % |
| Drop of the brightness in the fold | 77.7 | -6.2 to -5.3 |
| Step of the brightness at the right edge | 98.9 | 0.0 to 0.1 |
| Width divided by height | 2.2000 | 2.1977 |

| Reader on the 16 controls | Known text exact | Changed word named, and only it |
|---|---|---|
| Claude Sonnet 5.6 | 8 of 8 | 8 of 8 |
| Claude Haiku 5.5 | 8 of 8 | 5 of 8 |

| Words of the kept text that differ, read one time by Sonnet | Fixture (44 words) | Harbour spread (75 words) |
|---|---|---|
| The input | 0 | 0 |
| Edit with no layout table | 2 (the text is right, 2 line ends left their box) | 13 |
| Edit with the layout table | 0 | 2 |

The owner looked at the sheet of the harbour spread on 2026-12-23 and
accepted the edit with the layout table.

### The limits of the pixel check

Each limit is `assumed`: it stands between the number of the input and the
number of the edits above, and no other source gives it.

| Check of `edit-by-instruction` | Pass | Fail |
|---|---|---|
| Dark pixels of a `remove` region | `1.00 % -> pass, assumed` | `1.01 % -> fail, assumed` |
| Dark pixels of a `keep` region | `3.00 % -> pass, assumed` | `2.99 % -> fail, assumed` |
| Drop of the brightness in the fold | `15.0 -> pass, assumed` | `15.1 -> fail, assumed` |
| Step of the brightness at the right edge | `15.0 -> pass, assumed` | `15.1 -> fail, assumed` |
| Aspect ratio against the input | `0.50 % away -> pass, assumed` | `0.51 % away -> fail, assumed` |
| Pixels against 4.0 x 1024 x 1024 | `2.0 % away -> pass, assumed` | `2.1 % away -> fail, assumed` |

The left edge of the fixture is not checked: its strip has the brightness of
the sky next to it (a step of 3.9 in the input).

For `region-text-drawn` on the fixture, the reader finds at most 2 of the 44
words that differ: `2 of 44 -> pass, assumed`, `3 of 44 -> fail, assumed`.

## The design

- **The graph** has 10 nodes of ComfyUI 0.44.0 and no custom node:
  `UNETLoader`, `CLIPLoader` (type `flux3`), `VAELoader`, `LoadImage`,
  `CLIPTextEncode`, `ConditioningZeroOut`, `ReferenceMultiLatent` (resolution
  `resize`, megapixels), `KSampler` (16 steps, CFG 1, `euler`, `simple`),
  `VAEDecode` and `SaveImage`.
- **The layout table** is text. A row is
  `{"id": "obj_N", "bbox": [ymin, xmin, ymax, xmax], "desc": "..."}` on a grid
  of 0 to 1000, as the ComfyUI node `Flux3LayoutPrompt` writes it. horus
  builds it in Go.
- **The reader** is `claude -p` with the model `sonnet` and only the tool
  `Read`. horus writes the crops to a folder of its own and gives the reader
  their paths.
- **The tool command** is `horus edit-image`, with one flag for each argument.
- **The saved prompt** "clean a scanned page" is in `prompts/flux3-klein/`. It
  states 4.0 megapixels.

## The order of the work

Three pull requests, each one alone on `main`:

1. The kind, the tool on the direct path with a file path, the tool command,
   the workflow folder and the saved prompt: `edit-by-instruction`,
   `wrong-kind-names-the-tool` and `instruction-as-written`.
2. The upload route, the job id and the stack: `image-gets-in`.
3. The regions, the reader and the check: `region-text-drawn` and
   `text-check-names-the-words`.

**Done** means:

1. Each row passes from `go test -tags goal -count=1 -timeout 60m -v ./goals/2026-12-22-edit-image`.
2. `scripts/check.sh fast` and `scripts/check.sh journey` end with `CHECK PASS`.
3. The owner looked at the result of the harbour spread next to its scan.
