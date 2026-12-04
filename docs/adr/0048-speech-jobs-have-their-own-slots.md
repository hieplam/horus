# 0048. Give speech jobs their own slots in `horus worker`

- **Status:** Accepted
- **Date:** 2026-12-04
- **Deciders:** the owner, at the ratification of the spec `2026-12-04-speech-in-the-stack`

## Context

The spec: [`2026-12-04-speech-in-the-stack.md`](../specs/2026-12-04-speech-in-the-stack.md),
the goal row `speech-beside-image`.

- [ADR 0025](0025-run-each-job-through-a-broker-and-one-worker.md) decided:
  "`HORUS_WORKER_CONCURRENCY` (default 1) is the number of slots: the jobs
  that the worker runs at the same time, for all backends together."
- An image job runs 3 to 8 min on the GPU of the PC. A speech job of one
  sentence runs about 5 s on the CPU, and the first one also loads the models
  (5 to 20 s).
- With one shared slot, a speech job waits until the running image job ends.
  The two jobs do not use the same device: the image uses the GPU, and the
  speech worker uses the CPU and about 2 GB of memory (5.3 GB for a text of
  4,000 characters, measured in epic #181).
- One speech worker answers one request at a time
  ([ADR 0022](0022-speech-runs-in-a-python-speech-worker.md)).
- The owner chose this rule on 2026-12-04.

## Decision

- `HORUS_WORKER_CONCURRENCY` (default 1) counts the image jobs only: the
  jobs of the work queue `jobs.comfyui`.
- `HORUS_SPEECH_CONCURRENCY` (default 1) counts the speech jobs: the jobs of
  the work queue `jobs.speech`.
- An image job and a speech job run at the same time.
- Each speech slot has its own speech worker. `horus worker` starts the
  speech worker of a slot at the first speech job of that slot, and keeps it
  until `horus worker` stops.
- The other rules of ADR 0025 stay: one worker, the queue timeout, the run
  timeout, `QUEUE_FULL` and `WORKER_LOST`.

## Consequences

- A short speech call does not wait behind a long image job.
- The PC can hold the models of ComfyUI on the GPU and one speech worker in
  memory at the same time. Each more speech slot adds one more speech worker
  of about 2 GB.
- The estimate of the start time of a job counts the jobs of its own work
  queue and its own slots.
- The Horus UI shows two counts of slots.
- To reverse this decision, count all jobs in one setting again. The speech
  jobs then wait behind the image jobs.
