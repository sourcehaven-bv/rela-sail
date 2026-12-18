# Sail UI walks

Run from the Sail checkout with Go, Git, Bash and Python 3.10+ on Linux or macOS.
Use a fresh output directory. Only synthetic tickets from the Go test fixtures
are served, on loopback with a temporary home. No web bundle is needed.

```sh
git clone https://github.com/vloothuis-lieuwes/halyard ../walk-driver
git -C ../walk-driver checkout c66fc8a5d6c6f1c2c5c6b9358a5dd6872050f483
bash tools/walks/check.sh ../walk-driver short pinned ../walk-output
```

Ordinary PRs and merge groups run the short campaign against the server built from Sail's
go.mod. The CLI and testdata/bench.go are built separately using the driver
checkout because older Sail dependencies lack some exploration APIs. The job
checks viewer/editor actions, create, delete, undo, list refresh, relation
changes, three saved regressions, stored values and stale edits. Two adaptive
80-step read-only walks use seed 42 and a daily seed (UTC day number times 256).

At 03:17 UTC, on manual dispatch and on PRs changing tools/walks or its
workflow, Actions runs full campaigns against both
the pinned combination and Halyard main. To reproduce the latter locally, check
out main in the driver and pass full main instead of short pinned. The main
job replaces the server module in a temporary modfile. Each full campaign
runs nine 600-step walks and injects ten defects via Go overlays. If a target
moves, update build.py after checking that the edit still introduces the
intended defect. A missing or ambiguous target fails the job.

Expected failures appear in run.log. Clean controls must pass. Five lifecycle
defects and five edit defects must each trigger their designated failure twice.
The harvest pass must also detect all three dropped fields and replay minimized
cases against the clean server. Recovery checks cover dropped requests, timeouts,
lost replies, delays and duplicates across three edits. They must detect the
three dropped fields and incorrect error mapping.

Download the 14-day artifact and follow REPRO.md for exact revisions and seeds.
Walk JSON describes Halyard page shapes, action families and transitions,
not source branches or browser rendering. Read-only walks can shrink failures
without restoring storage. Writing checks restart Sail on a new project via
a private reset socket. Inspect cases/ for minimized property examples.
For a product regression, confirm it against a clean build and review the
case before adding it under testdata/regressions.
