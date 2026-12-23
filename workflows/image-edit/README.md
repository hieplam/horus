# image-edit

An image and an instruction in, an image out. The model is FLUX 3 Image Klein
(int8 build) running in ComfyUI, with the 3 model files of
[`it-illustration`](../it-illustration/README.md). The tool is `edit_image`.

The workflow has no style. horus sends the instruction to the model exactly as
written. The result has the aspect ratio of the input, and `megapixels` gives
its size. The default is 4.0 megapixels.

| Input | Result |
|---|---|
| ![a synthetic scanned spread with a fold, edge strips, glare and story text](examples/scanned-spread.jpg) | ![the same picture, clean](examples/scanned-spread-clean.png) |

The input is the fixture of [`tests/edit`](../../tests/edit/make_fixture.py):
a picture that a script draws, with the faults of a scanned page. The
instruction is in
[`prompts/flux3-klein/clean-scanned-page.md`](../../prompts/flux3-klein/clean-scanned-page.md).

Files in this folder:

| File | What it is |
|---|---|
| `manifest.json` | The public contract for the horus MCP server: summary, megapixels, instruction rules, and the graph inputs that horus sets. |
| `workflow.json` | The graph, in ComfyUI "UI" format. 10 nodes. Do not edit it by hand. |
| `models.json` | The model files, with size and SHA-256: the same 3 files as `it-illustration`. |
| `examples/` | One input and its result. |

## What the model does badly

**The model draws the whole picture again**, also the parts that the
instruction keeps. A kept part is not a copy of the pixels of the input.

- Small text can come back with wrong letters, tone marks or digits. The
  caller cannot see which letters changed without a look at the text.
- More megapixels help. On a real scan with a newspaper of about 45 words of
  Vietnamese capital letters: at 2.0 megapixels many words were wrong, at 4.0
  megapixels about 2.
- A kept part can move by some pixels.

So: use 4.0 megapixels for a page with text that must stay, give `regions`
for that text, and read `text_check` of the result.

## Regions: text that must stay right

