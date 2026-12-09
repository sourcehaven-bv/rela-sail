---
id: RR-L5KKSI8
type: review-response
title: First stream wake can be lost
finding: The Halyard server calls Topics before Hub.Subscribe. A write that lands between the initial Page and the subscribe produces no wake, so the client misses it until an unrelated change.
severity: significant
resolution: Halyard v0.1.2 re-checks the slot after subscribing and the watch first round parks the rebuilt page before Topics returns; TestStream_WriteBeforeSubscribe pins a write that lands before the subscription reaching the client.
status: addressed
---
