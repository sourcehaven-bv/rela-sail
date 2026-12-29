"""Generate paired training data. No user documents or network access."""

import json
import random
import sys
from pathlib import Path

FORMATS = ["lines", "json"]
GRAMMAR = """Output only requested schema edits. Use lowercase keys. Operations:
entity KEY
field ENTITY KEY TYPE [required]
label ENTITY KEY New label
remove ENTITY KEY
link FROM TO one/many
body ENTITY on/off
noop
Types: string integer decimal date datetime image file boolean email url tags markdown"""


def encode(rows, fmt):
    if fmt == "json":
        return json.dumps(rows, separators=(",", ":"), ensure_ascii=False)
    return "\n".join("|".join(row) for row in rows)


def question(schema, request, fmt):
    style = (
        "JSON array of arrays of strings"
        if fmt == "json"
        else "One operation per line, separate columns with |"
    )
    example = encode([["entity", "pet"], ["field", "pet", "age", "integer"]], fmt)
    return f"{GRAMMAR}\n{style}. Example for pet with age:\n{example}\nExisting: {schema or 'none'}\nRequest: {request}"


def initial(schema):
    rows = []
    for entry in schema.split("; ") if schema else []:
        entity, *fields = entry.split()
        rows.append(["entity", entity])
        for pair in fields:
            rows.append(["field", entity, *pair.split(":")])
    return rows


def sample(r):
    a, b = r.sample(
        [
            "order",
            "supplier",
            "club",
            "job",
            "team",
            "member",
            "bird",
            "car",
            "hotel",
            "recipe",
            "trip",
            "film",
            "event",
            "class",
            "lesson",
            "sale",
            "artikel",
            "klant",
            "winkel",
            "reis",
            "lid",
            "fiets",
            "clubhuis",
            "woning",
            "dier",
            "taak",
            "school",
            "docent",
        ],
        2,
    )
    x, y, z = r.sample(
        [
            "code",
            "number",
            "amount",
            "location",
            "start",
            "notes",
            "name",
            "weight",
            "contact",
            "rating",
            "logo",
            "address",
            "details",
            "photo",
            "addressline",
            "avatar",
            "price",
            "size",
            "owner",
            "contactpersoon",
            "aantal",
            "omschrijving",
            "kleur",
            "adres",
            "datum",
            "soort",
            "foto",
            "bedrag",
        ],
        3,
    )
    t, u = r.sample(
        [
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
        ],
        2,
    )
    label = r.choice(
        [
            "Full name",
            "Display name",
            "Start date",
            "My note",
            "Info",
            "New name",
            "Kosten",
            "Volledige naam",
            "Beschrijving",
            "Naam",
        ]
    )
    nl = r.choice([True, False])
    req = r.random() < 0.3
    field = ["field", a, y, t] + (["required"] if req else [])
    typed = f"{y} ({t})" + ((" verplicht" if nl else " required") if req else "")
    add = r.choice(
        [f"Voeg {typed} toe aan {a}", f"Maak veld {typed} op {a}"]
        if nl
        else [f"Add {typed} to {a}", f"On {a} add {typed}", f"Give {a} a field {typed}"]
    )
    rename = r.choice(
        [f"Toon {a}.{x} als {label}", f"Hernoem {x} op {a} naar {label}"]
        if nl
        else [
            f"Rename {a}.{x} to {label}",
            f"On {a} show {x} as {label}",
            f"Change the label of {a}.{x} to {label}",
        ]
    )
    relabel = ["label", a, x, label]
    schema = f"{a} {x}:string; {b} {z}:integer"
    if r.random() < 0.5:
        schema = "; ".join(reversed(schema.split("; ")))
    many = r.choice(["one", "many"])
    quant = {"one": "één", "many": "meerdere"}[many] if nl else many
    link = f"Koppel {a} aan {quant} {b}" if nl else f"Link each {a} to {quant} {b}"
    relation = ["link", a, b, many]
    create = f"Maak {a}" if nl else f"Create {a}"
    state = r.choice(["on", "off"])
    return r.choice(
        [
            ("", f"{create} with {typed}", [["entity", a], field]),
            (
                "",
                f"{create} " + ("met" if nl else "with") + f" {typed}, {z} ({u})",
                [["entity", a], field, ["field", a, z, u]],
            ),
            (
                "",
                f"{create} " + ("en" if nl else "and") + f" {b}. {link}.",
                [["entity", a], ["entity", b], relation],
            ),
            (schema, add, [field]),
            (schema, add + ". " + rename, [field, relabel]),
            (schema, rename + ". " + add, [relabel, field]),
            (schema, rename, [relabel]),
            (schema, link, [relation]),
            (
                schema,
                f"Verwijder {a}.{x}" if nl else f"Remove {x} from {a}",
                [["remove", a, x]],
            ),
            (schema, f"Turn {state} the Markdown body for {b}", [["body", b, state]]),
            (schema, f"Keep {a}.{x} unchanged. {add}", [field]),
            (
                schema,
                f"Behoud {a}.{x}" if nl else f"Keep {a}.{x} unchanged",
                [["noop"]],
            ),
            (schema, add + f". Add {x} ({u}) to {b}", [field, ["field", b, x, u]]),
        ]
    )


def generate(root):
    rng = random.Random(42)
    pairs = {}
    while len(pairs) < 5200:
        schema, request, rows = sample(rng)
        pairs[schema, request] = rows
    records = list(pairs.items())
    for fmt in FORMATS:
        directory = root / fmt
        directory.mkdir(parents=True, exist_ok=True)
        for part, items in [("train", records[:5000]), ("valid", records[5000:])]:
            with (directory / f"{part}.jsonl").open("w") as out:
                for (schema, request), rows in items:
                    messages = [
                        {"role": "user", "content": question(schema, request, fmt)},
                        {"role": "assistant", "content": encode(rows, fmt)},
                    ]
                    print(json.dumps({"messages": messages}), file=out)
    with (root / "pairs.jsonl").open("w") as out:
        for (schema, request), rows in records:
            print(json.dumps([schema, request, rows]), file=out)


if __name__ == "__main__":
    generate(Path(sys.argv[1]))
