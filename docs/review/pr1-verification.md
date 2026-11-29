# PR 1: ZRouterX rebrand verification

## Scope and compatibility

PR 1 rebrands the `yanstd888/9routerx` fork as ZRouterX. It does not add or enable signup automation, change provider routing/retry policy, merge a branch, or publish a release.

- Preserve port `20128`, historical data directory `~/.9router`, SQLite compatibility, and client configuration `[model_providers.9router]`.
- Prefer `ZROUTERX_*`; retain automatic `9ROUTERX_*` fallback and explicitly supported `NINEROUTER_*`/`ROUTERX_*` aliases. Explicit older aliases are caller-specific, not universal prefix substitution.
- Preserve sync bundles, historical provider-share links, email-masking preferences, and service ownership IDs. Recognize both current and predecessor X executable/HTTP identities separately from genuine legacy `9router`.
- Service-inspection hints use discovered registration paths; cron shows the complete crontab. Confirmation and PID/process-identity checks remain in place.
- Windows installer retains `%LOCALAPPDATA%/9routerx`, installs `zrouterx.exe`, and checks current and both supported predecessor process names before writing. Native Windows upgrade/task migration is not verified.
- X/unknown listeners still skip legacy-autostart discovery. Custom old-X supervisors may respawn after takeover; inspect/disable their parent explicitly or use a different port. This PR does not redesign supervisor migration.
- Preserve original notices, licenses, attribution, and passive provenance canaries. Bootstrap `version.json` advertises `0.0.0` with no inherited release assets, digests, or publication timestamp.

## Frontend verification

| Check | Result |
| --- | --- |
| Frontend tests | 948 passed, 0 failed; 102 files, 2,426 assertions |
| New branding regressions | Three failed before the correction, passed afterward |
| Strict oxlint | Passed |
| Svelte ratchet | Passed: 0 unresolved identifiers; 63 errors against unchanged baseline 63 |
| Production frontend build | Passed, including TypeScript project checks |
| Precompressed assets | 134 variants checked; no integrity failures |
| Login authentication script | Byte-identical to the version before the final login-branding follow-up |
| Windows installer source contracts | Four static checks: two failures before correction, all passed afterward; no PowerShell execution |

The Svelte ratchet is not a clean typecheck. Earlier raw diagnostics recorded 63 errors and 70 warnings; raw diagnostics were not separately rerun after the final login copy/artwork change.

Final frontend build stamp: `e9ca8fcabd76f3f18cf98b3154edeeae81ea78837fdc5fc3511ace5d19b40cc3`.

`web/dist/index.html` SHA-256: `3e2ba74b6409495f94313d82c533c1976e8c92238c721a33618c765ca05ddc7d`.

### Stored asset budget

- Total stored payload: **6,544,262 bytes**, including compression siblings; filesystem allocation **7.5M**.
- Entry JS: **519,213 / 105,217 / 130,588 bytes** raw/Brotli/gzip.
- CSS: **175,762 / 22,754 / 28,519 bytes** raw/Brotli/gzip.
- No new frontend runtime dependency. Self-hosted editable SVG supplies the Z mark; existing PNG/ICO paths and dimensions retained.

These are stored sizes, not browser transfer measurements.

## Go gates and final-candidate evidence

Read-only closing audit captured selected source and gate records through 2026-11-29 01:33:30 UTC. A separate authoritative post-header build finished at 01:33:32 UTC and passed production-router embedded-asset verification. The build evidence below does not retroactively bind every earlier command to exact execution-time source or establish a blanket Go-suite pass.

| Gate | Recorded result and qualification |
| --- | --- |
| Offline full unit suite | Historical exit 1: four free-fallback tests attempted `api.groq.com`, a Qoder unknown-model test attempted `api3.qoder.sh`, and a testnet diagnostic failed during DNS before dialer `Control`. Focused baseline reproductions classified DNS failures for compared cases only; no full-suite pass |
| Integration race suite | Historical exit 1: changelog-fragment test failed on read-only filesystem and package timed out after 10 minutes. Focused baseline reproduced the read-only-write failure; full suite remains unresolved |
| Full vet | Historical run exited 1 on an `inspectHint` argument mismatch. A later full vet and integration-tag vet reported exit 0, but their records lack complete execution-time source binding; focused vet is not a substitute for that limitation |
| Fallback compatibility | Current source emits identical current and legacy chain headers, and identical paid-fallback headers when applicable. Post-header focused alias and paid-provider-isolation tests, including race checks, passed. Broader fallback retries exited 1 under DNS-blocked egress; one bad-request case observed 502 rather than verbatim 400 after DNS lookup failure. Header test records do not establish exact execution-time source binding |
| Focused regressions and formatting | Focused web/router checks and selected-file `gofmt -l` reported passes. These limited checks do not replace full gates or pinned diff lint |
| Cross-compilation | Five post-header target-pair commands reported passes. Their records do not fully bind execution-time source; no native Windows/macOS service or tray behavior is certified |
| Production build and embedding | Authoritative post-header build passed at 2026-11-29 01:33:32 UTC; isolated production-router gate passed 605 checks, zero failures, including the public `/logo-zrouterx.svg` route. Before/after manifests match for 3,109 source/inventory entries and 598 separately recorded dist entries. Earlier 604/605 failure remains historical. Canonical browser preparation and measurements are not completed by this gate |
| Pinned Go diff lint | Failed. Latest post-header run reports gofmt findings in `internal/thinking/clamp.go`, `format.go`, and `levels.go`; no passing pinned-diff lint result |

