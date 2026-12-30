"""Fixed English holdout. No test feedback is fed to the model."""

import csv
import json
import statistics
import sys
import time
from collections import Counter
from pathlib import Path

from data import question
from report import canonical
from validate import Validator, parse


def cases(confirm=False):
    with (
        Path(__file__)
        .with_name("english_confirm.tsv" if confirm else "english_cases.tsv")
        .open() as source
    ):
        for case in csv.DictReader(source, delimiter="\t"):
            yield (
                case["group"],
                case["schema"],
                case["request"],
                parse(case["target"].replace(";", "\n"), "lines"),
            )


def score(validator, schema, expected, answer):
    try:
        rows = parse(answer, "lines")
    except ValueError as exc:
        return {"result": "syntax", "error": str(exc)}
    error = validator.check(schema, rows)
    unexpected = [
        r
        for r in rows
        if (r[0] == "remove" or (r[0] == "body" and r[-1] == "off"))
        and r not in expected
    ]
    return {
        "result": "invalid"
        if error
        else "exact"
        if canonical(rows) == canonical(expected)
        else "wrong",
        "error": error,
        "unexpected": unexpected,
    }


def evaluate(root, base, step, confirm=False):
    import mlx.core as mx
    import mlx_lm

    mx.set_cache_limit(256 * 1024**2)
    adapter = None
    if step:
        folder = root / f"step-{step}"
        folder.mkdir(exist_ok=True)
        for name, prefix in [
            ("adapter_config.json", ""),
            ("adapters.safetensors", f"{step:07d}_"),
        ]:
            dest = folder / name
            if not dest.is_symlink():
                dest.symlink_to(root / "adapter" / (prefix + name))
        adapter = str(folder)
    model, tok = mlx_lm.load(str(base), adapter_path=adapter)
    validator = Validator(root)
    try:
        with (root / f"{'confirm' if confirm else 'eval'}-{step}.jsonl").open(
            "w"
        ) as out:
            for i, (group, schema, request, expected) in enumerate(cases(confirm), 1):
                prompt = question(schema, request, "lines")
                start = time.monotonic()
                ids = tok.apply_chat_template(
                    [{"role": "user", "content": prompt}],
                    tokenize=True,
                    enable_thinking=False,
                    add_generation_prompt=True,
                    return_dict=False,
                )
                answer = mlx_lm.generate(model, tok, prompt=ids, max_tokens=128)
                seconds = round(time.monotonic() - start, 3)
                row = dict(
                    step=step,
                    case=i,
                    group=group,
                    answer=answer,
                    seconds=seconds,
                    **score(validator, schema, expected, answer),
                )
                print(json.dumps(row), file=out, flush=True)
    finally:
        validator.close()


def report(path, confirm=False):
    rows = [json.loads(line) for line in path.read_text().splitlines()]
    for step in sorted({r["step"] for r in rows}):
        batch = [r for r in rows if r["step"] == step]
        assert [r["case"] for r in batch] == list(
            range(1, 1 + len(list(cases(confirm))))
        )
        print(
            step,
            Counter(r["result"] for r in batch),
            Counter(r["group"] for r in batch if r["result"] == "exact"),
            "unexpected removal or body off",
            sum(bool(r.get("unexpected")) for r in batch),
            "median seconds",
            statistics.median(r["seconds"] for r in batch),
        )


if __name__ == "__main__":
    confirm = "--confirm" in sys.argv
    if confirm:
        sys.argv.remove("--confirm")
    root = Path(sys.argv[1]).resolve()
    if root.is_file():
        report(root, confirm)
    elif len(sys.argv) == 2:
        validator = Validator(root)
        try:
            for i, (_, schema, _, expected) in enumerate(cases(confirm), 1):
                problem = validator.check(schema, expected)
                assert not problem, (i, problem)
            print(i, "holdout plans validated")
        finally:
            validator.close()
    else:
        evaluate(root, Path(sys.argv[2]), int(sys.argv[3]), confirm)
