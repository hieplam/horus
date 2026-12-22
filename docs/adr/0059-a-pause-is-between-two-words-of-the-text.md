# 0059. A pause is between two words of the text, at a sentence end when there is one

- **Status:** Accepted
- **Date:** 2026-12-22
- **Deciders:** the agent of the pull request for issue #350

## Context

- [ADR 0055](0055-generate-speech-returns-the-time-of-each-word-of-the-text.md)
  gives the words with `aligned: false` a share of the time of their place by
  their count of letters. That share does not look at the pauses, so a word can
  start in silence. In issue #350, the pause between two sentences was at 4.97
  to 5.50 s and the first word of the next sentence started at 5.06 s.
- The speech worker already gives the pauses of the file (0.12 s or longer,
  below -40 dBFS) to `WordTimes`. No new source is necessary.
- Issue #350 proposed to share the time without its pauses, by the count of
  letters only. The letters do not tell how long a word sounds, so the boundary
  between two words is then not at the pause. With the numbers of the issue,
  the next sentence starts at 4.85 s, in the last word of the sentence before.
  On a real file of 2026-12-22, that rule changed a start error of -216 ms to
  -816 ms, and it made a cut in a sentence.
- Measured on 2026-12-22 on 40 files, between two words that the transcript
  has: a pause was at 71 of 71 sentence ends, at 103 of 128 other punctuation
  marks, and at 34 of 1,489 places with only a space.

## Decision

- A word with `aligned: false` gets only sound: it does not start and does not
  end in a pause that the speech worker gives.
- A pause in the time of a run of such words is between two words of the run.
  The words before it share the sound before it, and the words after it share
  the sound after it, by their count of letters.
- The pause is at a sentence end of the run (`.`, `!`, `?` or `…` and then
  white space). With no sentence end in the run, it is between any two words.
  When more than one place is possible, it is the place that is nearest by the
  count of letters. The longest pause gets its place first.
- One word with a pause at its place is in the longer part of the sound.
- A word with no sound at its place has an entry with `start` equal to `end`,
  at the edge of the silence.

## Consequences

- A caller can cut the audio at the `start` of the first word of a sentence,
  also when that word has `aligned: false`.
- The words of the run keep an estimate: only their edges at a pause are
  measured facts.
- When the speech model speaks two sentences with no pause between them, and
  makes a pause at another place of the same run, the pause goes to the wrong
  place. This was not seen in the files.
- A change of this rule needs a new run of `tests/speech/word_times.py`, and
  new numbers in `word_times` of the manifest.
- To reverse: the change is in the function `place` of `internal/speak` only.
  No field of a result changes.
