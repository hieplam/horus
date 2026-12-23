
"""Cut each text region out of an image, with the boxes of fixture.json scaled to the size of the image.
usage: crops.py <fixture.json> <image> <out folder> <tag>"""
import json, sys, os
from PIL import Image
fx = json.load(open(sys.argv[1])); im = Image.open(sys.argv[2]).convert("RGB"); out, tag = sys.argv[3], sys.argv[4]
os.makedirs(out, exist_ok=True)
sx, sy = im.width / fx["width"], im.height / fx["height"]
for r in fx["regions"]:
    if r["kind"] not in ("keep", "remove"): continue
    x0, y0, x1, y1 = r["box"]
    c = im.crop((round(x0 * sx), round(y0 * sy), round(x1 * sx), round(y1 * sy)))
    if c.height < 120: c = c.resize((round(c.width * 120 / c.height), 120), Image.LANCZOS)
    c.save(os.path.join(out, "%s--%s.png" % (tag, r["id"])))
print("ok", im.size)
