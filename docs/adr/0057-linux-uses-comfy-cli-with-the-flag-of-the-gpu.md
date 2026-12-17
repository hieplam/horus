# 0057. On Linux, install ComfyUI with comfy-cli and the flag of the GPU

- **Status:** Accepted
- **Date:** 2026-12-17
- **Deciders:** the owner asked for Linux support on their Linux PC. The agent chose the design

## Context

ADR 0007 gave Linux no backend. The owner has a Linux PC: Ubuntu 26.04 with a
Radeon AI PRO R9700 (32 GB). ComfyUI has no portable build for Linux. comfy-cli
1.25.0, which horus already runs on macOS, installs ComfyUI on Linux, and it
takes one flag for each GPU vendor.

Facts of the first install on that PC:

- The PyTorch build for ROCm 7.2 holds the ROCm libraries. The `amdgpu` driver
  of the kernel is enough, and no ROCm package of the system is needed.
- The download of PyTorch is 6.2 GB. pip unpacks it in `TMPDIR`. `/tmp` of
  Ubuntu 26.04 is a disk in memory with a quota for each user, so the install
  failed with `Disk quota exceeded`.
- comfy-cli makes `ComfyUI/main.py` before it installs PyTorch. After that
  failure, horus answered `SKIP: ComfyUI is already installed`.
- Ubuntu 26.04 has Python 3.14 and no package of Python 3.12.

## Decision

- On Linux, `backend.New` gives the comfy-cli backend of ADR 0007, with the
  same ComfyUI version and the same folders as on macOS.
- The install flag comes from the PCI vendor ids in `/sys/class/drm`:
  `--nvidia`, else `--amd --rocm-version 7.2`. Without one of these vendors, the
  install stops with an error. horus never installs the CPU build by itself.
- On each system of the comfy-cli backend, `TMPDIR` of the install is a folder
  in the install folder, and horus deletes it after the install.
- An install that fails deletes the ComfyUI folder when that install made it. A
  ComfyUI folder that was there before stays.
- The package steps on Linux are `uv python install 3.12` and
  `sudo apt-get install -y ffmpeg`.

## Consequences

- A failed install downloads PyTorch again on the next run.
- A new ROCm version is a change of one constant, and it needs a real run.
- The NVIDIA path on Linux has only tests with a fake comfy, and no real run.
- `sudo` cannot ask for a password when an agent runs `install_workflow`. The
  step then fails, and its error names the install by hand.
- The release and `install.sh` have no Linux program yet (ADR 0013, ADR 0015).
- To reverse this decision, give Linux the backend `unsupported` again.
