---
id: TKT-P525
type: ticket
title: Update Go to 1.26.12
kind: chore
priority: high
effort: xs
status: ready
---

## Description

`govulncheck` reports six findings in the standard library of Go 1.26.10
(GO-2026-6859, GO-2026-7037, GO-2026-7039, GO-2026-7049, GO-2026-7051 and
GO-2026-7052). They are in `net/http` and `mime/multipart`, and Go 1.26.12 fixes
them. `go.mod` sets the Go version for CI.
