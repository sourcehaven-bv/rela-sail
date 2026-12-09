---
id: DOCS-JOOWYBY
type: docs-checklist
title: Documentation
status: done
---

## Code Documentation

- [x] Comments where logic isn't obvious (package docs on internal/halyardui and pages explain the provider, guard, stream caps and live bridge)
- [x] Function/type docs if public API (uihost.Host.API, Watch, StreamKey and ErrWatchAnonymous are documented in godoc)

## Project Documentation

- [x] ~~README updated (if applicable)~~ (N/A: rela-halyard is an experimental binary; users are pointed to it only once the lens slices land)
- [x] ~~AGENTS.md updated (if new patterns)~~ (N/A: no new convention; the seam follows DEC-QN21QLD)
- [x] ~~Help text accurate (if CLI changes)~~ (N/A: no rela CLI changes)
- [x] The halyard audit tool value is documented in GUIDE-acl-security and GUIDE-audit-log

## External Documentation

- [x] ~~Changelog entry added~~ (N/A: the repo keeps no changelog file; release notes come from PR titles)
- [x] ~~API docs updated (if applicable)~~ (N/A: the Halyard wire protocol is specified in the halyard repo spec)
