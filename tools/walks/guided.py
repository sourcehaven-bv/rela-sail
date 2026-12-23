"""Extend a corpus of short routes to Go statement ranges on fresh fixtures."""

import json
import os
import shutil
import subprocess
import tempfile
from pathlib import Path

from fixture import root, serve

if os.environ["MODE"] == "short":
    raise SystemExit

cache = Path(os.environ.get("SAIL_CORPUS", root / "prefixes"))
cache.mkdir(parents=True, exist_ok=True)
saved = cache / "corpus.json"
corpus = Path("corpus.json")
if saved.exists():
    shutil.copyfile(saved, "initial-corpus.json")
    shutil.copyfile(saved, corpus)
    print("Restoring prior corpus")
for seed in range(int(os.environ["DAY"]) * 256 + 16, int(os.environ["DAY"]) * 256 + 20):
    with (
        tempfile.TemporaryDirectory(dir=root) as directory,
        serve(build="covered", coverage=directory) as (base, _),
    ):
        cmd = [
            root / "halyard",
            "explore",
            "-strategy",
            "adaptive",
            "-seed",
            str(seed),
            "-steps",
            "40",
            "-path",
            "/list/open",
            "-trace",
            f"{seed}.trace.json",
            "-coverage",
            f"{seed}.coverage.json",
            "-feedback",
            Path(__file__).with_name("feedback.py"),
            "-corpus-out",
            "next.json",
        ]
        if corpus.exists():
            cmd += ["-corpus-in", corpus]
        subprocess.run(
            [*cmd, base],
            check=True,
            timeout=180,
            env={**os.environ, "GOCOVERDIR": directory},
        )
        Path("next.json").replace(corpus)
count = sum(k.startswith("code/") for k in json.loads(corpus.read_text()))
if not count:
    raise ValueError("missing code prefixes")
print(count, "statement ranges in corpus")
shutil.copyfile(corpus, saved)