A region is a box of the input image, in pixels, and the text that the result
must show in it. horus adds one table of the boxes and the texts after the
instruction, in the form that FLUX 3 reads, and nothing else
([the regions](../../docs/mcp.md#the-regions-and-the-check-of-the-text)).

```
horus edit-image -workflow image-edit -image tests/edit/fixture/fixture.jpg -instruction-file tests/edit/fixture/instruction-regions.txt -regions-file tests/edit/fixture/regions.json -seed 7
```

With `HORUS_READER=claude`, the result has `text_check`: the text that the
reader read in each box of the result, and the words that differ. horus gives
no verdict. On a real scan with 75 words of kept text, a reader did not find
13 words with no regions, and 2 words with regions.

A region does not change a text to another text. In 2 runs, a region with
another text than the input kept the text of the input.

## The graph

| Node | Class | Job | Slot address |
|---|---|---|---|
| Load Diffusion Model | `UNETLoader` | Loads the FLUX 3 Klein model. | `1.unet_name` |
| Load CLIP | `CLIPLoader` | Loads the Qwen3-VL text encoder. `type` must be `flux3`. | `2.clip_name`, `2.type` |
| Load VAE | `VAELoader` | Loads the VAE. It must be `flux2-vae`. | `3.vae_name` |
| **Load Image** | `LoadImage` | Reads the input image from the input folder of ComfyUI. horus puts the image there first. | **`11.image`** |
| **Prompt** | `CLIPTextEncode` | Turns the instruction into conditioning. | **`4.text`** |
| Negative | `ConditioningZeroOut` | An empty negative prompt. CFG 1 ignores it. | none |
| **Reference** | `ReferenceMultiLatent` | Encodes the input image as the reference, resized to the megapixels, and makes the empty latent of the same size. | **`17.resolution.megapixels`** |
| **Sampler** | `KSampler` | 16 steps, CFG 1, sampler `euler`, scheduler `simple`. | **`7.seed`**, `7.steps` |
| VAE Decode | `VAEDecode` | Latent to pixels. | none |
| **Save Image** | `SaveImage` | Writes the PNG to the ComfyUI `output/` folder. | **`9.filename_prefix`** |

Bold rows are the inputs that horus sets for each call.

The graph is the ComfyUI template `image_flux3_klein_distilled_image_edit`
without its prompt upsampler and without its bounding boxes. The pairing rules
of the 3 model files are in the
[README of `it-illustration`](../it-illustration/README.md#models-and-pairings).

`ReferenceMultiLatent` has a combo `resolution` with the value `resize`, and
that value adds the input `megapixels`. The API format names it
`resolution.megapixels`. `graph.inputs` of the manifest uses that name.

## Edit an image

1. `list_workflows`. Check that `image-edit` shows `install_state: installed`. If it does not, call `install_workflow`.
2. `describe_workflow(workflow="image-edit")`. Read `instruction.rules` and `instruction.examples`.
3. `edit_image(workflow="image-edit", image="<absolute path>", instruction="...")`. `megapixels` and `seed` are optional. The call waits until the PNG is on disk and returns its path.
4. Open the PNG next to the input. Check each thing that the instruction removes, and read each text that it keeps.

From a script:

```
horus edit-image -workflow image-edit -image page.jpg -instruction-file instruction.txt -seed 7
```

On the direct path, `image` is the absolute path of the file. In the Docker
stack, send the file to the upload route first and give its id, or give the
`job_id` of an earlier image
([`edit_image`](../../docs/mcp.md#edit_image)):

```
curl -sf --variable %HORUS_API_TOKEN --expand-header "Authorization: Bearer {{HORUS_API_TOKEN}}" --data-binary @page.jpg http://127.0.0.1:8190/uploads
horus edit-image -docker -workflow image-edit -image <the id of the answer> -instruction-file instruction.txt
```

## Hardware notes

- Tested on Linux with a Radeon AI PRO R9700 (32 GB of VRAM, Ubuntu 26.04), ComfyUI 0.44.0 on ROCm, started with `--enable-dynamic-vram --fast-disk`.
- Measured at 16 steps: 90 s at 2.0 megapixels, 224 to 245 s at 4.0 megapixels.
- The VRAM that the graph needs is not measured: with dynamic VRAM, ComfyUI fills the card. A GPU with less VRAM is not tested. `max_megapixels` is 4.0 because no run used more.
- Windows and macOS: not tested.

## Evidence

`validate_workflow` on `workflow.json` (2026-12-23, ComfyUI 0.44.0): `valid: true`, `converted_node_count: 10`.

| Route | Input | Megapixels | Seed | Seconds | Result |
|---|---|---|---|---|---|
| `horus edit-image` (2026-12-23) | The synthetic scanned spread, 3872x1760 | 4.0 | 7 | 224 | Passes. 3024x1376. `tests/edit/pixels.py --check`: 14 of 14. The fold, the right edge strip, the glare and the 5 lines of story text are gone. The 8 lines of kept text read right. |
| `horus edit-image` with the 8 regions of `tests/edit/fixture/regions.json` and `HORUS_READER=claude` (2026-12-23) | The same | 4.0 | 7 | 238 | Passes. `text_check`: 44 words. Two readings of the same PNG by Claude Sonnet 5.6: one found 1 word that differs (`năm` drawn with the mark of `ǎ`), one found none. The mark in the PNG is pointed, not round: the first reading is right. |
| ComfyUI API, the same graph (2026-12-22) | A real scan of a double page of a picture book, 3870x1759 | 2.0 | 7 | 90 to 92 | The picture is clean, but the kept text has many wrong words. |
| ComfyUI API, the same graph (2026-12-22) | The same scan | 4.0 | 7 | 228 | The picture is clean. A reader did not find 13 of the 75 words of the kept text as written. |

The real scan is private, so it is not in this repo. The measurements of the
spec are in
[`docs/specs/2026-12-22-edit-image.md`](../../docs/specs/2026-12-22-edit-image.md).
