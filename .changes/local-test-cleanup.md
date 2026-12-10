### Fixed
- Align Anti Slop parity expectations with the fork's ZeroRoute runtime note while preserving core-section, mode, and concern-skill checks.
- Keep the expensive informational usage-write latency probe opt-in with `ZROUTERX_RUN_USAGE_LATENCY_PROBE=1`; normal unit runs still exercise usage accounting and asynchronous-writer correctness tests. The probe retains all scenarios and sample counts.
- Migrate key-management E2E workflows to `/dashboard/keys`, preserve confirmation and one-time-secret assertions, and assert the current hashed-key explanation rather than obsolete controls.
- Give previously colliding E2E instances distinct ports; separate browser startup deadlines from scenario deadlines. Scope Usage section selection to its accessible listbox and use the rendered lifetime label.
- Avoid one redundant filesystem stat per regular source entry in the shipped-secret scan, without reducing source or symlink coverage.

### Validation
- `make test-short`: passed across all Go packages, including chat and testingparity. The informational latency probe remains available through the documented explicit opt-in.
- `bun test src`: 1,172 passed, zero failed across 120 files; the shipped-secret scan is included.
- `make build`: passed, producing the current embedded dashboard; existing Svelte accessibility/unused-CSS warnings remain.
- Focused rerun after correcting sidebar transition readiness, desktop inventory readiness, and multi-step key deadlines: **30 passed, 0 failed** across 4 files. Readiness assertions preserve secret masking, authentication, layout, and duplicate-validation contracts.
- Final full Chromium E2E run (`bun run e2e`): **89 passed, 0 failed**, 279 assertions across all 22 files in 300.19 seconds.
- Final prepublication checks: targeted Oxlint passed with warnings denied; both changed Go files are gofmt-clean; all 22 E2E instances have distinct ports.
- Publication hygiene scan covered 3 reachable commits and 3,274 text blobs using private-key and common credential patterns. Matches were reviewed as test fixtures; no tracked private environment/database/key artifacts were found. This is a bounded pattern scan of the shallow checkout, not a full application security audit.
