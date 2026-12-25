# music-clear-voice

A song whose words are easy to understand, in minutes. The model is MiniMax
Music 3 (int8 build) running in ComfyUI. The tool is `generate_music`.

The workflow has no style. horus sends the style, the theme and the lyrics to
the model exactly as written. When time matters, use
[`music-fast`](../music-fast/README.md).

Files in this folder:

| File | What it is |
|---|---|
| `manifest.json` | The public contract for the horus MCP server: the limits, how to write each text, and the graph inputs that horus sets. |
| `workflow.json` | The graph, in ComfyUI "UI" format. 9 nodes. Its style and its lyrics are empty. Do not edit it by hand. |
| `models.json` | The model files, with size and SHA-256. |
| `examples/` | Short MP3 copies of real results. The tool gives FLAC. |

## What the workflow does badly

**With few lyrics, the song ends early.** `duration_seconds` is the most that
the model makes, and the model ends the song when it has sung the words.
Measured: with one verse and one chorus for 90 seconds, 4 of 6 songs ended
early (2.3, 18.4, 31.5 and 43.1 seconds). With 2 verses, the chorus two times
and a bridge for 120 seconds, 6 of 6 songs had 119.99 seconds.
With no lyrics for 60 seconds, the one song ended at 33.1 seconds.

**With many lyrics, the song stops in the middle.** It stops at
`duration_seconds`. In 60 seconds, the Vietnamese example sings its first verse
and the start of the chorus.

**A second song on a loaded model is often broken.** Measured: the first song
after the model load was good (3 of 3), and the songs right after it were too
short or were only a loud signal at 0 dB (0 of 7 good). With the memory of
ComfyUI freed before each song, or a song of `music-fast` before it, 6 of 6
songs were good. The cause is not known.

- horus frees the memory of ComfyUI before each song (`graph.free_memory_first` of the manifest). ComfyUI does it only when no job runs or waits. So make one song at a time: with two songs of this workflow one after the other in the ComfyUI queue, the second can be broken.
- horus refuses a song shorter than 80 % of the request with `GENERATION_FAILED`, and keeps no file. Call again with another seed. If it fails again, write more lyrics or ask for fewer seconds.
- horus does not find a broken song that has the full length. Listen to each song. In a clone, `python3 tests/music/audio.py <file> --check 60` finds a silent file and a loud signal.

## Make a song

1. `list_workflows`. Check that `music-clear-voice` shows `install_state: installed`. If it does not, call `install_workflow`.
2. `describe_workflow(workflow="music-clear-voice")`. Read the rules and the examples of `style`, `theme` and `lyrics`.
3. `generate_music(workflow="music-clear-voice", style="...", theme="...", lyrics="...", duration_seconds=60)`. The call waits until the FLAC file is on disk and returns its path. In the Docker stack, it also returns `download_url`, for an agent on another device.
4. Listen to the file. An agent cannot listen, so it gives the path to the user.

From a script:

```
horus generate-music -workflow music-clear-voice -style-file style.txt -theme-file theme.txt -lyrics-file lyrics.txt -duration-seconds 60 -bpm 96 -key "G major"
```

## How to write a song

- **Style:** the genre and the recording on the first line, then a line that starts with `Vocal Details:` and a line that starts with `Arrangement:`. Say that the voice is clear and in front.
- **Theme:** one to three sentences about the mood and the story.
- **Lyrics:** a section tag alone on its line before each part, one sung line on each line. Write the chorus in full each time that it is sung. For 60 seconds, write 2 verses and the chorus two times.
- **No voice:** use `music-fast`. With no lyrics, the model gets the tag `[Instrumental]`, and the song can end early.
- **Language:** the model reads it from the lyrics. The argument `language` is refused.

horus puts the label `Global Metadata: `, the tempo, the key and the theme on
the first line, then your style.

A saved song: [`prompts/minimax-music/river-harbour-song.md`](../../prompts/minimax-music/river-harbour-song.md).

## The limits

