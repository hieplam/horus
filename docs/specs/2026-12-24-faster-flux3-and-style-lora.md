# Spec: a faster FLUX 3, and a LoRA with the owner's drawing style

Date: 2026-12-24. Status: **a draft.** It has facts from code and from pages,
arithmetic, and [the first measurements on the PC](#measured-on-the-pc-2026-12-24):
the three checks, the time, and a first look at the pictures. The owner judges
the pictures, and then changes and ratifies the goal rows. The ordered tasks are in the body of the pull request that adds
this file.

## What this work delivers

The owner wants pictures for children's comics, in the owner's own drawing
style, made on the PC in less time than today. The model stays FLUX 3 Image
Klein. An older or weaker model is not an option.

1. The same picture in less time, with a quality that the owner accepts in a
   blind comparison.
2. A LoRA that holds the owner's drawing style, tested with that faster
   setting.
3. An answer, by test, for the two other things that the owner wants to teach
   the model: the characters, and the rough sketches of a comic.
4. A decision on how a LoRA gets into horus. Rule 11 of
   [`AGENTS.md`](../../AGENTS.md) says that a workflow has no style.

This work needs no new MCP tool. A cartoon is an image, and each kind of
output has one tool
([ADR 0023](../adr/0023-a-workflow-has-a-kind-and-each-kind-has-its-tool.md)).
So a cartoon is a call of `generate_image`, and the caller writes the look.

## The short answers

1. **A distilled model is not a stolen model.** Black Forest Labs (BFL)
   trained the fast FLUX 3 from its own slow FLUX 3. horus uses the fast one
   today, and BFL runs the same one behind its paid API.
2. **Fewer steps keep the quality only down to some number of steps.** The
   official range is 4 to 16 steps. One user says that 6 is the minimum. For
   line drawings we found no published number. Our own result with 8 steps was
   bad, but its sampler does not seem to fit this model. Test the official
   sampler first.
3. **The integrated graphics cost two thirds of the time.** On the PC they
   turn all fast int8 kernels off. With only the R9700 visible, a picture with
   16 steps takes 11.3 s in place of 34.2 s (measured). Our graph also turns
   the fast attention off, because of a problem of old NVIDIA drivers. With it
   on, the picture takes 9.3 s (measured).
4. **LoRAs that cut the steps exist, but only for the slow model.** They are
   the second choice.
5. **A LoRA with the owner's style is realistic.** BFL names 15 to 40 pictures
   for a style (FLUX.2). Train on the slow model, and draw with the fast one.
   The open risks are the training on this AMD card, and the style with few
   steps.
6. **Characters and sketches come after the style.** A character is harder to
   teach than a style. A rough sketch may need no training at all: it can go
   into the model as an input picture, or as a list of boxes.
7. **The LoRA must beat a good prompt.** Without a LoRA, the model already
   draws pictures that look hand-made. This test costs nothing, so it comes
   before the training.

## How sure each statement is

| Mark | Meaning |
|---|---|
| (code) | We read the code: horus, or the version of ComfyUI that the PC runs |
| (page) | We read the page, the model card or the license |
| (summary) | We read only the summary of a search engine, because the site is blocked for the research session. Check it before you rely on it |
| (FLUX.2) | BFL says it about FLUX.2 klein, the model before ours. The method is the same, and FLUX 3 can behave in another way |
| (guess) | Our conclusion from the facts. No test shows it |
| (measured) | We measured it on the PC on 2026-12-24 |

## Measured on the PC (2026-12-24)

The PC: Radeon AI PRO R9700, Ryzen 7 9700X, Ubuntu 26.04, ComfyUI 0.44.0,
PyTorch 2.14.1 on ROCm 7.2, comfy-kitchen 0.2.40. Each picture is 1536x1024,
through `horus run-illustration` on a second ComfyUI on port 8189. The seconds
are `execution_seconds`. No model file was downloaded.

### The three checks

| Check | Result |
|---|---|
| 1. `devices` | **Two GPUs**: the R9700, and the integrated graphics of the Ryzen 7 9700X. Suspect 2 is true on this PC |
| 2. The backend `hip` | `'available': True`, but no `int8_linear` in `capabilities`. The fast int8 kernels are off |
| 3. `ModelAttentionBackend` | Only `pytorch attention`. ComfyUI does not offer the fast attention |

With `HIP_VISIBLE_DEVICES=0` in the environment, ComfyUI sees only the R9700.
Then `capabilities` has `int8_linear`, `int8_linear_modulated`,
`int8_linear_rms_modulated` and `sol_attn`, and the node offers
`comfy kitchen attention`. The variable also arrives when horus starts
ComfyUI: `HIP_VISIBLE_DEVICES=0 horus start-comfyui` gave the same one device
and the same two options.

### The time

The median of 3 warm pictures, with a new subject for each picture. "One step"
is the rate that ComfyUI prints for the sampler.

| Setting | 4 steps | 8 steps | 16 steps | One step |
|---|---|---|---|---|
| Today: two GPUs, `er_sde`, `pytorch attention` | 12.3 s | 19.4 s | 34.2 s (1 picture) | 1.87 s |
| Only the R9700 (`HIP_VISIBLE_DEVICES=0`), the same graph | 4.5 s | 6.9 s | 11.3 s | 0.60 s |
| Only the R9700, and `comfy kitchen attention` | 3.8 s | 5.4 s | 9.3 s | 0.47 s |

- The fixed part of a picture (the text encoder, the decoder and the file) is
  about 4.4 s today and about 2 s with only the R9700. The text encoder alone
  is about 0.9 s.
- The 16-step number of today is one picture. Another program used the GPU
  during the two others (43.5 s and 49.2 s), so they do not count.
- With the setting of today, 16 steps go from 34.2 s to 11.3 s, 67 % less,
  with no change of the graph. With the fast attention it is 9.3 s, 73 % less.

The graph of the blind test, the median of 24 pictures each (12 scenes, 2 seeds),
all with only the R9700:

| Graph | Steps | Median | One step |
|---|---|---|---|
| The graph of today (`er_sde`, `pytorch attention`) | 15 | 10.7 s | 0.60 s |
| `euler` and `comfy kitchen attention` | 12 | 7.0 s | 0.40 s |
| `euler` and `comfy kitchen attention` | 8 | 5.2 s | 0.39 s |
| `euler` and `comfy kitchen attention` | 6 | 4.75 s | 0.37 s |

So the limit of the proposed row `faster-picture` (15 s) is reached without a
new graph, and way 4 (the small decoder) and way 6 (a turbo LoRA) are not
needed for it.

### The pictures

An agent looked at them first. Then the owner judged the 24 blind pairs of
`euler` with 6 steps: it passes, exactly at the limit. No step count is chosen
yet.

- **The kernels.** The same 9 subjects and seeds with the three settings of the
  first table: the same composition, small differences in details, no broken
  shape and no fake text.
- **`er_sde` with 8 steps.** In 3 pictures of this style we saw no fake text
  and no confused shapes.
- **`euler`, scenes 2, 5, 6 and 7, one seed.** 4 steps are clearly worse: a
  ribbon is not on the hair, a face has a dark mark, the paper has stains. With
  6, 8, 12 and 16 steps we saw no hard defect. With 8 steps the gap between the
  teeth of scene 7 is gone.
- **The blind test of 6 steps (the owner, 2026-12-24).** The graph of today
  (`er_sde`, 15 steps) against `euler` and `comfy kitchen attention` with 6
  steps, 24 pairs: the candidate is better in 3, worse in 7, the same in 14.
  "Worse" minus "better" is 4, and the limit is 4. No picture has a hard
  defect. So it passes the rule, with no margin. The owner picked the picture
  of today for both seeds of scene 11 (the tree), and for one seed each of
  scenes 2, 7, 8, 9 and 12. The pairs of 8 and 12 steps are made, and nobody
  has judged them.
- **The choice of the owner (2026-12-24).** 6 steps are good enough. The graph
  of `it-illustration` now uses `euler` with 6 steps, and keeps
  `pytorch attention`. The owner dropped the test with 48 pairs
  ([ADR 0065](../adr/0065-it-illustration-draws-with-euler-and-6-steps.md)).
- **How the pairs were made.** 24 pairs each of the graph of today against
  `euler` with 6, 8 and 12 steps, made with
  `tests/quality/blind_pairs.py make`. The two controls of the check gave the
  right answer: a file that always picks the candidate passes, and a file that
  never picks it fails.

### Not done

- Task 5 and the tasks after it: they need the owner's drawings, or a download
  that the owner approves.
- The time of `edit_image` with only the R9700.
- horus does not set `HIP_VISIBLE_DEVICES`, and `horus doctor` does not warn
  about a second GPU. Until a decision, the owner sets the variable
  ([how](../setup.md#linux-what-differs)).

## Terms

- **Step:** one pass of the image model. A picture starts as noise, and each
  step removes a part of the noise.
- **Sampler:** the rule that goes from one step to the next. `euler` and
  `er_sde` are samplers.
- **Base model:** FLUX 3 Image Klein Base. 50 steps with guidance 3.5. Each
  step calls the model two times, so a picture needs about 100 calls.
- **Distilled model:** FLUX 3 Image Klein. It learned from the Base model to
  go the same way in a few large steps. 16 steps with CFG 1, so 16 calls.
- **LoRA:** a small extra file that changes how a model draws
  ([concepts](../concepts.md#lora)). Its **strength** goes from 0 (off) to 1
  (the full effect).
- **Turbo LoRA:** a LoRA that lets the Base model work with fewer steps.
- **Kernel:** a GPU program for one operation. The int8 model file has fast
  kernels in the package comfy-kitchen, which ComfyUI installs.
- **Trigger word:** a word without a meaning. In a prompt, it turns the style
  of a LoRA on.
- **Cold and warm picture:** a cold picture is the first one, with the load of
  the model. For a warm picture, the model is already in the memory of the GPU.
- **int8, MXFP8, bf16:** ways to store the numbers of a model. int8 and MXFP8
  take half of the space of bf16, and they can run faster.
- **ROCm:** the software of AMD that lets programs use the GPU.

## The distilled model

- **How it is made.** A teacher model draws with many small steps. A student
  model learns to reach the same result with a few large steps.
- **Who made it.** BFL is the owner of the teacher and of the student. Its
  card gives the Base model for "fine-tuning, LoRA training, research", and
  the distilled model for "generation and editing, self-hosting; the
  checkpoint behind the BFL API" (page).
- **When it is theft.** When somebody distils the model of another company
  without permission. The license of FLUX forbids this in section 4.b: nobody
  may use its outputs to improve another, similar model (page).
- **What it costs.** A distilled model has no guidance and no negative prompt,
  and a student can be a little worse than its teacher. Users do not agree on
  how much: one user gets better results from the Base model with 50 steps
  (page, discussion 25). We found no measured comparison for drawings.

## Where the time goes today

| Fact | Number |
|---|---|
| `it-illustration` on the Radeon AI PRO R9700, 1536x1024, 15 steps | 41.8 s cold, 30.1 s warm ([the run](../../workflows/it-illustration/README.md#linux-run-2026-12-17)) |
| One step of that run, at most | 2.0 s (30.1 divided by 15) |
| An RTX 5070 Ti laptop, bf16 model, 1440x1440, `euler` (page) | 2.16 s for one step. For our picture size, about 1.6 s |
| The same laptop, MXFP8 model (page) | 1.28 s for one step. For our picture size, about 1.0 s |

The 30.1 s are the whole call. Nobody has measured its parts: the text encoder,
the steps, the decoder and the file. A desktop card that is not faster than a
laptop card is a sign that its fast kernels do not run (guess).

### Suspect 1: our graph turns the fast attention off

The int8 file asks for a fast attention kernel, `comfy_kitchen_int8`. The
graph of `it-illustration` has the node `ModelAttentionBackend` with the value
`pytorch attention`. In ComfyUI 0.44.0, the node wins over the file (code:
`wrap_attn` in `comfy/ldm/modules/attention.py`).

The node is there for a PC with an old NVIDIA driver
([why](../../workflows/it-illustration/README.md#why-the-attention-node-exists)).
The R9700 is an AMD card, so the reason does not hold there. ComfyUI 0.44.0
installs comfy-kitchen 0.2.40, and that version has this kernel for AMD cards
with matrix cores, such as the R9700 (code). So the test needs no update: a
copy of the graph with the value `comfy kitchen attention`. The workflow
`image-edit` has no such node, so it asks for the fast kernel already.

AMD reports up to 66 % more speed for other models on an R9700, with this
attention and a newer ComfyUI (summary). FLUX 3 is not in that report.

**A test on the PC is simple. A new default is not.** horus also runs on a Mac
and on a PC with an old NVIDIA driver. On that driver, the fast kernel fails
at the first step, and no check warns before it
([the trap](../why-flux3-klein.md#2-hardware-traps-on-a-6-gb-card)). So nobody
just changes the node in `workflows/it-illustration`. The design of a new
default comes after the numbers of the PC.

### Suspect 2: the integrated graphics turn the int8 kernels off

comfy-kitchen gives its int8 matrix kernels only when **every** visible GPU
has matrix cores (code: `_has_wmma` in `backends/hip/__init__.py`). The Ryzen
7 9700X has small integrated graphics of the type gfx1036, and the package
lists that type as one without matrix cores. If ROCm shows it to ComfyUI, the
fast kernels go off without an error, and the pictures only take longer. The
PC shows it, and the kernels are off (measured).

Show only the R9700 to ComfyUI: `HIP_VISIBLE_DEVICES=<number>` in the
environment. horus gives its own environment to the programs that it starts
(code: `internal/platform/programs.go`), so the variable must be in the
environment of horus. On the PC the number is 0, and the kernels come back
(measured). The flag `--cuda-device <number>` of ComfyUI is not tested.

### Three checks that change nothing

They read the state of a running ComfyUI and start no job.

```bash
curl -s http://127.0.0.1:8188/system_stats
curl -s http://127.0.0.1:8188/internal/logs/raw
curl -s http://127.0.0.1:8188/object_info/ModelAttentionBackend
```

1. `devices` must name one GPU, the R9700. Two names mean suspect 2.
2. The line `Found comfy_kitchen backend hip` must show `'available': True`
   and the name `int8_linear` in `capabilities`. The log keeps 300 entries, so
   read it soon after a start of ComfyUI.
3. The options must have `comfy kitchen attention`. ComfyUI offers it only
   when the kernel can run (code).

## Fewer steps

| Source | What it says | Its weak point |
|---|---|---|
| The ComfyUI guide of the model (page) | 4 to 16 steps, 16 by default, CFG 1, sampler `euler`, scheduler `simple` | It gives no number for the quality |
| The picture grid of that guide (page) | 8, 12, 16 and 32 steps look almost the same | One landscape photo, small pictures, no drawing |
| A user, discussion 20 (page) | 4 steps break sleeves and a wall. 6 steps repair them and are the minimum. From 12 to 16 steps, an elbow broke | One person, few pictures |
| horus, [our own finding](../why-flux3-klein.md#4-prompt-findings) | 8 steps add fake text and confused shapes | The sampler was `er_sde`, not `euler` |

**Why the sampler can be the cause (guess, from the code).** The distilled
model gets two times for each step: the time now, and the time where the step
ends. Its answer is one jump between the two. `euler` makes exactly this jump.
`er_sde` also calls the model one time for each step, but it mixes the answers
of up to three steps and adds new noise. The model did not learn that. With 15
small steps the difference can be small. With 8 large steps it can be large.
The workflow `image-edit` of horus uses `euler` with 16 steps already.

**What to expect.** This is arithmetic, not a measurement. It takes 30.1 s for
15 steps, and a fixed part of 0 to 8 s for the text encoder, the decoder and
the file. The 8 s is an assumption.

| Steps | Expected seconds for a warm picture |
|---|---|
| 15 (today, measured) | 30.1 |
| 12 | 24 to 26 |
| 8 | 16 to 20 |
| 6 | 12 to 17 |
| 4 | 8 to 14 |

The faster kernels come on top of this, because they make each step shorter.

**A weak point of the model itself.** Users say that FLUX 3 Image Klein is
weak at bodies and small figures, also with all its steps (page, discussion
22). Their examples are photos. So the scenes with people count most in the
test below, and a bad hand is not always the fault of fewer steps.

## The ways to a faster picture, in the order of the tests

| # | Change | What gets faster | Risk | Download |
|---|---|---|---|---|
| 1 | Show only the R9700 to ComfyUI, if check 1 finds two GPUs | Each step: the int8 kernels can run | None known | None |
| 2 | `comfy kitchen attention` in place of `pytorch attention` | Each step | The picture can change a little | None |
| 3 | `euler` in place of `er_sde`, then 12, 8, 6 and 4 steps | Fewer steps | Broken shapes below some number of steps | None |
| 4 | The small decoder of BFL | Only the decoder: about 1.4 times faster (page) | It was made for FLUX.2. FLUX 3 has the same VAE, so it should fit (guess) | 0.25 GB |
| 5 | Smaller pictures for drafts | Fewer pixels in each step | Users get better faces from larger pictures (page, discussion 22) | None |
| 6 | A turbo LoRA on the Base model | 4 or 8 steps | See below | 6 GB or more |

**The two turbo LoRAs (page).** Both are for the Base model, not for the model
that horus uses. So they are only for the case that way 3 does not reach the
goal. The style LoRA must then work next to a second LoRA, and we found no
report of such a pair.

- `NoiseToNova/Flux-3-Klein-turbo-pdd-4_8-steps`: best with 8 steps, 4 also
  work. It needs a custom node of a third party. Read the code of that node
  before you install it. Its card says that faces are weak.
- `Muinez/flux3-klein-distil-4step`: 2 to 4 steps, with core nodes only. Its
  card says "Experimental" and "Expect rough edges."

**Not worth a test now:**

- The recipe with the sampler `gauss-legendre_5s_ascending` and 4 steps. Its
  own author measured 7.03 s for it, and 3.17 s for `euler` (page,
  discussion 6). One of its steps calls the model many times.
- `WAS/flux3_klein` and
  `terminusresearch/flux-3-klein-image-distilled-lora-extract`. Both turn the
  Base model into the distilled one that we have, and still need 16 steps and
  a node or a loader of a third party (page).
- The LoRAs of FLUX.2. They do not work with FLUX 3 (page: discussion 21 of
  `flux-3-image-klein`).
- The core nodes `EasyCache`, `LazyCache` and `TorchCompileModel`. With 6 or 8
  steps there is little left to skip (guess).
- The core node `FluxKVCache` for faster edits. The FLUX 3 code of ComfyUI
  0.44.0 does not use its patches (code).

## The LoRA with the owner's style

The right word is **fine-tuning**, not pre-training. Pre-training builds a
model from nothing with a very large set of pictures. Fine-tuning a LoRA
changes a finished model a little. The model file stays as it is, and the LoRA
is a file of about 160 MB (rank 32).

### What others did

| LoRA (page) | Pictures | Training | Used with | Result |
|---|---|---|---|---|
| Halloween postcards, the example of the official guide | 65 | Base, rank 32, 4,000 steps | Base, 50 steps, strength 1 | Looks like a printed card from step 300. The author likes step 2,000 best |
| `jurecerkez/baltazar-style-lora`, a flat hand-drawn cartoon | 23 | Base, rank 32, 2,000 steps | **Distilled, 16 steps**, strength 0.5 to 1.0 | Works. The first run drew fake text, because two training pictures had text |
| `pjecuacion/flux3-klein-mnt-oil-monet-lora` | 22 | Base, rank 16, 1,500 steps, 16 minutes on an RTX 5090 | Base, 25 steps | A clear style in 10 of 11 pictures. It often paints a fake signature |
| `SketchyAI/tintin-flux3-klein-LoRA`, a comic with clear lines | 949 | Base, rank 64, 3,000 steps | Base, 50 steps, strength 0.85 | A comic style |
| `ausboss/FLUX-3-Image-Klein-Consistency-LoRA`, for edits | 778 pairs | Base, rank 32, 3,000 steps | **Distilled, 16 steps**, strength 1.0 | Works for its job |
| `XcaliburMoon/xcmcomic-flux3-klein`, comic panels | 184 | Base, rank 16, 2,000 steps, 35 minutes on an A100 for $1.91 | Base, 50 steps | The author expects that the distilled model loses most of the effect, and shows no test |
| The test of the SimpleTuner team, a **character** | 27 | Base, 10,000 steps | Base and distilled | "Concept activation becomes less reliable after transfer" |

### What we learn from them

BFL also has a public LoRA guide for FLUX.2 klein, the model before ours. Our
model stays FLUX 3. We use that guide only for the method, marked (FLUX.2).

1. Start with 20 to 40 drawings. BFL names 15 to 40 pictures of one look
   (FLUX.2).
2. Train on the Base model. BFL says that the distilled model is not the
   starting point for training (page).
3. Use the LoRA on the distilled model. BFL recommends this: it is faster, and
   it "typically gives better results than the base model" (FLUX.2). For FLUX 3,
   two reports show that it works with 16 steps, and one author does not
   believe it. We found no report with fewer steps. So test each strength with
   the step count that way 3 found.
4. In these reports, a style moves to the distilled model better than a
   character. Start with the style only.
5. A caption says what is in the picture, and never how it looks. The LoRA
   learns what the captions do not say.
6. Pick a trigger word without a meaning, such as `vqx`. Put it in a prompt
   without the LoRA first. If the picture changes, pick another word.
7. Save the LoRA every 250 steps, and compare. The best one is often not the
   last one: step 750 to 1,500 (FLUX.2), and step 2,000 of 4,000 in the
   official example for FLUX 3.
8. In the official example, the model without the LoRA already draws cards
   that look hand-made, from the prompt alone. The LoRA moves them to the ink
   colours and the letters of the training pictures (we looked at the
   published pictures).

### The three things to teach

| The model must know | First, without a training | Then, only if that is not enough |
|---|---|---|
| **The drawing style** | `generate_image` with a subject that describes the lines, the colours and the paper | The style LoRA of this section |
| **The characters** | `edit_image` with a drawing of the character, and a new scene for it | A LoRA for one character, with its own trigger word |
| **The rough sketches of a comic** | `edit_image` with the rough sketch, and the finished picture in words. Or `generate_image` with a list of boxes in the subject | The words "rough sketch" in the captions of the style LoRA. Or an edit LoRA from pairs |

The first column needs no download and no training. No test shows yet how well
it works for drawings.

**An edit (`edit_image`)**

- Name the input picture `<ref_image_0>`, and describe the whole new picture,
  not only the change. A short instruction moves the view (page).
- The input picture does not lock the layout. The card of the model says:
  "reference images anchor content, they do not lock structure" (page). So a
  finished picture can move things of the sketch.
- The model takes up to 10 input pictures (page), and `edit_image` takes one.
  So put the front, the side and the back of a character on one sheet (guess).
- An edit is slower than a new picture, because each step also reads the input
  picture (code): [90 s at 2.0 megapixels](../../workflows/image-edit/README.md)
  today. The fast kernels and fewer steps also help an edit.

**A list of boxes** puts each person and object in its place. A box is `[top,
left, bottom, right]` on a grid of 0 to 1000. It sets the place and the size,
and it is not a hard edge (page). horus sends the subject as written and only
joins its lines, so a caller can do this today:

```
A crayon drawing on white paper. A small orange cat <obj_1> sits left of a
round blue robot <obj_2> on a green hill. The picture contains no text.
[{"id": "obj_1", "bbox": [450, 80, 950, 420], "desc": "A small orange cat."},
 {"id": "obj_2", "bbox": [300, 550, 950, 900], "desc": "A round blue robot."}]
```

horus uses the same list for the text regions of an edit
([ADR 0062](../adr/0062-the-caller-gives-regions-with-text-and-horus-adds-only-the-layout-table.md)).
Nobody has tested it with `generate_image`.

**The training, if it is needed**

- One LoRA can hold two looks. Put the words "rough sketch" only in the
  captions of the sketches. Later, these words in a subject ask for a sketch,
  and a subject without them gives the finished style (FLUX.2).
- A character is the harder case. The one test that we found used 27 pictures
  and 10,000 steps, and the character became less reliable on the distilled
  model (page).
- An edit LoRA learns a change from pairs: here a rough sketch and its finished
  drawing. BFL names 50 to 200 pairs (FLUX.2), and SimpleTuner can train it for
  FLUX 3 (page). That is much work, so it comes last.

**One picture for one panel.** Put the panels on a page, and the text in the
speech bubbles, in a drawing program. The author of the comic LoRA above says
that it spells short texts badly (page).

### The training pictures

- Only drawings that the owner made, or may use for this.
- One style: the same pen, the same way to fill the colours.
- Many subjects: people, animals, objects, inside, outside, near and far. Do
  not repeat one background.
- No text, no speech bubble, no signature and no page number. Add the text of
  a comic later, in a drawing program.
- A flat scan with even light, cut to the drawing, with 1,024 pixels or more
  on the long side (FLUX.2).
- Keep 5 drawings out of the training. They show what the style must look like.
- **The drawings, the captions and the LoRA stay out of this repo.** It is
  public.

### The training program

| | SimpleTuner 5.3.0 | AI Toolkit |
|---|---|---|
| FLUX 3 Base | Yes (page) | Yes, and the official example uses it (page) |
| FLUX 3 distilled | Yes, with a helper LoRA during the training (page) | No: the code refuses it (code) |
| AMD on Linux | It has an install for ROCm 10.0 (page) | "AMD ROCm support is experimental and largely untested." (page) |
| Recipe for 32 GB | Yes: Base, 512 px, 4 pictures at a time, 2,000 steps (page) | No recipe by memory. The official example asks for 24 GB and CUDA |

**Our choice for the first try is SimpleTuner**, in its own Python venv and its
own folder. Its PyTorch is for ROCm 10.0, and the PC has ROCm 7.2. We found no
report of a FLUX 3 training on an R9700, so this step can fail.

**The first recipe** is the 32 GB recipe of SimpleTuner for the Base model:
rank 32, learning rate 1e-4, 2,000 steps, a file every 250 steps. Change three
things before the first run:

1. **The pictures.** The recipe trains on an example of another character. Put
   the owner's drawings in that place, with one caption file for each drawing.
2. **The general pictures: take them out.** Half of the training pictures of
   the recipe come from another image model. They are the set
   `webshart/qwen-image-2.1-generated-images`, and its license allows only
   "research or evaluation" (page). A comic that you sell is not that.
3. **`crepa_enabled`: set it to `false`.** It loads one more model, DINOv2-g,
   about 4.5 GB, to compare picture features (code).

The official example of BFL has neither 2 nor 3 (code), and it learned its
style. If thin lines get lost, train again with 1,024 px and 1 picture at a
time, as in that example.

If the R9700 cannot do it, a rented NVIDIA GPU can: one report paid $1.91 for
one run. The drawings then leave the PC, so the owner decides.

### The license

This is our reading of the FLUX Kommunity License v1.0, not legal advice.

- **Selling the pictures is allowed** for an owner with a yearly revenue below
  US$5 million, also when a LoRA made them (section 2.a). Before you publish,
  look at each picture for unlawful content or use a filter, and say that AI
  made it where the law asks for that (section 2.e).
- **The LoRA is a derivative of the model.** To give it to others, give the
  license and the notice with it (section 3). Selling the LoRA is not clearly
  allowed. Ask BFL first.

### How the LoRA gets into horus

| Way | What changes | Rule 11 |
|---|---|---|
| A. A new argument of `generate_image` that names a LoRA | The tool, its command, the idempotency key, the docs and the tests | Kept: the caller chooses the look |
| B. A built-in workflow with the LoRA inside | A new folder in `workflows/` | **Broken**, and the repo is public |
| C. A private workflows folder, `HORUS_WORKFLOWS_DIR` | Nothing in horus. The folder replaces the built-in workflows, so it also needs a copy of each one that you use ([ADR 0016](../adr/0016-embed-the-built-in-workflows.md)) | Not touched: horus ships no style |

**Use C for the pilot.** After the pilot, the owner decides between A and C in
a new ADR.

For a test, one command is enough:
`horus run-illustration -workflow <folder>/<name>/workflow.json`. The field
`name` of `manifest.json` must be the name of the new folder, or horus refuses
the folder. We ran this command without a GPU: horus finds the private
workflow and goes on to ComfyUI. An extra LoRA node does not disturb horus: it
looks for one node of each class that the manifest names (code).

Build the graph with a LoRA from a copy of `recipe.json`, with the core node
`LoraLoaderModelOnly` between the model and the attention node. Do not edit
`workflow.json` by hand.

A LoRA from the Base model fits the int8 file: ComfyUI 0.44.0 joins the names
of the layers and writes the LoRA into the int8 weights at load time (code). So
it should add no time to a step. A weak LoRA can lose detail in int8 (guess).
Then compare with the bf16 file.

## How to measure

### The time

- Use `horus run-illustration`. It prints `execution_seconds`, the time inside
  ComfyUI.
- Change one thing at a time. No other job runs on the GPU.
- Use a new subject for each picture. ComfyUI keeps the result of a node when
  its input did not change, so a repeated subject hides the text encoder.
- Do not count the first picture after a start. Take the median of 3.
- Measure at 4, 8 and 16 steps. The time is a fixed part plus the steps times
  the seconds of one step, so these runs give both numbers.

### The quality

The owner is the judge, and does not know which picture is which.

**The 12 scenes.** They are fixed before the first run. Each one tests a weak
point. All of them name the same drawing style in the subject.

| # | Scene | It tests |
|---|---|---|
| 1 | A child runs with a kite | A body in motion |
| 2 | Two children shake hands | Hands |
| 3 | A cat and a dog share one umbrella | Two animals and one object |
| 4 | A grandmother reads to a child in an armchair | Two bodies that touch |
| 5 | A boy rides a bicycle, from the side | Thin lines: spokes and pedals |
| 6 | Five children sit in a classroom | A count, small figures |
| 7 | The face of a laughing girl, near | A face |
| 8 | A small robot walks in a street at night | A dark picture |
| 9 | Three animals sit in a boat | A count, an object with a load |
| 10 | Bread, a jug and two cups on a table | Objects without a person |
| 11 | A child climbs a tree, seen from below | A hard view |
| 12 | A lion with a cape on a hill, an empty sky | A large flat area |

1. **Look first.** Draw scenes 2, 5, 6 and 7 with 16, 12, 8, 6 and 4 steps.
   Drop each step count that is clearly bad.
2. **Then the blind test.** Take the lowest step count that is left. Draw the
   12 scenes with 2 seeds, with the setting of today and with the candidate:
   24 pairs. `tests/quality/blind_pairs.py make` writes a page that shows the
   two pictures in a random order, and `blind_pairs.py check` applies the rule
   below to the answers. The owner says
   left, right or same, and counts the hard defects: broken limbs, broken
   lines, fake text, extra objects.
3. **The rule.** The candidate passes when "worse" minus "better" is at most 4
   and it has at most 1 more hard defect. If it fails, take the next higher
   step count.
4. **Before the default of horus changes,** do the test again with 48 new
   pairs and the limit 6.

The rule is not proof. This table gives how often it passes a candidate
(arithmetic):

| The truth about the candidate | 24 pairs, limit 4 | 48 pairs, limit 6 |
|---|---|---|
| Equal: a third better, a third worse | 87 % | 87 % |
| A little worse: 25 % better, 40 % worse | 59 % | 45 % |
| Worse: 20 % better, 50 % worse | 24 % | 7 % |
| Much worse: 15 % better, 60 % worse | 5 % | below 1 % |

### The LoRA

- Compare it with **the best prompt without a LoRA**, not with a plain prompt.
- Test the files of 500, 1,000, 1,500 and 2,000 steps, with the strengths 0.5,
  0.75 and 1.0, on the distilled model with the steps of way 3. Look at the
  same scenes on the Base model with 50 steps to see what the transfer loses.
- Look for copies: a test picture that repeats a training drawing means too
  much training.

## Proposed goal rows

The owner changes and ratifies them. Until then, this spec has no goal suite.

| Row | What the owner sees | It passes when | Ratchet |
|---|---|---|---|
| `faster-picture` | A 1536x1024 picture in half of the time of today | The median of 3 warm pictures on the R9700 is at most 15 s | Seconds for one warm picture, lower is better |
| `quality-kept` | The faster pictures are as good as those of today | 48 blind pairs: "worse" minus "better" is at most 6, and at most 1 more hard defect | none (new behaviour) |
| `own-style` | The pictures look like the owner's drawings | In 24 blind pairs against the best prompt without a LoRA, the owner picks the LoRA in 18 or more. Chance alone does this in about 1 % of such tests | none (new behaviour) |
| `same-character` | One character is the same in each panel | In 12 new scenes with one character, the owner says "the same character" in 10 or more | none (new behaviour) |
| `sketch-kept` | A rough sketch becomes a finished picture | For 12 rough sketches, the owner says "this is my layout" in 10 or more | none (new behaviour) |
| `no-style-for-others` | A caller that asks for no LoRA gets no style | `tests/mcp_contract.py` passes, also its style checks | none (new behaviour) |

## Standing rules

- The owner approves each download first: rule 9 of
  [`AGENTS.md`](../../AGENTS.md).
- A test uses a second ComfyUI on port 8189
  ([ADR 0018](../adr/0018-real-runs-on-the-owners-machines.md)), and nobody
  stops the ComfyUI of the owner
  ([ADR 0008](../adr/0008-never-stop-a-comfyui-that-a-person-started.md)).
- Two programs do not share the GPU during a measurement or a training.

### Downloads that need a yes from the owner

| Download | For | Size | License |
|---|---|---|---|
| `black-forest-labs/FLUX.2-small-decoder`, `full_encoder_small_decoder.safetensors` | Way 4 | 0.25 GB | Apache-2.0 |
| `black-forest-labs/flux-3-image-klein-base`, the folders `transformer`, `text_encoder` and `vae` | The LoRA | 20.3 GB (11.1, 8.9 and 0.3) | FLUX Kommunity License, with its own click on Hugging Face |
| SimpleTuner 5.3.0 with PyTorch for ROCm 10.0, in its own venv | The LoRA | Not known. Read it before the install | AGPL-3.0 for SimpleTuner, and one license for each package |
| `black-forest-labs/flux-3-image-klein-comfy`, `flux3-image-klein-base-int8-convrot.safetensors` | Way 6, and the LoRA on the Base model | 5.81 GB | FLUX Kommunity License |
| `NoiseToNova/Flux-3-Klein-turbo-pdd-4_8-steps`, the file for ComfyUI | Way 6 | 0.70 GB | FLUX Kommunity License |
| `Muinez/flux3-klein-distil-4step` | Way 6 | 0.17 GB | FLUX Kommunity License |

## What is not known

- If 6 steps are good on the GTX 1660 Ti class card and on the Mac, and for
  flat-vector pictures. The owner chose 6 steps from 24 blind pairs of comic
  scenes on the R9700 (measured). The test with 48 pairs is dropped.
- If a style LoRA keeps its style on the distilled FLUX 3 below 16 steps. This
  is the largest open question, because it joins the two parts of this work.
- If `edit_image` keeps a character, or the layout of a rough sketch, and if
  the list of boxes works for people and objects. horus tested edits only to
  clean scanned pages, and boxes only for text.
- If SimpleTuner trains FLUX 3 on the R9700, and how long it takes.
- The text of the official LoRA guide for FLUX 3 on `docs.bfl.ai`. The site is
  blocked for the research session. We read the public repository of its
  author: the notebook, the settings, the captions and the pictures. One
  summary names the strength 0.75 for the distilled model, and a second search
  did not find that number (summary). So the test goes from 0.5 to 1.0.

## Sources

Read on 2026-12-23 and 2026-12-24.

- The model: [the ComfyUI guide](https://docs.comfy.org/tutorials/flux/flux-3-klein),
  [the discussions](https://huggingface.co/black-forest-labs/flux-3-image-klein-comfy/discussions)
  6, 20, 22 and 25, and the official card and the license in the public copies
  [unsloth/flux-3-image-klein-GGUF](https://huggingface.co/unsloth/flux-3-image-klein-GGUF)
  and [addlabsviral/flux-3-image-klein-distilled](https://huggingface.co/addlabsviral/flux-3-image-klein-distilled).
- The speed: [ComfyUI v0.44.0](https://github.com/Comfy-Org/ComfyUI/tree/v0.44.0),
  the package comfy-kitchen 0.2.40,
  [the laptop report](https://huggingface.co/FP8Enjoyer/FLUX.3-Klein-Step-Distilled-MXFP8),
  [the small decoder](https://huggingface.co/black-forest-labs/FLUX.2-small-decoder)
  and [the blog of AMD](https://www.amd.com/en/blogs/2026/generative-ai-comfyui-84-faster-radeon-ai-pro-r9700.html)
  (only a summary).
- The turbo LoRAs: [PDD](https://huggingface.co/NoiseToNova/Flux-3-Klein-turbo-pdd-4_8-steps),
  [Muinez](https://huggingface.co/Muinez/flux3-klein-distil-4step) and
  [WAS](https://huggingface.co/WAS/flux3_klein).
- The method: [the LoRA guide of BFL for FLUX.2 klein](https://huggingface.co/blog/black-forest-labs/flux-2-klein-lora).
- The style LoRAs: [the repository of the official example](https://github.com/MaanavD/flux3-klein-lora-guide),
  [baltazar](https://huggingface.co/jurecerkez/baltazar-style-lora),
  [Monet](https://huggingface.co/pjecuacion/flux3-klein-mnt-oil-monet-lora),
  [Tintin](https://huggingface.co/SketchyAI/tintin-flux3-klein-LoRA),
  [consistency](https://huggingface.co/ausboss/FLUX-3-Image-Klein-Consistency-LoRA),
  [xcmcomic](https://huggingface.co/XcaliburMoon/xcmcomic-flux3-klein) and
  [the test of SimpleTuner](https://huggingface.co/SimpleTuner/flux-3-klein-image-LoRA-experiments).
- The training programs: [SimpleTuner](https://github.com/bghira/SimpleTuner)
  at 9d07603 and [AI Toolkit](https://github.com/ostris/ai-toolkit) at 6eb28f0.
  The general pictures of the recipe, with
  [their license](https://huggingface.co/datasets/webshart/qwen-image-2.1-generated-images/blob/main/LICENSE).
