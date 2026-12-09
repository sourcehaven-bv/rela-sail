---
id: RR-1WFF9YL
type: review-response
title: No test for a cross-origin submit
finding: Nothing pins that POST /api/halyard/submit from another origin gets 403.
severity: minor
resolution: TestHalyard_CrossOriginSubmitIsForbidden pins 403 for a cross-origin or origin-less cookie submit to /api/halyard/submit with nothing written.
status: addressed
---
