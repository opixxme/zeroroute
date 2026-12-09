---
bump: patch
---

fix(db): release the retention once-guard when ctx cancels early; use errors.Is for ErrNoRows

Two small robustness fixes:

- `StartRetentionLoop` took a process-wide bool and never released it. A ctx
  that was already cancelled — or that cancelled during the 60-second initial
  delay — exited the goroutine before the ticker loop started, leaving the
  guard set so a later `StartRetentionLoop` was a silent no-op. Diagnostics
  rows then accumulated with no retry or log line. The guard is now released
  on the cancelled-exit path so a later caller can start the loop for real.
- `RecordAuditChainEntry` compared the previous-hash read error by message
  string (`err.Error() != "sql: no rows in result set"`). If the driver ever
  rewraps that error, every audit-chain insert on an empty `auditLog` table
  fails silently. It now uses `errors.Is(err, sql.ErrNoRows)`, matching the
  rest of the codebase.
