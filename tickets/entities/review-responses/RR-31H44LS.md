---
id: RR-31H44LS
type: review-response
title: One principal can take every stream slot
finding: maxStreams (1024) is a global cap. A single signed-in user can open 1024 streams and lock out everyone else. Add a per-principal cap keyed on the stamped principal and keep the global cap as a backstop.
severity: significant
resolution: Added uihost.Host.StreamKey (wired from the stashed stamped principal) and a cap of 8 streams per principal answered with 429 and a problem body; the 1024 global cap stays as a backstop (TestGuard, TestHalyard_StreamCapPerPrincipal).
status: addressed
---
