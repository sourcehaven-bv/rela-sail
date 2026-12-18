import os
import subprocess

from fixture import root, serve

daily = int(os.environ["DAY"]) * 256
full = os.environ["MODE"] == "full"
for seed in [42, *range(daily, daily + 8 if full else daily + 1)]:
    with serve() as (b, p):
        # Exploration is read-only. Each shrink attempt gets a fresh Halyard session.
        subprocess.run(
            [
                root / "halyard",
                "explore",
                "-strategy",
                "adaptive",
                "-path",
                "/list/open",
                "-steps",
                "600" if full else "80",
                "-seed",
                str(seed),
                "-coverage",
                f"{seed}.coverage.json",
                "-trace",
                f"{seed}.trace.json",
                "-reset",
                "/usr/bin/true",
                "-shrink",
                f"{seed}.minimal.json",
                b,
            ],
            check=True,
            timeout=180,
        )
