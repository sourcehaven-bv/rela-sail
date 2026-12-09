---
id: PLAN-CY75LRR
type: planning-checklist
title: 'Planning: Halyard UI S1: uihost UI, Source, provider stubs and live bridge (Go)'
started: "2026-12-03"
completed: "2026-12-03"
status: done
---

<!-- @managed: agent-workflow v1 -->

## Understanding

- [x] Problem/requirements clearly understood
- [x] Scope defined (what's in/out documented below)
- [x] Acceptance criteria documented with specific test scenarios

**Scope:**

In: `internal/halyardui` (the `uihost.UI`, the provider, the live bridge, the
stream and submit guards), `internal/halyardui/source` (typed REST over
`Host.API`), `internal/halyardui/pages` (route table with a stub per lens path,
outcome mapping, caps filter), `cmd/rela-halyard`, the arch-lint entries, the
archguard UI-module roots, a `justfile` target, and the audit tool `halyard` for
writes through `/api/halyard/`.

Out: the web shell (`internal/halyardui/web`); it depends on halyard-components,
which is not published yet, and follows in a separate PR. The real lenses
(S2-S16). Halyard core changes: none are needed, see Approach.

**Acceptance Criteria:**
1. `GET /api/halyard/page?path=<p>` answers a baseline-only page for every
lens path of design.md section 3; an unknown path or config id is 404.
2. An entity the caller may not read gives the same 404 status and body as a
missing entity and as an unknown type.
3. The entity stub's field action PATCHes through `Host.API` with the
submitted preconditions; rela's write warnings become outcome warnings with
`/fields/<name>` paths; a 412 becomes a refused outcome with code `stale` and
the conflicting field's path; 403 and 404 become `forbidden` and `not_found`
problems.
4. A write through the Source from a context that did not pass the `/api/`
edge is refused (401) and changes nothing.
5. A page holds only types in caps or the baseline: other block, markup and
link types fall back to `entry@1`, `section@1` and `related@1`. Bad caps answer
400 without echoing the value.
6. `GET /api/halyard/stream` sends a frame after a write to a watched entity,
built through `Host.Watch` rounds and `halyard.Diff`; an unchanged page sends no
frame.
7. `world` and `as_of` in the page path are forwarded on every loopback read.
8. `POST /api/halyard/submit` without `application/json` answers 415.
9. Writes through `/api/halyard/` are audited with tool `halyard`.

## Research

- [x] For larger features: run `/research` to create a structured research doc
- [x] Searched for existing libraries that solve this problem
- [x] Checked codebase for similar patterns or reusable code
- [x] Looked for reference implementations in other projects
- [x] Reviewed relevant rela concepts for prior art

**Research Doc:** N/A: the design is `.ignored/halyard-rela/design.md` (local),
sections 1-8, with the slices in `slices.md` and the parity matrix in
`parity.md`.

**Existing Solutions:**
- `internal/dataentry` is the existing `uihost.UI`; `halyardui` follows its
`Builder`/`New`/`checkHost` shape.
- `github.com/vloothuis-lieuwes/halyard/go@v0.1.0`: `server.Handler`,
`server.Topics`, `server.Hub`, `server.Check`, `halyard.Diff`, the baseline
vocabulary and `manifest.Caps`.
- `sseConn.frame` (`internal/httpapi/watcher.go`): per-write deadlines; the
stream guard does the same.

## Approach

- [x] Technical approach chosen and documented
- [x] Approach builds on existing patterns (not reinventing)
- [x] Alternatives considered (document why rejected)
- [x] Dependencies identified (packages, APIs, types)

**Technical Approach:**
- `halyardui.UI` mounts `server.Handler` at `/api/halyard/` in `MountAPI`, so
it sits behind the JWT gate, the principal stamp and the ACL request. `Mount`
registers nothing; `Root` answers a short notice until the web shell lands.
- `source.Source` wraps `Host.API`: `Schema`, `Entity`, `Patch`; non-2xx
answers become `*source.Problem` (status, code, conflicts, field errors).
- `pages.Router`: a route table of path patterns. Each route builds a page
(`Built{Page, Live}`) and may handle submits. Stubs check the config id against
`Snapshot.APIConfig` and draw a `section@1` over one `entry@1`. The entity stub
reads the entity and offers one field action per writable field.
- Provider: one `Host.State()` per Page and Submit; caps filter, `TrimDecor`
and a content-hash position after every build.
- Live bridge on halyard v0.1.0, without a core change: a guard puts a
per-stream slot on the stream request's context. The provider's `Topics` hook
starts `Host.Watch` with the page's live subs. Each round rebuilds the page with
the round's context, parks it in the slot and wakes the stream through a
per-stream hub topic; the stream's next `Page` call takes it, and the server
sends `halyard.Diff`. Watch's end (config change, expiry) ends the stream with a
reload frame.
- Guards: submit requires `application/json` (415); every stream write gets
a deadline of two heartbeats; at most 1024 concurrent streams per server.

**Alternatives rejected:**
- A provider-owned wake loop in halyard core (design section 2): not in
v0.1.0, and `Topics` plus a per-stream hub topic gives the same behaviour, so no
core change or local `replace` is needed.
- Building pages in the stream with the stream's own context: the loopback
refuses an edge mark older than one minute, so rounds must build.
- Mapper reading the store: forbidden by design (RES-YX09WX4); all reads go
through `Host.API`.

**Files to modify:**
- new `internal/halyardui/*.go`, `internal/halyardui/source/*.go`,
`internal/halyardui/pages/*.go`, `cmd/rela-halyard/main.go`
- `internal/httpapi/mcp_http.go`, `internal/httpapi/router.go` (tool
`halyard`), `internal/principal/principal.go` (`ToolHalyard`)
- new `internal/httpapi/halyardui_test.go` (router-level tests)
- `internal/archguard/uimodule_test.go` (UI module roots)
- `.go-arch-lint.yml`, `justfile`, `go.mod`, `go.sum`

## Security Considerations

- [x] Input sources identified (user input, config, external APIs)
- [x] Input validation approach defined (allowlist preferred over blocklist)
- [x] Security-sensitive operations identified (file access, auth, crypto)
- [x] Error handling doesn't leak sensitive information

**Input Sources & Validation:**
- Halyard path and query: parsed into segments (no empty, `.` or `..`
segments, length cap), matched against the route table; loopback paths are built
from parsed parts with `url.PathEscape`, never taken from the client.
- `world`, `as_of`: forwarded as encoded query values; rela validates them.
- caps: parsed by `manifest.ParseCaps` (4 KiB, 256 names); bad caps → 400,
never echoed.
- Submit body: JSON only, 1 MiB cap (halyard server), resolved against the
page as rebuilt for the user (`server.Check`).

**Threat model (design.md section 6):**

Assets: entity content and existence, relation content, the user's identity, the
operator's config (not secret, AGENTS.md).

| Threat | Mitigation |
|---|---|
| Halyard route reached without identity | Routes sit on `/api/` behind the JWT gate and ACL request; router test for `/api/halyard/stream`. |
| Loopback used to escalate (allow-all, other principal) | No identity of its own, no option takes a principal; reuses the edge-bound `Request`. |
| Recursion or SSRF through the loopback | It serves only `/api/v1` routes registered in-process; it never dials. Paths are built by the Source from parsed parts, not taken from the client. |
| Hidden rows leak into counts or spans | Mapper computes no aggregates (rule 1); gated server reads only. |
| Existence oracle through Halyard errors | Hidden and missing entities both map to `ErrNotFound` (404, gone `not_found`); 403 only for config capabilities. |
| Cross-principal leak through caching or the Hub | No page cache; Hub topics are per stream; diff state is per stream. |
| Stale write overwrites | Per-field tokens; 412 → `stale` refusal. |
| XSS through entity text | Halyard props are data; clients render text, never HTML. |
| Terminal escape injection (TUI) | Fixed in halyard-components (`sanitize`, fail closed). |
| Placeholder path traversal in action `to` | Fixed in core (dot segments unfillable, strict escaping). |
| Stream exhaustion | 8 open streams per principal (`Host.StreamKey`) and 1024 per server as a backstop; over the cap answers 429. `Host.Watch` applies the hub caps (16/stream, 64/identity). Write deadlines on every frame. |
| Anonymous traffic exhausts shared resources | Callers with no user share one stream key, so all of them together hold at most 8 streams. Their watch is refused with `ErrWatchAnonymous`, so their stream answers 204 and holds no slot or store read. Caps are per server instance: N instances allow N x 8 per principal, each bounded by its own store pool. A slow store slows only the page rebuilds of the streams it serves: wakes coalesce into one pending signal per stream, and a frame that misses its write deadline ends the stream. |
| Web shell file serving (`/`) | Serves only the embedded `dist` through `http.FS`; no path from the request reaches the disk. The client sends Origin and a same-origin Referer on every call, and the server's same-origin check decides. |
| Long-lived stream keeps stale identity or expired credential | Fresh `Request` per round; stream ends at `credentialExpiry`. |
| Outer-mux handler reads data through the loopback | `requireAPIEdge` marker (S0); `Mount` registers no data route. |
| Cross-principal wake reveals a hidden write | Position derived only from the gated page; an unchanged page sends no frame. A submit's hub notify wakes streams that only return their parked page. |
| CSRF on `/api/halyard/submit` | Same-origin middleware where configured; submit requires `application/json`. |
| Audit attribution | Writes through the Halyard routes carry tool `halyard`. |

**Security-Sensitive Operations:**
- Every read and write runs as the request's principal through `Host.API`;
watch rounds use the round context (read-only edge mark).
- Errors: rela's problem titles may reach the client (they name config
capabilities, not data); internal errors answer the generic 500 problem.

