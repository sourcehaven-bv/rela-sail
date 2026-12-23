import json
import os
import random
from pathlib import Path

from fixture import get, serve, submit

caps = "nav@1,many@1,edit@1"


class Difference(Exception):
    pass


def check(ok, reason):
    if not ok:
        raise Difference(reason)


def run(build, scenario, steps=None):
    with serve(build=build) as (b, _p):

        def read(path):
            return get(b, path, caps)

        def write(path, action, subject="", values=None):
            page = read(path)
            data = {
                "path": path,
                "position": page["position"],
                "action": action,
                "subject": subject,
                "values": values or {},
            }
            if subject == "form:save":
                data["preconditions"] = next(
                    m for m in page["markup"] if m["id"] == subject
                ).get("v", {})
            r = submit(b, data, caps)
            if r.get("outcome") != "stored":
                raise ValueError((scenario, build, r.get("outcome"), r.get("refused")))
            return r

        def rows():
            return {
                x["id"]: x["label"]
                for x in read("/list/open")["blocks"]
                if x["id"].startswith("TKT-")
            }

        before = rows()
        if len(before) != 4:
            raise ValueError(before)
        edit = "/form/edit_ticket/TKT-1"
        if steps is not None:
            model = before.copy()
            ids = {i: f"TKT-{i}" for i in range(1, 5)}
            fields = {}
            for op, key, value in steps:
                if op == "create":
                    reply = write(
                        "/form/new_ticket",
                        "save",
                        "form:save",
                        {"p:title": value, "p:status": "open", "p:points": "3"},
                    )
                    tid = ids[key] = reply["focus"]
                    check(tid not in model, "duplicate identity")
                    model[tid] = value
                    fields[tid] = {
                        "p:title": value,
                        "p:status": "open",
                        "p:points": "3",
                    }
                elif key not in ids:
                    return False  # shrinking removed the required create
                else:
                    tid = ids[key]
                    if op == "restore":
                        reply = write("/list/open", "delete", tid)
                        check(
                            rows() == {k: v for k, v in model.items() if k != tid},
                            "delete",
                        )
                        write(reply["to"], "undo")
                    else:
                        write(
                            "/form/edit_ticket/" + tid, "save", "form:save", {op: value}
                        )
                        fields.setdefault(tid, {})[op] = value
                        if op == "p:title":
                            model[tid] = value
                check(rows() == model, "list after " + op)
                for target, expected in fields.items():
                    form = read("/form/edit_ticket/" + target)
                    actual = {
                        b["props"]["name"]: str(b["props"].get("value"))
                        for b in form["blocks"]
                        if "name" in b.get("props", {})
                    }
                    for name, v in expected.items():
                        check(actual.get(name) == v, "persisted " + name)
            return True
        if scenario == "duplicate":
            r = write(
                "/form/new_ticket",
                "save",
                "form:save",
                {"p:title": "one new ticket", "p:status": "open", "p:points": "3"},
            )
            check(rows() == {**before, r["focus"]: "one new ticket"}, scenario)
        elif scenario in ["wrong-delete", "broken-undo"]:
            r = write("/list/open", "delete", "TKT-2")
            check(
                rows() == {k: v for k, v in before.items() if k != "TKT-2"},
                "wrong-delete",
            )
            write(r["to"], "undo")
            check(rows() == before, "broken-undo")
        elif scenario == "old-list":
            write(edit, "save", "form:save", {"p:title": "renamed"})
            check(rows() == {**before, "TKT-1": "renamed"}, scenario)
        elif scenario == "relation":
            write(edit, "save", "form:save", {"r:implements": "feature:FEAT-2"})
            values = {
                x["props"]["name"]: x["props"].get("value")
                for x in read(edit)["blocks"]
                if "name" in x.get("props", {})
            }
            check(values["r:implements"] == "feature:FEAT-2", scenario)


if replay := os.environ.get("SAIL_WRITES"):
    if not run("clean", "sequence", json.loads(Path(replay).read_text())):
        raise ValueError("missing created ticket")
    print("Saved write sequence passed")
    raise SystemExit

for name in ["duplicate", "wrong-delete", "broken-undo", "old-list", "relation"]:
    run("clean", name)
    if os.environ["MODE"] == "short":
        continue
    for i in range(2):
        try:
            run(name, name)
        except Difference as e:
            if str(e) != name:
                raise
        else:
            raise ValueError("survivor " + name)
    print(name, "clean passed, mutation reproduced twice", flush=True)


def generate(seed, count):
    rng = random.Random(seed)
    keys = [1, 2, 3, 4]
    for i in range(count):
        options = {
            "p:title": f"renamed {seed}-{i}",
            "p:points": str(rng.randint(1, 9)),
            "r:implements": f"feature:FEAT-{rng.randint(1, 3)}",
            "restore": None,
            "p:status": rng.choice(["open", "done"]),
        }
        if len(keys) < 8:
            options["create"] = f"created {seed}-{i}"
        op = rng.choice(list(options))
        if op == "create":
            keys.append(len(keys) + 1)
            key = keys[-1]
        else:
            key = rng.choice(keys)
        yield op, key, options[op]


def minimize(build, steps, reason):
    for i in reversed(range(len(steps))):
        candidate = steps[:i] + steps[i + 1 :]
        try:
            run(build, "sequence", candidate)
        except Difference as error:
            if str(error) == reason:
                steps = candidate
    return steps


full = os.environ["MODE"] == "full"
for seed in [42] + (
    [int(os.environ["DAY"]) * 256 + i for i in range(4)] if full else []
):
    steps = list(generate(seed, 32 if full else 10))
    Path(f"{seed}.writes.json").write_text(json.dumps(steps, indent=2))
    try:
        run("clean", "sequence", steps)
    except Difference as error:
        small = minimize("clean", steps, str(error))
        Path(f"{seed}.writes.minimal.json").write_text(json.dumps(small, indent=2))
        raise
    print(seed, len(steps), "stateful actions passed", flush=True)

if full:
    # Validate that the generator and shrinker expose a lost relation.
    steps = list(generate(42, 32))
    try:
        run("relation", "sequence", steps)
    except Difference as error:
        if str(error) != "persisted r:implements":
            raise
        small = minimize("relation", steps, str(error))
        Path("relation.minimal.json").write_text(json.dumps(small, indent=2))
        if not run("clean", "sequence", small):
            raise ValueError("invalid reduction")
        if len(small) >= len(steps):
            raise ValueError("no reduction")
    else:
        raise ValueError("sequence missed relation mutation")
