# 0055. `generate_speech` returns the time of each word of the text

- **Status:** Accepted; how the words with `aligned: false` share a time that has a pause is changed by 0059
- **Date:** 2026-12-09
- **Deciders:** the owner asked for the field for a caller that builds a video. The agent of the pull request chose the method

## Context

- A caller that builds a video from speech needs a timeline: when each
  subtitle line starts and ends, and when a marker in the text happens. The
  result of `generate_speech` had only `audio_seconds`.
- The caller marks positions in its own text. The transcript has other words
  than the text ("joc" for "job"), so the times of the transcript words are not
  enough.
- The speech model VieNeu gives no times. The speech recognition model
  (Whisper small with the package faster-whisper) already reads each file
  ([ADR 0024](0024-generate-speech-returns-a-transcript.md)), and its option
  `word_timestamps` gives the start and the end of each word that it reads.
- Measured on 2026-12-09 on 3 files: the transcript with the option is the
  same text as without it, and the read takes 8.4 to 9.1 s where it took 8.2
  to 10.4 s.
- The speech recognition model often gives the silence before a word to that
  word. In the same 3 files, 1 of the 5 places between two sentences had a
  start of the next sentence 0.06 s before the end of the sound of the
  sentence before, and 0.61 s before its own sound.
- A forced alignment model for Vietnamese gives the times of the text itself.
  It is one more model to download, to load and to approve (rule 9 of
  `AGENTS.md`).

## Decision

- The result of `generate_speech` has `words`: one entry for each word of the
  text, in the order of the text, with `word` (as written), `start`, `end`
  (seconds from the start of the audio file) and `aligned`.
- The words are those that `wrong_word_share` counts
  ([ADR 0050](0050-generate-speech-returns-the-share-of-wrong-words.md)): a
  `[tag]` has no entry. The count of entries never depends on the transcript.
- The times never go back, and the last `end` is at most `audio_seconds`.
- The speech worker reads each file with `word_timestamps`, and it gives the
  words of the transcript with their times and the pauses of the file. horus
  adds no model.
- The pure function `WordTimes` of `internal/speak` calculates the entries.
  It pairs the words of the text with the heard words by the edit distance.
  A word that the transcript has at its place gets the times of its heard
  word and `aligned: true`. Each other word gets `aligned: false`, and shares
  the time of the heard words at its place, or the time between the words
  around it.
- A time of a heard word that is in a pause moves out of the pause.
- A speech workflow gives the measured error in `word_times` of its
  `manifest.json`, and `describe_workflow` shows it. `tests/speech/word_times.py`
  measures it with the real models.
- horus gives no verdict on the times: the caller decides what an entry with
  `aligned: false` is good for.

## Consequences

- A caller places a subtitle line or cuts the audio between two sentences
  without a second tool. Measured for `vi-speech` on 20 files: no start of a
  sentence was before the end of the sentence before, and the start error at
  such a place had a median of 4 ms.
- The times are those of a speech recognition model, not of the speech model.
  A word in the middle of a sentence has no measured error, because no
  reference exists for it.
- The result of a text of 4,000 characters has about 900 entries.
- A change of the read settings of the speech worker (the model, the option
  `word_timestamps`, the pause level) needs a new run of
  `tests/speech/word_times.py`, and new numbers in the manifest.
- To reverse: remove the field from the result, the tool schema and the
  manifest. A caller that reads `words` then breaks, so it is a breaking
  change.
