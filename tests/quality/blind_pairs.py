"""The blind test of two sets of pictures: a person compares pairs and does not know which is which.

usage: blind_pairs.py make <folder A> <folder B> <work folder> [--seed N]
       blind_pairs.py check <work folder> <answers.json> [--limit N] [--defects N] [--min-better N]

make: A is the setting of today, B is the candidate. A pair is two PNG files with the same name.
It copies each pair into the work folder under names that tell nothing (p01-l.png, p01-r.png),
with left and right in a random order, and writes blind.html and blind-key.json. Open blind.html
in a browser. For each pair, say which picture is better, or "same", and count the hard defects
of each picture: broken limbs, broken lines, fake text, extra objects. The last page gives
answers.json. Do not open blind-key.json before the end.

check: it prints the numbers and applies the rule of the spec
docs/specs/2026-12-24-faster-flux3-and-style-lora.md. The exit code is 0 only when "worse" minus
"better" of B is at most --limit (default 4) and B has at most --defects (default 1) more hard
defects than A. With --min-better, B must also be the better picture in that many pairs.
"""
import json, os, random, shutil, sys

PAGE = """<!doctype html><meta charset="utf-8"><title>blind pairs</title>
<style>body{font:16px sans-serif;margin:12px;background:#ddd}img{width:100%;background:#fff}
.row{display:flex;gap:12px}.col{flex:1}button{font-size:18px;padding:8px 18px;margin:6px}
input{font-size:18px;width:4em}textarea{width:100%;height:16em}</style>
<h3 id="t"></h3><div id="main"><div class="row">
<div class="col"><img id="l"><br>hard defects left: <input id="dl" type="number" min="0" value="0"></div>
<div class="col"><img id="r"><br>hard defects right: <input id="dr" type="number" min="0" value="0"></div></div>
<p><button onclick="say('left')">left is better (1)</button><button onclick="say('same')">same (2)</button>
<button onclick="say('right')">right is better (3)</button><button onclick="back()">back</button></p>
<p>Hard defects: broken limbs, broken lines, fake text, extra objects. Click a picture to see it in full size.</p></div>
<div id="end" hidden><p>Done. Save this text as answers.json, then run the check.</p><textarea id="out"></textarea>
<p><a id="dl_link" download="answers.json">download answers.json</a></p></div>
<script>
const N = __N__; let i = 0; const ans = [];
const pad = n => String(n).padStart(2, '0'), $ = id => document.getElementById(id);
function show() {
  if (i >= N) { $('main').hidden = true; $('end').hidden = false; $('t').textContent = 'all pairs done';
    const s = JSON.stringify(ans, null, 1); $('out').value = s;
    $('dl_link').href = 'data:application/json,' + encodeURIComponent(s); return; }
  $('main').hidden = false; $('end').hidden = true; $('t').textContent = 'pair ' + (i + 1) + ' of ' + N;
  $('l').src = 'p' + pad(i + 1) + '-l.png'; $('r').src = 'p' + pad(i + 1) + '-r.png';
  $('dl').value = ans[i] ? ans[i].defects_left : 0; $('dr').value = ans[i] ? ans[i].defects_right : 0; }
function say(b) { ans[i] = {pair: i + 1, better: b, defects_left: +$('dl').value, defects_right: +$('dr').value}; i++; show(); }
function back() { if (i > 0) { i--; show(); } }
for (const id of ['l', 'r']) $(id).onclick = e => window.open(e.target.src);
document.onkeydown = e => { if (e.target.tagName == 'INPUT') return;
  if (e.key == '1') say('left'); if (e.key == '2') say('same'); if (e.key == '3') say('right'); };
show();
</script>"""

