---
id: RR-U7JB666
type: review-response
title: guard.go routes with its own string match
finding: guard.go:22 matches paths itself instead of the way the binding resolves them. Topics should treat a missing slot as an error.
severity: minor
resolution: guard routes with a ServeMux on the binding patterns POST /submit and GET /stream after stripping the prefix, and Topics fails without a slot or before the first build.
status: addressed
---