## Test Plan

- [x] Test scenarios documented for each acceptance criterion
- [x] Edge cases identified and documented
- [x] Negative test cases defined (invalid input, error conditions)
- [x] Integration test approach defined (not just unit tests)

**Test Scenarios:**
1. AC1: table test over every lens path (known and unknown config ids).
2. AC2: header mode and JWT mode; alice reads tickets, not documents:
hidden document, missing ticket, unknown type → identical 404 bodies.
3. AC3: submit set field → stored with warnings; stale precondition →
refused `stale` at `/fields/title`; a reader without update → refused
`forbidden`.
4. AC4: `source.Patch` with `context.Background()` → `*Problem` 401; entity
unchanged.
5. AC5: unit test of the caps filter; `caps=%%%` → 400 without the value.
6. AC6: open a stream, update the entity through the store, receive a patch
frame with the new title.
7. AC7: a recording RoundTripper sees `world` and `as_of` on the reads.
8. AC8: submit with `text/plain` → 415.
9. AC9: audit record of a halyard submit has tool `halyard`.

**Edge Cases:** dot segments and empty segments in the path; a field action not
on the page (`unknown_action`); a stream whose Watch is refused ends with
reload.

**Negative Tests:** AC2, AC4, AC5, AC8 above.

## Risk Assessment

- [x] Technical risks assessed with mitigations
- [x] Security risks assessed (see Security Considerations)
- [x] Effort estimated (xs/s/m/l/xl)

**Risks:**
- The live bridge depends on halyard's stream calling `Page` before `Topics`
with one context: pinned by the router-level stream test.
- Stream slots: bounded per principal by `Host.StreamKey` (8) and per server
(1024); anonymous callers share one key and get 204 for live streams.

Effort: l.

## Documentation Planning

For enhancements: identify what documentation needs updating.

- [x] User-facing docs identified (skip if internal refactor)
- [x] Docs-checklist will be created when entering implementation

**Documentation Impact:**
- [x] N/A - Internal change, no user-facing docs needed (the Halyard UI is
not usable before the web shell lands; the docs follow with it)

## Design Review

- [x] Run `/design-review` before starting implementation
- [x] All critical/significant findings addressed in plan

**Design Review Findings:** done by go-architect (design.md section 8,
2026-12-03): 2 critical (loopback re-resolved identity; stream kept one identity
and credential), 4 significant (`_events` not reachable through the loopback; UI
routes missing from it; DEC-QN21QLD conflict; missing threats), 5 minor, 3 nits.
All are addressed in the design and in S0; this plan follows it.
