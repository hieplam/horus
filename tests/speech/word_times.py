"""word_times: measure the field words of generate_speech with the real speech models (ADR 0055).

It starts '<horus> mcp' over stdio and calls generate_speech, as an agent does. Each text is 3 of the fixed sentences
of tests/speech/sentences.json, one after the other, and each text is spoken in each voice of --voices. For each audio
file it checks the contract of the field: one entry for each word of the text, times that never go back, and no time
after audio_seconds. Then it measures the error at each place where one sentence ends and the next sentence starts:

- ffmpeg (the filter silencedetect, -40 dB, 0.12 s) finds the pauses of the file. horus does not give them.
- The pause of a place is the longest pause between the start of the last word of the sentence and the end of the
  first word of the next sentence. A place without a pause is counted, and it has no error.
- The start error is the start of the first word of the next sentence minus the end of the pause.
- The end error is the end of the last word of the sentence minus the start of the pause.
- A cut in a sentence is a start of the next sentence that is before the start of the pause: a cut of the audio at
  that time removes the end of the sentence before.

A word that starts in a pause has silence before its sound. The script counts these words in the whole file, for each
value of the field aligned: the start of the word is in a pause that ffmpeg finds, or at the start of the pause with the
end of the word after it. EDGE is the tolerance: horus and ffmpeg do not find the same edge of a pause to the millisecond.

    python tests/speech/word_times.py --horus <horus program> [--out <folder>] [--voices "Hải Đăng,Mai Anh"]

It uses the real speech folder of the user (HORUS_SPEECH_DIR, default <user folder>/speech) and no stack. ffmpeg must
be on the PATH. Needs the Python package mcp of tests/requirements.txt. The last line is, for example:

    word_times: 20 files, 0 contract failures, 68 places, start error median 30 ms (worst 120 ms), end error median 40 ms (worst 200 ms), 0 cuts in a sentence, starts in a pause: 0 of 120 words with aligned false, 2 of 924 with aligned true
"""
from __future__ import annotations

import argparse
import asyncio
import json
import os
import re
import shutil
import statistics
import subprocess
import sys
import tempfile
import unicodedata
from pathlib import Path

from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client

HERE = Path(__file__).resolve().parent
WORKFLOW = "vi-speech"
VOICES = "Hải Đăng,Mai Anh,Quang Sơn,Ngọc Huyền"
LIMIT = 3600.0  # seconds
EDGE = 0.02  # seconds


def words_of(text: str) -> list[str]:
    """The words of a text by the rule of wrong_word_share: no [tag], and each run of letters and digits is a word."""
    text = unicodedata.normalize("NFC", re.sub(r"\[[^\]]*\]", " ", text))
    return re.findall(r"[^\W_]+", text)


def pauses_of(path: Path) -> list[tuple[float, float]]:
    r = subprocess.run([shutil.which("ffmpeg") or "ffmpeg", "-nostdin", "-i", str(path), "-af",
                        "silencedetect=noise=-40dB:d=0.12", "-f", "null", "-"],
                       capture_output=True, text=True, encoding="utf-8", errors="replace")
    starts = [float(x) for x in re.findall(r"silence_start: (-?[\d.]+)", r.stderr)]
    ends = [float(x) for x in re.findall(r"silence_end: (-?[\d.]+)", r.stderr)]
    return list(zip(starts, ends))


def contract(text: str, r: dict) -> list[str]:
    """The parts of the contract of the field words that the result r breaks."""
    words, want = r.get("words") or [], words_of(text)
    broken = []
    if [w["word"] for w in words] != want:
        broken.append(f"{len(words)} entries for {len(want)} words of the text")
    times = [t for w in words for t in (w["start"], w["end"])]
    if times != sorted(times) or (times and times[0] < 0):
        broken.append("a time goes back")
    if times and times[-1] > r["audio_seconds"]:
        broken.append(f"the last end {times[-1]} is after audio_seconds {r['audio_seconds']}")
    return broken


def places(text: str, r: dict, pauses: list[tuple[float, float]]) -> list[dict]:
    """One entry for each place where a sentence ends and the next one starts."""
    out, words, first = [], r["words"], 0
    for sentence in re.split(r"(?<=[.!?])\s+", text)[:-1]:
        first += len(words_of(sentence))
        last_word, next_word = words[first - 1], words[first]
        between = [p for p in pauses if p[1] > last_word["start"] and p[0] < next_word["end"]]
        place = {"next": next_word["word"], "start": next_word["start"], "aligned": next_word["aligned"] and last_word["aligned"]}
        if between:
            p = max(between, key=lambda p: p[1] - p[0])
            place.update(pause=p, start_error=round(next_word["start"] - p[1], 3), end_error=round(last_word["end"] - p[0], 3),
                         cut_in_sentence=next_word["start"] < p[0] - 0.001)
        out.append(place)
    return out


