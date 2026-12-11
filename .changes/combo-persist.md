---
bump: patch
---
fix(combos): make combo persistence and its API consistent
The combo row and settings.comboStrategies disagreed about who owns the
routing strategy, and the optimistic lock was unusable from the dashboard.
- The combos table never had a `strategy` column, yet three writes issued
  `UPDATE combos SET strategy` and swallowed the error. They are gone: the
  strategy is settings.comboStrategies[name], then the global default, which is
  what every read already did.
- One version format (RFC3339Nano, strictly increasing even on a coarse
  platform clock) for every combo write. Create/update with budget and rules is
  now one transaction, and the update returns the row's final version after the
  smart-rule reconcile, so the next save cannot spuriously 409. The dashboard
  sends that version back.
- comboStrategies patches merge per combo server-side (a null entry deletes),
  so two tabs editing different combos no longer overwrite each other.
- Renaming, deleting or recreating a combo moves/clears its strategy entry
  instead of leaving it for the next combo with the same name.
- A duplicate combo name is a typed 409, not a UNIQUE-constraint 500.
- A rules-only update leaves an unreadable legacy models column untouched
  instead of writing `null`.
- The smart-rule maxMembers cap now also shrinks an already-overfull combo.
- Strategy drift: capacity prefers free tiers, complexity is offered in the UI,
  respectStoredOrder applies to every strategy except smart/tokenmaxxing, and
  stickyMode/stickyTTLSeconds drive the combo sticky rotation.