Authoritative `browser-artifact-gate.json` has `schemaVersion: 1`, `purpose: "final-browser-candidate"`, and SHA-256 `7ace7f3e40ca7f356b75734743f6ab031351b38d112fab47ebab25bbff9e01c5`. Executable SHA-256 is `2d91110126b5168eb48732bbce594051c407d6596a4c47c4eef5c4ed79f0d070` (51,560,608 bytes). Toolchain is `go1.27.4-X:nodwarf5`, linux/amd64, `CGO_ENABLED=0`; exact flags are `["-p=2", "-trimpath", "-buildvcs=false", "-ldflags=-s -w"]`, matching baseline, with default auto PGO. No release version or epoch stamp was injected. Build-info, command log/record, before/after manifests, and embedded-gate evidence hashes were independently rechecked. Documentation paths in the source manifest are verification inventory, not all compiler inputs.

Original failed and interrupted gates remain part of the record. Focused retries do not establish a passing full suite. Updating this verification record and changelog fragment changes two inventory paths after that build; do not relabel those edits as zero drift. Before canonical browser preparation, reconcile the final checkout against a fresh authoritative build/input report, preserve the earlier report, and require zero unexplained drift. Harness cancellation/storage readiness, refreshed measurements, and screenshots remain pending. Distinguish source failures, inherited failures, source-binding limits, and infrastructure failures.

## Measurement method

Baseline source is exact commit `7b90bd19785fbfe8e2e08fbeef415ff7cfae7116`. Baseline executable SHA-256 is `b35a6cf7ca44dae0ed20f0082db77767b9fd9a395d371998e3f78a7c66dfa07b`.

Final-candidate measurements require the authoritative executable hash, build-time source/input manifests with no unexplained drift, and served embedded-asset hashes matching the verified frontend. A preparation record binds the executable and final measurement manifest; an archive alone does not establish candidate readiness. Command completion and evidence verification are separate states. Verification requires expected process/context/screenshot counts, unchanged source, embedded-asset matches, clean gateway shutdowns, and reviewed browser failures. Historical measurements and current screenshot files predate final login/compatibility changes and are not final-candidate evidence until refreshed.

### Runtime

Use a separate user/network namespace with only loopback and no outbound routes. Each gateway has a fresh synthetic SQLite database, isolated HOME/data/work directories, login enabled, updates disabled, no providers, and no API keys. Live services and operator databases are not reused or restarted.

Run three fresh processes per version, alternating order. Each process receives 2,000 logical warmup operations, idle RSS sampling, then 60,000 measured logical operations alternating authentication status and dashboard navigation. Assuming each dashboard operation follows exactly one authentication redirect to `/login`, this implies 90,000 HTTP transactions per process and **270,000 per version**, excluding readiness/warmup/probes. These transaction counts are inferred from the workload and redirect assumption, not independently counted hops. CPU per logical operation uses the observed operation count; any per-HTTP-request CPU or throughput quantity is explicitly inferred.

Record process CPU ticks, sampled RSS, throughput, medians, and full observed ranges. `GOMAXPROCS=1` limits Go scheduler parallelism but is not dedicated-core pinning or small-hardware emulation. Local auth/static delivery is not provider inference throughput.

### Browser and screenshots

Use real Chrome with fresh contexts, cache disabled, service workers blocked, English locale, dark theme, reduced motion, and device scale factor 1. Three repetitions per version cover login/dashboard at `1440x1000` and mobile-width `390x844`: **24 contexts**. Mobile-width is not complete mobile-device emulation.

Authenticate dashboard contexts with a synthetic API login before page measurement. After the load event, expected-view readiness and font readiness, wait at least 1.5 seconds before collecting metrics and freezing capture. Report observed `observationMs`: metrics evaluation and scheduling add time, so the capture window is not exactly 1,500 ms. Polling requests within that observed window count toward totals.

Freeze request/error records at one capture cutoff before screenshots or context shutdown. Preserve each browser redirect hop; report initiated, completed, in-flight, and failed requests separately. CDP totals use `loadingFinished`/redirect response values when available and observed `dataReceived` encoded body bytes for partial transfers; partial values do not establish complete wire-byte counts. Report load-event medians/ranges and first contentful paint separately. Record console/page/HTTP errors, external-origin attempts, cache flags, horizontal overflow, icon dimensions, and cancellation timing. Keep later screenshot/teardown events separate; `net::ERR_ABORTED` alone does not establish a harmless cause. Filesystem size or decoded bundle bytes cannot substitute for observed transfer bytes.

Capture eight screenshots from the first repetition only. Password fields must be empty; mask the built-in default-password hint identically. No credentials, provider rows, API keys, cookies, or authorization headers belong in published evidence. See [before/after captures](pr1-screenshots/README.md).

## Limits

Local behavioral-spec checkout `../9router` was unavailable. Historical HEAD provides the available comparison baseline; no full upstream parity certification is claimed. Native Windows/macOS service/tray behavior, real supervisor takeover, all API routes, and release publication remain outside the completed evidence. Original direct installer downloads still lack digest verification; that inherited limitation is separate from the checksum-enforcing Go updater.