def starts_in_pause(words: list[dict], pauses: list[tuple[float, float]]) -> list[dict]:
    """The words whose start is in a pause: there is silence between the start and the sound of the word."""
    return [w for w in words
            if any(a - EDGE <= w["start"] < b - EDGE and w["end"] > a + EDGE for a, b in pauses)]


async def run(args: argparse.Namespace, out: Path) -> int:
    fixed = [s["text"] for s in json.loads((HERE / "sentences.json").read_text(encoding="utf-8"))["sentences"]]
    texts = [" ".join((fixed * 2)[i:i + 3]) for i in range(len(fixed))]
    env = {**os.environ, "HORUS_OUTPUT_DIR": str(out / "horus")}
    env.pop("HORUS_DATABASE_URL", None)
    files, broken, found = 0, 0, []
    silent, count = {True: 0, False: 0}, {True: 0, False: 0}  # by the field aligned: the starts in a pause, all words
    params = StdioServerParameters(command=str(Path(args.horus).resolve()), args=["mcp"], env=env)
    async with stdio_client(params, errlog=sys.stderr) as (read, write):
        async with ClientSession(read, write) as session:
            await session.initialize()
            for voice in [v.strip() for v in args.voices.split(",") if v.strip()]:
                for n, text in enumerate(texts):
                    res = await session.call_tool("generate_speech", {"workflow": WORKFLOW, "text": text, "voice": voice},
                                                  read_timeout_seconds=LIMIT)
                    answer = res.structured_content or {}
                    r = answer.get("result")
                    if not r:
                        sys.exit(f"word_times: generate_speech failed: {answer.get('error')}")
                    files += 1
                    bad = contract(text, r)
                    broken += bool(bad)
                    pauses = pauses_of(Path(r["path"]))
                    here = places(text, r, pauses) if not bad else []
                    found += here
                    early = starts_in_pause(r["words"], pauses)
                    for w in r["words"]:
                        count[w["aligned"]] += 1
                    for w in early:
                        silent[w["aligned"]] += 1
                    aligned = sum(w["aligned"] for w in r["words"])
                    print(f"{voice} text {n + 1}: audio {r['audio_seconds']} s, {len(r['words'])} words, {aligned} aligned, "
                          f"wrong_word_share {r['wrong_word_share']}, call {r['seconds']} s"
                          + "".join(f"\n  CONTRACT: {b}" for b in bad)
                          + "".join(f"\n  before {p['next']!r} at {p['start']}: " + (
                              f"pause {p['pause'][0]:.3f} to {p['pause'][1]:.3f}, start error {p['start_error'] * 1000:+.0f} ms, "
                              f"end error {p['end_error'] * 1000:+.0f} ms" + (", CUT IN THE SENTENCE" if p["cut_in_sentence"] else "")
                              if "pause" in p else "no pause") + ("" if p["aligned"] else " (aligned false)") for p in here)
                          + "".join(f"\n  {w['word']!r} starts in a pause: {w['start']} to {w['end']}"
                                    + ("" if w["aligned"] else " (aligned false)") for w in early))
                    (out / f"{voice}-{n + 1}.json").write_text(json.dumps({"text": text, "result": r, "places": here},
                                                                          ensure_ascii=False, indent=1), encoding="utf-8")
    with_pause = [p for p in found if "pause" in p]
    if not with_pause:
        sys.exit("word_times: no place has a pause: nothing to measure")

    def ms(key: str) -> str:
        errors = sorted(abs(p[key]) * 1000 for p in with_pause)
        return (f"{key.replace('_', ' ')} median {statistics.median(errors):.0f} ms "
                f"(9 of 10 places within {errors[max(0, -(-len(errors) * 9 // 10) - 1)]:.0f} ms, worst {errors[-1]:.0f} ms)")

    cuts = sum(p["cut_in_sentence"] for p in with_pause)
    print(f"word_times: {files} files, {broken} contract failures, {len(found)} places, {len(found) - len(with_pause)} without a pause, "
          f"{ms('start_error')}, {ms('end_error')}, {cuts} cuts in a sentence, "
          f"starts in a pause: {silent[False]} of {count[False]} words with aligned false, "
          f"{silent[True]} of {count[True]} with aligned true")
    return 1 if broken else 0


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--horus", required=True, help="the horus program")
    ap.add_argument("--out", type=Path, help="keep the result of each call in this folder; default: a temporary folder")
    ap.add_argument("--voices", default=VOICES, help=f"the voices, with a comma between them; default: {VOICES}")
    args = ap.parse_args()
    sys.stdout.reconfigure(encoding="utf-8")
    if not shutil.which("ffmpeg"):
        sys.exit("word_times: ffmpeg is not on the PATH")
    with tempfile.TemporaryDirectory(prefix="horus-word-times-") as tmp:
        out = (args.out or Path(tmp)).resolve()
        out.mkdir(parents=True, exist_ok=True)
        return asyncio.run(run(args, out))


if __name__ == "__main__":
    sys.exit(main())