def make(a, b, work, seed):
    names = sorted(n for n in os.listdir(a) if n.endswith(".png") and os.path.exists(os.path.join(b, n)))
    if not names: sys.exit("no PNG file has the same name in both folders")
    rnd = random.Random(seed); rnd.shuffle(names); os.makedirs(work, exist_ok=True); key = []
    for i, n in enumerate(names, 1):
        left = rnd.choice("AB"); right = "B" if left == "A" else "A"
        shutil.copyfile(os.path.join(a if left == "A" else b, n), os.path.join(work, "p%02d-l.png" % i))
        shutil.copyfile(os.path.join(a if right == "A" else b, n), os.path.join(work, "p%02d-r.png" % i))
        key.append({"pair": i, "file": n, "left": left, "right": right})
    json.dump({"a": os.path.abspath(a), "b": os.path.abspath(b), "pairs": key}, open(os.path.join(work, "blind-key.json"), "w"), indent=1)
    open(os.path.join(work, "blind.html"), "w").write(PAGE.replace("__N__", str(len(names))))
    print("%d pairs. Open %s" % (len(names), os.path.join(os.path.abspath(work), "blind.html")))

def numbers(key, answers):
    """pure: the counts of B from the key and the answers"""
    side = {k["pair"]: k for k in key["pairs"]}; n = {"better": 0, "worse": 0, "same": 0, "defects_a": 0, "defects_b": 0}
    seen = set()
    for x in answers:
        k = side[x["pair"]]
        if x["pair"] in seen: raise ValueError("pair %d has two answers" % x["pair"])
        seen.add(x["pair"])
        if x["better"] == "same": n["same"] += 1
        elif x["better"] in ("left", "right"): n["better" if k[x["better"]] == "B" else "worse"] += 1
        else: raise ValueError("pair %d: better must be left, right or same" % x["pair"])
        n["defects_" + k["left"].lower()] += int(x["defects_left"]); n["defects_" + k["right"].lower()] += int(x["defects_right"])
    if seen != set(side): raise ValueError("%d of %d pairs have an answer" % (len(seen), len(side)))
    return n

def opt(name, default):
    return int(sys.argv[sys.argv.index(name) + 1]) if name in sys.argv else default

def check(work, answers):
    n = numbers(json.load(open(os.path.join(work, "blind-key.json"))), json.load(open(answers)))
    limit, defects, min_better = opt("--limit", 4), opt("--defects", 1), opt("--min-better", 0)
    total = n["better"] + n["worse"] + n["same"]
    print("pairs %d: B better %d, B worse %d, same %d" % (total, n["better"], n["worse"], n["same"]))
    print("worse minus better: %d (limit %d)" % (n["worse"] - n["better"], limit))
    print("hard defects: A %d, B %d, B minus A %d (limit %d)" % (n["defects_a"], n["defects_b"], n["defects_b"] - n["defects_a"], defects))
    if min_better: print("B better in %d pairs (at least %d)" % (n["better"], min_better))
    ok = n["worse"] - n["better"] <= limit and n["defects_b"] - n["defects_a"] <= defects and n["better"] >= min_better
    print("blind test: %s" % ("PASS" if ok else "FAIL")); sys.exit(0 if ok else 1)

def selftest():
    """two controls with a known answer: B always better passes, B always worse fails"""
    key = {"pairs": [{"pair": i, "file": "x", "left": "AB"[i % 2], "right": "BA"[i % 2]} for i in range(1, 25)]}
    pick = lambda want: [{"pair": k["pair"], "better": "left" if k["left"] == want else "right", "defects_left": 0, "defects_right": 0} for k in key["pairs"]]
    assert numbers(key, pick("B")) == {"better": 24, "worse": 0, "same": 0, "defects_a": 0, "defects_b": 0}
    assert numbers(key, pick("A"))["worse"] == 24
    d = pick("A"); d[0]["defects_left"] = 3; assert numbers(key, d)["defects_" + key["pairs"][0]["left"].lower()] == 3
    try: numbers(key, pick("A")[:5]); raise SystemExit("a short answer file must fail")
    except ValueError: pass
    print("selftest: ok")

if __name__ == "__main__":
    cmd = sys.argv[1] if len(sys.argv) > 1 else ""
    if cmd == "make" and len(sys.argv) >= 5: make(sys.argv[2], sys.argv[3], sys.argv[4], opt("--seed", 1))
    elif cmd == "check" and len(sys.argv) >= 4: check(sys.argv[2], sys.argv[3])
    elif cmd == "selftest": selftest()
    else: sys.exit(__doc__)
