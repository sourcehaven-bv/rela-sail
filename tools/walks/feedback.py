#!/usr/bin/env python3
"""Sample the instrumented process after each Halyard action."""

import json
import os
import subprocess
import time
from pathlib import Path

directory = Path(os.environ["GOCOVERDIR"])
request = directory / "request"
request.touch()
for _ in range(500):
    if not request.exists():
        break
    time.sleep(0.01)
else:
    raise TimeoutError("no response from coverage process")
profile = directory / "profile"
subprocess.run(
    ["go", "tool", "covdata", "textfmt", f"-i={directory}", f"-o={profile}"], check=True
)
hits = []
for line in profile.read_text().splitlines()[1:]:
    location, _, count = line.split()
    if int(count) and "/internal/halyardui/" in location:
        hits.append(location.split("/internal/halyardui/")[1])
if not hits:
    raise ValueError("no Sail statement ranges")
# Each snapshot contains cumulative counts, so the previous files can go.
for snapshot in directory.glob("covcounters.*"):
    snapshot.unlink()
print(json.dumps(hits))
