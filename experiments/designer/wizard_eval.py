"""Feed only schema and English request to the model. Score after generation."""

import json
import os
import statistics
import subprocess
import sys
import tempfile
import time
from collections import Counter
from pathlib import Path

from english_run import cases


def run(root):
    executable = "guide"
    with (root / "wizard.jsonl").open("w") as out:
        for i, (_, schema, request, _) in enumerate([*cases(), *cases(True)], 1):
            payload = json.dumps([schema, request]) + "\n"
            start = time.monotonic()
            try:
                with tempfile.TemporaryDirectory() as temp:
                    reply = subprocess.run(
                        [root / executable],
                        input=payload,
                        text=True,
                        timeout=90,
                        check=True,
                        capture_output=True,
                        env={**os.environ, "TMPDIR": temp},
                    )
                result = json.loads(reply.stdout)
            except (subprocess.TimeoutExpired, subprocess.CalledProcessError) as error:
                result = {"failure": type(error).__name__}
            print(
                json.dumps(
                    {"case": i, "seconds": round(time.monotonic() - start, 3), **result}
                ),
                file=out,
                flush=True,
            )
            if i == 1 and result.get("failure") in (
                "CalledProcessError",
                "TimeoutExpired",
            ):
                raise RuntimeError("check runner")


def score(root, path):
    examples = [*cases(), *cases(True)]
    rows = [json.loads(line) for line in path.read_text().splitlines()]
    if [r["case"] for r in rows] != list(range(1, len(examples) + 1)):
        raise ValueError(f"{path}: incomplete or unordered run")
    inputs = []
    counts = Counter()
    for r, (_, _, request, expected) in zip(rows, examples, strict=True):
        edits = r.get("edits", [])
        inputs.append(
            json.dumps(
                {
                    "request": request,
                    "expected": expected,
                    "edits": edits,
                    "failed": bool(r.get("failure")),
                }
            )
        )
        gold = Counter(tuple(row) for row in expected if row != ["noop"])
        actual = Counter(tuple(row) for row in edits if row != ["noop"])
        counts["matched"] += (gold & actual).total()
        counts["requested"] += gold.total()
        counts["proposed"] += actual.total()
        counts["failed"] += int(bool(r.get("failure")))
    output = subprocess.run(
        [root / "score"],
        input="\n".join(inputs) + "\n",
        text=True,
        check=True,
        capture_output=True,
    )
    successes = set()
    unsafe = []
    for row, line, (group, *_) in zip(
        rows, output.stdout.splitlines(), examples, strict=True
    ):
        metrics = json.loads(line)
        if metrics["exact"]:
            successes.add(row["case"])
            counts[group] += 1
        if metrics["unexpected"]:
            unsafe.append(row["case"])
    print(
        path,
        len(successes),
        "exact",
        dict(counts),
        "flagged",
        unsafe,
        "median",
        statistics.median(r["seconds"] for r in rows),
    )
    return successes


if __name__ == "__main__":
    root = Path(sys.argv[1])
    paths = list(map(Path, sys.argv[2:]))
    if not paths:
        run(root)
        paths = [root / "wizard.jsonl"]
    before = score(root, paths[0])
    for path in paths[1:]:
        after = score(root, path)
        print("Gained", sorted(after - before), "lost", sorted(before - after))
