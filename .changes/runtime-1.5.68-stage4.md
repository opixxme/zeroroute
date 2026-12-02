### Added
- O-1 DNS resolution cache (upstream 6a9a2addd62f): the safe dialer memoises hostname lookups (45s TTL, 3s error TTL) behind a mutex; literal addresses and non-host:port targets bypass the memoire. The SSRF ControlContext guard still runs on the base dialer, so a cached loopback resolution stays blocked.
- O-2 optional soft memory limit: `ZROUTERX_GOMEMLIMIT` parsed (b/kib/mib/gib/tib + fractions) and applied via `debug.SetMemoryLimit` before boot; an invalid value logs and continues. The float boundary check is stricter than upstream's (which lets MaxInt64 round past the signed range).
- O-3 Vite vendor chunking: Svelte + Tailwind roll into one `vendor` chunk so app changes stop invalidating the framework cache entry.
- O-4 free-tier stall budget: `ResolveStallTimeoutForRegime` + `FreeTierStallBudget` (120s) for free/freetier/free-tier regimes; provider override, then env override, then regime, then default.
- Free-model catalog additions from upstream 0dab83cc9c58: 8 opencode rows, 5 opencode-zen rows, fish-audio `s2.1-pro-free`, tokenrouter `kimi-k3-free`/`glm-5.3-free` (17 rows total).
- `web/src/lib/models.ts` alias rows for the PR49 batch.

### Deliberate divergences
- `deepseek-v4-flash-free` and `jev-1.13-free` stay excluded from opencode-zen — local evidence records them failing live; upstream's restore is not blindly followed pending re-verification.
- O-6 (prompt-miss singleflight) skipped per task instruction: upstream ships no production call site.
- Pollinations quota row (frontend 96k vs seed 2,880,000, 30x apart) NOT ported — unresolved upstream inconsistency.

### Skipped / remaining
- `web/public/providers/*.png` artwork (53 files): curl/download approvals unavailable this session; icons fall back to the existing generic icon path. Re-run the raw download pass when shell access is granted.
- Free-tier QUOTA seed rows (internal/db/freetier.go + web free-tier catalog): not touched in this fragment; the 30x pollinations conflict must be resolved upstream-first.
- Frontend rebuild (`npm ci && npm run build`) not run — needs shell approval.

### Verification
- **gofmt, `go build ./...` and the new tests were NOT executed** (shell approvals unavailable). No green run is claimed.
- No credentials, DB writes, commits, pushes, deploys or restarts.
