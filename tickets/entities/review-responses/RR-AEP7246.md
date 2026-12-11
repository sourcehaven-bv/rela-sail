---
id: RR-AEP7246
type: review-response
title: Version preconditions are optional
finding: A submit without a version token overwrites silently even when the page carried one. Require the token when the page has one.
severity: minor
resolution: A submit that omits the token for a field the page versioned is refused as stale on that field without a write (TestSubmitEntity, TestHalyard_SubmitWithoutTokenIsStale).
status: addressed
---
