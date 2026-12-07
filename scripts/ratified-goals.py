#!/usr/bin/env python3
"""Refuse a change to the ratified goal of a merged spec.

The section "## Ratified goal" of a spec docs/specs/<spec stem>.md holds what
the owner ratified: the goal rows with their outcome, oracle, threshold and
ratchet, and what "done" means. After the merge of the spec, only the owner
changes it (AGENTS.md, section "Goal suites").

    python scripts/ratified-goals.py --base <commit>   the CI step
    python scripts/ratified-goals.py --self-test       run the cases of this file

--base   Compares the section of each spec on the commit with the section on
         HEAD. A spec that is not on the commit is new, and the step leaves it.
         It prints one line for each changed section and exits 1 when there is
         one. With the label "owner-ratified" on the pull request, it prints
         the same lines and exits 0. The step reads the labels as a JSON list
         from the environment variable PR_LABELS.
--root   The repo root. Default: the repo of this script.

The section starts at the line "## Ratified goal" and ends before the next
line that starts with "## ". The step compares the lines without the spaces at
their ends, so a change of the line endings is no finding.
"""
from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
HEADING = "## Ratified goal"
LABEL = "owner-ratified"
SPECS = "docs/specs"


def section(text: str | None) -> list[str] | None:
    """The lines of the section "Ratified goal", or None when the text has no such section."""
    if text is None:
        return None
    out: list[str] | None = None
    for line in text.splitlines():
        line = line.rstrip()
        if line.startswith("## "):
            if out is not None:
                break
            if line.startswith(HEADING):
                out = [line]
        elif out is not None:
            out.append(line)
    if out is None:
        return None
    while out and not out[-1]:
        out.pop()
    return out


def finding(rel: str, before: str | None, after: str | None) -> str | None:
    """The finding for one spec, or None. `before` is the text on the base commit, `after` the text on HEAD."""
    old = section(before)
    if old is None:
        return None  # a new spec, or a spec with no ratified goal on the base commit
    new = section(after)
    if new == old:
        return None
    if after is None:
        return f"{rel}: ratified-goal: the pull request deletes a spec with a ratified goal"
    if new is None:
        return f"{rel}: ratified-goal: the pull request removes the section \"{HEADING}\""
    changed = sum(1 for line in old if line not in new) + sum(1 for line in new if line not in old)
    return f"{rel}: ratified-goal: the pull request changes {changed} line(s) of the section \"{HEADING}\""


def labels_of(raw: str) -> list[str]:
    try:
        value = json.loads(raw or "[]")
    except ValueError:
        return []
    return [str(v) for v in value] if isinstance(value, list) else []


def git(root: Path, *args: str) -> subprocess.CompletedProcess:
    return subprocess.run(["git", "-C", str(root), *args], capture_output=True, text=True, encoding="utf-8", errors="replace")


def show(root: Path, commit: str, rel: str) -> str | None:
    got = git(root, "show", f"{commit}:{rel}")
    return got.stdout if got.returncode == 0 else None


def base(root: Path, commit: str, labels: list[str]) -> int:
    diff = git(root, "diff", "--name-only", "--no-renames", commit, "HEAD", "--", SPECS)
    if diff.returncode != 0:
        print(f"ratified-goals: git diff against {commit} failed: {diff.stderr.strip()}")
        return 1
    findings = []
    for rel in diff.stdout.splitlines():
        if not rel.endswith(".md"):
            continue
        f = finding(rel, show(root, commit, rel), show(root, "HEAD", rel))
        if f:
            findings.append(f)
    for f in findings:
        print(f)
    print(f"ratified-goals: {len(findings)} finding(s)")
    if not findings:
        return 0
    if LABEL in labels:
        print(f"ratified-goals: allowed, the pull request has the label {LABEL}")
        return 0
    print(
        f"Only the owner changes a ratified goal. An agent shows the measurement and the row that it proposes, "
        f"and waits. The owner adds the label {LABEL} to the pull request, and this step passes."
    )
    return 1


GOAL = "# Spec\n\n## Ratified goal (owner, 2026-01-02)\n\n| Row | Threshold |\n|---|---|\n| `speech-real` | at most 0.17 |\n\n**Done** means: 1 row passes.\n\n## Design\n\nText.\n"

# (name, the text on the base commit, the text on HEAD, the part of the finding or None)
CASES = [
    ("the same spec", GOAL, GOAL, None),
    ("a new spec", None, GOAL, None),
    ("a spec with no ratified goal on the base commit", "# Spec\n\n## Design\n\nText.\n", GOAL, None),
    ("a change outside the section", GOAL, GOAL.replace("Text.", "More text."), None),
    ("the block of a finished phase before the section", GOAL, GOAL.replace("# Spec\n", "# Spec\n\n> **Record of a finished phase.** Done.\n"), None),
    ("other line endings", GOAL, GOAL.replace("\n", "\r\n"), None),
    ("a changed threshold", GOAL, GOAL.replace("0.17", "0.344"), "changes 2 line(s)"),
    ("a removed row", GOAL, GOAL.replace("| `speech-real` | at most 0.17 |\n", ""), "changes 1 line(s)"),
    ("a new row", GOAL, GOAL.replace("|---|---|\n", "|---|---|\n| `speech-fast` | at most 5 s |\n"), "changes 1 line(s)"),
    ("a changed Done sentence", GOAL, GOAL.replace("1 row passes", "the owner agrees"), "changes 2 line(s)"),
    ("a changed heading of the section", GOAL, GOAL.replace("(owner, 2026-01-02)", "(owner, 2026-02-03)"), "changes 2 line(s)"),
    ("a removed section", GOAL, "# Spec\n\n## Design\n\nText.\n", "removes the section"),
    ("a deleted spec", GOAL, None, "deletes a spec"),
]


def self_test() -> int:
    bad = 0
    for name, before, after, want in CASES:
        got = finding("docs/specs/x.md", before, after)
        ok = got is None if want is None else (got is not None and want in got)
        if not ok:
            bad += 1
            print(f"FAIL {name}: got {got!r}, want {want!r}")
    for raw, want in (('["owner-ratified", "x"]', True), ("[]", False), ("", False), ("not json", False), ('"owner-ratified"', False)):
        if (LABEL in labels_of(raw)) != want:
            bad += 1
            print(f"FAIL labels {raw!r}: want {want}")
    total = len(CASES) + 5
    print(f"ratified-goals self-test: {total - bad} of {total} passed")
    return 1 if bad else 0


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    mode = ap.add_mutually_exclusive_group(required=True)
    mode.add_argument("--base", metavar="COMMIT", help="the CI step: compare the specs on COMMIT with the specs on HEAD")
    mode.add_argument("--self-test", action="store_true", help="run the cases of this file")
    ap.add_argument("--root", type=Path, help="the repo root")
    args = ap.parse_args()
    if args.self_test:
        return self_test()
    return base(args.root or ROOT, args.base, labels_of(os.environ.get("PR_LABELS", "")))


if __name__ == "__main__":
    sys.exit(main())
