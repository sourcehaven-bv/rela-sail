import json
import os
import subprocess
import sys
from pathlib import Path

root = Path(os.environ["BIN_DIR"])
repo = Path(os.environ["SAIL"]).resolve()
pages = repo / "internal/halyardui/pages"


def build(name, file=None, needle=None, replacement=None):
    args = ["go", "build"]
    if os.environ["SERVER"] == "main":
        args += ["-modfile", root / "go.mod"]
    if name == "covered":
        args += [
            "-tags=sailwalks",
            "-cover",
            "-covermode=atomic",
            "-coverpkg=./cmd/rela-sail,./internal/halyardui/...",
        ]
    if file:
        src = pages / file
        text = src.read_text()
        if text.count(needle) != 1:
            raise ValueError(f"{name} needs a new mutation site")
        (root / "variant.go").write_text(text.replace(needle, replacement))
        (root / "overlay.json").write_text(
            json.dumps({"Replace": {str(src): str(root / "variant.go")}})
        )
        args += ["-overlay", root / "overlay.json"]
    subprocess.run([*args, "-o", root / name, "./cmd/rela-sail"], cwd=repo, check=True)
    print("Built", name, flush=True)


build("clean")
if os.environ["MODE"] == "short":
    sys.exit(0)
build("covered")
build(
    "duplicate",
    "form.go",
    "if err := fc.in.API.Do(ctx, http.MethodPost, path, body, &out); err != nil {",
    "if err := fc.in.API.Do(ctx, http.MethodPost, path, body, &out); err != nil {return nil,err}; if err := fc.in.API.Do(ctx, http.MethodPost, path, body, &out); err != nil {",
)
build(
    "wrong-delete",
    "list_submit.go",
    "ls.deleteOne(ctx, id, subject)",
    'ls.deleteOne(ctx, "TKT-3", subject)',
)
build(
    "broken-undo",
    "list_submit.go",
    'if err := ls.api.Do(ctx, http.MethodPost, apiPath(nil, ls.l.plural, id, "restore"), nil, nil); err != nil {',
    "if err := error(nil); err != nil {",
)
build(
    "old-list",
    "list.go",
    "lb.sub.restQuery = rq",
    'for i,b:=range lb.page.Blocks { if b.ID=="TKT-1" { lb.page.Blocks[i].Label="ticket 1" } }; lb.sub.restQuery = rq',
)
build(
    "relation",
    "form.go",
    "patch.Preconditions = pre",
    "patch.Relations = nil; pre.Relations = nil; patch.Preconditions = pre",
)
build(
    "stale",
    "form.go",
    "if t, ok := s.Preconditions[input]; ok {",
    "if t, ok := s.Preconditions[input]; ok && false {",
)
build(
    "mapping",
    "form.go",
    "o.Refused[i].Path = valuesPointer(o.Refused[i].Path)",
    'o.Refused[i].Path = "/values/unknown"',
)
for field in ["title", "points", "status"]:
    build(
        field,
        "form.go",
        "patch := entityPatch{Properties: w.props",
        'delete(w.props, "' + field + '")\n patch := entityPatch{Properties: w.props',
    )
