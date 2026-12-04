# 0050. `generate_speech` returns the share of wrong words, and the calling agent still decides

- **Status:** Accepted
- **Date:** 2026-12-04
- **Deciders:** the owner, after the prompt audit of 2026-12-04

## Context

ADR 0024 gives the calling agent a transcript, and the agent compares it with
its text. `text.rules` of `vi-speech` told the agent how to do that: remove
each `[tag]`, write both texts in lower case, split them into words, count the
words of the text that the transcript does not have, divide, and compare the
result with 0.344.

That is arithmetic, and an agent does arithmetic less reliably than code. Two
agents can also count the same pair of texts in two ways. horus has the text
and the transcript in the same call, and the measure is one pure function.

## Decision

- The result of `generate_speech` has `wrong_word_share`: the words of the
  text that the transcript does not have, divided by the words of the text,
  rounded to 3 digits.
- horus counts the words as the baseline of the text-to-speech spec did:
  no `[tag]`, the Unicode form NFC, lower case, and each run of letters and
  digits is one word. A word that is 2 times in the text must be 2 times in
  the transcript. A text with no word gives 1.
- horus gives no verdict. It does not compare the share with a limit, and it
  does not change `ok`. The calling agent reads the limit in `text.rules` of
  `describe_workflow` and decides.
- The field `transcript` stays, so that the agent sees which words differ.

## Consequences

- An agent reads one number in place of a count that it must do itself, and
  each agent gets the same number for the same pair of texts.
- `text.rules` of a speech workflow gives the limit, not the way to count.
- The sentence of ADR 0024 "The calling agent compares the transcript with its
  text" now means: the agent reads the share and the transcript. The rest of
  ADR 0024 holds.
- The function `WrongWordShare` of `internal/speak` and `wrong_share` of
  `tests/speech/baseline.py` must give the same number. The test of the
  function has the cases of the goal suite.
- A job of the stack that ended before this change has no share in its stored
  result, so its result shows 0.
- To reverse this decision, remove the field and put the way to count back in
  `text.rules`.
