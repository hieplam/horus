# Concepts

A glossary for people who are new to local image AI. Each entry says what the
thing is and what breaks when it is wrong. Agents read this page too.

## ComfyUI

**What it is.** A program that makes images from AI models. It runs on your
computer and shows a web page at `http://127.0.0.1:8188`. You build a workflow
from nodes, and ComfyUI runs it.

**If wrong.** If ComfyUI is not running, `generate_image` of the horus MCP
server starts it. The tools of the comfy MCP server fail: a developer calls
`server_info` first to check.

## Node

**What it is.** One step in a workflow. A node has inputs, outputs, and
settings. Examples: load a model, encode text, sample, decode an image.

**If wrong.** A node name that does not exist on the server fails validation.
Take node names from the `nodes` tool, never from memory.

## Graph and workflow

**What it is.** A graph is nodes joined by links. A workflow is a saved graph.
ComfyUI has two file formats:

- **UI format.** It stores node positions and the layout. The web page saves and loads it.
- **API format.** It stores only nodes, settings, and links. The server runs it.

**If wrong.** An old UI file can fail to convert to the API format. Then
`validate_workflow` checks zero nodes and still says `valid: true`. Compare
`converted_node_count` with the real node count.

## Model family

**What it is.** A group of models with the same design and the same latent
space, for example FLUX 3 or SDXL. Parts of one family fit each other.

