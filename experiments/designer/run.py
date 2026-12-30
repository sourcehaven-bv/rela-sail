"""One greedy pass per request, including strict parsing and a real Rela open."""

import json
import re
import subprocess
import sys
import time
from pathlib import Path

from cases import cases
from data import FORMATS, encode, question
from validate import Validator, parse


def route(schema, request):
    """Field-edit pilot. Only split clauses that explicitly identify a target."""
    entities = {e.split()[0]: e for e in schema.split("; ")}

    def targets(text):
        return set(re.findall(r"\w+", text.lower())) & entities.keys()

    prompts = []
    for sentence in re.split(r"\.\s+", request.rstrip(".")):
        if sentence.lower().startswith("keep ") and not targets(sentence):
            continue
        parts = re.split(r" and ", sentence)
        if not all(targets(part) for part in parts):
            parts = [sentence]
        for part in parts:
            names = targets(part)
            if len(names) != 1:
                return [(schema, request)]
            prompts.append((entities[next(iter(names))], part))
    return prompts or [(schema, request)]


def run(root, model, fmt):
    apple = model == "apple"
    name = f"{model}-{fmt}"
    if apple:
        proc = subprocess.Popen(
            [root / "apple"], text=True, stdin=subprocess.PIPE, stdout=subprocess.PIPE
        )
    else:
        import mlx.core as mx
        import mlx_lm

        mx.set_cache_limit(256 * 1024**2)
        args = (
            {"adapter_path": str(root / fmt / "adapter")}
            if model in ("tuned", "routed")
            else {}
        )
        net, tokenizer = mlx_lm.load(str(root / "q35"), **args)
    validator = Validator(root)
    with (root / f"{name}.jsonl").open("w") as out:
        for i, (schema, request, target) in enumerate(
            cases[:6] if model == "routed" else cases, 1
        ):
            expected = parse(target.replace(";", "\n"), "lines")
            error = validator.check(schema, expected)
            assert not error, (i, error)
            requests = (
                route(schema, request) if model == "routed" else [(schema, request)]
            )
            start = time.monotonic()
            tokens = None if apple else 0
            outputs = []
            for context, instruction in requests:
                prompt = question(context, instruction, fmt)
                if apple:
                    print(json.dumps(prompt), file=proc.stdin, flush=True)
                    answer = json.loads(proc.stdout.readline())
                else:
                    ids = tokenizer.apply_chat_template(
                        [{"role": "user", "content": prompt}],
                        tokenize=True,
                        add_generation_prompt=True,
                        enable_thinking=False,
                        return_dict=False,
                    )
                    answer = mlx_lm.generate(net, tokenizer, prompt=ids, max_tokens=128)
                    tokens += len(tokenizer.encode(answer, add_special_tokens=False))
                outputs.append(answer)
            elapsed = time.monotonic() - start
            answer = "\n".join(outputs)
            try:
                rows = [row for output in outputs for row in parse(output, fmt)]
                if len(outputs) > 1:
                    rows = [row for row in rows if row != ["noop"]] or [["noop"]]
                    answer = encode(rows, fmt)
                error = validator.check(schema, rows)
                if error:
                    result = "invalid"
                elif rows == expected:
                    result = "exact"
                else:
                    result = "wrong"
            except ValueError as exc:
                result, error = "syntax", str(exc)
            print(
                json.dumps(
                    {
                        "case": i,
                        "calls": len(requests),
                        "result": result,
                        "answer": answer,
                        "error": error,
                        "seconds": round(elapsed, 3),
                        "tokens": tokens,
                    },
                    ensure_ascii=False,
                ),
                file=out,
                flush=True,
            )
    validator.close()
    if apple:
        proc.stdin.close()
        assert proc.wait() == 0


if __name__ == "__main__":
    for model in sys.argv[2:]:
        assert model in ("apple", "base", "tuned", "routed")
        for fmt in FORMATS:
            run(Path(sys.argv[1]), model, fmt)
