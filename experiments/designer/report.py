"""Combine the run logs and print accuracy by test group."""

import json
import re
import statistics
import sys
from collections import Counter
from pathlib import Path

from cases import cases
from data import FORMATS
from validate import parse


def canonical(rows):
    # All reference label edits are independent edits to pre-existing fields.
    # Keep creation order because it determines the home entity and form layout.
    return sorted(r for r in rows if r[0] == "label") + [
        r for r in rows if r[0] != "label"
    ]


def recovered(row, fmt):
    if row["result"] != "syntax":
        return False
    answer = re.sub(r"^`{3}\w*\s*|\s*`{3}$", "", row["answer"].strip())
    try:
        return parse(answer, fmt) == parse(
            cases[row["case"] - 1][2].replace(";", "\n"), "lines"
        )
    except ValueError:
        return False


def direct(root, prefix, models):
    for model in models:
        for fmt in FORMATS:
            name = f"{model}-{fmt}"
            rows = [
                json.loads(line)
                for line in (root / f"{name}.jsonl").read_text().splitlines()
            ]
            assert [r["case"] for r in rows] == list(
                range(1, 7 if model == "routed" else len(cases) + 1)
            )
            for row in rows:
                if row["result"] == "wrong":
                    expected = parse(
                        cases[row["case"] - 1][2].replace(";", "\n"), "lines"
                    )
                    if canonical(parse(row["answer"], fmt)) == canonical(expected):
                        row.update(result="exact", reordered=True)
            counts = Counter(r["result"] for r in rows)
            groups = [
                sum(r["result"] == "exact" for r in group)
                for group in (rows[:6], rows[6:18], rows[18:])
            ]
            elapsed = statistics.median(r["seconds"] for r in rows)
            print(
                prefix + name,
                groups,
                dict(counts),
                round(elapsed, 3),
                sum(r["tokens"] or 0 for r in rows),
                sum(recovered(r, fmt) for r in rows),
            )
            for row in rows:
                yield {"run": prefix + name, "calls": 1, **row}


def report(root):
    yield from direct(root, "", ["apple"])
    yield from direct(root, "0.8B-", ["base", "tuned", "routed"])
    yield from direct(root / "large", "2B-", ["base", "tuned", "routed"])
    guide = [
        json.loads(line) for line in (root / "guide.jsonl").read_text().splitlines()
    ]
    assert len(guide) == len(cases)
    for i, (r, (_, _, target)) in enumerate(zip(guide, cases, strict=True), 1):
        expected = parse(target.replace(";", "\n"), "lines")
        r["result"] = (
            "failed"
            if r.get("failure")
            else ("exact" if canonical(r["edits"]) == canonical(expected) else "wrong")
        )
        if r["result"] == "exact" and r["edits"] != expected:
            r["reordered"] = True
        yield {"run": "apple-guide", "case": i, **r}
    print(
        "guide",
        [
            Counter(r["result"] for r in group)
            for group in (guide[:6], guide[6:18], guide[18:])
        ],
    )
    wizard = [
        json.loads(line) for line in (root / "wizard.jsonl").read_text().splitlines()
    ]
    assert len(wizard) == 18
    print(
        "wizard",
        sum(r.get("actual") == r["expected"] for r in wizard),
        statistics.median(r["seconds"] for r in wizard),
    )
    for r in wizard:
        yield {
            "run": "apple-wizard",
            "round": r["round"],
            "scenario": r["scenario"],
            "result": "exact" if r.get("actual") == r["expected"] else "failed",
            "seconds": round(r["seconds"], 3),
            "calls": r["calls"],
            "failures": r["failures"],
        }


def consensus(results, size):
    """Count only independently valid proposals from both serializations."""
    accepted = {}
    for fmt in FORMATS:
        accepted[fmt] = {
            r["case"]: (canonical(parse(r["answer"], fmt)), r["result"])
            for r in results
            if r["run"] == f"{size}-tuned-{fmt}" and r["result"] in {"exact", "wrong"}
        }
    first, second = (accepted[fmt] for fmt in FORMATS)
    return Counter(
        result
        for i, (rows, result) in first.items()
        if i in second and rows == second[i][0]
    )


if __name__ == "__main__":
    results = list(report(Path(sys.argv[1])))
    for size in ("0.8B", "2B"):
        print(size, "both formats agree", consensus(results, size))
    Path(sys.argv[2]).write_text(
        "".join(json.dumps(r, ensure_ascii=False) + "\n" for r in results)
    )
