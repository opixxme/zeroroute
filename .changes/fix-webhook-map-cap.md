---
bump: patch
---

fix(webhooks): bound the lastSentAt dedupe map

`lastSentAt` (keyed by event type) only ever grew. The production event
vocabulary is closed, but nothing in the dispatcher enforces that, so one
hand-added `notifications.<category>` string in an operator-configured
fan-out could open an unbounded map.

`allowSend` now rebuilds the map wholesale at `lastSentAtCap = 1024`, the
same cheap guard `tokenLimitsCache` and the dashboard RBAC token cache use.
The per-minute dedupe window is unchanged.
