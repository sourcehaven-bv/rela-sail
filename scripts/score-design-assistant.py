"""Score a complete JSONL run of scripts/benchmark-design-assistant."""
import csv
import json
import statistics
import sys
from itertools import product

focused = "--focused" in sys.argv
mixed = "--mixed" in sys.argv
wizard = mixed or focused or "--wizard" in sys.argv
flows = ("baseline", "idempotent", "quorum", "wizard", "stageVote", "adaptive") if wizard else (
    "structured", "flat", "single", "pair")
if focused:
    flows = ("wizard", "stageVote", "adaptive")
cases = ("create", "extend", "remove", "mixed") + (("trips", "planning") if wizard else ())
if mixed:
    flows = ("wizard", "combined", "split", "fieldVote")
    cases = ("mixed", "same", "reverse", "two", "keep", "only")
if mixed:
    flows = ("wizard", "combined", "split", "fieldVote", "routed")
    cases = ("mixed", "same", "reverse", "two", "keep", "only")


def score(row):
    initial, expected, actual = row["initial"], row["expected"], row.get("actual")

    def normalize(schema):
        result = {}
        for key, value in schema.items():
            if key not in initial:
                # The requests specify new keys and types, not their display labels.
                if "." not in key:
                    value = ""
                else:
                    kind, _, choices, required = value.split("|", 3)
                    value = (kind, choices, required)
            result[key] = value
        return result

    requested = {k for k in initial.keys() | expected.keys() if initial.get(k) != expected.get(k)}
    changed = {k for k in initial.keys() | actual.keys() if initial.get(k) != actual.get(k)} if actual is not None else set()
    observed = normalize(initial if actual is None else actual)
    target = normalize(expected)
    wrong = {k for k in requested if observed.get(k) != target.get(k)}
    extra = changed - requested
    matched = actual is not None and observed == target
    return dict(
        round=row["round"], scenario=row["scenario"], flow=row["flow"],
        success=int(row["complete"] and matched),
        exact=int(row["complete"] and actual == expected),
        complete=int(row["complete"]), reopened=int(actual is not None),
        matched=int(matched), seconds=round(row["seconds"], 3),
        calls=row["calls"], corrections=row["corrections"],
        output_bytes=sum(len(s.encode()) for s in row["outputs"]),
        missing_or_wrong=" ".join(sorted(wrong)), unexpected=" ".join(sorted(extra)),
        rejected=len(row["failures"]),
        **({key: row[key] for key in ("fresh", "ignored", "votes", "splits")} if wizard else {}),
    )


def main():
    rows = [score(json.loads(line)) for line in sys.stdin]
    if sorted((r["round"], r["scenario"], r["flow"]) for r in rows) != sorted(product(range(1, 4), cases, flows)):
        sys.exit(f"Expected three full rounds of {len(cases)} cases and {len(flows)} methods")
    writer = csv.DictWriter(sys.stdout, fieldnames=rows[0].keys(), lineterminator="\n")
    writer.writeheader()
    writer.writerows(rows)
    for flow in flows:
        trials = [r for r in rows if r["flow"] == flow]
        counts = {key: sum(r[key] for r in trials) for key in
                  ("success", "exact", "complete", "reopened", "matched", "calls", "corrections")}
        if wizard:
            counts.update({key: sum(r[key] for r in trials) for key in ("fresh", "ignored", "votes", "splits")})
        counts["unexpected"] = sum(bool(r["unexpected"]) for r in trials)
        per_case = [sum(r["success"] for r in trials if r["scenario"] == case) for case in cases]
        medians = {key: statistics.median(r[key] for r in trials) for key in ("seconds", "output_bytes")}
        print(flow, counts, per_case, medians, file=sys.stderr)


if __name__ == "__main__":
    main()
