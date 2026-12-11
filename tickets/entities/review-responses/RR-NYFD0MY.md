---
id: RR-NYFD0MY
type: review-response
title: Expired or reconfigured watches log at Error
finding: live.go:54 logs ErrWatchExpired and ErrWatchConfigChanged at Error. These are normal; send a reload frame and log lower.
severity: minor
resolution: An expired or reconfigured watch, and changed subscriptions, now end the stream with server.ErrReload, which sends a reload frame logged at Debug.
status: addressed
---
