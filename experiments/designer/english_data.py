"""English-only training and validation. Test cases live in a separate file."""

import json
import random
import sys
from pathlib import Path

from data import encode, question

NAMES = [
    "trip",
    "team",
    "car",
    "recipe",
    "album",
    "club",
    "hotel",
    "course",
    "supplier",
    "order",
    "delivery",
    "pet",
    "class",
    "invoice",
    "lesson",
    "player",
    "ticket",
    "artist",
    "meal",
    "room",
    "flight",
    "photo",
    "bird",
    "tool",
    "event",
    "contact",
    "client",
    "venue",
    "customer",
    "movie",
    "item",
    "job",
    "author",
    "book",
    "device",
    "meeting",
]
FIELDS = {
    "string": "code city category address color region",
    "integer": "count seats capacity quantity rank",
    "decimal": "price weight cost height rate",
    "date": "deadline birthday departure expiry",
    "datetime": "arrival timestamp appointment",
    "image": "portrait thumbnail cover avatar",
    "file": "attachment receipt contract document",
    "boolean": "active verified paid visible",
    "email": "email contact_email mailbox",
    "url": "website homepage link",
    "tags": "tags keywords topics",
    "markdown": "notes summary details",
}
TYPES = {key: t for t, names in FIELDS.items() for key in names.split()}
ALIAS = {
    "string": "text",
    "integer": "whole number",
    "decimal": "decimal number",
    "date": "calendar date",
    "datetime": "date and time",
    "image": "picture",
    "file": "file upload",
    "boolean": "checkbox",
    "email": "email address",
    "url": "web address",
    "tags": "tag list",
    "markdown": "Markdown text",
}


def sample(r):
    a, b, c = r.sample(NAMES, 3)
    x, y, z, k = r.sample(list(TYPES), 4)
    schema = f"{a} {x}:{TYPES[x]} {y}:{TYPES[y]}; {b} {x}:{TYPES[x]}"
    choose = r.choice

    def field(name, key):
        t = TYPES[key]
        required = choose([True, False, False])
        desc = choose([t, ALIAS[t]])
        phrase = choose(
            [f"{key} ({desc})", f"{desc} field called {key}", f"{key} as {desc}"]
        )
        return (
            choose(["mandatory ", "required "]) + phrase if required else phrase,
            ["field", name, key, t] + (["required"] if required else []),
        )

    p, f = field(a, z)
    q, g = field(a, k)
    label = (
        choose(["Primary", "New", "Preferred", "Billing", "Display", "Original"])
        + " "
        + x.capitalize()
    )
    rel = choose(["one", "many"])
    word = choose(
        ["a single", "one", "only one"]
        if rel == "one"
        else ["several", "many", "multiple"]
    )
    link = ["link", a, b, rel]
    state = choose(["on", "off"])
    verb = choose(["Enable", "Allow"] if state == "on" else ["Disable", "Hide"])
    body = ["body", a, state]
    add = choose(
        [
            f"Give {a} a {p}",
            f"Add {p} to {a}",
            f"On {a} I need {p}",
            f"{a} should include {p}",
        ]
    )
    rename = choose(
        [
            f"Show {a}.{x} as '{label}'",
            f"Relabel {x} on {a} to {label}",
            f"On {a} change the display name for {x} to {label}",
        ]
    )
    edit = ["label", a, x, label]
    create = choose(
        [
            f"Create {a}",
            f"I need a new entity called {a}",
            f"Make a {a}",
            f"Start an app for {a}",
        ]
    )
    entity = ["entity", a]
    match r.randrange(15):
        case 0 | 1:
            return schema, add, [f]
        case 2:
            return schema, f"{add} and {q}", [f, g]
        case 3:
            return schema, rename, [edit]
        case 4:
            return (
                schema,
                choose(
                    [
                        f"Drop {a}.{x} but keep {y}",
                        f"Delete the {x} field from {a}",
                        f"Remove {x} from {a} only",
                    ]
                ),
                [["remove", a, x]],
            )
        case 5:
            return (
                schema,
                choose(
                    [
                        f"{verb} the Markdown body for {a}",
                        f"Turn the body {state} on {a}",
                        f"For {a}, switch body {state}",
                    ]
                ),
                [body],
            )
        case 6:
            return (
                schema,
                choose(
                    [
                        f"Each {a} can reference {word} {b} records",
                        f"Link {a} to {word} {b}",
                        f"From {a} allow {word} links to {b}",
                    ]
                ),
                [link],
            )
        case 7:
            return (
                schema,
                choose(
                    [
                        f"Don't remove {a}.{x}",
                        f"Keep {x} on {a} as is",
                        f"Add {x} to {a} only if missing",
                        f"Leave {a} and {b} alone",
                    ]
                ),
                [["noop"]],
            )
        case 8:
            return schema, f"{rename}. {add}", [edit, f]
        case 9:
            return schema, f"{add}. {verb} body on {a}", [f, body]
        case 10:
            return "", create + " with " + p, [entity, f]
        case 11:
            return "", f"{create} with {p} and {q}", [entity, f, g]
        case 12:
            return (
                "",
                f"{create} and {b}. Each {a} links to {word} {b}",
                [entity, ["entity", b], link],
            )
        case 13:
            return (
                f"{b}; {c}",
                f"{create} with {p}. Link it to {word} {b}",
                [entity, f, link],
            )
        case _:
            return schema, f"Do not remove {x} from {a}. {add}", [f]


def vary(schema, request, rows, r):
    # Preserve all fields referenced by "keep", rename and delete instructions.
    if schema:
        entries = schema.split("; ")
        if (
            all(row[0] in ("field", "link", "body") for row in rows)
            and "remove" not in request
        ):
            entries = [
                entry.split()[0] if r.random() < 0.65 else entry for entry in entries
            ]
        r.shuffle(entries)
        schema = "; ".join(entries)
    return schema, request + r.choice(["", ".", "."]), rows


def dataset(varied=False):
    augmentation = random.Random(741)
    r = random.Random(137)
    emitted = set()
    seen = set()
    while len(seen) < 5200:
        schema, request, rows = sample(r)
        if (schema, request) not in seen:
            seen.add((schema, request))
            example = (
                vary(schema, request, rows, augmentation)
                if varied
                else (schema, request, rows)
            )
            if example[:2] in emitted:
                example = schema, request, rows
            assert example[:2] not in emitted
            emitted.add(example[:2])
            yield example


if __name__ == "__main__":
    root = Path(sys.argv[1])
    path = root / "data"
    path.mkdir(parents=True, exist_ok=True)
    with (
        (root / "pairs.jsonl").open("w") as pairs,
        (path / "train.jsonl").open("w") as train,
        (path / "valid.jsonl").open("w") as valid,
    ):
        for i, (schema, request, rows) in enumerate(dataset("--varied" in sys.argv)):
            print(json.dumps([schema, request, rows]), file=pairs)
            print(
                json.dumps(
                    {
                        "messages": [
                            {
                                "role": "user",
                                "content": question(schema, request, "lines"),
                            },
                            {"role": "assistant", "content": encode(rows, "lines")},
                        ]
                    }
                ),
                file=train if i < 5000 else valid,
            )
