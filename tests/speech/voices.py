"""voices: measure each preset voice of the workflow vi-speech, and print the list voice_details of its manifest.

For each voice, it speaks the 5 fixed sentences of tests/speech/sentences.json with VieNeu, --runs times. For each
file, it measures the pitch (the fundamental frequency of the voiced parts, with librosa.pyin) and reads the file back
with the speech recognition model through the function `transcribe` of internal/speechworker/worker.py. Then it prints
one entry for each voice:

    name               the name of the voice, as the package vieneu writes it
    gender             from the voice table of the package: male or female
    region             from the voice table of the package: north, central or south
    style              from the voice table of the package: natural, storytelling or news
    median_pitch_hz    measured: the median of the pitch of all the voiced frames of the files of the voice
    wrong_word_share   measured: the median of the share of wrong words of the files of the voice

The voice table of the package is vieneu/assets/voices_v3_turbo.json. The script copies no field that the table does
not have, and it stops when the table has a value that it does not know. It never reads a fact from the name of a voice.

Run it with the Python of the speech venv, with ffmpeg on the PATH:

    <venv python> tests/speech/voices.py --models <folder> [--out <folder>] [--runs N] [--voice NAME ...]

The last lines are the list voice_details as JSON, for workflows/vi-speech/manifest.json. The folder of --out keeps
each file, and results.jsonl in it keeps the pitch, the transcript and the share of each file.
"""
from __future__ import annotations

import argparse
import json
import os
import re
import statistics
import sys
import tempfile
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import baseline  # noqa: E402  the same load, loudness and word count as the baseline

GENDERS = {"male": "male", "female": "female"}
REGIONS = {"Bắc": "north", "Trung": "central", "Nam": "south"}
STYLES = {"tu_nhien": "natural", "doc_truyen": "storytelling", "tin_tuc": "news"}
PITCH_MIN_HZ, PITCH_MAX_HZ = 55.0, 450.0  # the search range of the pitch: below a low male voice, above a high female voice


def voice_table() -> dict:
    """The presets of the voice table of the package vieneu."""
    import vieneu

    path = Path(vieneu.__file__).parent / "assets" / "voices_v3_turbo.json"
    return json.loads(path.read_text(encoding="utf-8"))["presets"]


def table_facts(name: str, preset: dict) -> dict:
    """gender, region and style of one voice, in English. A value that this script does not know stops it."""
    facts = {}
    for key, known in (("gender", GENDERS), ("region", REGIONS), ("style", STYLES)):
        value = preset.get(key)
        if value is None:
            continue  # the table does not say it, so the entry does not have it
        if value not in known:
            sys.exit(f"voices: the voice {name!r} has {key} {value!r}, which this script does not know")
        facts[key] = known[value]
    return facts


def pitch_frames(path: Path) -> list[float]:
    """The pitch in Hz of each voiced frame of an audio file."""
    import librosa
    import numpy as np

    y, sr = librosa.load(str(path), sr=16000, mono=True)
    f0, voiced, _prob = librosa.pyin(y, fmin=PITCH_MIN_HZ, fmax=PITCH_MAX_HZ, sr=sr, frame_length=1024)
    return [float(x) for x in f0[voiced & ~np.isnan(f0)]]


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--models", type=Path, required=True, help="the folder with vieneu/, codec/ and whisper-small/")
    ap.add_argument("--out", type=Path, default=None, help="where the audio files go; default: a temp folder")
    ap.add_argument("--runs", type=int, default=2, help="speak each sentence this many times for each voice")
    ap.add_argument("--voice", action="append", default=None, help="measure only this voice; repeat it for more")
    args = ap.parse_args()
    models = args.models.resolve()
    sys.stdout.reconfigure(encoding="utf-8", line_buffering=True)

    scratch = Path(tempfile.mkdtemp(prefix="horus-speech-voices-"))
    out_dir = (args.out or scratch / "out").resolve()
    out_dir.mkdir(parents=True, exist_ok=True)
    os.environ["HF_HUB_OFFLINE"] = "1"  # a download fails, so each model comes from the local folder
    os.environ["HF_HOME"] = str(scratch / "empty-hf-cache")
    os.environ.setdefault("HF_HUB_DISABLE_SYMLINKS", "1")

    tts = baseline.load_vieneu(models)
    from faster_whisper import WhisperModel

    stt = WhisperModel(str(models / "whisper-small"), device="cpu", compute_type="int8")
    worker = baseline.worker_module()
    table = voice_table()
    voices = [voice_id for _label, voice_id in tts.list_preset_voices()]
    for name in args.voice or []:
        if name not in voices:
            sys.exit(f"voices: no preset voice {name!r}")
    missing = [v for v in voices if v not in table]
    if missing:
        sys.exit(f"voices: the voice table of the package does not have {missing}")
    sentences = json.loads((HERE / "sentences.json").read_text(encoding="utf-8"))["sentences"]
    print(f"voices: {len(voices)} voices, {len(sentences)} sentences, {args.runs} runs")

    details = []
    results = (out_dir / "results.jsonl").open("w", encoding="utf-8")
    for index, voice in enumerate(args.voice or voices, 1):
        frames: list[float] = []
        shares: list[float] = []
        medians: list[float] = []
        for run in range(1, args.runs + 1):
            for s in sentences:
                clean = re.sub(r"\[[^\]]*\]", lambda m: m.group(0) if m.group(0) in baseline.TAGS else " ", s["text"])
                take = scratch / "take.wav"
                out = out_dir / f"{index:02d}-{s['id']}-{run:02d}.wav"
                started = time.monotonic()
                tts.save(tts.infer(re.sub(r"\s+", " ", clean).strip(), voice=voice), str(take))
                baseline.encode(take, out)
                transcript = worker.transcribe(stt, out)
                share = baseline.wrong_share(s["text"], transcript)
                pitch = pitch_frames(out)
                if not pitch:
                    sys.exit(f"voices: {out} has no voiced frame")
                frames += pitch
                shares.append(share)
                medians.append(statistics.median(pitch))
                results.write(json.dumps({"voice": voice, "run": run, "id": s["id"], "file": out.name,
                                          "median_pitch_hz": round(medians[-1], 1), "voiced_frames": len(pitch),
                                          "wrong": share, "transcript": transcript,
                                          "seconds": round(time.monotonic() - started, 1)}, ensure_ascii=False) + "\n")
                results.flush()
        entry = {"name": voice, **table_facts(voice, table[voice]),
                 "median_pitch_hz": round(statistics.median(frames)),
                 "wrong_word_share": round(statistics.median(shares), 3)}
        details.append(entry)
        print(f"{index:2d} {voice}: pitch {entry['median_pitch_hz']} Hz (the files: {min(medians):.0f} to {max(medians):.0f} Hz), "
              f"wrong words median {entry['wrong_word_share']}, worst {max(shares)}, {len(shares)} files")
    results.close()

    print(f"files: {out_dir} (the pitch, the transcript and the share of each file: results.jsonl)")
    print("voice_details:")
    print(json.dumps(details, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())
