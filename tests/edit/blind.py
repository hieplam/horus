"""Make the blind set of the reader (docs/specs/2026-12-22-edit-image.md, "The proof is mechanical").

It cuts each text region out of the fixture (the set "source"), out of each
edit that you name, and out of 8 copies of the fixture with one changed
character each (the set "control", controls.json). Then it copies the crops to
names with no meaning, in an order from a fixed seed, so that a reader cannot
tell a control from an edit.

usage: blind.py <work folder> [<tag>=<png of an edit> ...] [--bold <ttf>] [--regular <ttf>]

It writes <work folder>/blind/c01.png ... for the reader, and
<work folder>/blind-key.json for score.py. The reader gets only blind/.
The fonts are those of make_fixture.py: Noto Serif Bold and Regular.
"""
import json, os, random, shutil, subprocess, sys

HERE = os.path.dirname(os.path.abspath(__file__))
FIXTURE = os.path.join(HERE, "fixture")
args = sys.argv[1:]
fonts = {"--bold": "/usr/share/fonts/truetype/noto/NotoSerif-Bold.ttf", "--regular": "/usr/share/fonts/truetype/noto/NotoSerif-Regular.ttf"}
for flag in fonts:
    if flag in args:
        i = args.index(flag); fonts[flag] = args[i + 1]; del args[i:i + 2]
work, edits = args[0], [a.split("=", 1) for a in args[1:]]
crops = os.path.join(work, "crops")
fx = json.load(open(os.path.join(FIXTURE, "fixture.json")))

def run(script, *a):
    subprocess.run([sys.executable, os.path.join(HERE, script), *a], check=True, stdout=subprocess.DEVNULL)

run("crops.py", os.path.join(FIXTURE, "fixture.json"), os.path.join(FIXTURE, "fixture.jpg"), crops, "source")
for tag, png in edits:
    run("crops.py", os.path.join(FIXTURE, "fixture.json"), png, crops, tag)
items = []  # (file, set, region, the text that is in the crop, or None when a model drew it)
for r in fx["regions"]:
    if r["kind"] == "keep":
        items.append((os.path.join(crops, "source--%s.png" % r["id"]), "source", r["id"], r["text"]))
    if r["kind"] in ("keep", "remove"):
        for tag, _ in edits:
            items.append((os.path.join(crops, "%s--%s.png" % (tag, r["id"])), tag, r["id"], None))
for name, rid, text in json.load(open(os.path.join(HERE, "controls.json"))):
    jpg, js = os.path.join(work, "control.jpg"), os.path.join(work, "control.json")
    run("make_fixture.py", jpg, js, "--bold", fonts["--bold"], "--regular", fonts["--regular"], "--set", rid + "=" + text)
    run("crops.py", js, jpg, crops, name)
    items.append((os.path.join(crops, "%s--%s.png" % (name, rid)), "control", rid, text))
random.Random(365).shuffle(items)
blind = os.path.join(work, "blind")
shutil.rmtree(blind, ignore_errors=True); os.makedirs(blind)
key = {}
for i, (f, kind, rid, text) in enumerate(items):
    name = "c%02d" % (i + 1)
    shutil.copy(f, os.path.join(blind, name + ".png"))
    key[name] = {"set": kind, "region": rid, "in_crop": text}
json.dump(key, open(os.path.join(work, "blind-key.json"), "w"), ensure_ascii=False, indent=1)
print(len(items), "crops in", blind)
