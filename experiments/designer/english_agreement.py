"""Exploratory agreement among three checkpoints of one training run."""

import json
from collections import Counter, defaultdict
from pathlib import Path

from report import canonical
from validate import parse


def agreement(path):
    votes = defaultdict(list)
    for line in path.read_text().splitlines():
        r = json.loads(line)
        if r["step"] in (125, 500, 1250):
            votes[r["case"]].append(r)
    results = Counter()
    for rows in votes.values():
        assert sorted(r["step"] for r in rows) == [125, 500, 1250]
        counts = Counter()
        outcomes = {}
        for row in rows:
            if row["result"] in ("wrong", "exact"):
                plan = json.dumps(canonical(parse(row["answer"], "lines")))
                counts[plan] += 1
                outcomes[plan] = row["result"]
        accepted = [outcomes[p] for p, n in counts.items() if n >= 2]
        results[accepted[0] if accepted else "abstain"] += 1
    return results


if __name__ == "__main__":
    for name in ["english", "english_varied"]:
        for split in ["results", "confirm"]:
            print(
                name,
                split,
                agreement(Path(__file__).with_name(f"{name}_{split}.jsonl")),
            )
