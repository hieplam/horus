#!/usr/bin/env python3
"""Check that the body of a pull request has its proof.

The proof of a piece of work is the `## Verify` section of its pull request
(AGENTS.md, section "Feature work"). The section names three parts: Red, Green
and Stub check. This script fails a body with no such section, or with a
section that does not name each part.

    python scripts/pr-verify.py               the CI step
    python scripts/pr-verify.py --self-test   run the cases of this file

The CI step reads the body from the environment variable PR_BODY and the login
of the author from PR_AUTHOR. A pull request of release-please has no proof:
the step passes when the author is github-actions[bot].

The script does not check that the output in the section is true. A person or
an agent reads the section before the merge.
"""
from __future__ import annotations

import argparse
import os
import re
import sys

PARTS = ("Red", "Green", "Stub check")
RELEASE_AUTHOR = "github-actions[bot]"

HELP = """The body of a pull request needs this section (AGENTS.md, "Feature work"):

## Verify

- **Red:** the command before the change, and the failure that it shows. Or "not applicable" and the reason.
- **Green:** the command after the change, and its literal output.
- **Stub check:** why an empty change fails the Green command."""


def verify_section(body: str) -> str | None:
    """The text below the heading `## Verify`, up to the next `## ` heading."""
    lines = body.replace("\r\n", "\n").split("\n")
    start = None
    fence = False
    for i, line in enumerate(lines):
        if line.lstrip().startswith("```"):
            fence = not fence
            continue
        if fence:
            continue
        if start is None:
            if re.fullmatch(r"## Verify\s*", line):
                start = i + 1
        elif line.startswith("## "):
            return "\n".join(lines[start:i])
    return None if start is None else "\n".join(lines[start:])


def named(part: str, section: str) -> bool:
    """A part is named by a label: a heading, a bold text or a list item that starts with its name."""
    label = re.compile(r"^\s*(?:#{3,6}\s+|[-*]\s+)?(?:\*\*)?" + re.escape(part) + r"\b", re.M)
    return bool(label.search(section))


def findings(body: str) -> list[str]:
    section = verify_section(body or "")
    if section is None:
        return ["the body has no `## Verify` section"]
    return [f"the `## Verify` section does not name the part `{p}`" for p in PARTS if not named(p, section)]


FULL = "Closes #1\n\n## Verify\n\n- **Red:** `go test` fails.\n- **Green:** `go test` prints ok.\n- **Stub check:** an empty change fails.\n\n## Decisions\n\nNone.\n"
CASES = [
    ("the three parts as bold list items", FULL, 0),
    ("the three parts as headings", "## Verify\n\n### Red\nx\n### Green\ny\n### Stub check\nz\n", 0),
    ("a part with more words in its label", FULL.replace("**Green:**", "**Green, part 1 (this PR):**"), 0),
    ("Windows line ends", FULL.replace("\n", "\r\n"), 0),
    ("an empty body", "", 1),
    ("no Verify section", "Closes #1\n\nThe tests pass.\n", 1),
    ("the heading only", "## Verify\n\nThe suite is green.\n", 3),
    ("no Stub check", FULL.replace("- **Stub check:** an empty change fails.\n", ""), 1),
    ("the parts are in another section", "## Verify\n\nSee below.\n\n## Notes\n\n- **Red:** a\n- **Green:** b\n- **Stub check:** c\n", 3),
    ("the heading is only in a code block", "```\n## Verify\n- **Red:** a\n- **Green:** b\n- **Stub check:** c\n```\n", 1),
    ("the words are only in a sentence", "## Verify\n\nThe Red, the Green and the Stub check are fine.\n", 3),
]


def self_test() -> int:
    bad = 0
    for name, body, want in CASES:
        got = len(findings(body))
        if got != want:
            bad += 1
            print(f"FAIL {name}: {got} finding(s), want {want}")
    print(f"pr-verify self-test: {len(CASES) - bad} of {len(CASES)} passed")
    return 1 if bad else 0


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--self-test", action="store_true", help="run the cases of this file")
    args = ap.parse_args()
    if args.self_test:
        return self_test()
    if os.environ.get("PR_AUTHOR", "") == RELEASE_AUTHOR:
        print(f"pr-verify: skipped, the author is {RELEASE_AUTHOR}")
        return 0
    found = findings(os.environ.get("PR_BODY", ""))
    for f in found:
        print(f"pr-verify: {f}")
    print(f"pr-verify: {len(found)} finding(s)")
    if found:
        print(HELP)
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main())
