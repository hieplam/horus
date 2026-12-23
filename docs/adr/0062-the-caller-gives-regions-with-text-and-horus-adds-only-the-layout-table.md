# 0062. The caller gives regions with text, and horus adds only the layout table to the instruction

- **Status:** Accepted
- **Date:** 2026-12-22
- **Deciders:** the owner, in the session of issue #365

## Context

The spec: [`2026-12-22-edit-image.md`](../specs/2026-12-22-edit-image.md),
the goal row `region-text-drawn`, and its section "Measured".

- The model draws the whole picture again. Text that the instruction keeps is
  drawn again too, and letters can change.
- FLUX 3 Image reads a layout table at the end of its prompt: a JSON list of
  rows with `id` (`obj_N`), `bbox` (`[ymin, xmin, ymax, xmax]` on a grid of 0
  to 1000) and `desc`. The ComfyUI node `Flux3LayoutPrompt` builds that table
  and does nothing else.
- Measured on the fixture at 4.0 megapixels on 2026-12-22, one seed: without
  the table, the text was right but moved, and 2 of 8 lines left their box.
  With the table, each line stayed in its box.
- Measured on a real scan of the owner at 4.0 megapixels, with 75 words of
  kept text in 8 regions: a reader did not find 13 words with no table, and 2
  words with the table. The owner looked at the crops of both results next to
  the scan on 2026-12-23 and accepted the result with the table.
- Not shown: that the table makes the model draw another text. In 2 runs, a
  row with a text that differs from the input image changed nothing: the
  result kept the text of the input image.
- The owner wants a later feature: change the language of the text in the
  picture. Then the caller gives a new text for each box.
- Rule 11 of `AGENTS.md`: horus sends the words of the caller as written and
  adds no style.

## Decision

- `edit_image` has the optional argument `regions`: a list of objects with
  `box` (`[x0, y0, x1, y1]` in pixels of the input image), `text`, and an
  optional `description` in the words of the caller.
- For each region, horus adds one row to a layout table at the end of the
  instruction: `id` is `obj_N` in the order of the list, `bbox` is the box on
  the grid of 0 to 1000, and `desc` holds the description of the region and
  then its text in double quotes. The table has the form that the ComfyUI
  node `Flux3LayoutPrompt` writes.
- The table is the only thing that horus adds to the instruction. Each word
  of it comes from the arguments of the caller. horus builds it in Go, and the
  graph gets no new node.
- The instruction of the caller may cite a region as `<obj_N>`.
- A region with no `text` gets the text that the reader reads in that box of
  the input image ([ADR 0063](0063-a-vision-model-reads-the-text-back-behind-controls.md)).
  With no reader, a region with no `text` gets `INVALID_ARGUMENT`.
- The text of a region may differ from the text of the input image. horus
  does not compare them.

## Consequences

- The caller owns the list of regions and the text of each one. The later
  language change needs no new argument.
- `tests/mcp_contract.py` checks that the prompt that ComfyUI gets is the
  instruction of the caller, then one space, then the table of the regions,
  and nothing else.
- A new version of the model can read another table format. Then this record
  gets a new one.
- To reverse this decision, remove the argument. The text of a kept region is
  then only as good as the megapixels make it.
