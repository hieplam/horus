"""Measure the reader of horus on the 16 controls (ADR 0063; docs/specs/2026-12-22-edit-image.md,
"The proof is mechanical").

usage: controls.py --horus <the horus program> <work folder> [--corrected]

It makes the blind set of blind.py with no edit: 8 crops with the text of the fixture and 8 crops with
one changed character. It gives the crops to "horus read-text" (the reader of the setting
HORUS_READER), and scores the answers with score.py --check. The exit code is 0 only when the reader
qualifies: 8 of 8 known texts exact, and 8 of 8 changed words named, and only those.

--corrected does not start the reader. It scores the answers of a reader that corrects each wrong
word: for each crop, the text of the fixture. Such a reader must not qualify, so the exit code is 1.
It needs Pillow and the fonts of make_fixture.py. The real reader sends the crops to its service.
"""
import json, os, subprocess, sys

HERE = os.path.dirname(os.path.abspath(__file__))
args = [a for a in sys.argv[1:] if a != "--corrected"]
horus, work = args[args.index("--horus") + 1], args[-1]
subprocess.run([sys.executable, os.path.join(HERE, "blind.py"), work], check=True)
key = json.load(open(os.path.join(work, "blind-key.json")))
if "--corrected" in sys.argv:
    fx = json.load(open(os.path.join(HERE, "fixture", "fixture.json")))
    truth = {r["id"]: r.get("text", "") for r in fx["regions"]}
    read = {name: truth[k["region"]] for name, k in key.items()}
else:
    blind = os.path.join(work, "blind")
    files = sorted(f for f in os.listdir(blind) if f.endswith(".png"))
    out = subprocess.run([horus, "read-text", *files], cwd=blind, capture_output=True, text=True, encoding="utf-8")
    if out.returncode != 0:
        print("horus read-text failed:", out.stderr.strip()[-500:])
        sys.exit(2)
    answer = json.loads(out.stdout)
    print("the reader:", answer["reader"])
    read = {name[:-4]: text for name, text in answer["texts"].items()}
path = os.path.join(work, "read.json")
json.dump(read, open(path, "w"), ensure_ascii=False, indent=1)
sys.exit(subprocess.run([sys.executable, os.path.join(HERE, "score.py"), work, path, "--check"]).returncode)
