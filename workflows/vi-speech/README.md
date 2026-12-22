# vi-speech

Text in, audio out. The workflow speaks a Vietnamese text in one of 25 preset
voices. English words inside a Vietnamese text also work. The model is
VieNeu-TTS v3 Turbo. It runs on the CPU, so the workflow needs no GPU and no
ComfyUI. Its kind is `speech`.

Model family: **VieNeu-TTS v3 Turbo** (text to speech), with the speech
recognition model **Whisper small** (reads the transcript) and the audio codec
**MOSS Audio Tokenizer Nano**.

## What works today

| Part | State |
|---|---|
| The folder, `manifest.json` and `models.json` | Done. The program holds the folder. |
| `list_workflows` and `describe_workflow` show `vi-speech` | Done. The kind is `speech`. `describe_workflow` shows the text limits, the voices, the details of each voice, the tags and the formats. |
| The tool `generate_speech` | Done. |
| `install_workflow`, `horus setup` and `horus doctor` for this workflow | Done. |
| A real run through the horus MCP server | Done. See the section "Evidence". |

## Files in this folder

| File | What it is |
|---|---|
| `manifest.json` | The public contract: summary, text limits, the 25 voices, the details of each voice (`voice_details`), the default voice, the tags, the formats and the measured timing. It has no graph, no subject and no output size. |
| `models.json` | The 19 model files with repo, revision, license, byte size and SHA-256. The files come from 3 repos. |
| `examples/` | `plain.mp3` and `tag.mp3`: two example audio files from the real run. |
| `README.md` | This page. |

## What the caller gives

The caller gives a text and a voice name. Nothing else.

| Item | Value |
|---|---|
| Text length | 2 to 4,000 characters. horus sends the text to the model as written. |
| Voice | One of the 25 names in `manifest.json`. The default is `Hải Đăng`. `voice_details` gives the gender, the accent, the style and the measured pitch of each voice. |
| Tags | `[cười]` (laughs), `[thở dài]` (sighs), `[hắng giọng]` (clears the throat). The model reads any other `[tag]` aloud. |
| Formats | `wav` and `mp3`. |

Write the text with all Vietnamese tone marks. The model does not give the same
audio for the same text two times. So the caller checks `wrong_word_share` of
the result: the share of the words of the text that the transcript does not
have. Up to about 3 words in 10 of the text can be missing
from the transcript while the audio can be right: the speech recognition model
writes some words with another tone or another letter that sounds almost the
same (`lối` for `lỗi`). A `wrong_word_share` above 0.344 is outside the
measured spread, so treat that file as wrong. `text.rules` of
`describe_workflow` gives these numbers. horus counts the words as the measure
did: each syllable between spaces is one word (`hàng đợi` is 2
words), in lower case, without punctuation and without the tags.

## The time of each word

The result of `generate_speech` has `words`: one entry for each word of the
text, in the order of the text, with `start` and `end` in seconds from the
start of the audio file. A `[tag]` has no entry. The speech recognition model
gives the times of the words of the transcript, and horus gives each word of
the text the times of the heard word at its place. An entry with
`aligned: false` is a word that the transcript does not have at its place:
horus calculates its times from the heard words around it and from the pauses
of the file, so it starts and ends in sound. To cut the audio
between two sentences, cut at the `start` of the first word of the next
sentence. `word_times` of `describe_workflow` gives these rules and the
measured error.

## The voices

The 25 preset voices come from the Python package `vieneu` 3.8.7, file
`vieneu/assets/voices_v3_turbo.json`. `manifest.json` holds the names exactly as
that file writes them: `Adam bựa`, `Trúc Ly`, `Thiện Minh`, `Mai Anh`,
`Hải Đăng`, `Thùy Dung`, `Thiền Tâm Đức`, `Ngọc Huyền`, `Quang Sơn`,
`Ngọc Trân`, `Minh Đức`, `Phạm Tuyên`, `Thái Sơn`, `Xuân Vĩnh`, `Thanh Bình`,
`Ngọc Linh`, `Đoan Trang`, `Thục Đoan`, `Minh Triết`, `Mỹ Duyên`, `Quỳnh Anh`,
`Đức Trí`, `Kim Thanh`, `Adam`, `Quốc Tuấn`.

A caller cannot listen to a voice. So `voice_details` of `manifest.json` has
one entry for each voice, and `describe_workflow` shows it. A caller chooses a
voice from these facts:

| Field | Where it comes from |
|---|---|
| `gender` (`male`, `female`), `region` (the accent: `north`, `central`, `south`), `style` (`natural`, `storytelling`, `news`) | The voice table of the package, the same file `voices_v3_turbo.json`. The table has no age, so an entry has no age. |
| `median_pitch_hz` | Measured. The median of the pitch (the fundamental frequency) of all the voiced frames of the 10 files of the voice. A smaller number is a lower voice. |
| `wrong_word_share` | Measured. The median of the share of wrong words of the 10 files of the voice. |

