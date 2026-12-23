# 0063. The agent program of the machine reads the text back, behind controls, and horus gives no verdict

- **Status:** Accepted
- **Date:** 2026-12-23
- **Deciders:** the owner, in the session of issue #365

## Context

The spec: [`2026-12-22-edit-image.md`](../specs/2026-12-22-edit-image.md),
the goal row `text-check-names-the-words`, and its section "The proof is
mechanical".

- The caller cannot see which letters of a result changed.
  [ADR 0050](0050-generate-speech-returns-the-share-of-wrong-words.md) solved
  the same problem for speech: horus reads the output back and counts.
- No reader for Vietnamese text is installed as a local model.
- The owner: horus runs on a personal machine that already has an agent
  program with a subscription (Claude Code, Codex). horus uses that program.
  It needs no API key and no second bill.
- Measured on 2026-12-23: `claude -p` with the model `sonnet` and only the
  tool `Read` read one crop in 3 s, with no key in the environment.
- A reader that is a language model can correct a wrong word while it reads.
  Then the check hides the error that it must find. Measured on 2026-12-22
  with 8 controls, each a crop with one changed character: Claude Sonnet 5.6
  named the changed word in 8 of 8. Claude Haiku 5.5 named it in 5 of 8, and
  wrote the right word for the 3 others.
- On the real scan of the owner, the same reader found each of the 75 words
  of the source text in the crops of the scan.

## Decision

- horus reads text from an image with a reader: an agent program of the
  machine that horus starts as a separate process, as it starts comfy-cli
  ([ADR 0004](0004-direct-rest-and-separate-processes.md)). The first reader
  is `claude -p` with the model `sonnet` and only the tool `Read`.
- The setting `HORUS_READER` names the reader. Empty means no reader. horus
  holds no key and no token of the reader: the program uses the sign-in of
  the user.
- Only the package `internal/textread` starts the reader.
- horus gives the reader only the crop of each region, never the whole
  image. `describe_workflow` says that these crops go to the service of the
  reader.
- With `regions`, the result of `edit_image` has `text_check`: the name of the
  reader, and for each region the text that the caller gave, the text that the
  reader read in that box of the result, and the pairs of words that differ.
- One pure function compares two texts: the Unicode form NFC, split at white
  space, align the words, list the pairs that differ. Case, tone marks, digits
  and punctuation count.
- horus gives no verdict. It does not change `ok`. The caller decides.
- With no reader, `text_check` is `null` and `text_check_note` says why. The
  edit still runs.
- **A reader is trusted only behind controls.** `tests/edit/` holds the
  controls: crops with a known text, and crops with one changed character.
  A reader qualifies when it reads each known text exactly and names each
  changed word, and only it. A real run of the goal suite runs the controls
  first, and a reader that fails them makes the run invalid, not passed.
- A change of the reader (another program, another model, another prompt)
  runs the controls again, and the new numbers go into the pull request.

## Consequences

- A check of text uses the subscription of the user and needs the internet.
  The edit itself stays local.
- The crops of the caller's image leave the machine. A caller that must not
  send them sets no reader, or gives no regions.
- The containers of the stack have no agent program. In the stack,
  `text_check` is `null` until a later record gives the stack a reader.
- A test of `go test ./...` uses a fake reader. The real reader runs only in
  the real run, on the owner's machine.
- A reader can still be wrong on a text that no control covers. The result
  shows the text that it read, so the caller can look.
- To reverse this decision, remove the field and the package. The regions of
  ADR 0062 stay, but each region then needs its `text`.
