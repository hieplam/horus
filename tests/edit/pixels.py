"""Pixel facts of an edit of the fixture, with no reader (docs/specs/2026-12-22-edit-image.md,
"The proof is mechanical" and "The limits of the pixel check").

usage: pixels.py <fixture.json> <image> [--check]

It prints the size, the share of dark pixels of each text region, the drop of the brightness in the
fold and the step of the brightness at each edge. The boxes of fixture.json are scaled to the size of
the image. With --check, it also compares each number with its limit, prints one PASS or FAIL line
for each check, and exits with 1 when a check fails. It needs Pillow.
"""
import json, sys
from PIL import Image, ImageStat

# The limits of the spec. Each one stands between the number of the input and the number of the edits.
REMOVE_DARK_MAX = 1.00   # percent of dark pixels in a region whose text the edit removes
KEEP_DARK_MIN = 3.00     # percent of dark pixels in a region whose text the edit keeps
FOLD_DROP_MAX = 15.0     # brightness beside the fold minus brightness in the fold
EDGE_STEP_MAX = 15.0     # brightness of the strip of another page against the picture next to it
RATIO_AWAY_MAX = 0.50    # percent between the aspect ratio of the result and of the input
PIXELS_AWAY_MAX = 2.0    # percent between the pixels of the result and megapixels x 1024 x 1024
DARK = 90                # a pixel is dark below this brightness (0 to 255)

args = [a for a in sys.argv[1:] if not a.startswith("--")]
check = "--check" in sys.argv
megapixels = 4.0
fx = json.load(open(args[0])); im = Image.open(args[1]).convert("L")
sx, sy = im.width / fx["width"], im.height / fx["height"]
rows = []   # (name, number, passes or None, limit text)

def box(b): return im.crop((round(b[0] * sx), round(b[1] * sy), round(b[2] * sx), round(b[3] * sy)))
def dark(c): h = c.histogram(); return 100.0 * sum(h[:DARK]) / (c.width * c.height)
def mean(b): return ImageStat.Stat(box(b)).mean[0]

ratio_away = 100.0 * abs(im.width / im.height - fx["width"] / fx["height"]) / (fx["width"] / fx["height"])
pixels_away = 100.0 * abs(im.width * im.height - megapixels * 1024 * 1024) / (megapixels * 1024 * 1024)
print("size %dx%d ratio %.4f (fixture %.4f)" % (im.width, im.height, im.width / im.height, fx["width"] / fx["height"]))
rows.append(("aspect ratio away from the input, percent", ratio_away, ratio_away <= RATIO_AWAY_MAX, "at most %.2f" % RATIO_AWAY_MAX))
rows.append(("pixels away from %.1f megapixels, percent" % megapixels, pixels_away, pixels_away <= PIXELS_AWAY_MAX, "at most %.1f" % PIXELS_AWAY_MAX))
for r in fx["regions"]:
    b = r["box"]
    if r["kind"] == "remove":
        d = dark(box(b)); rows.append(("%s: dark pixels of a removed text, percent" % r["id"], d, d <= REMOVE_DARK_MAX, "at most %.2f" % REMOVE_DARK_MAX))
    if r["kind"] == "keep":
        d = dark(box(b)); rows.append(("%s: dark pixels of a kept text, percent" % r["id"], d, d >= KEEP_DARK_MIN, "at least %.2f" % KEEP_DARK_MIN))
    if r["kind"] == "fold":
        w = b[2] - b[0]   # the sky part of the fold, above the horizon of the fixture
        drop = (mean([b[0] - 2 * w, 0, b[0] - w, 1000]) + mean([b[2] + w, 0, b[2] + 2 * w, 1000])) / 2 - mean([b[0] + w // 3, 0, b[2] - w // 3, 1000])
        rows.append(("fold: drop of the brightness", drop, drop <= FOLD_DROP_MAX, "at most %.1f" % FOLD_DROP_MAX))
    if r["kind"] == "edge":
        inner = [b[2], 0, b[2] + 44, 1000] if b[0] == 0 else [b[0] - 44, 0, b[0], 1000]
        step = abs(mean([b[0], 0, b[2], 1000]) - mean(inner))
        # The left strip of the fixture has the brightness of the sky next to it, so only the right edge is a check.
        rows.append(("%s: step of the brightness" % r["id"], step, step <= EDGE_STEP_MAX if r["id"] == "edge-right" else None, "at most %.1f" % EDGE_STEP_MAX))
failed = 0
for name, number, ok, limit in rows:
    if not check or ok is None:
        print("%-52s %8.2f" % (name, number))
    else:
        failed += not ok
        print("%s  %-52s %8.2f  (%s)" % ("PASS" if ok else "FAIL", name, number, limit))
if check:
    print("pixels: %d of %d checks passed" % (sum(1 for r in rows if r[2]), sum(1 for r in rows if r[2] is not None)))
    sys.exit(1 if failed else 0)
