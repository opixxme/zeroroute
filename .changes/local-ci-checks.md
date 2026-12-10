### Fixed
- Make five intentional Svelte effect dependency reads explicit with `void`, preserving pagination/reload tracking while satisfying Oxlint's `no-unused-expressions` gate.
- Replace the obsolete blanket inactive-pool integration expectation with both supported policies: lax pools relay directly; strict pools return an error without contacting the provider. Both cases assert that an inactive proxy is not dialed, and the lax case checks the provider receives the intended model.
- Give the expanded race-enabled integration package a bounded 20-minute CI deadline. The previous run exhausted its 10-minute package budget while the next test was still bootstrapping; no tests or race detection are disabled.

### Validation
- `actionlint v1.7.12 .github/workflows/ci.yml`: passed.
- Whole-web Oxlint with warnings denied: passed. Svelte ratchet: passed with zero unresolved identifiers and 56 errors against the existing 63-error baseline; the baseline was not widened.
- Production dashboard build and precompression: passed. Existing Svelte accessibility and unused-CSS warnings remain.
- Targeted proxy integration run under `-race -count=1`: all three top-level tests passed, including both inactive-pool subtests; no race report. Inactive strict traffic returned 502 without a provider hop, while inactive lax traffic completed directly.
- Chromium paged-key scenarios against a freshly built gateway: 7 passed, 0 failed, 20 assertions.
