---
family: flux3-klein
workflow: workflows/image-edit
seed: 7
megapixels: 4.0
steps: 16
---

# Clean a scanned page

Use it with the tool `edit_image` before other work on a scan or a photo of a
printed page, for example before image to video. It removes the fold, the
strips of other pages at the edges, the glare and the printed text that is not
a part of the picture, and it keeps the picture.

**Use 4.0 megapixels.** It is the default of the workflow `image-edit`, and
the standard for this prompt. The model draws the whole picture again, also
the text that you keep. At 2.0 megapixels, kept text came back with many wrong
letters. At 4.0 megapixels it came back with about 2 errors in 45 words on a
real scan.

## How to write it for your page

1. Start with the scene and the input image: "The same ... as
   `<ref_image_0>`, as one clean, sharp, evenly lit illustration with no page
   fold."
2. Say each fault to remove, and what is in its place: the fold, the strips at
   the edges, the glare, each block of text that is not a part of the picture.
3. Name each thing that stays, with its place.
4. For text that stays, give `regions`: the box and the text of each line or
   block, and cite them in the instruction as `<obj_N>`
   (`tests/edit/fixture/instruction-regions.txt` and `regions.json` are an
   example). With no regions, write the text itself in the instruction, line
   by line, with each mark. Then read `text_check` of the result, or that
   text in the PNG.

## Instruction

The instruction of the example of
[`workflows/image-edit`](../../workflows/image-edit/README.md), for the
synthetic scanned spread of `tests/edit/fixture/`:

```text
The same flat picture-book harbour scene as <ref_image_0>, as one clean, sharp, evenly lit illustration with no page fold. Remove the dark vertical fold in the middle so that the two pages become one continuous picture. Remove the strips of other pages at the left edge and at the right edge. Remove the white glare. Remove the three lines of printed story text in the sky at the top left and the two lines of printed story text on the sea at the bottom right, and fill those places with the sky and the sea behind them. Keep everything else exactly in place: the sun, the three houses, the three sailing boats, the cream newspaper at the top right and the cream sign on the houses. Keep the printed text of the newspaper and of the sign exactly as it is, letter for letter, with every Vietnamese tone mark. The newspaper reads: "TIN CẢNG" / "Số 27" / "Ngày 5 tháng 9 năm 1902" / "TÀU LẠ ĐẾN BẾN LÚC RẠNG ĐÔNG" / "AI ĐÃ THẤY NGỌN ĐÈN XANH?" / "Người gác đèn chưa từng gặp chuyện gì như vậy!" / "Thuyền trưởng nói: đừng sợ, hãy chờ đến sáng.". The sign reads "QUÁN NHỎ".
```

## Result

- Input: `workflows/image-edit/examples/scanned-spread.jpg` (3872x1760).
- File: `workflows/image-edit/examples/scanned-spread-clean.png` (3024x1376).
- Run: `horus edit-image -workflow image-edit -image tests/edit/fixture/fixture.jpg -instruction-file tests/edit/fixture/instruction.txt -seed 7`, on 2026-12-23.
- Time: 224 s on a Radeon AI PRO R9700 (32 GB of VRAM), ComfyUI 0.44.0, 16 steps.
- Check: `python3 tests/edit/pixels.py tests/edit/fixture/fixture.json <the PNG> --check` passed 14 of 14 checks. The fold, the right edge strip, the glare and the 5 lines of story text are gone. One reading by an agent (Claude Sonnet 5.6, 2026-12-22, the same input, instruction and seed) found no wrong word in the 8 lines of kept text (44 words); the ends of 2 lines moved some pixels to the right.