**If wrong.** Parts from different families give noise, an error, or a
silent bad image. Never mix families. See [models](models.md#pairing-rules).

## Checkpoint

**What it is.** One file that holds the model weights. Older families put the
diffusion model, the text encoder, and the VAE in one checkpoint. Newer
families split them into separate files.

**If wrong.** If you load a separate VAE for a checkpoint that already has one,
you can get wrong colors. If a part is missing, you get an error.

## Diffusion model (UNet)

**What it is.** The part that makes the image. It starts from noise and
removes the noise step by step. The noise is guided by the text. Some models
call this part a UNet. Newer models use a transformer.

**If wrong.** The wrong diffusion model for the text encoder gives noise.
It is also the largest file, so it sets most of the memory use.

## Text encoder

**What it is.** The part that turns your prompt into numbers. The diffusion
model reads those numbers. Some models use one text encoder. Some use two or
more.

**If wrong.** A wrong text encoder file, or a wrong `type` setting in the
loader node, gives garbage images and no error.

## VAE

**What it is.** The Variational Autoencoder. It converts between pixels and the
small latent image. The workflow uses it to decode the final latent into a
picture.

**If wrong.** A VAE from another family decodes to noise, blur, or strange
colors.

## Latent

**What it is.** A small, compressed form of an image. The diffusion model works
on latents because they are cheaper than pixels. The size of the latent is the
image size divided by a fixed factor.

**If wrong.** An empty latent with a size that the model does not support
gives broken composition or an error. Use sizes that are multiples of 16.

## LoRA

**What it is.** A small file that changes a model to add a style or a subject.
LoRA means Low-Rank Adaptation.

**If wrong.** A LoRA from another family has no effect or breaks the image.
A LoRA with a strength that is too high ruins the image.

## Sampler and scheduler

**What they are.** The sampler is the method that removes noise at each step.
The scheduler sets how big each step is.

**If wrong.** A sampler or scheduler that the model was not made for gives soft
or noisy images. Use the values that the model card or the template gives.

## Steps

**What it is.** The number of denoising passes. More steps cost more time.

**If wrong.** Too few steps give blurry or confused shapes. Too many steps
waste time. A distilled model needs only 4 to 16 steps.

## CFG

**What it is.** Classifier-free guidance scale. A higher value makes the image
follow the prompt more closely.

**If wrong.** A distilled model needs CFG 1. A higher value burns the image
with too much contrast and color.

## Seed

**What it is.** A number that starts the random noise. The same seed with the
same settings gives the same image.

**If wrong.** If you change any other setting, the same seed gives a different
image. Record the seed when you want to repeat a result.

## VRAM and RAM

**What they are.** VRAM is the memory on the graphics card. RAM is the memory
of the computer. The model must fit in VRAM, or ComfyUI moves parts between
VRAM and RAM. A Mac with Apple Silicon has one memory that the CPU and the GPU
share. On a Mac, the GPU backend of PyTorch is MPS (Metal Performance Shaders).
In the Mac test run, ComfyUI used 9.1 GB of the 16 GB, and the Mac swapped.

**If wrong.** A file size is not the peak VRAM use. Activations, text encoders,
image size, and batch size add to it. When memory is short, runs are slow or
the process stops. Do a small test render before a large one.

## Safetensors

**What it is.** A safe file format for model weights. It does not run code when
you load it. The file starts with a header that lists the tensors by name.

**If wrong.** Do not load unknown `.ckpt` or pickle files. They can run code.
Read the header to see what the file holds.

## Quantised model (int8, GGUF)

**What it is.** A model with weights stored in fewer bits. int8 uses 8 bits for
each weight. GGUF is another format that ComfyUI loads through a custom node.
Quantised files are smaller and use less memory.

**If wrong.** A quantised file can need a special kernel or node. If the driver
or the node is missing, the run fails. Quality can also drop a little.

## MCP, the horus MCP server and the comfy MCP server

**What they are.** MCP is the Model Context Protocol. It lets an AI agent call
tools. horus has two MCP servers:

- The **horus MCP server** (`horus mcp`) is the tool for images, speech and music.
  Every agent makes them with it: `list_workflows`, `describe_workflow`,
  `generate_image`, `generate_speech`, `generate_music`. The
  agent never sees ComfyUI. `horus register` adds it to Claude Code or Codex.
  See [`mcp.md`](mcp.md).
- The **comfy MCP server** gives a developer low-level tools to control ComfyUI,
  such as `server_info`, `validate_workflow`, and `run_workflow`. Only an agent
  in a clone of this repo has it: the file `.mcp.json` starts it as
  `horus comfy-mcp`, which runs the program `comfy-mcp` that
  `horus install-comfy-mcp` installs. It is for building and debugging a
  workflow, not for making images for a user.

**If wrong.** If the client cannot start a server, it shows the server as
failed (`CONNECTION_CLOSED`). For `horus`, the program is not on the PATH. For
`comfy-mcp`, see [running workflows](running-workflows.md#failure-modes).

## TTS, transcript and speech worker

**TTS (text to speech).** A model reads a text and writes an audio file. The
workflow `vi-speech` uses the model VieNeu-TTS v3 Turbo. It speaks Vietnamese,
runs on the CPU and has 25 preset voices. Its kind is `speech`: a workflow of
the kind `speech` has no ComfyUI graph.

**Transcript.** The words that a speech recognition model reads from the audio
file that horus made. The model is Whisper small. The caller compares the
transcript with its text to check the file. The model does not give the same
audio for the same text two times, so the transcript can differ from the text
in a few words. Whisper small also writes some words with another tone or
another letter that sounds almost the same, for example `lối` for `lỗi`. So a
small difference does not prove a wrong file. The result has
`wrong_word_share`, the share of the words of the text that the transcript
does not have, and `describe_workflow` gives the share that a right file can
have.

**Word times.** The start and the end of each word of the text in the audio
file, in seconds: the field `words` of the result of `generate_speech`. The
speech model does not give them. The speech recognition model gives the times
of the words of the transcript, and horus gives each word of the text the
times of the heard word at its place. A word that the transcript does not
have at its place gets `aligned: false`, and its times come from the heard
words around it. A caller uses the times to show a subtitle line, or to cut
the audio between two sentences.

**Speech worker.** A Python process that holds the speech model and the speech
recognition model in memory, so each call does not load them again. `horus mcp`
starts it at the first `generate_speech` call. See
[the spec](specs/2026-11-20-text-to-speech.md).

**If wrong.** A text with a `[tag]` that the model does not perform is read
aloud, tag included. The model performs `[cười]`, `[thở dài]` and `[hắng giọng]`.

## Style, theme, lyrics and FLAC

**What they are.** The three texts of `generate_music`, and the file that it
makes.

- **Style:** how the song sounds: the genre, the instruments, the voice.
- **Theme:** the mood and the story of the song.
- **Lyrics:** the words that are sung. A **section tag** alone on a line, for
  example `[Verse]` or `[Chorus]`, names each part.
- **BPM:** beats per minute, the tempo. 60 is slow, 180 is very fast.
- **FLAC:** an audio file that loses no sound. Its header holds the length, and
  horus reads the length there.

**What goes wrong.** Lyrics in the style are not sung. A style in the lyrics can
be sung. With few lyrics for a long song, the workflow `music-clear-voice` ends
the song early, and horus gives an error and no file.

## Slot

**What it is.** One setting of a workflow that a tool can read and change. A
slot address has the form `<node_id>.<widget>`, for example `3.text` for a
prompt. Use `list_workflow_slots` and `set_workflow_slot`.

**If wrong.** A wrong address changes nothing or fails. Addresses differ for each
workflow, so list them each time.

## Stack and readiness

**Stack.** horus in Docker: the 3 containers of `compose.yaml` next to the
ComfyUI of the host. `horus-db` is the Postgres database of the jobs,
`horus-worker` runs the jobs on ComfyUI, and `horus-api` takes the calls of
the agents. `docker compose up -d --wait` starts them in that order.

**Readiness.** horus in the stack serves only when its 4 dependencies are up:
the 3 containers and ComfyUI. `docker exec horus-api horus ready` prints one
`ok` or `FAIL` line for each. See
[the stack and its readiness](mcp.md#the-stack-and-its-readiness).

**Horus UI.** The read-only page of the stack at `http://127.0.0.1:8190/`: the
readiness, the queue, the running jobs, the recent results, the worker and the
workflows. See [the Horus UI](mcp.md#the-horus-ui).

**Two ways in.** An agent connects to the stack over stdio or over HTTP, with
the same tools. Over stdio, its harness starts `docker exec -i horus-api horus
mcp` (`horus register -docker`). Over HTTP, its harness connects to
`http://127.0.0.1:8190/mcp` with the bearer token `HORUS_API_TOKEN`
(`horus register -http`). See [MCP over HTTP](mcp.md#mcp-over-http-mcp).

**If wrong.** When a dependency is down, an agent still starts a session and
`list_workflows` names the dependency. A call that needs it gets `NOT_READY`
with the next step. When it is up again, the same session works. The Horus UI shows the dependency that is down. Over HTTP,
a request without the right token gets 401.

## Job queue and shared folder

**Job queue.** In the stack, each `generate_image` call becomes a job. The job
waits in the queue of horus until the worker has a free slot, and ComfyUI never
holds more jobs than the slots (`HORUS_WORKER_CONCURRENCY`). A waiting call
gets its place in the queue and its estimated start as progress. See
[`generate_image` in the stack](mcp.md#generate_image-in-the-stack).

**Shared folder.** A folder of this machine that the stack mounts into its
containers. horus writes each PNG and audio file into its output folder, which
is a shared folder, and the result gives the path of this machine and the URL
of the file (`download_url`). `HORUS_SHARED_DIRS` names the
shared folders, and `horus stack-mounts` writes their mounts.

**Models folder of the stack.** The folder of this machine with the model
files that ComfyUI reads (`HORUS_MODELS_DIR`). `horus stack-mounts` mounts it
into `horus-api`. In the stack, `install_workflow` downloads only model files
into it, and never installs ComfyUI. See
[the model files in the stack](mcp.md#the-model-files-in-the-stack).

**If wrong.** A call with `out_path` gets `INVALID_ARGUMENT` that names
`out_path`: the caller gives no file path ([ADR 0054](adr/0054-the-caller-gives-no-file-path-and-downloads-the-file.md)). A full queue gives
`QUEUE_FULL`: call again after `details.retry_after_seconds`. A stack without
`HORUS_MODELS_DIR` shows each image workflow as `not_installed`, and its
`install_workflow` gives `BACKEND_NOT_INSTALLED` that names the setting.