No fact comes from the name of a voice. `Adam` and `Adam bựa` are two
different voices.

Measured on 2026-12-09 with [`tests/speech/voices.py`](../../tests/speech/voices.py)
`--runs 2`: each voice speaks the 5 sentences of
[`tests/speech/sentences.json`](../../tests/speech/sentences.json) two times
(250 files). The pitch comes from `librosa.pyin` with a search range of 55 to
450 Hz. The columns "Pitch of the files" and "Worst share" show the spread: the
lowest and the highest median pitch of one file, and the largest share of one
file. Two voices whose pitch differs by less than this spread are equal for a
caller.

| Voice | Gender | Region | Style | Pitch (Hz) | Pitch of the files (Hz) | Share of wrong words | Worst share |
|---|---|---|---|---:|---:|---:|---:|
| `Adam bựa` | male | north | natural | 156 | 147 to 172 | 0.000 | 0.062 |
| `Trúc Ly` | female | north | natural | 254 | 240 to 274 | 0.000 | 0.235 |
| `Thiện Minh` | male | north | storytelling | 110 | 100 to 116 | 0.031 | 0.235 |
| `Mai Anh` | female | north | news | 203 | 195 to 221 | 0.062 | 0.118 |
| `Hải Đăng` | male | north | natural | 154 | 144 to 166 | 0.000 | 0.176 |
| `Thùy Dung` | female | south | news | 220 | 215 to 231 | 0.216 | 0.294 |
| `Thiền Tâm Đức` | male | north | storytelling | 100 | 94 to 110 | 0.051 | 0.118 |
| `Ngọc Huyền` | female | north | natural | 209 | 195 to 221 | 0.029 | 0.118 |
| `Quang Sơn` | male | central | natural | 143 | 127 to 168 | 0.375 | 0.588 |
| `Ngọc Trân` | female | central | natural | 193 | 172 to 202 | 0.281 | 0.588 |
| `Minh Đức` | male | north | news | 156 | 137 to 170 | 0.000 | 0.118 |
| `Phạm Tuyên` | male | north | natural | 107 | 98 to 114 | 0.000 | 0.118 |
| `Thái Sơn` | male | south | storytelling | 126 | 118 to 132 | 0.079 | 0.188 |
| `Xuân Vĩnh` | male | north | natural | 109 | 100 to 115 | 0.051 | 0.154 |
| `Thanh Bình` | male | north | storytelling | 170 | 146 to 204 | 0.070 | 0.154 |
| `Ngọc Linh` | female | north | storytelling | 203 | 195 to 214 | 0.000 | 0.062 |
| `Đoan Trang` | female | north | natural | 240 | 216 to 254 | 0.020 | 0.080 |
| `Thục Đoan` | female | south | storytelling | 243 | 233 to 263 | 0.070 | 0.176 |
| `Minh Triết` | male | south | news | 148 | 138 to 152 | 0.157 | 0.250 |
| `Mỹ Duyên` | female | south | storytelling | 236 | 223 to 254 | 0.029 | 0.125 |
| `Quỳnh Anh` | female | north | storytelling | 217 | 208 to 232 | 0.020 | 0.125 |
| `Đức Trí` | male | south | storytelling | 101 | 88 to 108 | 0.000 | 0.059 |
| `Kim Thanh` | female | south | storytelling | 224 | 211 to 231 | 0.000 | 0.118 |
| `Adam` | male | south | natural | 90 | 80 to 101 | 0.020 | 0.176 |
| `Quốc Tuấn` | male | north | natural | 157 | 140 to 165 | 0.029 | 0.125 |

The speech recognition model reads the two voices of the region `central`
badly: the median share of `Quang Sơn` (0.375) is above the limit 0.344, and
`Ngọc Trân` has 0.281. A caller that checks `wrong_word_share` of a result
gets many refused files with these two voices. This does not prove that their
audio is wrong: nobody listened to the files.

When the package gets a new version, or a voice changes, run the script again
and copy the list `voice_details` of its last lines into `manifest.json`.

## Models

| Role | Repo | License | Files | Bytes |
|---|---|---|---:|---:|
| Speech model | `pnnbao-ump/VieNeu-TTS-v3-Turbo` | Apache-2.0 | 9 | 518,063,957 |
| Audio codec | `OpenMOSS-Team/MOSS-Audio-Tokenizer-Nano-ONNX` | Apache-2.0 | 6 | 90,572,161 |
| Speech recognition | `Systran/faster-whisper-small` | MIT | 4 | 486,212,372 |

