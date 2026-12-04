# 0047. Run the speech worker of the stack in `horus-worker`, from a second image, with the speech models of the host

- **Status:** Accepted
- **Date:** 2026-12-04
- **Deciders:** the owner, at the ratification of the spec `2026-12-04-speech-in-the-stack`

## Context

The spec: [`2026-12-04-speech-in-the-stack.md`](../specs/2026-12-04-speech-in-the-stack.md),
the goal rows `speech-in-stack` and `speech-setup-in-stack`.

- [ADR 0029](0029-horus-runs-as-a-stack-of-three-containers.md) runs
  `horus-api` and `horus-worker` from one image. On 2026-12-04 that image
  (`horus:local`) is Alpine with only the Go program: 52 MB.
- The speech worker ([ADR 0022](0022-speech-runs-in-a-python-speech-worker.md))
  needs Python 3.12, FFmpeg and a venv with `vieneu` and `faster-whisper`. The
  packages `onnxruntime` and `ctranslate2` publish Linux wheels for glibc. Not
  verified: that no wheel for musl exists.
- The speech worker runs on the CPU (`worker.py`: ONNX Runtime, and Whisper
  with `device="cpu"`). It needs no GPU in a container.
- The speech venv of the host is a Windows venv on the PC, so a Linux
  container cannot use it. The model files (1.1 GB on the PC) are the same on
  each OS.
- [ADR 0025](0025-run-each-job-through-a-broker-and-one-worker.md): the API
  process never calls a backend for a job.
- The owner chose two images on 2026-12-04: `horus-api` keeps the small image,
  because it never runs Python.

## Decision

- `horus-api` keeps the image `horus:local` from `docker/horus.Dockerfile`:
  Alpine and the Go program.
- `horus-worker` gets a second image, the worker image, from a second
  Dockerfile in `docker/`: Debian slim, the same Go program, Python 3.12,
  FFmpeg and the speech venv with the pinned packages of
  `speechsetup.Packages`. `compose.yaml` builds both images.
- The speech venv of the worker image is in the speech folder of the
  container, so the speak service finds it with the rules of
  [ADR 0032](0032-the-speech-setup-is-one-folder-in-the-user-folder.md).
- The stack reads the speech model files of the host. `horus stack-mounts`
  adds `models/` of the speech folder of the host (`HORUS_SPEECH_DIR`, default
  `<home>/horus/speech`) to `compose.override.yaml`, at `models/` of the
  speech folder of `horus-api` and of `horus-worker`.
- In the stack, `install_workflow` and `uninstall_workflow` of a speech
  workflow change only the model files in that folder, as
  [ADR 0041](0041-install-workflow-in-the-stack-changes-only-the-models-folder.md)
  does for an image workflow.
- Only `horus worker` starts a speech worker. `horus api` never does.

## Consequences

- A user who set up `vi-speech` on the host gets speech in the stack with no
  second download of 1.1 GB.
- The build of the stack takes longer: the worker image runs a `pip install`.
  CI builds two images for the stack.
- The image of `horus-api` stays small, and the API process that serves the
  home network holds no Python.
- The worker image must keep the pinned packages of `speechsetup.Packages`. A
  change of a package version changes the host and the stack together.
- To reverse this decision, remove the worker image and the mount: the stack
  then refuses `generate_speech` again, as before.
