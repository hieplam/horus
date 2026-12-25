# music-fast

A song or a piece of music in less than a minute. The model is ACE-Step 1.5
Turbo running in ComfyUI. The tool is `generate_music`.

The workflow has no style. horus sends the style, the theme and the lyrics to
the model exactly as written. For a song whose words must be easy to
understand, use [`music-clear-voice`](../music-clear-voice/README.md).

Files in this folder:

| File | What it is |
|---|---|
| `manifest.json` | The public contract for the horus MCP server: the limits, how to write each text, and the graph inputs that horus sets. |
| `workflow.json` | The graph, in ComfyUI "UI" format. 8 nodes. Its style and its lyrics are empty. Do not edit it by hand. |
| `models.json` | The model file, with size and SHA-256. |
| `examples/` | Short MP3 copies of real results. The tool gives FLAC. |

## Make a song

1. `list_workflows`. Check that `music-fast` shows `install_state: installed`. If it does not, call `install_workflow`.
2. `describe_workflow(workflow="music-fast")`. Read the rules and the examples of `style`, `theme` and `lyrics`.
3. `generate_music(workflow="music-fast", style="...", theme="...", lyrics="...", duration_seconds=60, language="en")`. The call waits until the FLAC file is on disk and returns its path. In the Docker stack, it also returns `download_url`, for an agent on another device.
4. Listen to the file. An agent cannot listen, so it gives the path to the user.

From a script:

```
horus generate-music -workflow music-fast -style-file style.txt -theme-file theme.txt -lyrics-file lyrics.txt -duration-seconds 60 -language en -bpm 100 -key "D major"
```

## How to write a song

- **Style:** the genre, 2 to 5 instruments, the voice and the mix. Do not write the tempo or the key there: give `bpm` and `key`.
- **Theme:** one to three sentences about the mood and the story. At most 150 characters.
- **Lyrics:** a section tag alone on its line before each part, one sung line on each line, and an empty line between the parts. About 2 lines for each 10 seconds.
- **No voice:** give no lyrics. The model then gets the tag `[Instrumental]`.
- **Language:** the short code of the language, for example `vi` or `en`.

A saved song: [`prompts/ace-step/river-harbour-song.md`](../../prompts/ace-step/river-harbour-song.md).

## The limits

| Argument | Limit | Source |
|---|---|---|
| `style` | 1 to 360 characters | The model reads 512 characters of style and theme together (the inference guide of ACE-Step 1.5): 360 + 1 line end + 150. |
| `theme` | 0 to 150 characters | The same. |
| `lyrics` | 0 to 4,096 characters | The inference guide of ACE-Step 1.5. |
| `duration_seconds` | 10 to 300, default 120 | The guide gives 10 to 600. The owner of horus set 300. The default is assumed. |
| `bpm` | 30 to 300, default 120 | The guide. The default is the default of the node. |
| `key` | 34 keys, default `C major` | The list of the node. |
| `language` | 51 codes, default `unknown` | The list of the node. Only `vi` and `en` ran on this machine. |

The beat is 4/4: the tool has no argument for it.

## The graph

| Node | Class | Job | Slot address |
|---|---|---|---|
| Load Checkpoint | `CheckpointLoaderSimple` | Loads the one model file: the diffusion model, the text encoders and the audio VAE. | `97.ckpt_name` |
| **Texts** | `TextEncodeAceStepAudio1.5` | Turns the style text, the lyrics and the numbers into conditioning. | **`94.tags`**, **`94.lyrics`**, **`94.seed`**, **`94.duration`**, **`94.bpm`**, **`94.keyscale`**, **`94.language`** |
| Negative | `ConditioningZeroOut` | An empty negative. CFG 1 ignores it. | none |
| **Length** | `EmptyAceStep1.5LatentAudio` | The empty latent: it sets the length of the file. | **`98.seconds`** |
| Shift | `ModelSamplingAuraFlow` | The noise schedule of the model, shift 3. | `78.shift` |
| **Sampler** | `KSampler` | 8 steps, CFG 1, sampler `euler`, scheduler `simple`. | **`3.seed`**, `3.steps` |
| Decode | `VAEDecodeAudio` | Latent to sound. | none |
| **Save** | `SaveAudioAdvanced` | Writes the FLAC file to the ComfyUI `output/` folder. | **`106.filename_prefix`** |

Bold slots are the inputs that horus sets for each call. The seed goes to two
nodes, and the length goes to two nodes: both must have the same value.

## Hardware notes

- Tested on Linux with a Radeon AI PRO R9700 (32 GB of VRAM), ComfyUI 0.50.0 on ROCm.
- A song of 60 seconds took 7 to 8 s. A song of 90 seconds took 21 to 23 s, and 45 s with the load of the model file.
- The VRAM that the graph needs is not measured. A GPU with less VRAM, Windows and macOS are not tested.

## Evidence

`validate_workflow` on `workflow.json` (2026-12-25, ComfyUI 0.50.0): `valid: true`, `converted_node_count: 8`.

Each run is `horus generate-music` for 60 seconds. `tests/music/audio.py --check 60` gives the length and the mean volume.

| Song (2026-12-25) | Seed | GPU seconds | Length | Mean volume | Result |
|---|---|---|---|---|---|
| English lyrics, folk pop, 100 BPM, D major: [`examples/river-harbour-en.mp3`](examples/river-harbour-en.mp3) | 11 | 7.1 | 60.00 s | -14.0 dB | Passes |
| Vietnamese lyrics, folk pop, 96 BPM, G major: [`examples/river-harbour-vi.mp3`](examples/river-harbour-vi.mp3) | 7 | 8 | 60.00 s | -15.6 dB | Passes |
| No lyrics, orchestral march, 110 BPM, D minor | 5 | 6.2 | 60.00 s | -14.8 dB | Passes. Whisper small finds no words |

Whisper small reads the words of the English song back with small errors:
"The lamp is out, the harbored wakes". It reads the Vietnamese song back with
more errors. No person judged the music.

An example file is an MP3 copy at 96 kbit/s, because the FLAC file has 4 to 7 MB.
