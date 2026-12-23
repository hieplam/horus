# 0060. The kind `image-edit` has the tool `edit_image`

- **Status:** Accepted
- **Date:** 2026-12-22
- **Deciders:** the owner, in the session of issue #365

## Context

The spec: [`2026-12-22-edit-image.md`](../specs/2026-12-22-edit-image.md).

- [ADR 0023](0023-a-workflow-has-a-kind-and-each-kind-has-its-tool.md): a new
  kind adds one value of `kind` and one tool.
- An edit takes an image and an instruction. `generate_image` takes a subject
  and a size. One tool for both needs arguments that are wrong for one of them.
- The edit graph of FLUX 3 Image Klein uses the 3 model files of
  `it-illustration`, and 10 nodes of ComfyUI 0.44.0 with no custom node.
- Measured on 2026-12-22 (issue #365): at 2.0 megapixels the text that must
  stay came back with many wrong letters, at 4.0 megapixels with about 2
  errors in 45 words.

## Decision

- `manifest.json` has a third value of `kind`: `image-edit`.
- The tool of the kind is `edit_image(workflow, image, instruction,
  megapixels, seed, regions, idempotency_key)`. It returns one PNG.
- The script command of the tool is `horus edit-image`
  ([ADR 0056](0056-a-script-calls-a-tool-through-a-command-that-is-an-mcp-client.md)).
- `megapixels` has the default 4.0. The manifest gives the default and the
  limits. A caller may ask for less.
- The output has the aspect ratio of the input. The caller gives no width and
  no height.
- A tool that gets a workflow of another kind answers `INVALID_ARGUMENT`, and
  its `next_step` names the right tool. This holds for `edit_image`,
  `generate_image` and `generate_speech`.
- "Clean a scanned page" is a saved prompt in `prompts/flux3-klein/`, not a
  tool and not a workflow.
- The manifest of an `image-edit` workflow says that the model draws the whole
  picture again, also the parts that the instruction keeps.

## Consequences

- `horus register` does not change: an agent that has horus has `edit_image`.
- Code that reads a manifest reads `kind` first. An `image-edit` manifest has
  `instruction` in place of `subject`, and `output` has megapixels in place of
  a width and a height.
- An edit job runs in an image slot of the worker, because it uses ComfyUI.
- The server has 7 tools. The frozen suites `goals/2026-11-19-job-queue` and
  `goals/2026-12-03-home-network` check "the 6 tools", so those checks become
  false.
- To reverse this decision, remove the kind and the tool. The 3 model files
  stay, because `it-illustration` uses them.
