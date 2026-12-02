### Added
- Ported stage-2 pieces of `yanstd888/9routerx` v1.5.70: Nous credential-scoped resilience admission, typed OAuth refresh errors and the refreshed validation model; OpenCode Server catalog refresh with `provider/model` resolution; semantic-cache byte budgets (`ZROUTERX_SEMANTIC_CACHE_MAX_BYTES` / `_MAX_ENTRY_BYTES`); the MCP server guide; the v1.5.70 VERSION bump and the v1.5.65-v1.5.70 changelog history.
- Registered the FreePI provider from stage 1 (API-key lane; upstream's device OAuth flow #61 remains unported and is not advertised).

### Deliberate divergences
- FreePI's queue/affinity implementation is a Go-native re-port, not a transliteration; the queue counts holders *and* waiters so cleanup cannot strand a caller (upstream's sweep comment overclaims that safety).
- FreePI affinity storage is capped at 1024 sessions; excess falls back to credential queuing only.
- The retired local free-model exclusions (`deepseek-v4-flash-free`, `jev-1.13-free`) are kept out of the free catalog pending live re-verification, against upstream's restore of them.

### Remaining from v1.5.70 (not ported here)
- AI Horde request rules and OVH model pacing; 54 PR49 providers; the free-tier quota seed/frontend rows (including the unresolved 30x pollinations discrepancy); O-1 DNS cache, O-2 GOMEMLIMIT, O-3 vendor chunking, O-4 free-tier stall budget, O-6 miss singleflight; wiki/README count syncs.

### Verification
- Statically ported from upstream summaries and local reads. **gofmt, `go build ./...` and related tests were NOT executed** (shell approvals unavailable in this session); no green run is claimed.
- No DB provider config touched; no commit/push/deploy.
