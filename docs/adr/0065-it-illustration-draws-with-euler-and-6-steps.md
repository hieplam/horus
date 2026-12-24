# 0065. `it-illustration` draws with `euler` and 6 steps

- **Status:** Accepted
- **Date:** 2026-12-24
- **Deciders:** the owner (on 2026-12-24)

## Context

- The graph of `workflows/it-illustration` used the sampler `er_sde` with 15
  steps. On the Radeon AI PRO R9700, a warm picture of 1536x1024 took 10.7 s.
- The owner judged 24 blind pairs of comic scenes: that graph against
  `euler` and `comfy kitchen attention` with 6 steps. The candidate was
  better in 3, worse in 7 and the same in 14, with no hard defect. "Worse"
  minus "better" is 4, and the limit of the rule is 4
  ([the spec](../specs/2026-12-24-faster-flux3-and-style-lora.md#measured-on-the-pc-2026-12-24)).
- The method of that spec asks for a second test with 48 new pairs before the
  default changes.
- `comfy kitchen attention` changes the time of a step and not the
  composition: the same subjects and seeds with both attention values gave the
  same composition, with no broken shape. ComfyUI offers that value only on
  some graphics cards, and on an old NVIDIA driver it fails at the first step
  ([the trap](../why-flux3-klein.md#2-hardware-traps-on-a-6-gb-card)).
- On a GTX 1660 Ti class card, 8 steps with `er_sde` added pseudo-text and
  confused shapes to flat-vector pictures. Nobody has tested `euler` with 6
  steps on that card.

## Decision

- The graph of `it-illustration` uses the sampler `euler` with 6 steps.
- The owner said that 6 steps are good enough, and dropped the test with 48
  pairs and the judging of the pairs of 8 and 12 steps.
- The node `ModelAttentionBackend` stays at `pytorch attention`. One graph
  serves each machine, and that value works on each of them.

## Consequences

- A picture needs 6 sampler steps in place of 15 on each machine. On the
  R9700, with only that card visible, one step takes 0.50 s to 0.60 s, so a
  warm picture takes about 5 s.
- The same subject and seed give another picture than before. The pictures in
  `examples/` and the times in `manifest.json` are from the graph with
  `er_sde` and 15 steps.
- The owner judged comic scenes. For flat-vector pictures, the proof is 3
  pictures with no fake text. Their lines are thinner than with 15 steps.
- The step count is not an argument of `generate_image`. A person who wants
  more steps uses `horus run-illustration -steps <n>`.
- The row `quality-kept` of the proposed goal rows of the spec (48 blind
  pairs) is not done, and the owner has not ratified it.
- To reverse this decision, set the two values of the `KSampler` node back
  with `set_workflow_slot`, and change `recipe.json` and
  `tests/fixtures/ui_to_api.golden.json` in the same way.
