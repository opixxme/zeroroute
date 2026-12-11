---
bump: patch
---

fix(dashboard): model test verdicts, probe limits and health-loop guards

- The Check All / Test All row no longer paints a "not attempted" probe red:
  the backend reports it as ok:false with a note and no error, and the SPA now
  surfaces it as unverified (the media detail shows the note too).
- Combo test validates the kind against the same whitelist as the single
  test (a kind with no lane silently rode the chat endpoint), and carries the
  full verdict detail back (note, blocked, resetAt, locked, lockedUntil,
  connectionId) instead of a reduced struct.
- /api/models/test caps its body at 1 MB (it read an unbounded body).
- A video job that reports its own failure (failed/error/cancelled) is not a
  live job; any status string used to count as alive.
- Model-health loop: a verdict with no error text (not attempted) no longer
  counts as a failure, and the loop no longer marks a model it did not disable
  as scheduler-owned (auto-enable could undo an operator's decision).
- Docs aligned with behaviour for the history scope and the failure threshold.
