---
id: TKT-RZFRO6B
type: ticket
title: 'Halyard UI S1: uihost UI, Source, provider stubs and live bridge (Go)'
kind: enhancement
priority: high
effort: l
started: "2026-12-03"
completed: "2026-12-03"
status: done
---

## Description

Slice S1 of the Halyard UI for rela (FEAT-DRUYKUW), Go part. Design, threat
model and design review: `.ignored/halyard-rela/design.md` sections 1-8 (local);
the threat model is copied into the planning checklist.

- `internal/halyardui`: a `uihost.UI` that serves the Halyard HTTP binding at
`/api/halyard/` through `github.com/vloothuis-lieuwes/halyard/go/server`
(v0.1.2).
- `internal/halyardui/source`: typed REST reads and writes over `Host.API`
(the in-process loopback), never the store, so rela's ACL applies.
- `internal/halyardui/pages`: a provider route table with a stub for every
lens path. Stubs draw the baseline vocabulary only (`entry@1`, `section@1`,
`related@1`); the real lenses are later slices.
- Outcome mapping: write warnings become outcome warnings, 412 becomes
`stale`, 403/404 become problems; a hidden entity gives the same 404 as a
missing one.
- Live bridge: `Host.Watch` rounds rebuild the page and the stream sends
`halyard.Diff` frames.
- `world` and `as_of` page parameters are forwarded on every loopback call.
- Caps are passed through; a page holds only types in caps or the baseline.
- `cmd/rela-halyard`, a `.go-arch-lint.yml` entry and a `justfile` target.

- The web shell (`internal/halyardui/web`), built on halyard-components v0.1.2
and embedded in `rela-halyard`.
- A per-principal stream cap (8) through `uihost.Host.StreamKey`, with the
global cap (1024) as a backstop.