The three sets work only together: the codec turns the output of the speech
model into audio, and the speech recognition model reads the transcript. The
byte size and the SHA-256 of each file are in [`models.json`](models.json) and
in [`docs/models.md`](../../docs/models.md#vietnamese-speech-vieneu-tts-v3-turbo-with-whisper-small).

## Measured numbers

Measured on 2026-11-20 with [`tests/speech/baseline.py`](../../tests/speech/baseline.py):
AMD Ryzen 7 4800H, CPU only, Windows 11. The details are in the section
"Measured baseline" of
[the spec](../../docs/specs/2026-11-20-text-to-speech.md#measured-baseline).

| Fact | Value |
|---|---|
| Time of one call, a sentence of 3 to 6 s of audio | 5.2 to 8.2 s |
| Time of one call, a text of 3,999 characters (210 s of audio) | 272 s |
| Load time of both models | 4.1 to 6.5 s |
| Memory at the peak, short text | 1,973 MB |
| Memory at the peak, a text of 3,999 characters | 5,255 MB |
| Share of wrong words, 240 files of the 5 test sentences | 0 in 133 files, 0.294 at worst. The limit of the real run is 0.344. |

The error of `words`, measured on 2026-12-22 with
[`tests/speech/word_times.py`](../../tests/speech/word_times.py) on another
PC (AMD Ryzen 7 9700X, CPU only, Linux): 20 files of 3 sentences in 4 voices
(1,044 words). The measured places are the 52 places where one sentence ends
and the next sentence starts. The reference of a place is the pause that ffmpeg
finds there. 2 of the 52 places have no pause, so they have no error.

| Fact | Value |
|---|---|
| Start of the first word of a sentence, against the end of the pause before it | median 6 ms, 9 of 10 places within 189 ms, worst 1,121 ms |
| End of the last word of a sentence, against the start of the pause after it | median 50 ms, 9 of 10 places within 108 ms, worst 213 ms |
| Starts that are before the end of the sentence before | 0 of 50 |
| Words that start in a pause | 0 of 1,044 |
| Words with `aligned: true` | 898 of 1,044 (0.86) |
| Time of one call, 3 sentences (7 to 17 s of audio) | 3 to 7 s |

The largest errors are at a `[tag]`: the sound of the tag is between the
pause and the word. No reference exists for a word in the middle of a
sentence, so its error is not measured.

## Evidence

The real run on the PC, through the horus MCP server, on 2026-11-20.
Hardware: AMD Ryzen 7 4800H, CPU only, Windows 11. The install used
`install_workflow` with both consents (219 s, 19 model files). The run is
`HORUS_SPEECH_REAL=1 go test -tags goal -v -run 'TestSpeechReal$' ./goals/2026-11-20-text-to-speech`.
The test starts `horus mcp` through [`tests/speech/real_run.py`](../../tests/speech/real_run.py),
calls `generate_speech` for the 5 sentences of
[`tests/speech/sentences.json`](../../tests/speech/sentences.json), measures the
loudness of each file with ffmpeg, and computes the share of wrong words from the
transcript of the tool. It reads the limit, 0.344, from the row `speech-real` of
[the spec](../../docs/specs/2026-11-20-text-to-speech.md).

Three runs, all passed. Each cell is the share of wrong words, then the seconds
of the call. The first call of each run also starts the speech worker.

| Sentence | Run 1 | Run 2 | Run 3 |
|---|---|---|---|
| `plain` | 0.000, 14.3 s | 0.125, 14.6 s | 0.000, 12.2 s |
| `commas` | 0.176, 7.1 s | 0.235, 7.7 s | 0.059, 7.0 s |
| `english-words` | 0.000, 6.8 s | 0.000, 7.2 s | 0.000, 6.5 s |
| `tag` | 0.062, 7.5 s | 0.000, 7.2 s | 0.000, 7.0 s |
| `two-sentences` | 0.120, 8.7 s | 0.000, 9.8 s | 0.080, 8.7 s |

The loudness of all 15 files is -18.0 to -17.9 LUFS.

Differences between a text and its transcript, from these runs:

| Sentence | Difference |
|---|---|
| `plain` | A word with another vowel or tone in one run. |
| `commas` | The words `Máy`, `dữ liệu`, `cho người` read as `Mái`, `giữ liệu`, `trong nơi`. The comma sentence changes most from run to run. |
| `english-words` | `cloud` is read as `cloud`. No difference. |
| `tag` | None, or one word with another tone. The tag `[cười]` is not in the transcript, as expected. |
| `two-sentences` | `và` read as `vào`, `ổn định` read as `định`, `lượng` read as `lương`. One run joins the two sentences with a comma. |

The speech model gives a different audio at each call, so the differences change
from run to run. Two example files are in [`examples/`](examples/): `plain.mp3`
and `tag.mp3` (64 kbps).

What this evidence does not prove: nobody listened to the files. The check of
the words is the transcript. It does not prove the tone, the rhythm or the
quality of the voice.
