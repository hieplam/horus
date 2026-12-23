
"""Score one reader on the blind set of blind.py. Pure text work: the form NFC, split at
white space, align the words, list the pairs of words that differ.

usage: score.py <work folder> <read.json> [--check]

read.json is what the reader wrote: one JSON object, the name of each crop (c01 ...) and its text.
The last lines give the numbers of the spec: the controls, then each edit.
With --check, the exit code is 0 only when the reader qualifies (ADR 0063): it wrote each known
text exactly, and it named each changed word of the controls, and only it.
"""
import difflib, json, os, sys, unicodedata
S = sys.argv[1]; key = json.load(open(S + "/blind-key.json")); read = json.load(open(sys.argv[2]))
fx = json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "fixture", "fixture.json"))); want = {r["id"]: (r["text"] if r["kind"] == "keep" else "") for r in fx["regions"] if r["kind"] in ("keep", "remove")}
def words(s): return unicodedata.normalize("NFC", s).split()
def differ(a, b):
    """the pairs (word of a, word of b) that differ; '' for a word that is missing on one side"""
    a, b = words(a), words(b); out = []
    for op, i0, i1, j0, j1 in difflib.SequenceMatcher(None, a, b, autojunk=False).get_opcodes():
        if op == "equal": continue
        n = max(i1 - i0, j1 - j0)
        for k in range(n):
            out.append((a[i0 + k] if i0 + k < i1 else "", b[j0 + k] if j0 + k < j1 else ""))
    return out
tot = {}
def add(k, ok): t = tot.setdefault(k, [0, 0]); t[0] += ok; t[1] += 1
for name in sorted(key):
    k = key[name]; got = read.get(name, "<no answer>"); rid = k["region"]
    if k["set"] in ("source", "control"):
        exact = words(got) == words(k["in_crop"]); add("reader exact on " + k["set"], exact)
        line = "%s %-8s %-13s reader %s" % (name, k["set"], rid, "EXACT" if exact else "WRONG %s" % differ(k["in_crop"], got))
        if k["set"] == "control":
            d_true, d_got = differ(want[rid], k["in_crop"]), differ(want[rid], got)
            add("control: the changed word is named, and only it", d_true == d_got)
            line += " | change %s -> named %s" % (d_true, d_got)
        print(line)
    else:
        d = differ(want[rid], got); kind = "keep" if want[rid] else "remove"
        add("%s: %s regions with no word that differs" % (k["set"], kind), not d)
        nw = len(words(want[rid])); tot.setdefault("%s: words that differ (keep)" % k["set"], [0, 0])
        if kind == "keep": t = tot["%s: words that differ (keep)" % k["set"]]; t[0] += len(d); t[1] += nw
        print("%s %-8s %-13s %s" % (name, k["set"], rid, "same" if not d else "DIFFERS %s" % d))
print()
for k in sorted(tot): print("%-60s %d of %d" % (k, tot[k][0], tot[k][1]))
if "--check" in sys.argv:
    gates = ["reader exact on source", "reader exact on control", "control: the changed word is named, and only it"]
    ok = all(k in tot and tot[k][0] == tot[k][1] and tot[k][1] > 0 for k in gates)
    print("reader: %s" % ("QUALIFIED" if ok else "NOT QUALIFIED: it did not pass each control"))
    sys.exit(0 if ok else 1)
