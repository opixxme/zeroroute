---
bump: patch
---

fix(combo): resolve the combo name, score fusion budgets and honour globals

- A "(level)" thinking suffix or "[1m]" context marker is a request override,
  not part of the combo name. Every bookkeeping read (budget, strategy,
  rotation state, usage stamp) is keyed by the name, so the raw client string
  silently bypassed the combo budget and per-combo settings. The dispatch
  wrappers and fusion now normalize it.
- Fusion combos are scored against their budget before the panel fans out;
  they used to spend members with no ceiling check at all.
- A per-combo strategy entry that sets only some fields no longer shadows the
  global sticky limit (it was reset to the hardcoded 1).
- Turn detection understands the Responses lane's input[] items (a
  function_call_output continues the turn) and image-only user turns.
