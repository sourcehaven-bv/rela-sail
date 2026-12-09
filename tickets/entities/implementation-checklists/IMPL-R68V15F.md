---
id: IMPL-R68V15F
type: implementation-checklist
title: 'Implementation: Halyard UI S1: uihost UI, Source, provider stubs and live bridge (Go)'
started: "2026-12-03"
completed: "2026-12-03"
status: done
---

<!-- @managed: agent-workflow v1 -->

## Development

- [x] Unit tests written for new code (`internal/halyardui/halyardui_test.go`, `pages/pages_test.go`, `source/source_test.go`; coverage 87.6% / 90.0% / 90.5%)
- [x] Integration tests written (test full flow, not just units): `internal/httpapi/halyardui_test.go` drives the real router in header and JWT modes
- [x] Happy path implemented: entity page, field submit, live frame, shell, lens stubs
- [x] Edge cases from planning handled: uniform 404, stale, warnings, bad caps, no-edge write, read-only user, 415, stream cap
- [x] Error handling in place (errors surfaced, not swallowed): loopback 401/405 and transport errors stay internal errors and are logged by the Halyard server

## Test Quality

- [x] Using fixture builders or factories for test data (`aliceReadsTickets`, `ticket1`, `newLiveEnvFor`, fakes in the unit tests)
- [x] No hardcoded values in assertions when object is in scope
- [x] Only specifying values that matter for the test
- [x] Interpolated values constructed from objects, not hardcoded
- [x] Property comparisons use original object, not hardcoded strings

## Manual Verification

- [x] Feature manually tested end-to-end
- [x] Each acceptance criterion verified with test scenario from planning
- [x] Edge cases manually verified

**Verification Evidence:**

Tests:

- `go test -race ./internal/halyardui/...`: ok (3 packages).
- `go test ./internal/halyardui/... ./internal/httpapi/ ./internal/archguard/ ./internal/principal/`: ok (httpapi 166 s).
- `TestHalyard_HiddenEntityIsUniformNotFound` (header, jwt): hidden DOC-001 gives the same 404 body as a missing id, an unknown type and an unknown path; a submit on it gives the same not_found as on a missing one.
- `TestHalyard_WriteWithoutEdgeIsRefused`: `source.PatchEntity` with `context.Background()` gets a 401 problem; the title is unchanged.
- `TestHalyard_Caps`: unknown valid caps give a baseline-only page; malformed caps and a repeated `caps` give 400 without echoing the value.
- `TestHalyard_SubmitOutcomes`: current token stores with a frame; stale token gives `stale` on `/fields/title`; a ticket without a title gives a stored outcome with a warning on `/fields/title`; an action not on the page gives `unknown_action`.
- `TestHalyard_ReadOnlyUserCannotWrite`, `TestHalyard_SubmitNeedsJSON` (415), `TestHalyard_AuditToolIsHalyard` (audit records `alice/halyard` in both modes), `TestHalyard_LensStubs` (every lens path), `TestHalyard_StreamFrameAfterWrite` (a store write sends a frame that applies to the first page and shows the new title).

Gates: `golangci-lint` on the new packages and on httpapi, principal, archguard:
0 issues. `just arch-lint`: OK. `just comment-lint`, `just comment-body`: clean.
`just plimsoll`: clean. `go build ./...`: ok. `go mod tidy`: no change beyond
the halyard require; no `replace`.

Manual: `rela-halyard` on a copy of `tickets/`. `/shell` lists the configured
lists; the entity page of TKT-RZFRO6B renders as entry@1; an unknown id gives
404; bad caps 400; a submit with the current token stored and the same token
again was refused as stale on `/fields/priority`; a text/plain submit gave 415;
the audit line has `"tool":"halyard"`. The anonymous local principal has no
name, so Watch refuses; the stream now stays open without live updates and logs
that at info level.

## Quality

- [x] Code follows project patterns (check similar code): mirrors `internal/dataentry` (Builder, New, MountAPI) and `cmd/rela-server`
- [x] Checked for DRY opportunities: outcome mapping in `pages/common.go`, one `configStub` for every lens route
- [x] No security issues introduced: reads and writes only through Host.API; no store access; archguard pins pkg-only imports
- [x] No silent failures (errors logged AND returned)
- [x] No debug code left behind

**Web shell evidence (commits baa05bf95, f75e9d2f9):**

- `internal/halyardui/web`: Vite app whose `App.vue` renders `HalyardApp`
against `/api/halyard` with `caps()` from the renderer registry. Each page gets
one `PageSession`: one stream, frames applied with `applyFrame`, block `v`
tokens sent as `preconditions`.
- Origin: the fetch wrapper sets `Origin` and `referrerPolicy: same-origin`.
Browsers drop a script-set Origin and send none on same-origin GETs, so rela's
check passes on the Referer. In the browser run the log had no `security blocked
request` line.
- `dist/` is built in CI and gitignored, like `internal/dataentry/static/v2`;
only `dist/.gitkeep` is tracked so the `go:embed` compiles. `Root` serves the
shell at `/` and hashed files under `/assets/`; without a build it serves a
notice.
- `npm ci`, `npm run typecheck`, `npm run test:run` (3 tests: Origin and caps
on every call, one stream applies a patch frame, preconditions from `v`) and
`npm run build`: pass. `go build ./...` and `go test ./internal/halyardui/...`
(adds `TestWebRoot`): ok. `golangci-lint` on `internal/halyardui` and
`cmd/rela-halyard`: 0 issues. `just arch-lint`, `just comment-body`: clean.
- Manual: `RELA_DATAENTRY_USER=tester rela-halyard` on a copy of `tickets/`,
opened in the built-in browser. The shell nav loads; the TKT-RZFRO6B entity page
renders; the stream status goes to `live`; a PATCH through
`/api/v1/tickets/TKT-RZFRO6B` updated priority on the page without a page
refetch; a "Set priority" form submit was stored. A node probe over the same
client showed `preconditions: {priority: ...}` on a submit and a `stale` refusal
for a wrong token.
- Dependencies: `@sourcehaven/halyard` v0.1.1 and
`@sourcehaven/halyard-components` v0.1.2 from git. With these a 204 stream ends
the watch without a reconnect. `npm ci` also passes with SSH disabled (the
lockfile's git+ssh URLs fall back to HTTPS). After the bump, typecheck, tests
and build pass again and the browser run shows the entity page and `live`.
- Gap: a stream at the current position sends no bytes until the first frame
or the 15 s heartbeat, so the client shows `connecting` for up to 15 s before
`live`. The fix is a flush of the headers on open in the Halyard server, not in
the web client.