| Argument | Limit | Source |
|---|---|---|
| `style` | 1 to 1,500 characters | The model takes 5,000 tokens (`MAX_PROMPT_TOKENS` in ComfyUI). Measured with its tokenizer: 0.24 tokens for each character in English, 0.31 in Vietnamese, 0.98 in Hindi. The three texts have at most 4,900 characters. |
| `theme` | 0 to 400 characters | The same. |
| `lyrics` | 0 to 3,000 characters | The same. |
| `duration_seconds` | 10 to 300, default 60 | The node takes at most 360. The owner of horus set 300. The least and the default are assumed. |
| `bpm` | 30 to 300, no default | Assumed: the limits of `music-fast`. The model reads the tempo as text. |
| `key` | 34 keys, no default | Assumed: the list of `music-fast`. The model reads the key as text. |

Without `bpm` or `key`, the model chooses them.

## The graph

| Node | Class | Job | Slot address |
|---|---|---|---|
| Load Diffusion Model | `UNETLoader` | Loads the music model. | `6.unet_name` |
| Load CLIP | `CLIPLoader` | Loads the text encoder. `type` must be `minimax`. | `3.clip_name`, `3.type` |
| Load VAE | `VAELoader` | Loads the audio VAE. | `7.vae_name` |
| **Texts** | `MiniMaxMusic3TextEncode` | Plans the song from the style text and the lyrics, and gives its length. | **`13.caption`**, **`13.lyrics`**, **`13.seed`**, **`13.max_duration`** |
| Negative | `ConditioningZeroOut` | An empty negative. | none |
| Length | `EmptyMiniMaxMusic3LatentAudio` | The empty latent. Its length comes from the node of the texts. | none |
| **Sampler** | `KSampler` | 30 steps, CFG 1.7, sampler `euler`, scheduler `simple`. | **`9.seed`**, `9.steps` |
| Decode | `VAEDecodeAudioTiled` | Latent to sound, in tiles. | none |
| **Save** | `SaveAudioAdvanced` | Writes the FLAC file to the ComfyUI `output/` folder. | **`35.filename_prefix`** |

Bold slots are the inputs that horus sets for each call. The seed goes to two
nodes: both must have the same value.

## Hardware notes

- Tested on Linux with a Radeon AI PRO R9700 (32 GB of VRAM), ComfyUI 0.50.0 on ROCm.
- A song of 60 seconds took 82 s, with the load of the model files. Songs of 90 to 120 seconds took 170 to 600 s.
- horus stops a call after `HORUS_GENERATE_TIMEOUT` (default 1800 s), and the wait in the ComfyUI queue counts. A song of 300 seconds did not run: give it a longer limit.
- The VRAM that the graph needs is not measured. A GPU with less VRAM, Windows and macOS are not tested.

## Evidence

`validate_workflow` on `workflow.json` (2026-12-25, ComfyUI 0.50.0): `valid: true`, `converted_node_count: 9`.

Each run is `horus generate-music` for 60 seconds. `tests/music/audio.py --check 60` gives the length and the mean volume.

| Song (2026-12-25) | Seed | GPU seconds | Length | Mean volume | Result |
|---|---|---|---|---|---|
| English lyrics, folk pop, 100 BPM, D major: [`examples/river-harbour-en.mp3`](examples/river-harbour-en.mp3) | 11 | 82 | 59.99 s | -16.2 dB | Passes |
| Vietnamese lyrics, folk pop, 96 BPM, G major: [`examples/river-harbour-vi.mp3`](examples/river-harbour-vi.mp3) | 7 | 82 | 59.99 s | -17.0 dB | Passes |
| No lyrics, orchestral march, 110 BPM, D minor | 5 | 44 | 33.11 s | -19.3 dB | Refused: `GENERATION_FAILED`, no file kept |

Before each of the 3 songs, horus freed the memory, and the job before it was
a song of `music-fast`. Whisper small reads the words of the English song back
with small errors, and the words of the Vietnamese song with more errors. No
person judged the music.

An example file is an MP3 copy at 96 kbit/s, because the FLAC file has 7 MB.
