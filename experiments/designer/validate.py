import json
import subprocess
import sys
from pathlib import Path

from data import initial


def parse(answer, fmt):
    rows = (
        json.loads(answer)
        if fmt == "json"
        else [s.split("|") for s in answer.strip().splitlines()]
    )
    if not isinstance(rows, list) or not 1 <= len(rows) <= 16:
        raise ValueError("expected operations")
    for row in rows:
        if (
            not isinstance(row, list)
            or not row
            or not all(isinstance(s, str) and s.strip() == s and s for s in row)
        ):
            raise ValueError("expected string columns")
        change(row)
        if row == ["noop"] and len(rows) > 1:
            raise ValueError("noop must stand alone")
    return rows


def change(row):
    match row:
        case ["entity", a]:
            return {"kind": "addEntity", "entity": a, "label": a.capitalize()}
        case ["field", a, key, t] | ["field", a, key, t, "required"]:
            if t not in [
                "string",
                "integer",
                "decimal",
                "date",
                "datetime",
                "image",
                "file",
                "boolean",
                "email",
                "url",
                "tags",
                "markdown",
            ]:
                raise ValueError("unknown field type")
            return {
                "kind": "addField",
                "entity": a,
                "field": key,
                "label": key.capitalize(),
                "type": t,
                "rules": {"required": len(row) == 5},
            }
        case ["label", a, key, label]:
            return {"kind": "labelField", "entity": a, "field": key, "label": label}
        case ["remove", a, key]:
            return {"kind": "removeField", "entity": a, "field": key}
        case ["body", a, state] if state in ("on", "off"):
            return {"kind": "body", "entity": a, "body": state == "on"}
        case ["link", a, b, q] if q in ("one", "many"):
            return {
                "kind": "addRelation",
                "entity": a,
                "label": b.capitalize(),
                "relation": {
                    "key": a + "_to_" + b,
                    "target": b,
                    "many": q == "many",
                    "inverse": a.capitalize(),
                },
            }
        case ["noop"]:
            return None
    raise ValueError("invalid operation")


class Validator:
    def __init__(self, root):
        self.proc = subprocess.Popen(
            [root / "validate"],
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            text=True,
        )

    def check(self, schema, rows):
        changes = [change(r) for r in initial(schema) + rows if r != ["noop"]]
        if not changes:
            return "empty app"
        print(json.dumps(changes), file=self.proc.stdin, flush=True)
        return json.loads(self.proc.stdout.readline())

    def close(self):
        self.proc.stdin.close()
        if self.proc.wait():
            raise RuntimeError("validator failed")


if __name__ == "__main__":
    root = Path(sys.argv[1])
    v = Validator(root)
    errors = 0
    for i, line in enumerate((root / "pairs.jsonl").read_text().splitlines(), 1):
        schema, request, rows = json.loads(line)
        problem = v.check(schema, rows)
        if problem:
            print(i, problem, flush=True)
            errors += 1
        if i % 500 == 0:
            print(i, "checked", flush=True)
    v.close()
    print(i, "total", errors, "invalid")
    sys.exit(bool(errors))
