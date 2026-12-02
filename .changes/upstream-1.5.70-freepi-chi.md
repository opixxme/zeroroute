### Added
- Ported the FreePI executor contract from `yanstd888/9routerx` v1.5.70 (#56): credential-scoped single-concurrency queuing with bounded waits, session queue affinity, a minimum explicit output-token budget, and one HTTP 426 client-version upgrade retry. The implementation uses ZRouterX's typed upstream errors and preserves native SSE flushing without mutating shared request configuration.
- Registered FreePI's transport, `fp` alias and pinned 29-model catalog. This scoped sync supports existing API keys/tokens only; upstream #61's device OAuth acquisition flow is not included and is not advertised by the dashboard metadata.

### Fixed
- Removed only the `devin-cli` executor registration, following upstream #66; `devin-desktop` is unchanged.
- Updated `github.com/go-chi/chi/v5` from v5.3.1 to v5.4.0 and synchronized its upstream checksums (#47).
- Queue entries count holders and waiters, preventing cleanup from splitting a credential across independent channels. Idle queue entries are removed immediately; expired affinity entries are swept on access and affinity storage is capped.

### Verification
- Added offline regression tests for token-budget clamping, HTTP 426 retry limits and typed errors, immutable request configuration, SSE flushing, queue timeout/cancellation/release, provider aliases/catalog and executor registration.
- Formatting, build, module validation and test execution remain pending: shell tool calls require approval in this session. No successful verification run is claimed.
