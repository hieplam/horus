#!/usr/bin/env python3
"""The numbers of one audio file: its length and its mean volume. No GPU. It needs ffmpeg and ffprobe on the PATH.

    python3 tests/music/audio.py <file>                    prints the length in seconds and the mean volume in dB
    python3 tests/music/audio.py <file> --check <seconds>  also compares them with the limits, for a request of <seconds>
    python3 tests/music/audio.py --selftest                each limit with the last value that passes and the first that fails

The limits are those of docs/specs/2026-12-25-generate-music.md ("The limits of the audio check"). The numbers say that
the file has the length of the request and holds sound. They say nothing about how good the music is.

Exit code 0: the numbers were read, and with --check each one passes. 1: a check failed. 2: the file has no audio that
ffprobe and ffmpeg can read.
"""

from __future__ import annotations

import argparse
import re
import subprocess
import sys

LENGTH_PERCENT = (80.0, 105.0)  # the length against the request
VOLUME_DB = (-30.0, -6.0)       # the mean volume


def checks(seconds: float, volume: float, requested: float) -> list[tuple[bool, str]]:
    """Each check of the spec: if it passes, and its line. A pure function."""
    percent = round(100 * seconds / requested, 1)
    volume = round(volume, 1)
    return [(lo <= got <= hi, f"{name} {got:.1f} {unit}, allowed {lo:.1f} to {hi:.1f}")
            for name, got, unit, (lo, hi) in (("length", percent, "% of the request", LENGTH_PERCENT),
                                              ("mean volume", volume, "dB", VOLUME_DB))]


def measure(path: str) -> tuple[float, float]:
    """The length in seconds and the mean volume in dB."""
    probe = subprocess.run(["ffprobe", "-v", "error", "-select_streams", "a:0", "-show_entries", "format=duration", "-of", "csv=p=0", path],
                           capture_output=True, text=True)
    volume = subprocess.run(["ffmpeg", "-hide_banner", "-nostats", "-i", path, "-map", "0:a:0", "-af", "volumedetect", "-f", "null", "-"],
                            capture_output=True, text=True)
    mean = re.search(r"mean_volume: (-?[\d.]+|-inf) dB", volume.stderr)
    try:
        return float(probe.stdout.strip()), float(mean.group(1))
    except (AttributeError, ValueError):
        print(f"no audio in {path}: {(probe.stderr or volume.stderr).strip()[-300:]}", file=sys.stderr)
        sys.exit(2)


def selftest() -> int:
    """The table of the spec: 80.0 and 105.0 % pass, 79.9 and 105.1 % fail; -30.0 and -6.0 dB pass, -30.1 and -5.9 dB fail."""
    failed = 0
    for percent, volume, want in ((80.0, -14.0, True), (79.9, -14.0, False), (105.0, -14.0, True), (105.1, -14.0, False),
                                  (100.0, -30.0, True), (100.0, -30.1, False), (100.0, -6.0, True), (100.0, -5.9, False)):
        got = all(ok for ok, _ in checks(percent * 0.6, volume, 60))
        failed += got != want
        print(f"{'ok' if got == want else 'WRONG'}: {percent} % and {volume} dB -> {'pass' if got else 'fail'}")
    return 1 if failed else 0


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("file", nargs="?")
    ap.add_argument("--check", type=float, metavar="SECONDS", help="the length of the request")
    ap.add_argument("--selftest", action="store_true")
    a = ap.parse_args()
    if a.selftest:
        return selftest()
    if not a.file or (a.check is not None and a.check <= 0):
        ap.error("give one audio file, and a length above 0 with --check")
    seconds, volume = measure(a.file)
    print(f"length {seconds:.2f} s, mean volume {volume:.1f} dB")
    if a.check is None:
        return 0
    rows = checks(seconds, volume, a.check)
    for ok, line in rows:
        print(f"{'PASS' if ok else 'FAIL'}  {line}")
    return 0 if all(ok for ok, _ in rows) else 1


if __name__ == "__main__":
    sys.exit(main())
