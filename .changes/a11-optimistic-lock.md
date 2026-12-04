## Added
- Optimistic-lock version token (A11) on `PUT /api/combos/{id}`. The editor sends
  the combo's `updatedAt`; when it differs from the row's current `updatedAt`
  (someone else saved in between), the edit is blocked with 409 instead of
  silently overwriting a concurrent edit.
- Absent `updatedAt` = off (save directly), the historical default.

## Verification
- Red-first: `TestCheckOptimisticVersion` (absent=off, matching passes, stale
  conflicts, empty-current still compares) failed to build before
  `comboVersionConflicts` existed, green after.
- go build + go vet + gofmt clean; dashboard suite green.
