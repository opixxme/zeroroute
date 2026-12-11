---
bump: patch
---

fix(chat): round-robin window, tie-break, cooldown ordering and strategy lookup

- ROTATION_WINDOW now narrows which connection the selector picks instead of
  slicing the candidate list, so connections outside the window stay reachable
  for failover within the same request.
- Equal rotation stamps keep list (priority) order: the tie-break compared with
  <= and handed the request to the lowest-priority row.
- Account cooldowns (and per-model locks) are filtered before rotation instead
  of after it: the selector used to stamp and count an account that the loop
  then skipped.
- Per-provider strategy lookup resolves the same alias set the proxy-pool
  lookup does, so a strategy saved under an alias is found.
- The dashboard's round-robin toggle no longer deletes the whole provider
  strategy entry (proxyPoolId/rotateStrategy) when switched off; it removes
  only the keys it owns.
