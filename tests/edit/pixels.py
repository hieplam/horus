
"""Pixel facts of an edit, with no reader. usage: pixels.py <fixture.json> <image>"""
import json, sys
from PIL import Image, ImageStat
fx = json.load(open(sys.argv[1])); im = Image.open(sys.argv[2]).convert("L")
sx, sy = im.width / fx["width"], im.height / fx["height"]
print("size %dx%d ratio %.4f (fixture %.4f)" % (im.width, im.height, im.width / im.height, fx["width"] / fx["height"]))
def box(b): return im.crop((round(b[0] * sx), round(b[1] * sy), round(b[2] * sx), round(b[3] * sy)))
def dark(c): h = c.histogram(); return 100.0 * sum(h[:90]) / (c.width * c.height)
for r in fx["regions"]:
    b = r["box"]
    if r["kind"] in ("keep", "remove"):
        print("%-13s %-6s dark pixels %.2f %%" % (r["id"], r["kind"], dark(box(b))))
    if r["kind"] == "fold":
        w = b[2] - b[0]; mid = ImageStat.Stat(box([b[0] + w // 3, 0, b[2] - w // 3, 1000])).mean[0]   # the sky part of the fold
        left = ImageStat.Stat(box([b[0] - 2 * w, 0, b[0] - w, 1000])).mean[0]; right = ImageStat.Stat(box([b[2] + w, 0, b[2] + 2 * w, 1000])).mean[0]
        print("fold          luma in the fold %.1f, beside it %.1f and %.1f, drop %.1f" % (mid, left, right, (left + right) / 2 - mid))
    if r["kind"] == "edge":
        inner = [b[2], 0, b[2] + 44, 1000] if b[0] == 0 else [b[0] - 44, 0, b[0], 1000]
        print("%-13s luma of the strip %.1f, of the sky next to it %.1f, step %.1f" % (r["id"], ImageStat.Stat(box([b[0], 0, b[2], 1000])).mean[0], ImageStat.Stat(box(inner)).mean[0], abs(ImageStat.Stat(box([b[0], 0, b[2], 1000])).mean[0] - ImageStat.Stat(box(inner)).mean[0])))
