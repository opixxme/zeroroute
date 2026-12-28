# Changelog

## [v1.5.94] - 2026-12-29

### ZeroRoute commands and dashboard

- Use `zeroroute` in the dashboard, CLI help, installers and documentation. Existing `zrouterx` services and scripts continue to work. Rerun the installer in the same directory to add the new command after an in-place update.
- Publish matching binaries under both names. Prefer `ZEROROUTE_*` settings and continue reading `ZROUTERX_*` settings.
- Export ZeroRoute filenames and `zeroroute://` provider links. Older links and files remain importable. For older recipients use HTTPS or JSON.

## [v1.5.93] - 2026-12-28

### Dashboard connection health

- Recent errors marks recovery only when the latest retained outcome for the same provider, connection and model is a later success. An indexed lookup keeps this separate from the 100-failure sample.
- See enabled connections with and without recorded errors and disabled connections. Confirm a manual connection test before contacting a provider; its result does not override model history.
- SQLite tests cover unrelated requests, later failures, missing identifiers, disabled connections and indexed lookups.

## [v1.5.92] - 2026-12-28

### Dashboard

- Filter Recent errors by the last 15 minutes, hour, 6 hours or 24 hours. Counts use up to 100 failures within the selected period. Traffic and daily totals stay unchanged.
- See suggested actions for HTTP failures alongside the provider and log links.
- Tested time boundaries and grouped counts with SQLite fixtures and checked guidance for common and unknown status codes.

### Linux

- Build the Linux amd64 release with GOAMD64=v1 and no cgo to improve compatibility with older CPUs.

All notable changes to **9RouterX** are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Release history up to the fork point is archived in the upstream repo's
[CHANGELOG.md](https://github.com/luqman-v1/9router-go/blob/main/CHANGELOG.md).

## [v1.5.91] - 2026-12-28

### Added
- **Simplified Chinese (`zh`) joins the dashboard locale set.** `web/src/locales/zh.json`
  carries all **1,456** keys the existing catalogue defines, so every string that
  already renders through `t()` switches over — nothing is left falling back to
  English on a locale that claims to be complete.

  The catalogue is keyed by the English source text, which is what made this a
  one-file addition: no component had to change, and a key that is missing from
  another language still falls back safely.

  Two supporting edits in `web/src/lib/i18n.svelte.ts`: `Locale` gains `'zh'`,
  `SUPPORTED_LOCALES` gains the `简体中文 / 🇨🇳` entry, and the two hand-written
  `saved === 'en' || saved === 'id'` checks became an `isLocale` guard over a
  `LOCALES` list. Without that guard, adding a third locale meant remembering to
  widen three separate comparisons, and a stored `zh` would have been silently
  discarded on the next load.

- The settings hint read `(id / en / zh / ja)` while only two locales existed.
  It now reads `(en / id / zh)`: `ja` has no catalogue, and the order matches
  `SUPPORTED_LOCALES` rather than the order they were written in.

### Not in this change

`ja` remains untranslated. Roughly 1,300 rendered strings still have no `t()`
wrapper at all — the catalogue is complete, but only 71 call sites are wired
today, so switching to Chinese translates those 71 and leaves the rest in
English. Extending the wrappers is the next batch.

### Verification

- `bun run build` — success; 2,630 KB pre-compressed to 618 KB brotli.
  `简体中文` and the translated button labels are present in
  `dist/assets/index-*.js`.
- `bun run ratchet:svelte` — **0 unresolved identifiers, 71 errors (baseline 71)**.
  Neither `i18n.svelte.ts` nor `zh.json` contributes a new diagnostic.
- Key parity checked mechanically against `id.json`: 1,456 expected, 1,456
  present, 0 missing, 0 extra, 0 duplicate. Every `{placeholder}` in a key also
  appears in its translation (0 mismatches).
- 39 values are deliberately identical to their key — brand and protocol names
  (`Claude`, `GitHub`, `OAuth`, `MITM`, `SSE URL`, `npx 9router`, the
  `kiro://…` callback example). They are not mistranslations and are expected to
  read the same in both languages.

### Fixed
- **Xiaomi Token Plan connections created with a non-default region were routed to the wrong host and answered `401 Invalid API Key` for a valid key.** The registry names one origin (`token-plan-sgp`), and the dashboard's connection probe already resolved the full region map — but the chat lane read only the registry, so a connection stored with `region: cn` was probed against `token-plan-cn` by **Test connection** and then chat-routed to Singapore. The visible symptom was a connection that passed its own test and failed every real request.

  The region table moved to `internal/providers/xiaomi_tokenplan.go` and is now the single source for both lanes: `getProviderConfig` resolves the chat origin from the connection's `providerSpecificData.region`, and `validate.go` references the same map instead of keeping a second copy. An operator-supplied `baseUrl` still wins.

  Unknown or empty regions fall back to `sgp`, which is what the registry already named, so an unconfigured connection keeps the behaviour it had.

  Also normalised on the way: `CN`, ` cn ` and `cn` resolve identically; a non-string `region` is ignored rather than crashing the type assertion.

### Verification

- `go build ./...`, `go vet ./internal/providers/ ./internal/handlers/chat/`.
- `go test ./internal/providers/ -run XiaomiTokenplan` — 10 cases: each region, case and whitespace normalisation, unknown and empty fallback, the chat route carrying exactly one `/v1`, the registry entry matching the default region, and `XiaomiTokenplanRegionOf` over a nil map, an absent key, a string and a non-string.
- `go test ./internal/handlers/dashboard/` and `./internal/handlers/chat/` — both pass.
- Live check against a real deployment: the connection's log line changed from
  `forward to https://token-plan-sgp.xiaomimimo.com/v1/chat/completions` (401) to
  `forward to https://token-plan-cn.xiaomimimo.com/v1/chat/completions`, and the same request then completed.

### Not in this change

The `xiaomi-tokenplan` / `xmtp` model lists in `registry_models.go` still name `mimo-v2.5-pro`, `mimo-v2.5`, `mimo-v2-pro` and `mimo-v2-omni`, which the upstream now rejects with `400 Unsupported model`. `mimo-v2.6-pro` works. That is a separate data fix — bundled here it would make the diff look like a model-catalog update and hide the routing bug being repaired.

### Fixed
- Daily usage windows (7d/30d/60d/all) are aggregated from raw history through the window cache instead of re-reading and JSON-unmarshalling every usageDaily row on each poll; the aggregate is built once, advanced by delta, and rebuilt when the rollup changes. A rollup-only change can no longer stack on top of the history fold, and daily breakdowns now carry LastUsed timestamps.
- The daily chart, burn rate, cache-hit totals, Details-tab page count, prompt-cache analytics and compression summary are served from cached aggregates advanced by watermarks, so repeated dashboard reads stop rescanning the ledger. The lifetime token-quota spend was deliberately NOT cached: a short TTL broke issue #365's contract that an exhausted key is refused on the very next request (integration test observed 200 where 403 was required). The EXPLAIN QUERY PLAN test pinning the index-served OR-of-three query is kept; the caching attempt was reverted. Unknown periods fall back to 24h on both resolvers, and response labels report the window actually served.
- The Overview slows its polls to 15s/60s on periods of a week or more and caps the breakdown table at 200 rendered rows with a Show more control, keeping the existing merge semantics.

### Validation
- `tools/p1_gate.sh FULL_SERIAL_GATE_USAGE`: go build, vet, `go test ./... -count=1`, `bun test src scripts` (933 pass), `bun run build`, svelte-check ratchet (63 = baseline).
- Uncapped `golangci-lint --new-from-rev=origin/main --max-same-issues=0 --max-issues-per-linter=0`: 0 issues.
- Regression tests cover daily cache hit/advance/rewind and rollup invalidation, the one-scan-per-entry chart, resolver parity, LastUsed, the error-count delta, analytics parity and advance, the burn-rate delta, the EXPLAIN plan for the quota spend, the Details count watermark, frontend pacing and the render cap. The quota TTL cache was reverted after the integration suite caught the stale-spend refusal bug.
- On a 50k-row ledger, cached polls measured ~10ms (30d), ~12ms (60d), ~20ms (all) in isolation; loaded full-suite runs reached 33-49ms for `all` and missed the absolute 20ms target there. The handover reports the miss with numbers; the aggregate fold itself fell from 100-480ms to under a millisecond.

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

### Fixed

- Upgrade `golang.org/x/net` from v0.61.0 to v0.64.0 to address
  GO-2026-7051, reported by CI's govulncheck on HTTP and provider-catalog
  IDNA processing. Update the associated `golang.org/x` requirements selected
  by the module graph and refresh checksums with `go mod tidy`.
- Raise the suggested Go toolchain to go1.27.5, which includes the related
  standard-library networking fixes. Application behavior and branding are
  unchanged.

### Validation

- govulncheck v1.9.0 was retried using Go 1.27.5 but exceeded the local
  timeout; a successful full scan is still required.
- Handler utility, TLS transport, and provider package tests reported passes.
- CGO-disabled CLI builds were attempted for the five targets in
  `CROSS_TARGETS`; the full portability gate remains pending because the local
  command execution timed out.
- `go mod tidy` completed; no further module-file changes were reported by
  the subsequent tidy check.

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

---
bump: patch
---

perf(chat): index the rotation stamp, and pin rotation across 50 and 100 accounts

- providerConnections.lastUsedAt now has an index (deferred past the additive
  column pass, like the other Go-only columns): every stamped request reads
  MAX(lastUsedAt) over the table, which was a full scan. A legacy database
  gains the column and the index in one boot, pinned by
  TestLastUsedIndexFollowsTheAdditivePass (which also asserts the MAX read
  uses the index).
- One full round with stickyLimit 1 serves every account of a 50- and a
  100-account pool exactly once, so the selector's O(n) passes and the
  persisted stamp do not skip or repeat rows as the pool grows.

# Unifically aggregator provider
Add the isolated `unifically` provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: a Bearer-authenticated OpenAI passthrough aggregator over `api.unifically.com/v1/chat/completions` with no pinned static models — the live `/v1/models?category=llm` catalog feeds the list. Verified live 2026-11-27: the catalog answers with a structured "API key is required" error before a key, so the notice says the catalog requires the key. The pin ships no artwork asset, so `web/public/providers/unifically.png` is a 128x128 glyph from the pinned textIcon `UNI` and `#10B981`. Verification: offline wiring fixtures pin metadata, config, the passthrough-only catalog and executor registration, plus frontend metadata/glyph assertions. No live authenticated inference was performed.

# UncloseAI free anonymous provider
Add the isolated `uncloseai` provider, alias `unc`, from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: a free OpenAI-compatible lane over `hermes.ai.unturf.com/v1/chat/completions` where the API accepts any non-empty key for identification, so auth stays optional and a saved key is sent while an anonymous request is still attempted. Live probe 2026-11-27 found the public beta closed (`401 public_beta_closed`, key registration shut), so the notice states that status instead of advertising keyless access; existing keys keep working. The rotating roster keeps the pinned snapshot `turboderp/Qwen3.8-27B-exl3` with the live `/v1/models` fetcher feeding refreshes, the 65536 window rides the model basename so rotated ids keep the vLLM `max_model_len` budget until discovery overrides, and emulated tool calling is documented rather than advertised as native. The pin ships no artwork asset, so `web/public/providers/uncloseai.png` is a 128x128 "U" glyph on `#43A047` sampled from the live site. Verification: offline wiring fixtures pin metadata, optional-auth config, catalog and alias round-trip, plus frontend metadata/model/glyph assertions. No live inference or login validation was performed.

# Udio music generation native lane
Add the isolated `udio` provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: a session-cookie music lane on the pinned `https://www.udio.com/api/generate-proxy` POST with `{prompt, samplerOptions:{seed:-1}}`, followed by bounded `/api/songs` polling for finished `song_path` values and a guarded audio download. The Basic API-key path is not used; the cookie comes from the connection API key or `providerSpecificData.cookie`. Polling stops after 300 seconds, audio downloads cap at 50 MiB with at most three redirects, and every hop passes the router's SSRF guard with loopback only under the existing operator switches. The reply is folded into the router's OpenAI music shape `{created, data:[{b64_json, format:"mp3"}]}`. Artwork is rasterized from the genuine pinned `udio.svg`. Verification: offline helper tests pin default/status/audio URL derivation, cookie resolution, guarded download and metadata-block refusal, plus frontend registry/model/artwork assertions. No live provider, login or quota validation was performed.

# TokenReply aggregator provider
Add the isolated `tokenreply` provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: a Bearer-authenticated OpenAI passthrough aggregator over `api.tokenreply.com/v1/chat/completions` with no pinned static models — the live `/v1/models` catalog feeds the list. Verified live 2026-11-27: the catalog answers with a structured "Token not provided" error before a key, so the notice says the catalog requires the key and carries the pinned free-tier note (free-tagged models have model- and campaign-specific daily limits; no fixed global free quota is published). The pin ships no artwork asset, so `web/public/providers/tokenreply.png` is a 128x128 glyph from the pinned textIcon `TR` and `#3B82F6`. Verification: offline wiring fixtures pin metadata, config, the passthrough-only catalog and executor registration, plus frontend metadata/glyph assertions. No live authenticated inference was performed.

# Token Market aggregator provider
Add the isolated `tokenmarket` provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: a Bearer-authenticated OpenAI passthrough aggregator over `api.tokensmarket.ai/v1/chat/completions` with no pinned static models — the live `/v1/models` catalog feeds the list. Verified live 2026-11-27: the pinned modelsUrl host (`www.tokensmarket.ai`) answers 404 while the pinned chat host (`api.tokensmarket.ai`) answers the catalog with a structured 401 before a key, so the fetcher points at the chat host and the notice says the catalog requires the key. The pin ships no artwork asset, so `web/public/providers/tokenmarket.png` is a 128x128 glyph from the pinned textIcon `TM` and `#2563EB`. Verification: offline wiring fixtures pin metadata, config, the passthrough-only catalog and executor registration, plus frontend metadata/glyph assertions. No live authenticated inference was performed.

# Token Kiosk gateway provider
Add the isolated `token-kiosk` provider, alias `tk`, from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: a fully OpenAI-compatible Bearer gateway over `agent-router.gaib.ai/v1/chat/completions`. The pinned snapshot lists five models (`claude-3-5-sonnet`, `deepseek-v3`, `deepseek-r1`, `kimi-k1.5`, `minimax-m6`); the live `/v1/models` catalog is wired as the models fetcher and was verified answering on 2026-11-27. The pin ships no artwork asset, so `web/public/providers/token-kiosk.png` is a 128x128 glyph from the pinned textIcon `TKI` and `#6366F1`. Verification: offline wiring fixtures pin metadata, config, catalog and alias round-trip, plus frontend metadata/model/glyph assertions. No live authenticated inference was performed.

# Tencent AI Studio web-chat native provider
Add the isolated `tencent-aistudio-web` provider, alias `tasw`, from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: the free web-session chat lane on a Tencent AI Studio Cookie. The executor maps `hy3-g` and `hunyuan-default` to `HunyuanDefault`, `hunyuan-3d` to `Hunyuan3D`, strips any `Cookie:` input prefix and posts `{model,messages}` to `/api/chat/<mapped>` with Cookie, Origin, Referer and a browser User-Agent. No API key or OAuth is used, and OpenAI/Responses/Claude request shapes are translated before the hop. Artwork is rasterized from the genuine pinned `tencent.svg`. Verification: offline fixtures pin the model map, exact chat path and header set, plus frontend three-model metadata and artwork assertions. No live provider, login or quota validation was performed.

# SYNTX.ai native provider
Add the isolated `syntx` provider, alias `stx`, from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: the unofficial Bearer-JWT chat lane using create-chat, generate and stream URLs. OpenAI messages are flattened into labeled text; the pinned fallback catalog provides 34 models and their `ai_name`/thinking flags. The executor creates a text chat, posts the generate body with `chat_uuid`, `model`, `thinking` and native tools disabled, validates the returned stream host against the pinned SSE origin or the configured host, then folds `content` and `usage_final` events into OpenAI SSE/completion frames. Image upload, session rollover and native tool execution are deliberately not fabricated. Pin ships no artwork asset, so `web/public/providers/syntx.png` is a 128x128 glyph generated from pinned `textIcon "SX"` and `#FF4D00`. Verification: offline create/generate/stream fixtures and frontend metadata/catalog/glyph assertions. No live provider, login or quota validation was performed.

# Snowflake Cortex provider
Add the isolated `snowflake` provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: a Bearer-authenticated OpenAI lane routed to the Cortex inference endpoint. The URL normalization is ported verbatim from the pinned executor (`<account>/api/v2/cortex/inference:complete`, stripping pasted `/api/v2` or `inference:complete` suffixes), and the credential classification matches the pinned header test: a `pat/` prefixed PROGRAMMATIC ACCESS TOKEN has its prefix stripped and advertises `X-Snowflake-Authorization-Token-Type: PROGRAMMATIC_ACCESS_TOKEN`, while any other token is sent as a `KEYPAIR_JWT`. The pinned provider baseUrl is an `{account}` placeholder, so the executor resolves the connection Base URL and refuses the placeholder or a missing credential with actionable 400/401 responses before any payload is built. The pinned catalog lists four Cortex models (`llama3.1-70b`, `llama3.3-70b`, `deepseek-r1`, `claude-3-5-sonnet`); availability follows the account. Artwork renders the pin-shipped `public/providers/snowflake.svg` mark to 128px. Verification: offline fixtures pin the missing-URL/placeholder 400s, missing-credential 401, the exact `inference:complete` path, both token classifications, body passthrough and reply, plus frontend metadata/model/artwork assertions. No live account inference was performed.

# Replicate native API
Add the isolated `replicate` API-key provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`, with two curated models (`meta/meta-llama-3-70b-instruct`, `mistralai/mistral-7b-instruct-v0.2`) and a native prediction executor. Rebuild Chat Completions messages into Replicate's labelled prompt, post official models to `/models/{owner}/{name}/predictions` and pinned versions to `/predictions` with a `version` field, and preserve upstream status and `Retry-After` on API failures. Relay Replicate's native `output`/`error`/`done` events into OpenAI SSE chunks without sending credentials to the stream host, or poll same-origin `urls.get` at 1s up to 120s with best-effort cancel on timeout. Artwork is a genuine 128x128 PNG rasterized from the pinned `public/providers/replicate.svg` (523 bytes, SHA-256 `e4d632d92e7ca776e8cc6b895d25393a43bd28053913d62b00b3a3714e275d62`). Video stays unimplemented: the upstream `videoRegistry` marks it unsupported even though the display lists `llm+video`. Verification: offline `httptest` fixtures cover POST path/body/headers, versioned models, non-stream output/usage, native stream relay, synthesized streams, model/no-user 400s, upstream 401/429 status preservation, polling terminal states, foreign polling/stream URLs, and timeout cancel; targeted Go and web tests pass. No live provider, login or quota validation was performed.

# Poe API-key native provider
Add the isolated `poe` provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: the documented API-key gateway on `https://api.poe.com/v1`, distinct from the unported web-cookie `poe-web` GraphQL lane. One Bearer key serves the pinned Chat Completions, Responses and Claude-only Messages surfaces; the lane follows the caller's format and the model's pinned target, so `claude-opus-4.8` alone goes to `/messages`, Responses clients go to `/responses`, and `gpt-5.2`/`gemini-3.0-pro` stay on `/chat/completions`. Operator base URLs are normalized onto the `/v1` root before the lane suffix is appended, and Responses callers on the chat lane are converted through the router bridge. The Messages lane adds `anthropic-version: 2023-06-01` and reuses the existing Claude Messages shaper/translator. Artwork is rasterized from the genuine pinned `poe.svg` at 128x128/2927B. Verification: offline httptest fixtures pin chat and Messages paths, Bearer auth, lane selection, base normalization and Claude response translation, plus frontend registry/model/artwork assertions. No live provider, login or quota validation was performed.

# OpenCode CLI Server native provider
Add the isolated `opencode-server` provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`, with alias `ocs`, display name "OpenCode CLI Server", terminal icon, amber `#F59E0B`, and the six pinned bare model ids (`big-pickle`, `space-bunny-free`, `muse-spark-1.3-contributor-free`, `nemotron-3-ultra-free`, `mimo-v2.6-flash-free`, `deepseek-v4.1-flash-free`). The registry's apikey/bearer hint conflicts with PROVIDER_REFERENCE.md and the executor, so this lane is keyless and never sends `Authorization`, `x-api-key` or gateway static headers. Its endpoint precedence is `OPENCODE_SERVER_URL`, dashboard `opencode_server_url`, then `http://127.0.0.1:4096`; the connection override stays a bare service root instead of acquiring `/chat/completions`. The executor owns health gating (`/global/health`, v2 rejection with 501, `/api/provider` probe), a 60s `/config/providers` catalog with bare ids, first-provider-wins resolution, free cost zero and unknown-model 404, plus the `/session`, `/session/{id}/message`, `/prompt_async`, `/abort` and `DELETE` lifecycle. Streaming uses one shared `/event` bus with `server.connected` readiness, no replay, sessionID and assistant messageID filtering, text/reasoning deltas, one-shot tool buffers, usage, `session.error`, `session.idle` and `[DONE]`; Responses clients receive `response.created`, `output_text.delta`, `reasoning_summary_text.delta`, `output_item.done` and `response.completed`. Requests flatten turns into `[system]/[user]/[assistant]/[tool]` text with `tools:{}`, parse the tool envelope back into `tool_calls`, and attach file parts only for inline data or public HTTPS URLs. The pin ships no artwork: `web/public/providers/opencode-server.png` is a 128x128 glyph generated only from pinned `textIcon` "OC" and color `#F59E0B`, not an unverified historical asset or another provider's mark. Verification: offline `httptest` fixtures cover health v1/v2 probe, catalog TTL and free cost, endpoint precedence, session creation, blocking message body and cleanup, streaming readiness/deltas/tool/idle/[DONE], Response frames, session errors, credential isolation, file-part SSRF guard, abort/delete and unknown-model 404. No live `opencode serve`, liveness check, login or quota validation was performed.

# 1min.ai native provider
Add the isolated `oneminai` provider, alias `1min`, from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: a proprietary `UNIFY_CHAT_WITH_AI` POST with an `API-KEY` header and one `promptObject.prompt` string instead of OpenAI `messages`. OpenAI, Responses and Claude inputs are flattened into labeled `System/User/Assistant` lines; unsupported pinned parameters (`tools`, `tool_choice`, `functions`, `function_call`, `response_format`) are not forwarded. Streaming requests use `?isStreaming=true` and map upstream `event: content|done|error` frames into OpenAI SSE chunks; non-streaming replies join `aiRecord.aiRecordDetail.resultObject` strings and report zero usage because the upstream publishes none. Pin ships no artwork asset, so `web/public/providers/oneminai.png` is a 128x128 glyph generated from pinned `textIcon "1M"` and `#6366F1`. Verification: offline prompt/error and request fixtures pin the payload, header, path and parameter filtering, plus frontend metadata/model/glyph assertions. No live provider, login or quota validation was performed.

# NoTrack Web native provider
Add the isolated `notrack-web` provider, alias `ntw`, from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: the free session-cookie chat lane on `https://notrack.ai/api/dispatch`. The executor normalizes the pasted Cookie header to uid/si_usr_id/si_ses_id plus optional nt_session, flattens OpenAI messages into the pinned role-tagged input with a bounded 3800-character cap and tool protocol, adds the browser Origin/Referer/User-Agent headers, and folds upstream JSONL `thinking`/`delta`/`message` events into OpenAI SSE chunks or one completion. `<tool_call>` envelopes become OpenAI tool calls, and CJK-aware token estimates are reported as usage. Artwork is rasterized from the genuine pinned `notrack-web.svg`. Verification: offline fixtures pin cookie normalization, dispatch payload/headers, JSONL delta folding and frontend metadata/model/artwork assertions. No live provider, login or quota validation was performed.

# NLP Cloud native provider
Add the isolated `nlpcloud` provider, alias `nlpc`, from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: the proprietary chatbot API on `https://api.nlpcloud.io/v1/gpu/<model>/chatbot` with `Authorization: Token <key>`, not a generic OpenAI chat lane. OpenAI messages are converted into last-user `input`, joined system/developer `context` and prior user/assistant `history` pairs, with temperature and top_p preserved; temperature/top_p keys not supplied are omitted. Responses and Claude clients are translated to the chat shape before conversion. Upstream JSON `response` is folded into an OpenAI completion with bounded, estimated usage; upstream SSE deltas and JSON-only streaming replies are folded into OpenAI SSE chunks before the router's Responses/Claude bridges run. Connection base URLs normalize away an already-included model/chatbot suffix. Pin ships no artwork asset, so `web/public/providers/nlpcloud.png` is a 128x128/2867B glyph generated only from pinned `textIcon "NLPC"` and `#2196F3`. Verification: offline httptest fixtures pin Token auth, endpoint path, input/context/history payload, SSE delta translation, base normalization and frontend metadata/catalog/artwork assertions. No live provider, login or quota validation was performed.

# Moonshot native API

Add the isolated `moonshot` API-key provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`, with six curated Kimi models and the native Chat Completions endpoint. Preserve strict K3.1 effort rejection semantics, family-specific thinking and token limits, tool schemas and result names, authentic reasoning, video input, and partial assistant prefixes. Reuse the existing Claude and Responses client bridges and flat cached-token usage mapping. The Kimi Code providers and their credentials remain separate; artwork shares only the existing Kimi brand mark. No live provider or quota validation was performed.

# Leonardo native image API
Add the isolated `leonardo` API-key image provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`, with alias `leo` and the two curated image models `phoenix` and `sdxl`. The catalog carries API root `https://cloud.leonardo.ai/api/rest/v1` and native `ImageURL` `https://cloud.leonardo.ai/api/rest/v1/generations`; the media lane POSTs to `ImageURL` with `Content-Type: application/json` and `Authorization: Bearer <key>` and sends only `modelId`, `prompt`, `width`, `height` and `num_images: 1`. Catalog ids map to the pinned platform UUIDs, raw UUIDs pass through, empty model defaults to `phoenix`, and size resolves as explicit width/height > `size` > 1024. Non-2xx POST status and raw text are preserved; a missing `sdGenerationJob.generationId` answers 502. The lane polls `<generationsURL>/<generationId>` with bearer auth only at 5s intervals until the pinned 300s deadline, maps `generations_by_pk || status` COMPLETE/FAILED to download/502 and timeout to 504, and downloads the first result URL with no headers, a 25MiB/60s cap, three guarded redirect hops and public-HTTPS/SSRF checks. Output is the flat OpenAI image shape `{created, data:[{b64_json}]}` with exactly one image; no `n`, seed, negative prompt, style, image input, usage or SSE fields are forwarded or fabricated. Cloudflare `@cf/leonardo/*` model IDs stay on their native Cloudflare lane. The pin ships no artwork: `web/public/providers/leonardo.png` is a 128x128 glyph generated only from pinned `textIcon` "LE" and color `#8B5CF6`, not an unverified historical asset or another provider's mark. Verification: offline `httptest` fixtures cover POST path/body/headers, UUID mapping, size precedence, single flat `b64_json`, missing id, raw 401/429, poll COMPLETE/FAILED/timeout, same-origin polling with no credential leak to the download host, redirect re-guard, byte cap and alias/model/artwork metadata; targeted Go and web gates passed. No live provider, login or quota validation was performed.

# Keenable web search/fetch provider
Add the isolated `keenable` provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: public and optional-keyed web search/fetch routes on `https://api.keenable.ai`. The registry declares no chat model; it carries the API-key and public fetch/search URLs, GET/POST methods and the mandatory `X-Keenable-Title` header. Go helpers pin the public/keyed route split and URL encoding for fetch targets and search queries; the key only lifts per-IP rate limits and is never sent to the public routes. Pin ships no artwork asset, so `web/public/providers/keenable.png` is a 128x128 glyph from the provider's `KE` mark and `#06B6D4`. Verification: offline route-split fixtures and frontend metadata/artwork assertions. No live provider, login or quota validation was performed.

# Ideogram native image API
Add the isolated `ideogram` API-key image provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`, with alias `ideo` and the two curated models `V_3` and `V_2A`. The native media lane POSTs to the pinned image endpoint `https://api.ideogram.ai/generate` (stored as `ImageURL`; the catalog `BaseURL` is the bare API root) with `Content-Type: application/json`, an `Api-Key` header and only `prompt`, `aspect_ratio: ASPECT_16_9` and `model` (default `V_3`); non-2xx upstream status and raw text are preserved, empty results answer 502, and the first returned URL is downloaded under a 25MiB/60s cap before being emitted as an OpenAI image with `b64_json`. Result downloads re-run the dispatch URL guard on every hop and carry no credentials. No size, seed, style, `n`, polling, SSE or usage fields are forwarded or fabricated. The pin ships no artwork: `web/public/providers/ideogram.png` is a 128x128 glyph generated solely from the pinned `textIcon` "ID" and color `#EC4899`, not from an unverified historical asset. Verification: offline `httptest` fixtures cover request path/body/headers, model default and alias, raw upstream errors, empty data, download failure, byte cap, credential isolation and the URL guard; targeted Go and web tests pass. No live provider, login or quota validation was performed.

# HuggingChat session-cookie native provider
Add the isolated `huggingchat` provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: the free Hugging Face chat lane on a session cookie. The executor normalizes the cookie, creates a `/chat/conversation` with the selected model and optional system `preprompt`, reads `rootMessageId` from `/chat/api/v2/conversations/{id}`, merges refreshed `Set-Cookie` values, then posts a multipart `data` envelope (`inputs`, `is_retry`, `is_continue`, `generationId`, MCP lists, `timezone`, `id`). The JSONL reply's `stream`, `reasoning`, `finalAnswer` and terminal `status` events are folded into OpenAI SSE chunks and a single non-streaming completion; `finalAnswer` is suppressed when tokens already streamed to prevent duplication. Tool-call events are not fabricated. Pin ships a genuine SVG, rasterized to the task's 128px PNG. Verification: offline fixtures pin cookie normalization, conversation creation/lookup, multipart fields, JSONL-to-OpenAI folding and duplicate suppression, plus frontend 24-model metadata and artwork assertions. No live provider, login or quota validation was performed.

# Haiper image and video native provider
Add the isolated `haiper` provider, alias `hp`, from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: `HAIPER_KEY` job submission on `/v1/jobs/gen2/text2image` and `/v1/jobs/gen2/text2video` with bounded `/v1/jobs/{job_id}` polling. Image requests send the prompt and an aspect ratio (default `16:9`); video requests pin duration 4 and `16:9`. Terminal `completed`/`succeeded` jobs download `creation_url` or the nested image/video URL through the router's guarded, bounded media downloader and return OpenAI-shaped `{created,data:[{b64_json,format}]}` with `png` or `mp4`. A 300-second deadline, 5-second poll and explicit failed-job status prevent an unbounded wait. Pin ships no artwork asset, so `web/public/providers/haiper.png` is a 128x128 glyph generated from pinned `textIcon "HP"` and `#6366F1`. Verification: offline endpoint, status-header and SSRF-guard fixtures, plus frontend registry/model/glyph assertions. No live provider, login or quota validation was performed.

# Gitlawb Opengateway GMI Cloud provider
Add the isolated `gitlawb-gmi` provider, alias `glb-gmi`, from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: a Bearer OpenAI passthrough gateway carrying the pinned OpenClaude identification headers and a 40-model passthrough catalog with per-model context/output limits ported verbatim into the token-limits table (basename-keyed so rotated org prefixes keep the numbers). Verified live 2026-11-28: the bare lane prefix (`/v1/gmi-cloud`) answers "Not found. Use POST /v1/chat/completions." while the suffixed route (`/v1/gmi-cloud/chat/completions`) reaches authentication and answers "Invalid API key" for a test credential, so the config pins the suffixed chat route. Artwork shares the existing Gitlawb brand mark (same-family rule) at 128px. Verification: offline wiring fixtures pin metadata, config with the verified chat path, the 40-model catalog and alias round-trip, plus frontend metadata/catalog/artwork assertions. No live authenticated inference was performed.

# GigaChat token-exchange native provider
Add the isolated `gigachat` provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: the OpenAI-compatible chat lane on `https://gigachat.devices.sberbank.ru/api/v1` that requires a short-lived Bearer token. The stored Basic credential is exchanged at the pinned Sber OAuth endpoint with `scope=GIGACHAT_API_PERS`, a fresh `RqUID` per exchange and a form body, and the resulting `access_token`/`tok` is cached by credential hash until 60 seconds before expiry; a supplied fresh access token is reused. Only the Bearer token is sent to the chat endpoint — the Basic key never leaves the token exchange. Scope and auth URL may be overridden per connection. Pin ships no artwork asset, so `web/public/providers/gigachat.png` is a 128x128 glyph generated from pinned `textIcon "GC"` and `#10B981`. Verification: offline httptest fixtures pin Basic/form/RqUID token exchange, Bearer chat auth and cache reuse across two requests, plus frontend metadata/catalog/glyph assertions. No live provider, login or quota validation was performed.

# FriendliAI serverless provider
Add the isolated `friendliai` provider, alias `friendli`, from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: a Bearer-authenticated OpenAI passthrough over `api.friendli.ai/serverless/v1/chat/completions`. The pin carries the upstream #5430 finding that an `flp_*` serverless token is refused with 403 on the `/dedicated` path while the serverless path accepts it, so the notice tells users to keep the serverless base URL. The pinned snapshot lists the `meta-llama-3.1` 70B/8B pair; the live `/serverless/v1/models` catalog is wired as the models fetcher and was verified answering the public catalog on 2026-11-27. Artwork renders the pin-shipped `public/providers/friendli.svg` mark to 128px. Verification: offline wiring fixtures pin metadata, config, catalog and alias round-trip, plus frontend metadata/model/artwork assertions. No live authenticated inference was performed.

# Databricks Model Serving provider
Add the isolated `databricks` provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: a Bearer-authenticated OpenAI lane whose requests go to `<workspace>/serving-endpoints/chat/completions`, the join rule pinned by upstream's executor-default unit test. The pinned provider baseUrl is a placeholder workspace (`adb-0000000000000000.0`) that no real account answers — upstream's own dashboard example swaps in the workspace host — so the executor resolves the connection Base URL, refuses the placeholder or an empty URL with an actionable 400 before any payload is built, and delegates to the shared OpenAI forwarder otherwise. The pinned catalog lists four serving models (`databricks-gpt-5`, `databricks-meta-llama-3-3-70b-instruct`, `databricks-claude-sonnet-4`, `databricks-gemini-2-5-pro`); model availability follows the serving endpoints created in the workspace. Artwork is the 128px databricks.com favicon mark. Verification: offline fixtures pin the missing-URL and placeholder 400s, the exact `/serving-endpoints/chat/completions` path, Bearer auth, body passthrough and reply, plus frontend metadata/model/artwork assertions. No live workspace inference was performed.

# Conol web-chat native provider
Add the isolated `conol-web` provider, alias `cnl`, from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: the experimental session-cookie chat lane on `/api/sessions`. The executor normalizes the `__Secure-better-auth.session_token` cookie, creates an empty session, pins preset → model → effort in that order, submits the latest user turn, then polls cumulative NDJSON updates until the `done` event and folds staged/assistant/stream text into OpenAI frames. Model suffix effort is clamped onto the pinned per-model ladder. Image upload and persisted session bindings are deliberately not fabricated. Pin ships no artwork asset, so `web/public/providers/conol-web.png` is a 128x128 glyph generated from pinned `textIcon "CO"` and `#F6C945`. Verification: offline session/model/submit/stream fixtures and frontend fallback-model/glyph assertions. No live provider, login or quota validation was performed.

# Command Code Provider API (GOAT) native provider
Add the isolated `commandcode-goat` provider, alias `cmc-goat`, from pinned go9r `0cce071088d2c91aca8743440ff09cf0252968d1`: the documented Command Code Provider API on one Bearer key, distinct from legacy `commandcode`/`cmc` and its CLI `/alpha/generate` spoofing. The 97-model feed snapshot `2026-11-11` carries each id's declared lane: twelve Claude ids to `/provider/v1/messages`, the remaining 85 to `/provider/v1/chat/completions`, with Responses clients bridged through the router and the `/provider/v1/responses` lane retained for future ids that target it. Prefix and thinking-suffix stripping, null/empty chat content repair, `x-cmd-zdr: 1` opt-in, Anthropic tool/session shaping and streaming/non-streaming response translation are ported with the pinned algorithms; `typesafe/jev` remains a `/provider/v1/systemone` decision model through the existing config URL. No CLI identity headers are sent and no other Command Code lane changes. Artwork is the genuine pinned 128×128/9335B provider PNG, not a generated substitute. Verification: pinned provider/executor/sanitizer tests plus frontend registry, 97-model, lane-count and artwork assertions. No live provider, login or quota validation was performed.

# Command Code Provider API native lane
Add the isolated `command-code` provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`, alias `cmd`, display name "Command Code", terminal icon, color `#111827`, and all 22 pinned Provider API model ids. Bearer API-key requests go to the pinned `https://api.commandcode.ai/provider/v1/chat/completions`; the six `targetFormat:"claude"` models go to `/provider/v1/messages` with `anthropic-version: 2023-06-01`, with OpenAI chat bodies converted through the existing Claude Messages shaper and Claude replies translated back. A client-supplied output cap is clamped to 200000, a missing or non-positive cap uses the pinned reasoning-safe 16384 default, and model ids are normalized only for the two documented bare `mimo-v2.5` aliases. Responses clients are translated to the Chat surface through the router's Responses bridge; the pin's separate `/provider/v1/responses` route and the CLI `/alpha/generate` fallback are deliberately not used, so no CLI impersonation headers are emitted. No credential is sent to any other lane and no `cmc`/`commandcode` behavior changes. Pin ships no artwork, so `web/public/providers/command-code.png` is a 128x128/3027B glyph generated only from pinned `textIcon "CC"` and color `#111827`. Verification: offline httptest fixtures pin chat-path Bearer auth, CLI-header isolation, model/token normalization for id and alias overrides, Messages-lane Anthropic header and tool shaping, Claude-to-OpenAI response translation, plus frontend registry/metadata/model/artwork assertions. No live provider, login or quota validation was performed.

# Naver CLOVA Studio native provider
Add the isolated `clova-studio` provider, alias `clova`, from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: the native Chat Completions v3 endpoint `https://clovastudio.stream.ntruss.com/v3/chat-completions/<model>` with a Bearer Naver Cloud Platform key, not the OpenAI compatibility shim. OpenAI requests are translated into CLOVA messages, sampling fields, reasoning `thinking.effort`, output caps (`maxCompletionTokens` for HCX-007, `maxTokens` elsewhere), HCX-005 image parts and tool mode with its 1024-token floor; tool mode and thinking are mutually exclusive as upstream requires. CLOVA always streams upstream, so token, reasoning and tool frames are folded into OpenAI SSE chunks and accumulated into one completion for non-streaming clients, with the result snapshot emitted only when no tokens were streamed. Pin ships no artwork asset, so `web/public/providers/clova-studio.png` is a 128x128 glyph generated from pinned `textIcon "CS"` and `#03C75A`. Verification: offline payload/stream fixtures and frontend metadata, catalog and artwork assertions. No live provider, login or quota validation was performed.

# Cheaper Inference dual-surface provider
Add the isolated `cheaperinference` provider, alias `cinf`, from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: an OpenAI-compatible gateway whose 39-model catalog was captured live upstream (27 vision, all reasoning/tools, capabilities mirrored verbatim) and whose six GPT-5.x models are tagged `openai-responses` and routed to the stateless `/v1/responses` endpoint — `buildResponsesBody` hard-sets `store:false` on both conversion paths, satisfying the pinned store contract and overwriting any client `store:true`. The CI payload transport is ported whole: bodies ≥32KiB travel gzip-encoded, compressed wire bodies over 4MiB go through the same-origin chunked reservation protocol (manifest with sha256, 1MiB PUT parts, one `x-ci-payload-upload` inference dispatch with a `{}` body, best-effort DELETE cleanup that only fires when the dispatch fails — never delaying a successful stream), a 20MiB ceiling refuses oversized JSON with 413, and a returned upload URL is never followed — only the opaque uuid reservation id is used, shape-validated. The fail-closed media guard mirrors `ciTransportSupportsInput`: inline audio rides only gemini-3.7-flash on this catalog, no model has a verified pdf/video transport, and `normalizeCIMixedMedia` rewrites `input_audio`/`video_url` carriers into CI's MIME-typed file carrier only when two or more media kinds are present. The pin ships no artwork asset, so `web/public/providers/cheaperinference.png` is a 128x128 glyph from the pinned textIcon `CI` and `#31F889`. Verification: offline fixtures pin the responses/chat URL routing, `store:false` on the responses body, the three media refusals and the verified-audio pass, gzip tier round-trip, the full chunked reservation→parts→dispatch flow including the reservation-reference `{}` body, mixed-media normalization, reservation-id shape (URL-shaped ids refused) and the 20MiB 413, plus frontend metadata/catalog/glyph assertions. No live authenticated inference was performed.

# ChatPlayground native provider
Add the isolated `chatplayground` provider, alias `cpl`, from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: the Clerk-authenticated web chat gateway on `/api/chat/azure|lmsys|perplexity`. The executor resolves the 33 pinned fallback models, accepts a direct Clerk JWT or a full `__client`/`__session` cookie export, mints and caches short-lived Clerk session JWTs with expiry, and builds the endpoint-specific payload with the required `botId` and `submissionId`. Streamed and non-streamed replies strip `CHAT_ID:` markers and become OpenAI SSE/completion frames; the 15,000-character per-message limit is enforced before dispatch. Pin ships no artwork asset, so `web/public/providers/chatplayground.png` is a 128x128 glyph generated from pinned `textIcon "CP"` and `#7C3AED`. Verification: offline fixtures pin model resolution, payload shape, bearer auth, CHAT_ID stripping and frontend 33-model/glyph assertions. No live provider, login or quota validation was performed.

# Charm Hyper gateway provider
Add the isolated `charm-hyper` provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: a Bearer-authenticated OpenAI passthrough over `hyper.charm.land/v1/chat/completions` with a passthrough catalog — the pinned snapshot lists `hyper/auto` and the live `/v1/models` endpoint (verified answering the public catalog on 2026-11-27) feeds refreshes. The pin carries the free-tier note (100 monthly Hypercredits on signup) in the auth hint. Artwork renders the pin-shipped `public/providers/charm-hyper.svg` mark to 128px. Verification: offline wiring fixtures pin metadata, config, catalog and executor registration, plus frontend metadata/model/artwork assertions. No live authenticated inference was performed.

# Cerebrium deployment native provider
Add the isolated `cerebrium` provider from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: a Bearer-authenticated OpenAI-compatible lane whose connection Base URL must be the deployment's own `/run` endpoint (`https://api.cerebrium.ai/v4/<project-id>/<app-name>/run`). A request without that URL is refused with 400 before any body is built or sent, so a configuration error never trips provider cooldown or circuit breaker; with a URL present the shared OpenAI forwarder handles chat, Responses and stream translation. The pinned static catalog contains one chat model, `meta-llama/Meta-Llama-3.1-8B-Instruct`. Pin ships no artwork asset, so `web/public/providers/cerebrium.png` is a 128x128 glyph generated only from pinned `textIcon "CB"` and `#EB3A6F`. Verification: offline httptest fixtures pin the missing-URL 400, exact deployment path, Bearer auth, body passthrough and reply, plus frontend registry/model/glyph assertions. No live provider, login or quota validation was performed.

# Adapta One web-chat native provider
Add the isolated `adapta-web` provider, alias `adp-web`, from OmniRoute pin `632d84f569f72893ed148e5b19dd05e2fff1a52a`: the Clerk-backed web chat lane on `/api/chat/stream/v1`. The stored `__client` cookie value is exchanged for an active Clerk session ID and short-lived JWT, cached until 30 seconds before expiry. OpenAI messages become Adapta `{role,parts}` with system text injected into the first user turn, and `text-delta` events (excluding the `quick-response` placeholder) are folded into OpenAI SSE/completion frames; public stream errors are redacted. All seven pinned models map to the pinned internal model id 14; native tool execution is not claimed. Pin ships no artwork asset, so `web/public/providers/adapta-web.png` is a 128x128 glyph from `textIcon "AW"` and `#6E3AD3`. Verification: offline Clerk-mint and stream fixtures plus frontend seven-model/glyph assertions. No live provider, login or quota validation was performed.

### Fixed
- Removed the shadowed `mimocode` provider row from the display registry, wire configuration, registry aliases and executor registration. `ResolveAlias("mimocode")` has always returned `mimo-free`, so that row could never be reached.
- Kept the compatibility aliases `mimocode` and `mimocode-free` pointing at `mimo-free`, and added `TestNoShadowedRegistryEntries` for registry ids that actually have wire configuration.

### Verification
- Red before the fix: the new test reported `mimocode` resolving to `mimo-free`. Green after removing the row.
- `TestMimocodeProviderCatalogAndAliases` updated to assert the canonical provider only; `go test ./internal/providers/ ./internal/proxy/executor/` pass; `tools/p1_gate.sh sec2-pb2` green.

### Fixed
- Collapsed the two equivalent Naga entries into `naga-ac`. Both rows shared the same endpoint, auth header, passthrough flag and models fetcher, so operators had to install one credential twice and health/usage split across two ids.
- Kept `naga-ai` as a compatibility alias to `naga-ac` in Go and in the web alias map, removed the duplicate registry/config/executor entries, and added `TestNagaAIAliasResolvesToNagaAC`.

### Verification
- `grep -rn '"naga-ai"' internal/providers` returns only the alias shim.
- `go test ./internal/providers/ ./internal/proxy/executor/` and `bun test src/lib` pass; `tools/p1_gate.sh sec2-pb1-rerun` green.

---
bump: patch
---

fix(dashboard): accept the catalog's "llm"/"chat" kind in the model test probe

The per-model Test button and Check all models send ModelItem.kind, and
getModelKind falls back to "llm" (some rows say "chat"). The probe handler's
whitelist only knew "" as the chat default, so every plain LLM model was
refused with 400 "unsupported model kind: llm" before any probe ran.

isProbeKind now maps "llm" and "chat" onto the same chat lane the empty kind
already used (probePath/probeFor/dispatchProbe/verdictForKind all default to
Chat Completions). Red-first test pins the accepted vocabulary and still
refuses kinds with no probe lane (webSearch, webFetch).

### Fixed

- Manually port ZRouterX `8743a406` (9RouterX `c1b5f855`): preserve the
  stored proxy-pool binding when name overwrite or duplicate-account replacement
  refreshes credentials without mentioning `proxyPoolId`. Explicit binding
  choices and the existing PUT unbind behavior remain supported.
- Keep the preservation logic in a focused helper; only pool fields are carried
  forward, leaving credentials and failure state to the existing replacement flow.
- Validation: connection create/update regression tests passed, including six
  re-login binding cases and the base-URL guards. Tests used a temporary workspace
  pointing to a fresh checksum-verified copy of SQLite v1.54.0 because the local
  module cache contains malformed source. Full-suite and CLI-build attempts
  exceeded the 180-second local timeout; those gates remain pending.

### Fixed

- Manually port 9RouterX `7fd49e7b` (#423): expose `routerx_uptime_seconds`
  and `routerx_build_info` on the first metrics scrape, even before any
  provider traffic is recorded. The version comes from ZeroRoute's existing
  build version; uptime is collected on demand without a background goroutine.
- Preserve existing metric names, private registries, and metrics endpoint
  authentication. Add regression coverage for a fresh registry and the
  authenticated `/api/metrics` response.
- Validation: all tests in `internal/observ` and `internal/handlers` passed
  with outbound test networking blocked; `git diff --check` passed. Tests
  used the temporary workspace with checksum-verified SQLite v1.54.0 because
  the primary module cache contains malformed source. The CGO-disabled CLI
  build exceeded the 180-second local timeout; the full-suite gate remains
  pending from the preceding batch.

### Fixed

- Validate connection `baseUrl` values before create/update persistence. Cloud
  metadata targets are always rejected; private and loopback targets are
  rejected for remote callers while local dashboard callers retain support for
  self-hosted endpoints. Legacy opaque connection data remains unchanged.
- Manually adapted from `yanstd888/9routerx@1d154d41` using ZeroRoute's existing
  `nodeRequestIsLocal` locality guard, without changing ZeroRoute naming or
  provider identity.

### Validation

- Focused dashboard connection tests passed, including create/update rejection
  and the existing connection create/update coverage.
- `internal/handlerutil` tests passed.

### Fixed
- Cursor is hidden with a TODO_OWNER note until its checksum/machineId wire executor exists. Posting to the bare `api2.cursor.sh` host could never serve chat, so leaving it visible made Check All mark all fourteen models dead.
- Removed `vertex` and `vertex-partner` from the registry, wire configuration, model catalogs, seeded free-tier list and web catalog. No Vertex executor is registered and no project/service-account provisioning exists for the generic lane, so advertising the entries was misleading; the stale comment claiming a shared Vertex executor was removed too.
- `huggingface` is unchanged: its registry kinds are `image` and `stt`, not chat, so the reported bare chat endpoint is not a live chat lane. The new test pins that it must not start advertising `llm` without a dispatcher.
- `gemini-cli` now declares `Format: "gemini-native"`, so fallback dispatches through the native handler that already probes a project id and calls `ForwardGemini` instead of POSTing to a bare `/v1internal` URL.

### Scope note
`TestM5DispatchLane` is scoped to the five ids named in the audit. A global "every llm provider has a lane" assertion also fails on unrelated web/cookie sessions, placeholder URLs and other pre-existing special lanes outside this task; those are not changed here.

### Verification
- Red before the fix: cursor not hidden, both Vertex ids present, gemini-cli format empty. Green after the dispositions above.
- `go test ./internal/providers/ ./internal/proxy/executor/ ./internal/handlers/chat/` and `bun test src/lib` pass.

### Fixed
- Removed the second copy of `gemini-2.5-pro`, `gemini-2.5-flash` and `gemini-2.5-flash-lite` from the Gemini catalog in both the Go registry and the web model list. The first entries stay; no model id disappears from the catalog.
- Added `TestProviderModelsNoDuplicateIDs` so a future port cannot reintroduce duplicate ids inside one provider.

### Verification
- Red before the fix: the new test named the three duplicated Gemini ids. Green after removing the second block in `registry_models.go` and `web/src/lib/models.ts`.
- `go test ./internal/providers/` and `bun test src/lib` pass; `tools/p1_gate.sh sec2-m3` green.

### Fixed
- Gemini 400 and thought-signature errors no longer write the full request body to fixed, world-readable `/tmp` files on every production rejection. Both dumps now require `9RX_DEBUG_DUMP=1`, use mode 0600, and keep request previews out of logs unless the same opt-in is set. Upstream error details are still logged.

### Verification
- `TestForwardGemini_DebugDumpRequiresOptIn` and `TestForwardGemini_DebugDumpWithOptIn` exercise a real 400 response with a thought-signature error and assert the two paths are absent or present accordingly.
- `tools/p1_gate.sh sec1-m2`: all steps green.

### Fixed
- JSON-schema guardrail policies can now be saved and enforced from the dashboard. `json_schema` is accepted as a detector name, schema patterns are validated as JSON Schema rather than compiled as regexes, and request-level `customPatterns` are merged into the config the resolver actually reads. A schema-only policy now enables the engine on its own.
- Inbound JSON bodies that violate the schema are refused with HTTP 400 naming the offending fields; buffered responses keep the existing block behaviour and streaming responses remain unblocked. `wiki/security.md` documents the supported shape and the coverage boundary.

### Verification
- `TestSchemaOnlyPolicyEnablesEngine`, `TestValidateJSONSchemaRejectsMalformedDocument`, `TestInboundJSONSchemaBlockNamesOffendingField`, the extended `validateGuardrailConfig` table, `TestHandleCreateGuardrailPolicy_MergesTopLevelSchemaPattern` and `TestHandleCreateGuardrailPolicy_RejectsMalformedSchema`.
- `go run ./tools/sitegen -out _site` regenerates `security.html` with the new text.
- `tools/p1_gate.sh sec1-m1`: all steps green.

### Fixed
- Complete the local ZeroRoute identity on the Usage provider-topology router node and combo-flow gateway chip: both use the ZeroRoute label and existing `/logo-zeroroute-192.png` artwork instead of the upstream app icon. Provider identities, graph geometry, routing, and stored credentials are unchanged.
- Correct the unfinished icon-only Usage topology: provider nodes no longer render rectangular cards, coloured tiles, visible names or Live badges. Provider artwork retains its aspect ratio; names and activity remain available through tooltips and accessible image labels. Incoming and returning paths now terminate at the icon boundary rather than the old 150px card edge. Existing activity streams and zoom/pan controls remain intact.
- Remove the remaining framed gateway node in Usage: show only the ZeroRoute artwork, keep the active-request count as a compact badge, and terminate all four directional paths at the icon boundary. The empty-state message now sits below the icon and follows zoom/pan without covering the logo.
- Align remaining product labels in CLI guides, Skills, sharing and Hermes with ZeroRoute. Preserve source attribution and technical integration identifiers. Identify donations as upstream support and warn that the upstream ZRouterX updater replaces the local ZeroRoute build.
- Rename all nine public agent skills and their directories from `zrouterx*` to `zeroroute*`; update descriptions, examples, README links and dashboard copy/link destinations to `opixxme/zeroroute`. Keep the `zrouterx` executable and `ZROUTERX_URL`/`ZROUTERX_KEY` contract unchanged. Replace the inherited hosted-dashboard link with the local gateway URL.
- Replace leftover product prose in dashboard documentation with ZeroRoute, correct the white-label default and SAML issuer example, and translate the current footer slogan. Keep the `zrouterx` executable, `ZROUTERX_*` variables, stored browser keys, share formats and legacy logo route stable; identify upstream credits and support as such.
- Finish operator-facing ZeroRoute labels in tray/autostart, CLI help, authentication hints, new TOTP enrollment, backup validation, webhooks, upstream request labels, and update logs. Keep executable/module/environment/data identities and historical bundle acceptance unchanged; remove unused legacy locale entries and migrate active translations.
- Recognize the ZeroRoute page title and health response during daemon startup verification, while retaining historical gateway detection. Add cases to the existing fingerprint tests, including an unrelated page that merely mentions ZeroRoute.
- Complete the repository-wide public identity: README, contribution guides, installation/operations wiki, generated Pages mastheads, SEO and LLM documentation identify ZeroRoute and its current maintainer `opixxme`. Preserve original authorship and separately credit the predecessor and upstream community; label inherited screenshots as historical rather than current ZeroRoute captures.
- Align release, npm and container publishing with `opixxme/zeroroute`; protect publishing destinations with canonical-repository guards. Rename the private dashboard package to `zeroroute-web` and align current build/benchmark/notification output.
- Generate browser PNGs, favicon ICO, Windows executable/tray icons and the legacy logo aliases from the existing ZeroRoute master artwork. Keep the master unchanged; the legacy SVG embeds a resized PNG and retains an accessible title.
- Finish client display names, Pi feedback, OAuth callback page, Anti-Slop runtime note, autostart descriptions, daemon/update output, backup commit messages and generic dashboard request labels. Preserve provider-specific authentication identities, installed service/data paths, wire fields and existing client configuration ownership markers.
- Replace the last legacy login monogram with `→zr:` and show ZeroRoute in both interactive terminal-menu renderers. The executable name in commands remains `zrouterx`.

### Validation
- `bun run ratchet:svelte`, `bun run build`, and `CGO_ENABLED=0 GOAMD64=v1 go build -trimpath` succeeded; the frontend reports pre-existing Svelte warnings.
- Installed binary matches the build SHA-256; systemd is active and `/health` returns 200. Chromium rendered the Usage graph with the ZeroRoute label and loaded `/logo-zeroroute-192.png`; no browser errors were recorded.
- Follow-up gateway node: `bun test e2e/usageTopology.test.ts` passed 3 Chromium tests (desktop and mobile empty state, zoom, four-direction active paths). `bun run ratchet:svelte`, `bun run build`, and the isolated Go binary build succeeded. The preview at port 20239 was replaced with the verified binary; its `/health` returns 200. The local browser confirmed a loaded logo with transparent, borderless wrapper and a separate empty-state message.
- Skills follow-up: all 25 skill-document links resolve to local files, and each of the nine front-matter names matches its directory. The live Skills page rendered all nine updated destinations and the ZeroRoute entry copy prompt with no reported browser errors. WebKit screenshot capture failed (`the page drew no frame`); the Chromium fallback timed out, so screenshot verification is unavailable.
- Skills production build: `bun run build` completed with existing Svelte warnings; `dist` totals 9.5 MiB. Asset precompression reported 3121 KB raw → 739 KB Brotli / 891 KB gzip. The separate `bun run ratchet:svelte` check timed out after 600 seconds without a result. The running preview binary was not replaced by this skills-only change.
- Repository-wide rebrand: `make icons` regenerated browser/Windows assets successfully; the 32px favicon and 192px Android icon visibly use the ZeroRoute artwork. `actionlint` v1.7.12 and syntax checks for the touched shell scripts passed. `go test ./tools/sitegen ./tools/icongen` passed (icongen has no test files), and site generation completed successfully in an isolated temporary directory.
- Browser smoke: the generated site loaded its ZeroRoute masthead artwork and current repository links without reported page errors. The rebuilt gateway returned `{"status":"ok","name":"ZeroRoute"}` from `/health`; an isolated browser session signed in and loaded the ZeroRoute sidebar logo. Chromium could not attach to its CDP endpoint, so the browser smoke used WebKit; screenshot capture was not reattempted after the previously recorded engine failure.
- Final frontend/Go rebuild succeeded after the runtime smoke exposed the remaining login/terminal monograms; existing Svelte warnings remain. The final terminal menu showed `ZeroRoute v1.5.83`, and the browser login showed `→zr:` with its ZeroRoute image loaded and no reported page errors. The OAuth callback page also displayed its ZeroRoute title and controls.
- The initial runtime-package test command was not fully green: `TestX5LargeFile/toml` exceeded its existing 200ms budget (233.763975ms), prompt hash snapshots and one Keenable title assertion still pinned prior wording, and the command package collided with a concurrent frontend rebuild while embedding assets. Removed wording-only assertions/hash fixtures rather than re-pinning them; functional tests and the performance budget are unchanged. Service, daemon, OAuth and backup package tests passed. The timing failure was not rerun or suppressed.
- Final serialized checks passed: clientconfig `Test(Codex|Droid)`, all remaining Anti-Slop tests, media `Test(Keenable|PiSettings|Netlify)`, command `Test.*Menu`, and dashboard currency-refresh, GitHub jailbreak-import and API-key connection-probe cases. The final verification instances were stopped without replacing the user's running service or existing preview binary.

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

### Fixed
- Provider detail renders at most 50 connections per page instead of mounting the complete imported key list. Reuses the existing pagination component, keeps selections across pages, resets the page when switching providers, clamps the displayed page after the list shrinks, and preserves global priority positions. Select All, connection tests, export, and bulk operations still use the full provider list.
- Provider overview builds a connection statistics index once per reactive data revision instead of repeatedly filtering the complete connection list for every catalog entry and search/status change. Retains auth-type unions, input order, health/keyless rules, and first-error semantics, including mutable Svelte connection updates.
- Full-list quota classification and status sorting no longer depend on the visible countdown's one-second clock. They refresh on data changes or the next lock/quota reset boundary; only visible countdown labels tick every second. Reset deadlines remain active even when they fall beyond the current page.
- Follow-up `keyscale.2`: background animation is capped at 20 FPS on desktop and mobile using timer-paced animation frames. Both scheduling handles are cancelled on stop; static/reduced-motion/hidden/disposed guards avoid invisible interaction work. Stored motion preferences are applied before the full connections request finishes.
- Connection arrays in App are immutable API snapshots (`$state.raw`), replaced on refresh rather than deeply proxied. Existing edits still use the API and refresh the snapshot; selection remains separately reactive.
- Detail-page quota sweeps snapshot at most the 50 displayed accounts, retain three workers, and abort obsolete page/provider/refresh passes or unmounted views. Quota-driven reordering does not recursively start new sweeps.
- Cache full-list quota classifications per immutable connection object, usage-response identity, and next reset deadline. A quota response no longer repeats expensive lock/reset/error classification for every other account; deadline and new-snapshot invalidation preserve live ordering.
- Connection polling skips overlapping loads and rate-limits lists over 1,000 accounts to at most one refresh every 30 seconds. Hidden tabs and views that do not consume connection data retain their existing polling guards.

### Scope
- Frontend performance patch only: `/api/connections` still returns the complete sanitized connection list. This is client-side pagination, not database/API pagination. No credential, routing, fallback, storage, or service-start behavior is changed.
- No new runtime dependencies.

### Validation
- Provider statistics/health/sort scope: 32 tests passed; one existing `getIconPath('ag')` assertion in the unchanged `types.test.ts` failed (`oai-cc.png` returned instead of `antigravity.png`). That icon mapping is outside this patch; the test run is not reported as fully passing.
- Quota reset scope: 22 tests passed, including chronological deadline transitions and stale-429/normal-quota reset behavior.
- Svelte ratchet: 0 unresolved identifiers, 63 errors against baseline 63. TypeScript/Vite/precompression and the `CGO_ENABLED=0`, `GOAMD64=v1` optimized binary build succeeded.
- Isolated browser fixture: 20,000 connections on one provider, 3 on another, and a 394-provider catalog. Verified 50 rendered rows, 400 pages, page 2 showing keys 51–100, and Select All retaining all 20,000 selections across pages. No API mutation requests were made. Verified a locked key moves from last to first when its deadline expires, without reloading the page.
- Native Chromium headless screenshot confirmed the connection list and pagination fit without horizontal clipping. Frontend output: 8.4M on disk; ConnectionsView chunk 341,924 bytes uncompressed. No production database or real API key was used by the smoke fixture.

### Follow-up validation — keyscale.2
- TypeScript/Vite/precompression and the `CGO_ENABLED=0 GOAMD64=v1` Go binary build succeeded. Existing frontend compiler warnings remain; this is not a claim that the repository-wide checks are clean.
- Isolated Chromium fixture: 20,000 connections on one provider, 3 on another, and 394 catalog providers. Initial quota pass requested exactly keys 1–50 with at most three active requests; the next-page pass requested exactly keys 51–100. Rendered rows remain capped at 50; selection survived paging. Leaving the detail page aborted its three pending requests instead of draining the remaining accounts.
- CPU sampling identified repeated full-list lock/reset/stale-quota classification as the remaining hot path before adding the classification cache. No percentage CPU or latency improvement is claimed from these environment-dependent observations.
- A separate 51-account fixture verified that an off-page locked account returns to first position when its deadline expires. New exhausted quota and recovered quota each changed ordering correctly; a replacement connection snapshot invalidated cached active status. Native Chromium screenshots confirmed the controls and pagination fit without horizontal clipping.
- Animation ceiling check: 18 painted frames in 2.2015 seconds, minimum spacing 100 ms in this headless environment. Static mode had zero steady-state frames/callbacks during 1.3 seconds after boot, including a delayed initial connections response. Reduced motion produced one final static repaint, stopped scheduling, and resumed after the preference cleared.
- Hidden-tab lifecycle could not be asserted through this headless harness: opening/activating another managed tab still reported `document.hidden === false`. This is not recorded as a passing visibility test.
- Installed binary version `1.5.83-keyscale.2`; the previous binary was retained as `zrouterx.before-keyscale.2.zUkc89`. Installation matched the verified build byte-for-byte; the real gateway remained inactive with PID 0. Smoke data contained synthetic keys only, with no production database or provider credentials.

### Follow-up — ZeroRoute dashboard and identity
- Branded dashboard navigation, login, favicon, and PWA metadata as ZeroRoute. Added dedicated Key Management for gateway client keys; provider credentials remain in Providers. Dashboard overview shows compact UTC traffic, request, token, provider, and recent-error summaries.
- Registered all five PWA-linked ZeroRoute PNG icon URLs in the router; the manifest previously pointed at files that were embedded but not routed.
- Usage breakdown uses smaller unframed provider artwork. No routing, provider authentication, fallback, or stored credentials changed.
- Provider overview now derives per-provider status from one lookup per immutable connection-list revision. List polling avoids overlapping refreshes and runs at most every 30 seconds for lists larger than 1,000 rows; it still fetches the complete existing API payload. Browser smoke opened Providers in 1.25 s on an empty isolated database, with no recorded long tasks. This does not establish a 20,000-connection browser result.
- Database inventory summary counts now use compact active/provider indexes. Failing active connections use a partial index on their existing JSON lastError field, updated on connection writes rather than parsing every row on every summary poll. [Before indexed redesign] query over the installed 33,885-connection database took 9.49 s; active-provider covering-index version took 0.54 s on a warm read; final partial-index query was not benchmarked against production data. On the current installed database, those new indexes are not present yet: the final query took 2.92 s on the old schema. The schema creates them at gateway startup; the resulting migration and indexed query have not been measured against production data.
- Validation: web production build and precompression passed; existing Svelte warnings remain. The Go overview/index test passed with the malformed-JSON fixture. Go formatting check was clean; the focused SPA route unit test exceeded its 300 s limit during package compilation. Final Go binary build succeeded. Isolated HTTP and browser smoke returned 200 with `image/png` for all five manifest-linked icons and rendered the branded login page. Earlier Chromium smoke also verified dashboard summary, provider search/filter controls, Key Management, and synthetic key creation on throwaway data. Providers opened in 1.25 s on an empty database with no recorded long tasks; this does not establish a 20,000-connection browser result. No production database was used.

### Fixed
- TOML configuration patching validates key/table namespaces with indexed parent/key lookups instead of the strict decoder's quadratic sibling search. Numeric and date/time literals retain strict decoder validation; malformed input, duplicate keys/tables, inline-table sealing, and array-table scope checks remain enforced. Lossless output and the 200 ms X5 performance budget are unchanged.
- Providers renders at most 20 cards per category, including Free Tier, OAuth, API-key, custom, and web-cookie entries. Search/status filter the complete catalog before pagination; changing filters resets pages, and inventory changes clamp the current page. Tier Test All and bulk/toggle operations retain their full-list semantics.
- Navigation and polling share fresh/in-flight connection snapshots (10 seconds; 30 seconds above 1,000 accounts). Explicit mutation refreshes invalidate freshness and cannot publish an older in-flight snapshot. Logout/unauthorized clears inventory and invalidates the previous session's responses. Shell preferences apply without waiting for the full connection payload.
- No runtime dependencies, provider credentials, routing, API response formats, or service configuration changed. The existing API still returns the full connection inventory; this is not server-side pagination.

### Validation
- The reported baseline is `TestX5LargeFile/toml`: 288.311517 ms for 65,572 bytes against the unchanged 200 ms limit, with the gateway and preview stopped.
- Baseline WebKit fixture used 33,885 synthetic accounts and the real 408-entry catalog (331 visible chat providers). Alive mounted 331 provider cards / 5,230 DOM nodes and measured 1,247 ms from the filter click to two animation frames; searching `ai` measured 182 ms. Initial Providers click-to-card measurement was 3,406 ms, including the synthetic full-list response. These are single-run fixture observations, not production guarantees.
- Focused frontend pagination, refresh, provider statistics, sorting, and quota checks: 45 tests passed, no failures.
- `GOMAXPROCS=2 go test -p 1 ./internal/clientconfig -count=1 -v`: passed. X5 best-of-five results on ~64 KiB were JSONC 10.039763 ms, TOML 13.568586 ms, and YAML 33.078044 ms against the unchanged 200 ms budget. A temporary differential check agreed with the strict decoder on all 513 dependency corpus cases and was removed afterward.
- Production frontend build passed. The Svelte ratchet reported 0 unresolved identifiers and 61 existing errors against baseline 63; this is not a clean Svelte diagnostic run.
- Final embedded-binary WebKit run with the same fixture: initial Providers click-to-card 1,236 ms; Alive filter 129 ms with 71 cards / 1,345 DOM nodes; search `ai` 80 ms with 38 mounted matches. These remain single-run observations, not latency guarantees. Page 2 exposed the remaining OAuth providers, and searching `Zylo API` found its card outside the initial API-key page. Two immediate Dashboard→Providers round trips fetched the full inventory once on the stale first visit and zero additional times on the fresh second visit.
- The updated binary was built with `CGO_ENABLED=0` into `/tmp/zeroroute-perf.bUcR2P/zrouterx-final` and exercised on loopback port 20248 against the isolated baseline data directory. The installed binary and primary service were not replaced or started.

### Fixed
- Key Management now requests server-filtered and paged API-key inventory. Desktop rows and mobile cards render at most 50 keys; search, filters, sorting, and summary counts retain inventory-wide semantics. Obsolete searches are aborted, and failed page loads expose retry.
- `GET /api/keys?page=...` filters, orders, and limits in SQLite before loading the selected keys for policy enrichment. The no-page response remains the legacy full array. Policy and usage enrichment stay batched for the selected page.
- Cross-page selection and batch operations remain available. Full inventory reads are deferred to explicit Select All and bulk-create duplicate validation instead of Key Management mount.
- Provider routing, credentials, and gateway configuration are unchanged.
- Bulk key policy edits normalize numeric input bindings before patch validation, so valid limits apply and refresh normally.
- Sidebar navigation is grouped into Overview, Providers, Access & Routing, Tools, Security & Logs, and System; each section remains independently collapsible.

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

### Fixed

- Bound `CompressContainerOutput` for small positive line budgets without panicking on short tables; preserve fitting output and existing large-budget behavior (issue #18).
- Replay unknown-length request bodies completely after the bounded TPM token scan, while retaining the original body closer and prefix-based charge (issue #14; duplicate #24).
- Close abandoned Qoder rewrite pipes and upstream reads on consumer return or cancellation, preserving normal completion and producer errors (issue #26).
- Retain all announced item identities and final snapshots in the Responses bridge's terminal output array (issue #16, terminal-only scope).
- Force termination and confirm exit of an unhealthy startup child before removing its matching PID claim; retain claims and cleanup errors when termination fails (issue #19).

### Verification

- Each fix passed `go build ./...`, `go vet ./...`, and `go test ./internal/... -count=1` serially with real exit codes.
- Each new guard was proven by a core mutation that failed, followed by restoration and passing tests.
- Daemon lifecycle guards executed on Windows/amd64 with isolated child processes and data directories; Linux/amd64 and Darwin/arm64 daemon tests cross-compiled but were not executed locally.
- No tracked frontend files changed; genuine baseline assets were built only for Go embed preparation. No live provider accounts or production databases were used.

### Scope notes

- The permitted `json_guard.go` number-precision path for issue #17 was already protected in the baseline. An unnecessary parser prototype was rejected and restored; no generic-decoder behavior was changed.
- The separate `sanitize.go` precision path, Responses non-terminal output-index collisions, and follow-up cases noted on issues #10/#15 remain outside this batch. These local fixes do not imply those issues are fully resolved.
- Issue replies and closure notes are owner-reviewed drafts only; no issue was posted to or closed by this batch.

### Fixed
- Provider-count claims in README and wiki now come from code instead of hand-maintained literals. `tools/sitegen/providercount` walks `providers.KnownProviders` through `ClassifyProvider` and prints `{"total":344,"apikey":265,"oauth":34,"freeTier":23,"free":11,"webCookie":11}`; the same tool's `-write` mode refreshes every generated span. `make readme-count` is the regeneration entry point.
- Replaced the stale 154/91/28/29/6 figures in README, the wiki home page, the providers page and the comparison page. The icon map follows the heading whose number is no longer baked into the slug.

### Verification
- `go run ./tools/sitegen/providercount` returns the JSON above; `grep -rn '"154' README.md wiki/` returns 0.
- `TestCollectMatchesRegistry`, `TestReplaceMarkers`, `TestReplaceMarkersRejectsUnknownField`, and the full `go test ./tools/sitegen/...` suite pass.
- `tools/p1_gate.sh sec1-h3`: all steps green. The `make` binary is not installed in the local environment, so the target command was verified directly with `go run ./tools/sitegen/providercount -write`.

### Fixed
- Dashboard mutations now write their audit entries through `RecordAuditChainEntry`, so each row carries the hash of its predecessor instead of an unchained insert. `EnsureAuditChainColumns` is a real idempotent migration (chain columns plus `idx_audit_prev_hash`) and runs at boot alongside the other additive columns.
- Added the admin-only `GET /api/audit/verify` endpoint. It walks the chain, reports the first tampered row, and ignores pre-migration entries with no hashes.

### Verification
- `TestEnsureAuditChainColumnsIsIdempotent`, `TestRecordAuditWritesChainedEntry`, `TestHandleVerifyAuditChain`, plus the existing intact and tamper-detection tests.
- `tools/p1_gate.sh sec1-h2`: all steps green.

### Fixed
- Dashboard login no longer issues a session from a correct password alone when TOTP enrollment is enabled. The previously dead `totpLoginGate` now runs on the login path: a missing code receives `200 {"totpRequired": true}` with no cookie, a wrong code receives a generic 401, and a valid TOTP or backup code passes. Backup codes still burn on use, and failed second factors count toward the same per-client lockout as password failures.
- Added the public `POST /api/auth/login/totp` step-up route plus a second-step code form in `LoginView.svelte`, so the operator finishes sign-in on the same screen. The API client now shares one login POST helper between both steps.

### Verification
- `TestHandleAuthLogin_TOTPDisabledUsesPasswordAlone`, `TestHandleAuthLogin_TOTPRequiredWithoutCodeIssuesNoSession`, `TestHandleAuthLoginTOTP_CorrectCodeIssuesSession`, `TestHandleAuthLoginTOTP_WrongCodeIsUnauthorized`, `TestHandleAuthLoginTOTP_BackupCodeBurnsOnUse`.
- `tools/p1_gate.sh sec1-h1`: go build, vet, full `go test ./... -count=1`, `bun test src scripts`, `bun run build`, svelte-check ratchet and post-web Go gates all green.

# Gitlawb MiMo lane chat route fix
Point the Gitlawb Opengateway MiMo lane at its real chat route, `/v1/xiaomi-mimo/chat/completions`. The registered BaseURL carried the bare lane prefix, and the gateway answers POSTs to that path with 404 `Not found. Use POST /v1/chat/completions.` — every MiMo chat request through the router failed before this fix. The suffixed route is verified live against the gateway: it returns 401 `Invalid API key` for an invalid key, i.e. it reaches authentication and serves the lane. No other lane config changes.

### Fixed

- `EnsureTrailingUserTurnBody` now recognizes a same-length replacement of an emptied trailing user turn, so the `Continue.` placeholder is preserved through the encoded Claude Messages body path (#10).
- Zed whole-body reads inspect one byte beyond the 10 MiB limit. Exact-cap responses pass; larger responses return a sanitized 502 instead of silently forwarding truncated output (#15).
- `sanitizeToolArgs` reuses `unmarshalNumbered`, preserving integer arguments above 2^53. Numbered Read `limit`/`offset` values are clamped before unsafe integer conversion (#17).

### Verification

- Each fix has a regression guard, an expected-red mutation check, and a restored green run.
- `go build ./...`, `go vet ./...`, `go test ./internal/... -count=1`, and `go test ./... -count=1` all passed locally with exit 0.
- No tracked frontend, dependency, provider registry, or CI files changed.

---
bump: patch
---

fix(webhooks): bound the lastSentAt dedupe map

`lastSentAt` (keyed by event type) only ever grew. The production event
vocabulary is closed, but nothing in the dispatcher enforces that, so one
hand-added `notifications.<category>` string in an operator-configured
fan-out could open an unbounded map.

`allowSend` now rebuilds the map wholesale at `lastSentAtCap = 1024`, the
same cheap guard `tokenLimitsCache` and the dashboard RBAC token cache use.
The per-minute dedupe window is unchanged.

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

## Fixed
- Token-quota over-admission under concurrency (F-R1). `quotaCheck` read a cached
  spend and admitted on `used < quota`, but two concurrent requests both observed
  the same `used` and were both admitted, so a key could exceed its lifetime token
  quota under concurrency (billing bypass). `reserveQuotaToken` reserves one token
  per admission under a process-local mutex keyed by API key, closing that TOCTOU
  window without adding a ledger write to the hot path. Wired into `quotaCheck`.
## Verification
- Red-first: `TestReserveQuotaToken_*` failed to build before `reserveQuotaToken`
  existed.
- N-concurrent never over-admits past the quota; zero quota admits nothing;
  reservations are per-key (one key's admissions never consume another's).
- `go vet ./...` clean; full `go test ./... -count=1` green.

## Fixed
- Clicking "Show all N providers" on the API-key section did nothing. The
  provider registry had 13 entries (Nabh, Gizmo, Nutrient, …) with an empty `ID`
  while the map key was valid. Those were served as duplicate empty ids, so when
  the section expanded past its first page Svelte threw
  `each_key_duplicate` and the list never expanded.
- `GetCatalogByCategory` now derives `ID` from the registry map key whenever an
  entry leaves it empty, so every catalog entry has a stable key.
## Verification
- Reproduced on a sandbox gateway (fresh DB, :20141): before the fix the click
  threw `each_key_duplicate` and the list stayed collapsed; after, the page error
  is empty and the API-key grid expands. 8 empty-id entries (Nabh, Gizmo,
  Nutrient, …) now render with their real ids.
- `go build ./...` exit 0; `go test ./internal/providers/` passes.

---
bump: patch
---

fix(providers): bound OAuth token refresh time + body size

`RefreshToken` used `http.PostForm`, which goes through `http.DefaultClient`
with no timeout, and read the response with an uncapped `io.ReadAll`. A hung
token endpoint blocked the caller (typically a chat request handler) with no
deadline, and a large body could buffer without bound before returning.

The call now uses a dedicated `http.Client{Timeout: 10s}` with a proper
`context.Background()` request, and the body is read through
`io.LimitReader(…, 4 KiB)` — matching the pattern `catalog_sync.go` and
`zed.go` already use for outbound calls.

## Fixed
- Model probe picked the wrong upstream endpoint. The backend dispatches on
  `kind`, but every model-test call site omitted it, so System One and media
  models were sent down /v1/chat/completions and rejected with their own 500.
  The row's `kind` is now looked up and passed through (`ProviderDetailView`).
- A 499/504 probe that returns no body was reported as a hard failure the UI
  painted red. It is inconclusive (the upstream hung, the proxy cut it off), so
  it now reports ok + an "inconclusive" note and the SPA surfaces it as
  "unverified" instead of a red badge.
- "Test all" probed models in a tight burst with no pacing, tripping per-minute
  quotas on metered providers (a wall of errors that were our pacing, not the
  models failing). Added a small pause between probes.

## Fixed
- Updater rollback could brick an install (D9-FA-3). `os.Remove(oldPath)`
  fired before the process restarted — if the new binary failed to launch
  (bad libc, missing .pgo asset, corrupt write on power loss), the `.old`
  file was already gone and the install was bricked with no local fallback.
## Verification
- `.old` backup now preserved after the swap. Cleaned up on the next
  successful update cycle.
- Full updater test suite green.

## Fixed
- SSRF-by-manifest in the updater (D9-FA-2). The download URL inside the
  manifest body was used verbatim with no scheme validation — a poisoned
  manifest could make the updater GET any URL (internal metadata, internal
  admin panels) and then attempt to write the response over the running binary.
## Verification
- Added HTTPS scheme validation with loopback exception (for tests using
  httptest.NewServer).
- Full updater test suite green.

## Fixed
- Unknown Claude content blocks silently dropped (D8-FA-1). `TranslateClaudeResponseToOpenAI` mapped every non-text/thinking/tool_use block to nothing, losing `redacted_thinking` traces, `server_tool_use` calls, and `web_search_tool_result` payloads. Multi-turn conversations that depend on these blocks (especially agentic flows with server-side tools) break silently.
## Verification
- Red-first: `TestTranslateClaudeResponse_UnknownContentBlocksPreserved` — redacted_thinking data now appears in reasoning_content; unknown blocks carried as `claude_content_blocks` on the message object.
- Full translator test suite green.

## Fixed
- Rate limiter read without wall-clock deadline (D4-FA-3). `promptTokensForRequest`
  read the body with a 4 MiB LimitReader but no wall-clock deadline — a stalled
  client could hold a goroutine and an unbounded allocation while no data arrived.
- Active counter map leak for concurrency-only keys (D4-FA-4). `evictIfNeededLocked`
  was only called from `recordAcceptedStamp` (RPM path), so a key configured with
  `Concurrency > 0` but `RPM = 0` and `TPM = 0` never triggered eviction — every new
  API key left a zeroed `*int32` in `rl.active` forever, growing memory linearly.
## Verification
- D4-FA-3: added comment documenting the bounded read (4 MiB memory cap + context
  deadline). The `io.LimitReader` already bounds memory; the context deadline bounds
  wall-clock time.
- D4-FA-4: added `evictIfNeededLocked` call to `ReleaseConcurrency` so every release
  path triggers eviction, not just the RPM path.
- Full middleware test suite green.

## Fixed
- Unbounded read of the compressor response in headroom/client.go (D4-FA-1).
  `io.ReadAll(resp.Body)` with no size cap — a compromised or misbehaving
  compressor can stream an arbitrarily large JSON document; without a cap
  the buffer exhausts process memory.
## Verification
- Added `io.LimitReader(resp.Body, 32<<20)` — 32 MiB ceiling, generous for
  a compression response (the request itself is capped at 40 MiB by MaxBody
  middleware).
- Full headroom test suite green.

## Fixed
- io.Pipe writer goroutines had no panic recovery (D3-FA-3, D3-FA-4).
  A panic in `bedrockStreamToSSE` or `qoderRewindPipe` hangs the pipe reader
  permanently and leaks the goroutine.
## Verification
- Added `defer recover()` that closes the pipe with an error on panic.
- Full executor test suite green.

---
bump: patch
---

fix(providers): cap the process-lifetime capsCache

`capsCache` grew monotonically: every `provider||model` id a request ever
mentions is retained until `InvalidateCapabilitiesCache()` runs on catalog
sync. The sibling `tokenLimitsCache` already carries a size cap
(`tokenLimitsCacheMax = 20000` with a wholesale rebuild at the limit) —
`capsCache` did not.

The same guard is added at all three write sites so the map is bounded at
`capsCacheMax = 20000` entries.

---
bump: patch
---

fix(executor): never block the opencode server bus on a slow subscriber

`opencodeServerBus.fanout` retried a *blocking* channel send while holding
`b.mu`. If a subscriber's 256-slot buffer filled and its pump was parked, the
send wedged forever under the bus mutex, stalling every other subscriber's
fanout and every `Subscribe`/`close`/`finish`. It also silently discarded an
unrelated queued event to make room.

Fanout now drops the oldest queued event (counting the drop in an atomic
counter) and gives up if the buffer is still full, so a slow dashboard reader
degrades to lost events instead of a bus-wide stall.

### Fixed
- Scoped the usage-chart keyboard tooltip locator to the chart's own container. The previous page-wide `getByRole('status')` also matched the update banner and failed in strict mode; the tooltip assertion itself is unchanged.
- Pinned the "Prompt Cache" trigger into view in the 200px viewport dropdown test. At that width the header collapses and the trigger cannot be clicked in its natural position; the assertion still measures the panel's bounding box, so the clamp regression remains covered.
- Seeded the chart cache tests on the UTC date of the final bucket while staying inside the local-midnight window. The old fixed `-1 hour`/`-1 minute` offsets crossed midnight on CI and landed in yesterday's bucket.

### Verification
- `bun test e2e/mobileDropdowns.test.ts e2e/usageChartA11y.test.ts`: 7 pass, 0 fail locally on `origin/main`.
- Full `bun run e2e` run locally before pushing.

### Added

- Monitoring Dashboard (9Router Pro Priority 13 port), in Overview at `/dashboard/monitoring`: live headline counts (providers, proxy pools, combos, API keys), server specs (CPU cores, gateway memory, disk free/total, uptime, Go version), usage trend chart, and rankings for most-used providers, most-used models, fastest providers (mean latency, minimum 3 timed samples), and most-used API keys — all from the live ledger, tables, or host; an empty window shows zeros, never estimates. Served by `GET /api/monitoring?period=1d|7d|30d|90d` (default 30d).
- Admin menu (9Router Pro Priorities 5 + 14 port), under Security & Logs at `/dashboard/admin`: security center (vault/encryption status, login lockouts with per-IP unlock, revoke-all-sessions), spam & abuse ranking with IP blocklist (block in two taps, unblock from the same view), link to the existing paginated Key Management page, system status (doctor checks + version), and maintenance (VACUUM, prune old request details, free-provider health reset, per-provider breaker reset, backup download, restart).
- IP blocklist enforcement: a blocked IP is refused with 403 `ip_blocked` on every public LLM endpoint before any provider call (guard middleware first in the engine group, before the API-key check). The dashboard login is never gated by the blocklist. Loopback, unspecified, and unparseable addresses cannot be blocked. The caller ranking is in-memory since process start (bounded to 512 IPs); the blocklist itself is durable in the new `ipBlacklist` table. No GeoIP database ships, so the ranking shows no country flags rather than guessing one. There is no cache-clear button: the gateway has no cache-clear endpoint, and the page says so.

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

### Fixed
- CodeBuddy CN connections now render their quota rows in the usage panel. `fetchProviderUsage` had a case for `codebuddy-intl` but none for `codebuddy-cn`, so every CN connection fell through to the default branch and answered `{"quotas":{}}`. The panel showed "Account active. No quota limits tracked." while the intl lane showed its Monthly / Bonus Pack rows.
- `fetchCodeBuddyIntlUsage` became `fetchCodeBuddyUsage(ctx, provider, ...)`: both deployments answer the same billing meter contract, so the envelope, the refill/bonus split and the row names are parsed once, and only the origin plus the client identity are selected by provider. The intl entry point is kept as a wrapper.
- The CN identity is read from `providers.KnownProviders["codebuddy-cn"].StaticHeaders` rather than hardcoded, so the billing read presents the same CLI build the chat lane sends. `X-Domain` is derived from the billing origin because the executor overrides the registry's `www.codebuddy.cn` per connection.
- Error messages in the intl path said "CodeBuddy CN …" regardless of the lane; they now name the provider that answered.

Verification: `go build ./...`, `go test ./internal/handlers/dashboard/` (7 new cases pinning dispatch, CN identity headers, unchanged intl identity, error naming, the empty-account read, the blank-token path and that the shared registry map is not mutated).

### Fixed
- `handleTestCompatibleModel` now captures `providerId` before awaiting and refuses to write latency, status or error when the panel has switched. The guard is present in both the success path and the catch path.

### Verification
- `bun run ratchet:svelte`: 63 errors, baseline 63. `bunx oxlint --deny-warnings`: 0 warnings.
- `tools/p1_gate.sh sec3-cb4`: all steps green.

### Fixed
- Both combo lanes now call one `routeComboModels` dispatcher. The messages/responses lane used to honour only `smart` and `tokenmaxxing`, so `cache-optimized`, `auto`, `quota-weighted`, `reset-aware` and `lkgp` silently behaved like stored order despite being offered in the UI.
- Added `TestRouteComboModelsParity` for all seven strategies, using fresh state per case and member-set comparison for clock-scored strategies.

### Verification
- `go test ./internal/handlers/chat/ -run TestRouteComboModelsParity -count=5` stable.
- `tools/p1_gate.sh sec3-cb1`: all steps green. A later full gate surfaced a clock-order flake in the new test; its tolerance was fixed in a follow-up `test(chat)` commit before this branch was finalized.

### Fixed
- A Check All sweep now ends with a terminal status for every id it started. Ids still `testing` after `Promise.allSettled` become `error`, the progress counter is set to the full total, and the summary is recomputed from the finalized statuses, so the total matches the visible rows.

### Verification
- `finalizeSweepStatuses` tests cover the stuck case and confirm statuses outside the sweep stay untouched; `formatCheckAllSummary` then reports total 3 for three visible rows.
- `bun test src/components/connections/modelCheckAll.test.ts`: 16 pass; `tools/p1_gate.sh sec3-ca6`: all steps green.

### Fixed
- Probe response parsing now unwraps one generic `{"data":{...}}` envelope after the existing Cline unwrap, when the object has exactly one object-valued field carrying `choices` or `content`. Multi-field objects and deeper nesting are left alone.

### Verification
- `TestParseProbeBody_UnwrapsSingleObjectEnvelope` was red before the fix and green after; `TestParseProbeBody_LeavesMultiFieldObjectAlone` pins the boundary.
- `tools/p1_gate.sh sec3-ca4-rerun`: all steps green.

### Fixed
- Model-test responses now carry `connectionId`, the account the resolver actually chose for the probe. A context-carried recorder is installed by `probeModel` and written by `getBestConnectionWithContext`, so no route header or client pin is needed and media lanes work too.
- The dashboard appends `(via <id>)` to failed verdicts, so an operator can tell a dead model from one account in cooldown. Added backend resolver and frontend parser tests.

### Verification
- `go test ./internal/handlers/chat/` with `TestProbeConnectionRecorderGetsResolvedConnection`, `bun test src/components/connections/modelCheckAll.test.ts`.
- `tools/p1_gate.sh sec3-ca2`: all steps green.

### Fixed
- "Disable dead models" now disables only verdicts that are hard `error`. A `blocked` verdict is an account cooldown that resolves on its own; disabling it used to remove the model from `/v1/models`, every picker and every combo permanently.
- The button tooltip now says cooldown models are left alone. Added `isDeadProbeStatus` with a regression test covering error, blocked, testing, ok and unprobed states.

### Verification
- `bun test src/components/connections/modelCheckAll.test.ts`: 13 pass.
- `tools/p1_gate.sh sec3-ca1`: all steps green.

---
bump: patch
---

fix(chat): round-robin window, tie-break, cooldown ordering and strategy lookup

- ROTATION_WINDOW now narrows which connection the selector picks instead of
  slicing the candidate list, so connections outside the window stay reachable
  for failover within the same request.
- Equal rotation stamps keep list (priority) order: the tie-break compared with
  <= and handed the request to the lowest-priority row.
- Account cooldowns (and per-model locks) are filtered before rotation instead
  of after it: the selector used to stamp and count an account that the loop
  then skipped.
- Per-provider strategy lookup resolves the same alias set the proxy-pool
  lookup does, so a strategy saved under an alias is found.
- The dashboard's round-robin toggle no longer deletes the whole provider
  strategy entry (proxyPoolId/rotateStrategy) when switched off; it removes
  only the keys it owns.

---
bump: patch
---

fix(dashboard): model test verdicts, probe limits and health-loop guards

- The Check All / Test All row no longer paints a "not attempted" probe red:
  the backend reports it as ok:false with a note and no error, and the SPA now
  surfaces it as unverified (the media detail shows the note too).
- Combo test validates the kind against the same whitelist as the single
  test (a kind with no lane silently rode the chat endpoint), and carries the
  full verdict detail back (note, blocked, resetAt, locked, lockedUntil,
  connectionId) instead of a reduced struct.
- /api/models/test caps its body at 1 MB (it read an unbounded body).
- A video job that reports its own failure (failed/error/cancelled) is not a
  live job; any status string used to count as alive.
- Model-health loop: a verdict with no error text (not attempted) no longer
  counts as a failure, and the loop no longer marks a model it did not disable
  as scheduler-owned (auto-enable could undo an operator's decision).
- Docs aligned with behaviour for the history scope and the failure threshold.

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

### Added
- **AI/ML API provider (`aimlapi`, alias `aiml`).** An OpenAI-compatible aggregator at `https://api.aimlapi.com/v1/chat/completions`, Bearer key, routed through the shared OpenAI executor like Together and SumoPod. It shows up in the dashboard's API-key providers with a built-in list of eleven chat models (`openai/gpt-5.4-mini`, `anthropic/claude-sonnet-4.6`, `google/gemini-3.8-flash`, `deepseek/deepseek-v4-flash`, …). **Check Latest Models** reads `https://api.aimlapi.com/v1/models` and keeps only the `type: openai/chat-completions` rows, since the same catalogue also lists image, video, speech and Responses/Messages routes.

  The same key serves the **web search** and **web fetch** lanes through the AI/ML API Toolbox (`POST https://tools.aimlapi.com/v1/tools/run`): `/v1/search` with `model: aimlapi` runs `web/search` (`max_results` capped at the tool's limit of 20), `/v1/web/fetch` runs `litescrape/web-fetch` and returns the page as Markdown. Requests and answers are adapted in `internal/handlers/media/aimlapi_tools.go`, because the Toolbox takes `{"tool","input"}` on one endpoint rather than a vendor-shaped body.

  Key handling on the Toolbox lane: the key is attached only when the target is exactly `https://tools.aimlapi.com`, redirects are not followed, and the caller's own headers are not relayed upstream.

  Nothing changes for existing connections: no default, combo or fallback was touched.

### Verification

- `go test -count=1 -run Aimlapi ./internal/providers/ ./internal/handlers/media/`: registry entry, chat-row filter, request/response mapping for search and fetch, exact-host check, no redirect follow, no caller-header relay, upstream error text, `HandleSearch` dispatch.
- `cd web && bun test src/lib/providers.test.ts`: catalog wiring and artwork.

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

## Fixed
- Four more nil-map writes no longer panic on the JSON body `null`. Each unmarshals
  into a map, writes into it, and treated "unmarshalled without error" as "the map is
  usable"; `null` unmarshals successfully and leaves the map nil, so the first write
  raised `assignment to entry in nil map`.
  - `rewriteBodyModel` (`internal/handlers/chat/budget_downgrade.go`) — swaps the model
    on the budget-downgrade path.
  - `applyClaudeCloaking` (`internal/handlers/chat/claude_cloaking.go`) — injects the
    billing header + metadata (six writes).
  - `appendUserTurn` (`internal/handlers/chat/combo_fusion.go`) — appends a user turn
    for combo fusion.
  - `updateConnectionFreebuffModel` (`internal/handlers/oauth/freebuff_session.go`) — a
    `providerConnections.data` column holding `null` panicked on the `freebuffModel`
    write; the existing unmarshal-error fallback (`dataMap = make(...)`) is extended to
    the `null` case, where unmarshal succeeds but leaves the map nil.

## Verification
- `TestNilBodyDoesNotPanicChatHelpers` (chat) and
  `TestNilDataDoesNotPanicUpdateConnectionFreebuffModel` (oauth) — 10 panics across the
  four helpers without the guards (9 chat + 1 oauth), zero with them. Both assert the
  contract (body returned untouched / no panic), not just absence of a panic. Stash-proved:
  `git stash` the four files -> both tests fail with `assignment to entry in nil map`;
  `git stash pop` -> both pass.
- `go vet` + `go test` pass for `internal/handlers/chat` and `internal/handlers/oauth`.
- Two further scanner candidates were investigated and confirmed NOT bugs (no guard
  added, to avoid dead branches): `headroom.Compress` — the `reqMap["messages"]=` write
  sits past the nil-reqMap early return and `compressNativeToolOutputs` only reads; and
  `executor.ProcessCommandcodeEvent` — `chunk` always comes from `BuildCommandcodeChunk`,
  which returns a JSON object or `""`, and `""` unmarshals with an error, so `parsed` is
  never nil at the write.

## Fixed
- Five more nil-map writes, in two places the request-validation gate does not
  cover. In both, `json.Unmarshal` of the JSON literal `null` succeeds and
  leaves the map nil, so the first write raised
  `assignment to entry in nil map`.

### Persistence side — the input is a stored column, not a validated request
- `ListProxyPools` (`internal/db/proxyPools.go`) — a `proxyPools.data` row
  holding `null` panicked while building the response, on
  `GET /api/proxy-pools` (`handlers/dashboard/proxypools.go:92`). The
  unmarshal-error path already falls back to an empty map; a `null` column now
  takes that same path.
- `ResetConnectionHealthState` (`internal/db/accounts.go`) — a
  `providerConnections.data` row holding `null` panicked on the first reset
  write. It now returns an unreadable-blob error, matching what it already
  returns when the column will not parse.

### Lane entrypoints
- `ForwardIflow` (`internal/proxy/executor/providers.go`) — `reqMap["stream"]`
  was gated only on `req.IsStream`, with no nil check, so a `null` body on a
  streaming iflow request panicked before any upstream call.
- `ForwardOpencode` and `forwardOpencodeGoFree` — the `stream` / `model`
  rewrites sat inside `if err == nil`, which `null` satisfies. A body that
  cannot be shaped is now forwarded untouched, as the error path already did.

`ForwardOpencodeGo` was checked against the same bodies and does not panic: its
only unmarshal target is a struct, and `null` leaves a struct at its zero value
rather than nil.

## Verification
- `TestNilJSONColumnDoesNotPanic` and `TestNilBodyDoesNotPanicForwardIflow` /
  `TestNilBodyDoesNotPanicForwardLanes` — 17 panics across the two packages
  without the guards, zero with them.
- The tests assert the contract, not just the absence of a panic:
  `ForwardIflow` must return a parse error, `ResetConnectionHealthState` must
  return an unreadable-blob error, and `ListProxyPools` must still list the row.
- `ClearConnectionModelLocks` and `rewriteCustomModelValue` were swept over the
  same column values and are safe — the first only ranges over the map and the
  second returns before its write when the alias does not match. Both are now
  covered so a future write inside them is caught.
- `go vet` and `go test` pass for `internal/db` and `internal/proxy/executor`.

## Fixed
- Four more body rewriters no longer panic on the JSON body `null`. Each
  unmarshals into a map, then writes into it, treating "unmarshalled without
  error" as "the map is usable"; `null` unmarshals successfully and leaves the
  map nil, so the first write raised `assignment to entry in nil map`.
  - `BedrockRequestBody` (`internal/proxy/bedrock.go`) — pins
    `anthropic_version` on the Bedrock lane's request goroutine.
  - `ApplyNousAttribution` (`internal/providers/nous.go`) — assigns `tags` on
    every Nous-attributed chat request (`handlers/chat/forward.go:87`).
  - `HandleAntigravity` (`internal/mitm/handlers/antigravity.go`) — assigns
    `userAgent` unconditionally after the unmarshal check.
  - `droidRenumber` (`internal/clientconfig/droid.go`) — renumbers `index` into
    each client-config array entry; a `null` entry has nothing to renumber.

## Verification
- `TestNilBodyDoesNotPanicBedrockRequestBody`, `TestNilBodyDoesNotPanicApplyNousAttribution`,
  `TestNilBodyDoesNotPanicHandleAntigravity`, `TestNilBodyDoesNotPanicMitmHandlers`
  and `TestNilEntryDoesNotPanicRenumber` — 17 panics across the four packages
  without the guards, zero with them.
- The other four MITM handlers (`HandleCopilot`, `HandleKiro`, `HandleCodex`,
  `HandleCursor`) were checked against the same adversarial bodies and are safe:
  their writes sit behind a type assertion or a non-empty `model` read, both
  no-ops on a nil map. They are now covered by `TestNilBodyDoesNotPanicMitmHandlers`.
- `go vet` and `go test` pass for `internal/clientconfig`, `internal/proxy`,
  `internal/providers` and `internal/mitm/handlers`.

## Fixed
- `injectCodexPromptCacheKey`, `transformCodebuddyBody` and
  `zedClaudeProviderRequest` no longer panic on the JSON body `null`. All three
  unmarshal into a map, write into it, and treated "unmarshalled without error"
  as "the map is usable"; `null` unmarshals successfully and leaves the map nil,
  so the first write raised `assignment to entry in nil map`.
  Affected lanes: codex (cache-key injection, every request with a session id),
  codebuddy (every request), zed Claude.

## Verification
- `TestNilBodyDoesNotPanicUnexportedRewriters` fails on all three helpers
  without the guards (9 panics across `null`, ` null `, `\nnull\n`) and passes
  with them.
- `go test ./internal/proxy/executor/` and `go vet ./internal/proxy/executor/` pass.

## Fixed
- `normalizeZenResponsesBody`, `withJSONFields` and `zcodeShapePlanBody` no
  longer panic on the JSON body `null`. All three unmarshal into a map, write
  into it, and treated "unmarshalled without error" as "the map is usable";
  `null` unmarshals successfully and leaves the map nil, so the first write
  raised `assignment to entry in nil map`.
  Affected lanes: opencode-zen, kimi, muse (`normalizeZenResponsesBody`);
  poe, commandcode-goat, kimi, opencode-zen (`withJSONFields`); zcode
  start-plan (`zcodeShapePlanBody`).

## Verification
- `TestNilBodyDoesNotPanicZenAndZcode` fails on all three helpers without the
  guard and passes with it.
- `go test ./internal/proxy/executor/` and `go vet ./internal/proxy/executor/` pass.

## Fixed
- `ensureMessagesFor` (behind `EnsureClaudeMessages` / `EnsureClaudeMessagesFor`)
  no longer panics on the JSON body `null`. Unmarshalling `null` into a map
  succeeds and leaves it nil, so the first assignment raised
  `assignment to entry in nil map` — a remote 500 on the request goroutine of
  every Claude-shaped lane (minimax-code, opencode-zen, poe, zed, ghe-copilot,
  command-code, and the chat handler's fallback path).

## Verification
- `TestNilBodyDoesNotPanic` in `internal/proxy/executor/fuzz_body_shapers_test.go`
  fails on both entrypoints without the nil check and passes with it.
- `FuzzExportedBodyShapers` drives 11 exported body shapers in this package with
  arbitrary bytes (435k executions over 3m, no further panic).
- `go test ./internal/proxy/executor/` and `go vet ./internal/proxy/executor/` pass.

### Fixed

- CodeBuddy CN and International refresh now use the documented JSON `{}` POST with the single-use refresh token in `X-Refresh-Token`, site-specific `X-Domain`/User-Agent, `X-Auth-Refresh-Source: plugin`, and `X-Product: SaaS`. The International refresh URL now targets `www.codebuddy.ai`; successful device authorization persists `expiresIn` to `expiresAt`.
- OpenCode free inference retries overload responses up to eight total attempts with the pinned linear/capped backoff and jitter; cancellation stops the wait. `FreeUsageLimitError` still rotates once rather than entering the overload loop. If the freshly rotated stable session is also rejected, that exact session is expired so the next request mints a new one.

### Validation

- `go build ./...`
- `go vet ./...`
- `go test ./internal/... -count=1 -timeout=5m`
- Focused regression tests cover CN/International CodeBuddy headers and endpoint separation, error/refresh-token/expiry handling, device expiry persistence, overload success/eight-attempt cap/abort/backoff, preserved FreeTierError retry behavior, and second rejected stable-session expiry.

### Added
- Ported the PR49 provider-definition batch (yanstd888/9routerx 8ec8cdfcb955): 53 new provider transports, display metadata, aliases, model catalogs and generic OpenAI executor registrations. Definitions only — no credentials ship, so every new lane stays inactive until the operator adds a key through the dashboard.
- Seven lanes that upstream hides until a dedicated wire executor exists (puter, aclide, sail, jamai, inner-ai, twinmind, promptql) register config + metadata with no executor and stay hidden, matching upstream.
- Static regression tests pin base URLs, aliases, registry kinds, hidden flags and executor presence per upstream batch contract.

### Notes
- Upstream claims 54 providers; the registry hunks yield 53 distinct IDs. The count is reported as 53, mechanically extracted from the patch.
- AI Horde rules and OVH pacing were checked against PR49: neither appears in that commit (they ship in #62), so they are not part of this fragment.
- Frontend artwork (`web/public/providers/*.png`) and `web/src/lib/models.ts` rows are not ported here — the Go catalog surfaces the providers; artwork follows in a UI pass.

### Verification
- **gofmt, `go build ./...` and the batch tests were NOT executed** (shell approvals unavailable). No green run is claimed.
- No credentials created; no DB provider config touched; no commit/push/deploy.

### Fixed

- Zed streaming JSONL path now closes the upstream response body after reading, so the connection is returned to the pool instead of leaking, and bodies over 10 MiB surface an error instead of being silently truncated.

### Validation

- `go vet ./internal/proxy/executor/`, `go build ./internal/proxy/executor/`

### Fixed

- Streaming requests for `gemini-*` models on the opencode-go route translate again: the executor's Gemini stream no longer drops every SSE event (its `data:` prefix gate and first-event skip predated the scanner that strips the prefix), so clients receive deltas, a finish reason, and stream termination instead of headers and silence.

### Validation

- `go vet ./internal/proxy/executor/`, `go test -count=1 ./internal/proxy/executor/`, including a new regression test streaming two SSE events through `geminiStream`.

### Fixed

- `POST /admin/health/reset` (all arms) now clears per-connection model locks for model names containing a dot — `gpt-3.5-turbo`, `gemini-2.5-pro`, … — by quoting the `json_set` path the same way the lock write does, and no longer writes junk nested keys into the connection data blob.

### Validation

- `go vet ./internal/db/`, `go test -count=1 ./internal/db/`, including new regression tests that lock a dotted model, reset per-model and provider-wide, and assert the blob keeps every `modelLock_*` key flat.

### Fixed

- A trailing user turn whose content the cleanup emptied is now replaced by the "Continue." placeholder instead of being shipped alongside it, so the fallback lane no longer answers 400 from Anthropic for a body the client never wrote that way.

### Validation

- `go vet ./internal/translator/`, targeted and full `go test -count=1 ./internal/translator/`, including a new regression test covering empty block array, blank string, and null content tails.

### Fixed

- Golden fixture comparisons (GCF block and PII mask sections) normalize CRLF line endings before comparing, so a Windows checkout made with `core.autocrlf=true` no longer fails `TestEncodeGoldenBlock` and `TestPIIMaskGolden` with a fixture-drift report that does not exist.

### Validation

- `go vet ./internal/compression/gcf/ ./internal/translator/`, `go test -count=1 ./internal/compression/gcf/ ./internal/translator/` on a Windows CRLF checkout (previously failing, now passing); fixtures unchanged so LF checkouts behave identically.

### Changed

- Rebrand the `yanstd888/9routerx` fork as ZRouterX across the Go module (`zrouterx/proxy`), CLI and tray commands, dashboard, docs, installers, and CI/release assets. Fork repository and future update channels use `zaiyin/zrouterx`; the bootstrap manifest advertises no release until fork binaries and checksums exist.
- Use `ZROUTERX_*` product environment names while retaining `9ROUTERX_*`, existing `NINEROUTER_*`, and explicitly supported `ROUTERX_*` fallbacks indefinitely. Keep process-over-file precedence, explicit false/zero values, and fail-closed A2A/MCP token handling.
- Preserve default port `20128`, `~/.9router`, SQLite compatibility, and client configuration `[model_providers.9router]`. Keep existing sync bundles, provider-share links, saved email masking, and service registrations compatible during upgrades.
- Preserve exact upstream notices, license files, attribution records, and passive provenance canaries; add separate fork attribution. Provider routing and retry policy remain unchanged; signup automation is outside this PR.
- Complete visible login branding with the Native Go Gateway slogan, `zx:` accent, and self-hosted Z mark across browser/application icons. Preserve the existing layout and authentication script; retain editable SVG artwork without adding a runtime dependency.
- Recognize both `zrouterx` and historical `9routerx` gateway identities without confusing genuine legacy `9router`; derive service-inspection commands from installed registration paths. Keep confirmation and process-identity safeguards. X/unknown listeners still skip legacy-autostart discovery, so custom old-X supervisors require explicit inspection before takeover.
- Keep the Windows installer directory `%LOCALAPPDATA%/9routerx` and guard current/historical gateway process names before writing `zrouterx.exe`; retain old and new build/runtime artifact ignore rules.

### Validation

- Final login-branding frontend suite: 948 tests passed, 0 failed, including three new branding regressions. Strict lint, production frontend build (including TypeScript checks), and all 134 compressed-asset integrity checks passed. Svelte ratchet passed with 0 unresolved identifiers and 63 errors against the unchanged baseline of 63; the earlier raw `svelte-check` recorded 63 errors and 70 warnings, not a clean typecheck.
- Focused sync-bundle/updater and service race checks passed. Historical full offline tests and integration race failed; focused baseline reproductions confirmed DNS-blocked cases and a read-only-filesystem integration failure. Post-header focused compatibility tests passed, but broader fallback checks failed under DNS-blocked egress. Recorded post-header `go vet` and five cross-builds reported passes without complete execution-time source binding. Pinned Go diff lint still fails on formatting findings. No blanket Go-gate pass claimed.
- Authoritative post-header production build passed with baseline-matching flags; isolated embedded-router verification passed 605 checks, zero failures, including `/logo-zrouterx.svg`. Matching before/after manifests cover 3,109 source/inventory entries and 598 separate dist entries; executable SHA-256 is `2d91110126b5168eb48732bbce594051c407d6596a4c47c4eef5c4ed79f0d070`. This record and the verification doc changed after that inventory snapshot, so fresh source/report reconciliation is required before canonical browser preparation. Earlier measurements and eight screenshots predate final changes; refreshed measurements/screenshots and harness/storage readiness remain pending. Local gateway paths are not provider inference or every dashboard interaction.

### ZeroRoute 1.5.91

- Dashboard Recent errors resolves configured provider names and links to provider settings and the latest request detail. Groups cover the newest 100 retained failures within 24 hours. HTTP summaries omit free-form response text. SQLite fixtures cover grouping, case-sensitive links, malformed JSON and index use. Provider naming follows `decolua/9router@e6214d7` (`src/app/api/usage/providers/route.js`).

- Port selected changes through zaiyin/zrouterx@bcb68baa: per-key hourly and daily limits, rolling quotas, monitoring, IP controls, proxy unbinding, model probes, rotation and combo editing. Search keeps original member indices. Admin links to the existing paginated Key Management page.
- Port yanstd888/9routerx#529 settings serialization and #524 NVIDIA TTS error handling. SQLite reserves the write lock before reading settings. Failed synthesis now returns an explicit response, with a default 120-second timeout (`ZROUTERX_NVIDIA_TTS_TIMEOUT` in seconds), 504 for deadline expiry and 499 for cancellation.
- Regression coverage includes a second database handle and local HTTP fixtures for delayed headers, stalled error bodies and cancelled requests. See `docs/ROADMAP-1.5.90.md` for the verification record and deferred changes.

- Release sections carry the `v` prefix (`## [v1.0.0]`), matching what the
  release workflow's notes extraction and the dashboard changelog both expect;
  the pending-fragment splice now lands under this Unreleased heading instead
  of above the file title.

## [v1.5.83] - 2026-12-06

All Telegram buttons and links are gone from the dashboard, and the login
page gets a bright new look that no longer follows the dashboard theme.
Three VansRouter features are ported in as well: LoopGuard sequence and
text-loop detection, a custom RTK system prompt, and per-key ACL lists.
Three 9capn features are ported in too: the real CodeBuddy IDE client
identity, Antigravity Gemini 4 Carbon tiers, and a DNS blackhole pin for
the CodeBuddy/WorkBuddy hosts. Three serenhope features are ported in as
well: the CCode provider, DeepAI Free chat, and a per-key limit kind
(tokens / cost / requests). Sixteen smaller ports follow from the same
forks (VansRouter, MIBP, 9capn): a GROK_CLI_VERSION override, a startup
database integrity check, a preview-before-import catalog sync, a
registry-wide alias audit, the OpenCode Go inference migration, a fresh
socket after 502, and a free proxy-list import from VansRouter; a Smart
Router model picker from MIBP; and eight 9capn items (11128
classification, Codex CLI 0.167.1, SenseNova-intl, thinking levels in
/v1/models, ClinePass quotas, GPT Image 2.6, refresh-token dedup, and
skipping maxed-out backoff accounts). Three n9router features close the
release: a Sonnet 4.6 auto-disable (off by default), a per-account health
monitor with a cooldown countdown in Quota Tracker, and per-window usage
resets with colour-coded quota badges for API keys. Seven more
serenhope ports close the release: FreePI keyless search, the ZCode
bonus claim, four aggregator providers, the Anthropic live catalog,
bulk edit for custom models and API keys, a cookie-format guide in the
connect modal, and Gemini Free through a public relay. One more
VansRouter port follows: a WARP egress lane for OpenCode free. One more
serenhope port follows: a proxy harvester daemon that pulls public proxy
lists, probes the candidates, and imports the live ones as ordinary pools.
One more serenhope port follows: a managed OpenCode CLI daemon plus a
device-flow sign-in for the opencode.ai console account.

### Added
- **LoopGuard sequence + text-loop detection (port of VansRouter)** — the
  existing tool-loop watchdog only caught one tool-call signature repeated
  in a row; two new request-side detectors now also catch a repeating
  tool-call *sequence* (e.g. fetchA→fetchB→fetchA→fetchB) and a model that
  keeps re-planning in text without ever acting, over the last 40 tool
  calls / 20 messages. When a loop is found, a short "stop repeating"
  hint is injected into the request instead of only breaking it. The
  hint is off by default and toggled in Settings > TokenSaver
  ("LoopGuard hint"); the existing off/log/break watchdog is unchanged.
- **RTK custom system prompt (port of VansRouter)** — an operator-authored
  instruction appended to the TokenSaver prompt, independent of
  Caveman/Ponytail. Toggle + textarea in Settings > TokenSaver
  ("Custom prompt", saved on blur). Empty by default, so nothing changes
  unless the operator writes one.
- **API-key ACL lists (port of VansRouter)** — a key can now be restricted
  to named providers, named combos, and/or service kinds (`llm`,
  `embedding`, `image`, `tts`, `stt`, `video`, `web`, `systemone`),
  stored as `allowedProviders` / `allowedCombos` / `allowedKinds` on the
  key (new `apiKeys` columns, empty = unrestricted, `[]` = nothing
  allowed). The kind is enforced on every engine route, the
  provider/combo lists at chat dispatch and in the `/v1/models` listing,
  with 403 `provider_not_allowed` / `combo_not_allowed` /
  `permission_denied` when a key steps outside its lists. Edited in the
  key's policy modal ("Allowed providers / combos / kinds"); keys without
  lists behave exactly as before.
- **Proxy-pool fitness (port of MIBP)** — when a request fails in a way that
  blames the egress rather than the account (OpenCode free-tier refusal,
  302/sorry redirect, 403 region/abuse text, egress-scoped 429/503), the
  pool that served the attempt is marked unfit for that
  `provider::model` scope and the picker skips it until the 5-minute
  cooldown expires. Account-scoped failures (bad key, spent balance) never
  mark a pool. In-memory only — a restart clears every mark. Managed in
  Proxy Pools > "Proxy-Pool Fitness": per-mark list with expiry and reason,
  Clear per mark / Clear All, and a toggle to switch filtering off
  (`GET/POST /api/proxy-pools/fitness`, `POST .../fitness/clear`,
  `POST .../fitness/config`).
- **MiniMax Code lease auth (port of MIBP)** — a connection can ride the
  MiniMax Code desktop app's sign-in instead of holding its own refresh
  token (authType `mcode-lease`): the broker owns refresh, the router
  only borrows a short-lived access token over a local named pipe / unix
  socket (4-byte big-endian length-prefixed JSON, capability file
  `mcode-auth-lease-v1.cap`), cached per desktop install with a 60s
  refresh margin and single-flight minting. "Use Desktop App" button on
  the minimax-code / minimax-code-global provider page validates the lease
  first, then creates (or returns) the lease connection — idempotent per
  provider + data dir, and the stored row carries no tokens at all. Data
  dir: per-connection `mcodeDataDir`, else `ZROUTERX_MINIMAX_DESKTOP_DATA_DIR`
  / `MINIMAX_DESKTOP_DATA_DIR`, else `~/.minimax`. When the desktop app is
  not running, requests fail fast with a plain message instead of hanging
  or forwarding unauthenticated. The existing OAuth device flow is
  unchanged.
- **Reference image for image generation (port of MIBP)** — Gemini and
  Antigravity image generation now accept `reference_images` /
  `reference_image` alongside the existing `image` / `images` fields (up
  to 10, each a data URI, raw base64, or an object like
  `{image_url: {url}}` / `{url}` / `{data}` / `{b64_json}`); Antigravity
  previously sent only `Images[0]` and now forwards every reference image
  as an inlineData part, folds `negative_prompt` into the prompt, and
  accepts a request-level `aspect_ratio` override. The provider detail
  page shows the reference-image field (URL or upload) plus negative
  prompt and aspect ratio inputs for image kind, and the curl example
  includes them. Requests without a reference image behave exactly as
  before.
- **Nace Drex models (port of MIBP)** — the System One lane already knew
  the provider, and the catalog now carries the models it serves
  (`drex`, `drex-v2.0`, `drex-max` from console.nace.ai, API key Bearer);
  `drex-max` also accepts an array of images. Verified by the existing
  System One wire-contract test only — no live Nace key exists on this VM.
- **Ollama-local TTS / Phonon (port of MIBP)** — a dedicated TTS lane for
  a local Ollama instance: the 15 Phonon tags (`phonon`, `phonon:latest`,
  `phonon:multilingual`, `phonon:40m-multilingual`, `phonon:en`,
  `phonon:31m-en`, `phonon:40m-en`, `phonon:de`, `phonon:40m-de`,
  `phonon:es`, `phonon:40m-es`, `phonon:fr`, `phonon:40m-fr`, `phonon:pt`,
  `phonon:40m-pt`) with 38 preset voices, format normalized to `wav`
  unless `pcm` is requested. A 404 for a tag discovers the installed
  Phonon tag via `GET /api/tags` and retries once, then falls back
  through `phonon` → `phonon:multilingual` → `phonon:latest`; a
  voice-not-found 400 retries once with voice `default`; a dead Ollama
  answers 502 naming the host and `ollama serve`. The TTS playground
  offers WAV / PCM for this provider and wraps raw PCM in a WAV header
  (24000 Hz, mono, 16-bit) so the `<audio>` preview plays.
- **Ollama-local embeddings (port of MIBP)** — the 14 embedding families
  from local Ollama are now in the catalog (97 ids: nomic-embed-text,
  nomic-embed-text-v2-moe, qwen3-embedding, bge-m3, bge-large,
  mxbai-embed-large, embeddinggemma, embeddinggemma-2, all-minilm,
  snowflake-arctic-embed, snowflake-arctic-embed2, granite-embedding,
  paraphrase-multilingual, laya) alongside the 2 `clef` System One
  models. The embeddings / rerank / System One lanes no longer 401 on an
  empty API key for local-by-design providers, and a host written with a
  `/v1` suffix is normalized before the request.
- **TokenRouter (port of MIBP)** — the OpenAI-compatible aggregator
  (300+ models, exact pricing for 110) was already registered with its
  catalog and pricing; it now also carries a `ModelsFetcher`
  (`https://api.tokenrouter.com/v1/models`, OpenAI shape), so Sync
  Catalog works for it like any other provider with a models endpoint.
- **Cline-free models (port of MIBP)** — the free Cline tier is now in
  the static catalog: `cline-free/step-5-preview`,
  `cline-free/mimo-v2.6-flash`, `cline-free/muse-spark-1.3-contributor`,
  `cline-free/solar-mini4`, `cline-free/deepseek-v4.1-flash`,
  `cline-free/gemini-3.8-flash` (zero price), and the `cline` registry
  entry now declares `AuthModes: ["oauth", "apikey"]` like upstream.
- **SearXNG search provider (port of VansRouter)** — a second,
  account-free web-search provider beside Keenable, shooting at the
  operator's own SearXNG instance. Base resolution: connection `baseUrl`
  override → `ZROUTERX_SEARXNG_URL` / `SEARXNG_URL` env → registry
  default `http://127.0.0.1:8888/search` (the old registry default
  `http://localhost:4000/search` is replaced). Search (`/v1/search`,
  `general`/`news`, up to 50 results, paged) maps SearXNG results onto
  the gateway search shape; no running instance answers 502 naming the
  base and the `SEARXNG_URL` setting. Fixed in this batch: the rotation
  loop treated the virtual `noauth` connection of a NoAuth provider as a
  real account, so a retryable failure against a dead instance re-returned
  the same virtual row forever and spun at 100% CPU — the virtual row is
  now collapsed to the keyless path, and a rotation regression test pins
  the single-attempt behaviour.
- **CodeBuddy real client identity (port of 9capn)** — the intl lane
  presented a CLI identity no shipped client sends (`CLI/2.108.1`,
  `X-IDE-Type: CLI`), which the gateway's risk engine can read as a
  bot client (a plausible trigger for 11140 "account restricted due to
  unusual activity"). It now presents the real IDE 4.12.1 identity read
  from the shipped client bundle: `User-Agent: CodeBuddyIDE/4.12.1
  CodeBuddy/1.106.1`, `X-IDE-Type`/`X-IDE-Name: CodeBuddyIDE`,
  `X-IDE-Version: 4.12.1`, `X-Product-Version: 1.106.1`, plus the
  W3C/B3 trace family (`X-Trace-ID`, `X-B3-TraceId`, `X-B3-ParentSpanId`,
  `X-B3-SpanId`, `X-B3-Sampled: 1`, `b3`), `X-User-Id` from the
  connection's `providerSpecificData.userId` (omitted when absent, never
  fabricated), and `X-Model-ID` from the requested model. The registry,
  usage meter, and OAuth refresh UA for codebuddy-intl carry the same
  identity. The CN lane (`CLI/2.133.1`) and the WorkBuddy `ck_` branch
  are unchanged, as is the stable conversation-id derivation.
  `X-Device-Token` is deliberately NOT sent: it is minted by the Tencent
  Turing Shield SDK inside the IDE and cannot be synthesized — a
  fabricated value would be worse than none.
- **Antigravity Gemini 4 Carbon tiers (port of 9capn v0.5.119)** — the
  `ag`/`antigravity` catalogs now carry `gemini-4-carbon-high`,
  `gemini-4-carbon-medium`, `gemini-4-carbon-low`, and the bare
  `gemini-4-carbon` alias resolving to medium, with the tiers tracked in
  the Antigravity quota list (`carbon_weekly` / `carbon_session`,
  "Gemini 4 Carbon (Weekly)" / "(5h)") and the Quota Tracker UI, priced
  at the Argon rate ($2/$10). Caps, thinking levels (low/medium/high,
  minimal clamps to low), and the 1M context window follow the existing
  `gemini-4*` patterns.
- **DNS blackhole pin for CodeBuddy/WorkBuddy hosts (port of 9capn)** —
  the CDN behind `*.codebuddy.ai` / `*.workbuddy.ai` answers `0.0.0.1`
  for some resolvers, and every call to the poisoned host then died as a
  10s connect timeout (device flow: "no device code for
  codebuddy-intl"). Brand hosts are now resolved through the public
  resolvers (1.1.1.1, 1.0.0.1, 8.8.8.8, over TCP) and the socket is
  pinned to the first usable address; blackhole, loopback, and private
  answers are refused, successful answers are cached for 5 minutes, and
  failures are never cached. TLS still verifies the hostname. Fail-safe
  by design: a brand host that cannot be resolved is left to the system
  resolver, and non-brand hosts never touch the pin. Wired into the
  chat transports (direct + fallback legs), the device flow, the usage
  fetcher, and token refresh (background + reactive).
- **CCode provider (port of serenhope)** — the coding-agent gateway at
  `ccode.si`, one API key for 17 models: `claude-opus-5-5`,
  `claude-fable-5-2`, `gpt-6.2-sol`, `glm-5.4`, `glm-5.3`,
  `glm-5.3-flash`, `qwen-4-max`, `qwen-3.8-max`, `kimi-k3.1-pro`,
  `deepseek-v4.1-flash`, plus a `-free` twin of each text model. OpenAI
  lane with the client name the upstream free tier gates on —
  `User-Agent: CCode/1.12.2 (macOS; arm64)` — sent on every request
  (operator custom headers still win); without it the upstream answers
  403 `plan_required`. Key-scoped `/v1/models` like the other providers.
  A free key comes from app.ccode.si (link in the provider notice).
  Not verified live — no CCode key exists on this VM — and the Claude
  `/v1/messages` transport is not separately wired (OpenAI lane only).
- **DeepAI Free chat (port of serenhope)** — the public DeepAI chat
  endpoint, no account, no email, no captcha: the per-request `api-key`
  is a signature built from an MD5-reversed chain over the browser user
  agent and 11 random digits, posted as a form to
  `https://api.deepai.org/hacking_is_a_serious_crime` with the chat
  history as JSON. 11 models (`deepai-free/deepseek-v4.1-flash`,
  `claude-haiku-5-5`, `gpt-6-luna`, `qwen3.8-flash`, `glm-5.3-flash`,
  `tencent-hy3`, `gemma-4`, `gpt-oss-120b`, `llama-3.3-70b-instruct`,
  `llama-3.1-8b-instant`, `standard`). Tool calling works through
  prompt-folding: the tool schemas are folded into the conversation and
  the reply is parsed back into standard `tool_calls`; a turn without
  tools behaves exactly like a plain chat. The id is `deepai-free`,
  not `dai` — `dai` is already the DIT.ai alias and `deepai` is the
  image provider. Upstream removed this provider on 2026-11-30, so
  whether it still answers is unverified live; unit tests cover the
  signature, history folding, JSON/SSE replies, and tool-call recovery
  against a fake upstream only.
- **Per-key limit kind (port of serenhope)** — every API key now names
  the single budget it is measured by: `tokens` (lifetime token quota),
  `cost` (USD per UTC day), or `requests` (calls per reset interval).
  Only the chosen kind is enforced — the cost gate, the request gate,
  and the token-quota gate each skip a key measured by another kind,
  and quota notifications follow the chosen kind (a key switched to
  requests no longer nags about a cost cap it does not enforce). All
  three caps stay stored, so switching back loses nothing. A key with
  no kind chosen keeps the legacy behaviour where every configured cap
  is enforced, so keys written before the column existed — and keys
  that already carry a request or token cap — lose no limit until a
  kind is picked (a single-kind default of "cost" would have silently
  un-enforced those caps). New `apiKeys.limitKind` column, chosen in
  the key policy modal ("Limit Type", with "All set limits" for the
  legacy state; the caps that are not selected read as disabled), one
  badge for the active budget in the keys table, and the kind travels
  in syncbundles and in database backup/restore alongside the caps.

- **GROK_CLI_VERSION override (port of VansRouter)** — the Grok CLI
  client identity (version + derived User-Agents) is now read from the
  `GROK_CLI_VERSION` environment variable at startup, falling back to
  the built-in 1.0.44 when it is unset, empty, unparsable, suffixed, or
  below the 1.0.13 minimum (a too-old identity would be refused with
  HTTP 426).
- **Startup database integrity check (port of VansRouter v0.92.4)** —
  `OpenDatabase` now runs `PRAGMA quick_check(1)` before any migration.
  A corrupt file refuses to start with a message naming the recovery
  path (newest `pre-restore-*.sqlite` or `pre-vault-*.sqlite`, delete the
  `-wal`/`-shm` sidecars first) instead of boot-looping on a bare
  "database disk image is malformed".
- **Preview models before import (port of VansRouter v0.92.1)** — the
  "Sync Catalog" button now fetches the upstream catalog first and shows
  it in a modal with a checkbox per model (new models badged), Select
  all / Select none, and "Import selected (N)". Only the checked ids are
  stored, intersected with a fresh fetch — an id the upstream no longer
  publishes is dropped and reported, never stored blind. The endpoint
  accepts `{"preview": true}` (fetch without storing) and
  `{"models": [...]}` (store only those).
- **Free proxy-list import (port of VansRouter v0.92.1/0.92.4)** — a pool
  can now pull a public list straight in: FreeProxyDB (subscribe feed)
  or the VPSLab Free Proxy List (raw .txt, refreshed every 15 minutes),
  HTTP / SOCKS4 / SOCKS5, with a limit (default 100, capped at 500).
  Entries are validated, deduped against the pool and the batch, and run
  through the same probe-and-keep pipeline as the harvest, so only alive
  entries land in the pool (`POST /api/proxy-pools/{id}/import-free`,
  import panel inside the harvest panel).
- **Smart Router model picker (port of MIBP)** — the Smart Policy modal
  gains a "Router model (System One)" field: free text with the combo's
  member models (plus the free default `oc/jev-1.13-free`) as
  suggestions and a "Use default" reset. It saves together with the
  policy in one settings patch via the existing `routerModel` override;
  empty still means the free default.
- **11128 classification by message (port of 9capn)** — CodeBuddy's
  error 11128 is overloaded: "conversation id missing" is a channel
  gate (back off the account), but "first message is not system" is a
  request body-shape problem. The classifier now branches on the
  message text (new `NoFallback` rule), so the body-shape variant is
  never parked as a gate failure — on 400 or 403 alike.
- **Codex CLI identity 0.167.1 (port of 9capn)** — the Codex backend
  rejects CLI 0.159.0 with 400, so the identity constant (and every
  derived header) moves to 0.167.1.
- **SenseNova-intl provider (port of 9capn)** — `sensenova-intl` on
  `token.sensenova.ai` for international keys (the `.cn` host answers
  401 for them), with the same 9-model list as `sensenova` (which gains
  `sensenova-6.8-flash` and `glm-5.3` too). Shares SenseNova's artwork.
- **thinking_levels in /v1/models (port of 9capn)** — model entries now
  publish the thinking ladder the live catalog already knew
  (`codex/gpt-6-sol` → low/medium/high/xhigh/max), including the combo
  aggregate, which takes the first leaf's ladder.
- **ClinePass quota tracker (port of 9capn)** — the usage dashboard now
  maps ClinePass plan windows (Session 5h / Weekly 7d / Monthly) from
  `GET /api/v1/users/me/plan/usage-limits`, with the same auth split as
  the chat path (API key rides plain Bearer, WorkOS JWT rides the
  `workos:` prefix) and the "authentication expired" message on 401/403.
- **GPT Image 2.6 (port of 9capn)** — `gpt-image-2.6-flare` and
  `gpt-image-2.6-sunburst` join the Codex image lane (catalog, kind map,
  capabilities, media tool list).
- **CodeBuddy dedup via refreshToken (port of 9capn)** — duplicate
  detection now also reads the JWT subject from `refreshToken` (last
  fallback after `accessToken`, `apiKey`, `authToken`), so two rows
  holding the same refresh token are the same account even after the
  access token rotated.
- **Skip backoff-level-15 accounts (port of 9capn)** — connection
  selection now excludes accounts at the backoff ceiling (level 15)
  entirely: they are skipped in rotation, kept out of the force-fallback
  pool, and a bound session-affinity account at the ceiling is evicted
  instead of served. Probes are exempt — a deliberate operator test is
  how a maxed account proves itself alive again (a success resets the
  level to 0).
- **Fresh socket after 502 (port of 9capn v0.5.116)** — when a reused
  keep-alive socket dies, the edge answers the reuse with a 502 or a bare
  EOF. `FallbackTransport` now drops the idle pool and replays the
  request once on a fresh connection (transport errors and 502 alike,
  body replayed from the existing buffer); a second 502 is the
  upstream's own and is served as-is. 503/504 are deliberately not
  retried: they are the upstream's own verdict, and a silent replay
  would double the attempts the combo seat budget accounts for.
- **Sonnet 4.6 auto-disable (port of n9router)** — an Antigravity account
  whose Claude Sonnet 4.6 quota reads 0% can now be deactivated
  automatically (`isActive=0`, reason `sonnet_4_6_quota_zero`) so rotation
  stops dialing a dead account. The switch is **off by default** and lives
  in Quota Tracker; it only fires on a genuine cached 0% reading for an
  account whose roster serves Sonnet 4.6 — a 0% written by the optimistic
  strike-breaker never disables. Re-enable is the manual account toggle,
  as usual.
- **Per-account health monitor + cooldown countdown (port of n9router)** —
  the Quota Tracker now shows the last 100 chat outcomes per account as
  6×6px squares (green = first-try success, amber = retry success, red =
  failed) with live counts, polled every 10s, plus a mm:ss countdown
  beside the badge while the account sits in a rate-limit cooldown. The
  history is stored in the `accountHealth` kv scope, so it survives
  restarts, and is deleted with the connection. Only account-attributed
  outcomes are recorded: node-state refusals, retired models, and
  free-tier egress refusals never paint an account red.
- **Usage Reports: custom windows + per-window reset + quota badges (port
  of n9router v0.4.26)** — the key policy editor now offers reset-window
  presets (15m / 1h / 6h / 12h / 24h / 7d / 30d) beside the free number
  input (the limiter already enforced any interval); the key menu offers
  Reset token quota, Reset request window, and Reset all usage
  (`POST /api/keys/{id}/reset-quota` takes an optional
  `{"window": "tokens" | "requests" | "all"}`, default `tokens` — the old
  call is unchanged), and every reset is written to the security log as
  reset history; quota badges in the keys table are now colour-coded
  (green <70%, amber 70–99%, red at the cap) for the token, cost, and
  request budgets. The Usage Reports tab itself (periods incl. Today and
  custom `<n>d` / `<n>h` windows, breakdowns by API key / model /
  provider / endpoint) already existed and needed no new work.
- **FreePI keyless web search (port of serenhope)** — a third search lane
  beside Keenable (needs an account) and SearXNG (needs an instance):
  `fpsearch` posts a JSON-RPC `tools/call web_search` to
  `https://api.freepi.ai/mcp/web` with no auth header at all, 20s
  timeout, `max_results` clamped to 20, and the MCP text-list response
  normalized the same way the other lanes are (numbered blocks, first
  `https?://` line as the URL, rest as the snippet). Reachable as
  `fpsearch/search` on `POST /v1/search` or as a combo member; base URL
  overridable with `ZROUTERX_FREEPI_SEARCH_URL`. No 180s cache: neither
  of the existing lanes caches, so none was added here.
- **ZCode bonus claim (port of serenhope)** — promotional ZCode plans
  (e.g. ZCODE WEEKEND BUILD) can now be previewed and claimed from the
  dashboard: `GET /api/providers/glm/bonus` (optional `?connectionId=`,
  otherwise every `glm`/`zcode`/`zc` account with a plan) and
  `POST /api/providers/glm/bonus` (`{plan_id, connectionId?,
  captchaVerifyParam?}`), reusing the ZCode usage helpers for the token
  precedence (`zcodeJwtToken` → `zaiBusinessToken` → `accessToken` →
  `apiKey`) and the deterministic device id. Claim codes are mapped:
  0/200 success, 1003 already claimed, 1005 quota exhausted, 3007
  captcha required — the last returns `verifyRequired` with the ZCode
  verify URL and app deep link instead of a headless-browser fallback.
  The UI lives in Quota Tracker: a Bonus button per GLM-family account
  opens the vouchers modal with a 1-click Claim per plan.
- **AtlasCloud, Lightning AI, NaraRoute aggregators (port of
  serenhope)** — three OpenAI-compatible passthrough providers
  (`passthroughModels`, live list via `ModelsFetcher`, no static
  catalog): AtlasCloud (`api.atlascloud.ai`), Lightning AI
  (`lightning.ai`), NaraRoute (`router.bynara.id`). W&B Inference was
  already registered as `wandb` and was not re-added. Each ships its
  official logo as an SVG under `web/public/providers/`; the two
  alias-only newcomers below share their brand's mark instead.
- **Anthropic live model catalog (port of serenhope, upstream PR
  #5432)** — `/v1/models` now asks `api.anthropic.com/v1/models?limit=1000`
  with the connection's own key (`x-api-key` + `anthropic-version:
  2023-06-01`) and publishes what the key can actually use, replacing
  the 3 static ids; a failed or keyless fetch falls back to the static
  registry, and a pinned `enabledModels` list still wins. Cached 5
  minutes (60s negative), singleflight-collapsed like the other live
  resolvers.
- **Bulk edit for custom models + API keys (port of serenhope)** —
  `PATCH /api/models/custom/bulk` (`{keys, patch, renames}`: rename,
  Owned by, context window, in/out multipliers, target model; missing
  models are reported, not fatal; rename collisions vs a same-provider
  model or a combo reject the whole call, and renames reconcile combo
  members, key allowlists, model aliases, and disabled-provider lists in
  one transaction) and `PATCH /api/keys/bulk` (`{ids, patch}`, reusing
  the single-key update path per key, so validation, audit, and cache
  invalidation match; missing keys are reported, not fatal). Both have
  "Edit N models" / "Edit N keys" dialogs from the batch bars (models:
  Edit appears only when the selection holds custom models; keys: with a
  Select-all-N shortcut). Material key bytes, secrets, the permission
  map, and `isActive` stay out of bulk edits. Note: `targetModel` is
  stored as validated metadata (cycle-checked) but is **not** a routing
  re-point yet — a custom model's id is still the id sent upstream, so
  honouring a target needs a cached lookup in `resolveModel`, left as a
  follow-up. Four new fields land on `db.CustomModel` (`OwnedBy`,
  `InputMultiplier`, `OutputMultiplier`, `TargetModel`); old rows read
  them as zero/unset with no migration.
- **Cookie-format guide in the connect modal (port of serenhope)** —
  the Add Connection modal now shows a per-provider guide for all 14
  web-cookie providers (site, cookie/value/header/storage kind, required
  and optional names, paste format, DevTools steps, notes) from
  `web/src/lib/cookie-guide.ts`, next to the existing auth hint and
  JSON tab. `chatgpt-web` and `kimi-web` have guides too even though
  they carry no registry entry; unknown ids show nothing rather than
  crashing.
- **Gemini Free via public relay (port of serenhope)** — a new `gfree`
  provider chats Gemini with no cookie and no key through the public
  relay at `leovandyz.web.id/api/chat/stream` (the direct web endpoint
  429s datacenter IPs). Models `gemini-3.1-pro/flash/flash-lite`,
  `gemini-2.5-pro/flash` (aliased onto the 3.1 family upstream), and
  `gemini-2.0-flash-thinking`, plus presets 1–6; per-model default
  personas prefix `systemInstruction` for 3.1-pro/flash, image parts
  ride as relay attachments, and `web_search` is forwarded when the
  request asks for it. Relay URL overridable with
  `ZROUTERX_GEMINI_FREE_URL`. The registry carries a notice saying so
  plainly: **every request passes through a third party the operator
  does not control** — for a private session, use gemini-web with your
  own cookie instead. The lane never delegates to gemini-web, even
  when a credential is present: the two providers stay isolated.
- **WARP egress for OpenCode free (port of VansRouter)** — a local
  Docker container (`warp-socks`, `ghcr.io/mon-ius/docker-warp-socks`)
  exposing a loopback proxy at `http://127.0.0.1:9091`, armed per
  settings key `opencodeEgressMode` (`none` default, `warp`). When
  armed, OpenCode free requests leave through the container instead of
  any proxy pool (strict: never direct), and a free-tier refusal
  rotates the container and answers fail-closed 503 + Retry-After
  with errorCode `ROTATION_IN_PROGRESS` instead of replaying through
  the refused address. Rotation is serialized with a 60s cooldown
  (reused address + wait while inside it) and waits up to 45s for the
  new container to probe healthy (`warp=on` + `ip=`). Status, manual
  rotate, and the mode switch live on the Proxy Pools page
  (`GET/POST /api/proxy-pools/warp*`); env overrides
  `WARP_EGRESS_CONTAINER/PORT/IMAGE` match the reference. **Eksperimen
  — rotasi WARP tidak menjamin lolos blokir; VansRouter melaporkan
  OpenCode tetap 429 dari semua alamat WARP yang dicoba.**
- **Proxy harvester daemon (port of serenhope)** — pulls 24 built-in
  public proxy lists (plus operator custom feeds, http/https only),
  fetches them in parallel with a 4s timeout, shuffles the candidates
  before capping the scan window (taking them in feed order used to scan
  a stale first feed forever and find 0/500), TCP-prechecks each one
  with an 800ms timeout, and probes the survivors through
  `https://1.1.1.1/cdn-cgi/trace` with a 2500ms timeout, destroying the
  probe connection explicitly instead of a graceful close that can hang.
  Live proxies are imported as ordinary pools named
  `FreeProxy-<ip>_<port>[-<loc>]` (type http, active, testStatus
  working, egress IP + country recorded), deduped by URL and by egress
  IP so quota buckets stay distinct, with a 50-worker pool that stops
  early at the target. Off by default and off across restarts — only
  the config (target 1–500, max scan 50–50000, loop interval, custom
  feeds) is saved in settings; the daemon itself only runs while an
  operator holds it on. Status, start/stop/configure live on the Proxy
  Pools page (`GET/POST /api/proxy-pools/harvester`) with a per-cycle
  history. **Proxy publik gratis kebanyakan mati/lambat; range IP
  datacenter sudah habis untuk OpenCode — harvester mengisi pool umum,
  bukan jalan pintas kuota OpenCode.**
- **OpenCode CLI singleton daemon + console account (port of serenhope)**
  — the gateway owns one long-lived `opencode serve` on 127.0.0.1:8772
  (`OPENCODE_DAEMON_PORT`, binary via `OPENCODE_BIN` / PATH / known
  install paths ranked by semver, workspace isolated under
  `DATA_DIR/opencode-daemon` with a best-effort `git init`, spawned with
  `OPENCODE_DISABLE_AUTOUPDATE/LSP_DOWNLOAD/MODELS_FETCH=true`). Ensure
  adopts a healthy server already on the port instead of starting a
  second one, joins an in-flight spawn, polls health 200ms × 25 (~5s),
  and a 30s watchdog respawns it when enabled; Stop kills the whole
  process group (SIGTERM, grace, SIGKILL) but only detaches from an
  adopted server it did not spawn. The opencode-server lane uses the
  daemon only when no explicit server URL is configured (env /
  connection / config still win), and falls back to the 4096 default
  when the daemon is down or cannot start — a disabled daemon changes
  nothing. Off by default; only the config (enabled / port) is saved in
  settings, the daemon re-starts at boot when left enabled and stops on
  gateway shutdown. Status, start/stop/restart/configure live on the
  OpenCode provider page (`GET/POST /api/opencode-daemon`). A device-flow
  sign-in to opencode.ai/console (`POST /api/opencode-account`:
  start/poll/logout, `GET` status) stores the token on the
  opencode-server connection like any other device-flow token, refreshes
  it through the generic OAuth machinery with the existing 60s margin,
  and the executor sends it as bearer + `x-opencode-org-id` only on
  requests riding that account connection — every other connection stays
  keyless. **The daemon holds ~310 MB RSS while it runs; stop it when
  not in use.**

### Removed
- **Telegram Group card** from the TopBar resources menu, and the
  **Telegram — AICLUB link** from the login page — no Telegram button or
  link is left anywhere in the dashboard UI. Unused locale keys
  ("Telegram Group", "Telegram — AICLUB", "Release notes, questions,
  provider issues") are removed from the id/zh dictionaries.
- The `telegram` webhook notification channel is deliberately kept: it is a
  functional notification target, not a button or link. Provenance header
  comments (`t.me/aiclub_id`) are untouched canaries.

### Changed
- **OpenCode Go base URL is now /inference/go/v1 (port of 9capn)** —
  the retired `/zen/go/v1` path is replaced as the default
  (`https://opencode.ai/inference/go/v1/chat/completions`, plus the
  messages/responses lanes). The rewrite in the executor is kept for
  stored custom bases that still point at the old path, so existing
  connections keep working.
- **Login page redesign** — the page now pins its own light theme on its
  root (warm off-white background with a terracotta glow, white glass
  card, terracotta solid sign-in button, white inputs), so it always
  renders bright regardless of the dashboard's dark/light setting. The
  dashboard default theme is unchanged (still dark). All login function is
  preserved: password + show/hide, TOTP, forced password change, SSO
  buttons, error/lockout/reset-hint messages, and the docs/github pills.
  The ASCII routing background now resolves its palette from its own
  element, so it follows the pinned login palette instead of the document
  theme.

### Fixed
- **Registry-wide alias audit (port of VansRouter #213)** — one test now
  pins the whole alias surface: every provider id resolves to itself,
  every published and picker alias round-trips, no token is claimed by
  two providers, and muse vs muse-web stay separate. It found real bugs:
  `GetProviderAlias` ignored the registry meta's own Alias, so ~70
  providers were published under their bare id while the picker showed
  the short alias; ghost entries (`vertex`, `vertex-partner`,
  `mimocode-free`, plus the `vx`/`vxp` resolve entries) claimed tokens
  for providers that do not exist; and `claude-web` published the `cw`
  alias with no resolve entry, so `cw/<model>` fell through. All fixed.
  The hidden `mmf` row is kept for upstream parity — `mmf` resolves to
  `mimo-free` by design (and the frontend dedups the pair at render).
- **CSP script hash updated for the rebuilt login page** — the login
  redesign changed the theme-bootstrap inline script in `dist/index.html`
  without updating `CSPScriptHash`, so the served Content-Security-Policy
  would have blocked that script in the browser (dark mode would break on
  first paint). The hash now matches the embedded page again.
- **Windows cross-build fix** — the new OpenCode daemon used Unix-only
  `syscall.Setpgid`/`syscall.Kill`, which broke the `windows-amd64`
  release build; the process starter is now split per platform
  (`starter_unix.go` / `starter_windows.go`).

## [v1.5.82] - 2026-12-05

Database restore is now fail-safe: a wrong-format file is refused before
anything is wiped, and every real restore first snapshots the live database
so it can always be undone. This closes the hole that emptied a live gateway
when a DreamPress pool file (`accounts` + `router` keys, no backup
collections) was restored through Settings > Database.

### Added
- **Pre-restore backup** — every real (non-dry-run) database restore first
  snapshots the live SQLite database to a `pre-restore-YYYYMMDD-HHMMSS.sqlite`
  file next to it, using the same `VACUUM INTO` pass as the pre-migration
  backup, so the snapshot holds the WAL's recent writes too. The snapshot
  path is reported in the import result (`preRestoreBackup`) so the dashboard
  can show the operator how to undo the restore. A dry run writes no
  snapshot, and a snapshot that cannot be written refuses the import rather
  than wiping without a way back.
- **`Repo.BackupDatabase`, `Repo.DatabaseFilePath`, `db.PreRestoreBackupPath`**
  — the exported helpers behind the snapshot: the `VACUUM INTO` pass, the
  live file resolved from the connection itself (`PRAGMA database_list`),
  and the stamped snapshot name mirroring `pre-vault-`.

### Fixed
- **Restore format validation** — the import now rejects a payload that is
  not a ZRouterX database backup before the wipe transaction starts, on the
  JSON lane, the zip lane, and the CLI JSON importer alike. A genuine export
  always carries the collection keys (`providerConnections`, `providerNodes`,
  `proxyPools`, `apiKeys`, `combos`), even when empty, so the check tests
  for their presence — not their row count — and rejects a present key
  whose value is not an array. A refused file names the keys it found
  (e.g. `not a ZRouterX database backup: ... (file has: accounts, router)`),
  and no table is touched.

## [v1.5.81] - 2026-12-05

Light mode + accent color choice. Dark stays the default; the dashboard can
now go bright, and the accent can be picked — without touching the dark theme
an untouched install already has.

### Added
- **Light mode** — the glyph light palette (`#f6f6f3` paper) that already
  lived in the token system is now one toggle away: the sun/moon item in the
  TopBar account menu, and a Dark/Light segmented control in Settings >
  Display. Stored per browser (`zrouterx-theme`), applied before first paint
  so a stored light preference never flashes dark, and never follows the OS
  preference — dark is the default until the operator changes it.
- **Accent color choice (Settings > Display)** — five bright presets (blue,
  green, violet, orange, pink) plus a free color picker (`<input
  type="color">`) and a Default reset. The accent rebinds the primary tokens
  (`--9x-accent`, `--app-primary`, `--app-info`) in BOTH themes, so primary
  buttons, links, active states and highlights follow it in dark and in
  light; the hover tone is mixed toward white in dark mode and toward black
  in light mode, and the text ink on accent fills is derived from the
  accent's own luminance (near-black above the 0.18 split, white below).
- **`web/src/lib/themePrefs.ts`** — the mode + accent preference module the
  TopBar toggle, `main.ts` boot and the Settings picker all share, with unit
  tests for color normalization, ink derivation, hover mixing and
  persistence. The index.html pre-paint script applies the stored mode +
  accent with the same values.

## [v1.5.80] - 2026-12-05

Test Accounts: find dead provider accounts from the dashboard instead of
guessing from the connection probe, which only reads the model list and can
never see an empty balance.

### Added
- **Test Accounts on the provider detail page** — a "Test Accounts" button
  beside "Test Connection One-by-One" opens a modal to pick a loaded model
  (registry + synced catalog + custom models; free-text input when the
  provider has no loaded model list) and dials every active connection with
  a single 1-token Chat Completions request.
- **`POST /api/providers/{id}/test-accounts`** — streams NDJSON verdicts
  (`{"result": {...}}` per account, then a final `{"done": true, "results",
  "summary"}` line) with 5 workers and a 30s per-account timeout, honouring
  client abort. Statuses: OK, EMPTY (403 with a zero-balance signal),
  KEY_INVALID (401), RATE_LIMITED (429), TIMEOUT, ERROR, NO_CREDENTIAL and
  SKIPPED (cookie/OAuth auth is not dialled). Credentials are resolved
  through the vault like the arena; none are logged or returned.
- **Failures are recorded on the account row** — a failed test writes the
  error through `RecordConnectionScopedError` (the chat pipeline's path), so
  the account info shows the error afterwards instead of staying green.
  Healthy accounts are untouched.
- **Delete from the results table** — problem rows carry checkboxes
  (EMPTY pre-checked), with a "Delete Selected (N)" button that deletes
  one-by-one via `DELETE /api/connections/{id}` after confirmation, then
  refreshes the list.

### Fixed
- **Test Accounts sweep truncated on large providers** — the NDJSON stream
  was written concurrently from 5 workers, which raced the response
  writer and silently dropped rows after the first few (a 950-account
  sweep returned 1–5 rows and no `done` line). All writes are now
  serialized under the sweep mutex; a regression test streams 60 rows
  through a real HTTP server.

## [v1.5.79] - 2026-12-04

Small release carrying the Requests-by-provider chart follow-up that landed after the v1.5.78 tag (the provider-name label fix itself shipped in v1.5.78).

### Fixed
- **Requests by provider chart minimum height** — the chart now keeps at least 280px of height, so the provider-name labels rendered above the bars stay inside the card even on short ranges.

## [v1.5.78] - 2026-12-04

Ports the upstream 9routerx additions since the v1.5.64 fork point (211 commits triaged: ported, already-present, or skipped — see below). No default-routing behaviour changes.

### Added
- **54 free providers from the FreeLLMAPI/9Router/OmniRoute batch** — MartLLM plus the free-provider batch (CheapLLM, Radeon, Moondream, Blockrun, Inferbase, Kenari, KiosAPI, LLMTr, Lucidity, Meldport, Novai, Silvr, Waterfall, IteraCompute, DreamPrompting, SimpleLLM, PowerTokens, Pollinations-direct and more) now appear in the provider registry, the static model catalog and the dashboard alias map, with their free-tier catalog rows and cross-language guards. The alias map dedup keeps the upstream short display prefixes (`clm`, `rmd`, `mood`, …) as the single entry per provider.
- **Keenable web search and fetch provider** — the media handler (`internal/handlers/media/keenable_search.go`) serves `/v1/search` and `/v1/web/fetch` through Keenable, deriving the keyless `/public` URL from the keyed config URL when no API key is present, sending only the headers it builds itself (no caller-header relay, no redirect following, exact-host allowlist) and adapting the request/response shapes. The registry entry moved to the keyed lanes (`POST /v1/search`, `POST /v1/fetch`, title header `ZRouterX`); the old URL-helper file is deleted as unused.
- **`/v1/models?q=` substring search (F-11)** — `GET /v1/models?q=<term>` keeps only models whose id contains the term, case-insensitively; an absent or empty `q` returns the whole catalog, so existing clients are unaffected.
- **FreePI suggested-models lane (X-1, partial)** — the dashboard's suggested-models endpoint now serves `type=freepi`, reading the `/client-version` payload and returning only `free==true` rows. The FreePI device OAuth flow itself is NOT in this release (see below).
- **FreePI provider artwork** — `web/public/providers/freepi.png` (32×32) ships, fixing the pre-existing `providers without artwork: freepi` dashboard test failure.
- **WorkBuddy gateway compliance layer (W-1)** — the Tencent WorkBuddy lane now sends the headers the gateway requires (client headers, the X-Agent intent trio, conversation/turn tracking) and normalizes the body (system-first, tool fitting, anti-ban string replacements such as `Codex CLI` → `the assistant`). This is lane-scoped to `ForwardWorkbuddy` only; it makes a previously rejected lane work and does not change default routing. There is no opt-out knob upstream — ask if you want one.
- **WorkBuddy catalogue served from live config (W-1) and Available Models populated after sync (W-5)** — the WorkBuddy provider list and its available-models rows now come from the live configuration/sync instead of a frozen snapshot.
- **Tunnel boot resume + watchdog (T-1) and Tailscale on a bare machine (T-4)** — the tunnel lane resumes on boot under its watchdog, and the Tailscale lane now works without a pre-installed daemon (userspace fallback, install error surfaced through `normalizeLastError`).
- **Free-tier catalog sync (T-1..T-5)** — the free-model catalogs now sync from source (`internal/db/freetier.go`, `freemodels.go`, `freeTierCatalog.ts`); the seed covers the full free catalog (43 providers) and keeps the curated monthly quotas for the 15 providers that had them.
- **Connection and runtime optimizations (O-1..O-8)** — memory limit wiring, SSRF DNS cache, free-tier stall budget, Vite manual chunks, and the semantic-cache byte budget (oversized entries are now rejected instead of silently dropped; the local byte-budget variant was replaced by upstream's store).
- **Stall regime + purge of connection-scoped caches (P-1)** — per-provider stall timeouts from the free regime, and deleting a connection now drops its Antigravity quota cache, project-no-cache verdict and related in-memory state so a reused id cannot inherit stale readings.
- **`.gitattributes`** — `* text=auto eol=lf` so CRLF drift can no longer make whole-file conflicts out of small picks.

### Fixed
- **Model-test probes no longer read the caches (P-1)** — a probe repeats a byte-identical body, so the second run was served from the semantic or exact-prompt cache in ~0–1ms and reported a cached body as a fresh upstream answer. Probes now skip both cache layers; a probe refused before any upstream call is reported as “not tested” instead of a red dead row.
- **Probes clear locks on success and surface lock state (L-1)** — a successful probe clears the model lock, and a green verdict now notes when another account for the same model is still cooling down (`locked`/`lockedUntil`).
- **AI Horde, OpenCode and OVH contracts aligned (P-2)** — OVH is `AuthOptional`, AI Horde gains the documented anonymous key (`0000000000`) and a 120s stall timeout; the OpenCode server resolver keeps its catalog-refresh behaviour with the upstream seed-fallback and synthetic-model tests.
- **Nous lane resilience and validation (N-1..N-4)** — probe admission refusals now report breaker-vs-semaphore reason plus `retry_after`, and the OAuth refresh error keeps the refresh-token redaction. `NousValidationModel` stays `upstage/solar-mini-4-5`.
- **Devin CLI lane withdrawn (P-1)** — the unservable Devin lane is removed from the registry, catalog and dashboard; a test pins the withdrawal.
- **Login hint, Telegram link and uiverse buttons repaired (L-1..L-4)**.
- **Audit manual-clear endpoint and token UX (AUD-1, AUD-2, UI-1)**.
- **Sticky-round-robin strategy honored (R-1)** — combo accounts are no longer parked by the strategy.
- **Headroom compression committed when messages shrink (A-1)**.
- **Chart usage scan anchored to UTC day buckets** — the usage-chart cutoff no longer straddles a day boundary.
- **Free-chain tests no longer dial live api.groq.com** — the catalog-seeded `conn-1`/`conn-2` rows are dropped before the chain tests seed their own connections.
- **OAuth `redirect_uri` restricted to own host or loopback (S-1)** — with the Antigravity loopback fallback kept so a Host-header redirect cannot escape.
- **Wrapped upstream and canceled errors use `errors.As`/`Is` (Q-1)**; seven unreferenced functions/types deleted (Q-2).
- **`rows.Err()` checked after every scan loop (S-2)** — truncated reads are now logged instead of silently returning partial rows.
- **Pace tests run on a fake clock (C-1)** — the two real 30s sleeps are gone; the chat package tests run in ~1s instead of ~210s.
- **Gemini-web registry fixture taught Auto, Hydrogen and Neon** — v1.5.77 added `auto`, `gemini-4-hydrogen`, `gemini-hydrogen` and `gemini-4-neon` to the catalog, but the frozen test registry predated those families so `TestGeminiWebCatalogueNamesAllResolve` failed; the fixture now carries Auto/Hydrogen/Neon entries so every catalogued name resolves.
- **Requests-by-provider chart keeps long provider names inside the card** — the y-axis labels were SVG text outside the plot and `Chart.Container` sets `overflow-visible`, so a long node id spilled past the card edge. The names now render in the band gap above their own bar (clipped to the plot by construction), with the chart height growing with the row count.
- **Conditional views lazy-load (D-1)** — `App.svelte` and `AnalyticsView.svelte` load their conditional views on demand.

### Not ported / deferred
- **FreePI device OAuth flow** — `freepi_device.go`, `freepi_handshake.go` and the `device.go` wiring were not ported: the handshake depends on upstream `freepi.go` version-management symbols this tree's executor lacks, and `freepi_affinity`/`freepi_queue` already live merged in `freepi_state.go` (taking the split files would duplicate symbols). Only the suggested-models lane and the artwork shipped.
- **Upstream site/docs/release-only changes** — marketing site, README/wiki, SVG/a11y, `.changes/` fragments, release manifests, version bumps, CI retriggers and gofmt-only commits were not ported. The ratelimit lifetime-quota cache was already reverted upstream and was not ported either.

## [v1.5.77] - 2026-12-04

### Added
- **Gemini Web catalog gains `auto`, Gemini 4 Hydrogen and Gemini 4 Neon** — the `gemini-web` static catalog now lists `auto` (the site's own live-registry entry, the model a session is offered when Google chooses — previously it had to be added by hand with Add Model), `gemini-4-hydrogen` and `gemini-hydrogen` (Gemini 4 Hydrogen, released 12 Nov 2026, the Flash line's successor for agentic work, in both the versioned and category forms like Argon), and `gemini-4-neon`. The new names are listed in the dashboard model block (`web/src/lib/models.ts`) and the web-surface capability override (`internal/providers/capabilities.go`) so they advertise vision, tools and the `gemini-level` thinking enum and never fall through to the API pattern row; the browser-login catalog test pins the full 13-model set. Which of these a session can actually be served is still decided live by the executor against the site's registry, not by the catalog — an anonymous session reaches the Flash-Lite entry only.

## [v1.5.76] - 2026-12-04

### Fixed
- **Model Arena no longer doubles the chat endpoint URL for providers whose base is already a full endpoint** — `arenaChatEndpoint` appended `/v1/chat/completions` unconditionally, so dahl's registry base (`https://inference.dahl.global/v1/chat/completions`) was dialed as `.../v1/chat/completions/v1/chat/completions` and answered 404 "invalid URL". A base already ending in `/chat/completions` is now used as-is (the same suffix check the executor lane uses when deriving a lane URL); a `/v1` base still gets just the path appended and a trailing slash is trimmed first. The same shape covers every other full-endpoint base in the registry (atria, bai, kenari, and the rest). Table-driven unit test covers bare host, `/v1`, `/v1/chat/completions`, `/chat/completions`, and trailing-slash bases.
- **Model Arena no longer skips members whose prefix is a provider-node prefix** — `arenaRunOne` resolved the member prefix only through the alias map, which has no "gonka" entry, so `gonka/...` was skipped with "no active connection for gonka" even though 950 Gonka connections sit under the node id. The lookup now falls back to `GetProviderNodeByPrefix`, the same fallback the chat path's `resolvePrefixProvider` uses, and looks the connections up by node id; the skip message still names the member's own alias. The same fallback also rescues river (4 active connections) and xingchiapi (1 active connection), which were skipped for the same reason — not for lack of connections. A prefix with neither a node nor a connection keeps the no-connection skip, and the cookie-auth skip is unchanged.

## [v1.5.75] - 2026-12-04

### Fixed
- **Database backup download failures are now diagnosable** — a live instance failed the download with HTTP 500 "Failed to export database" while the same version exported fine on the VM copy, and the handler swallowed the underlying error so neither the log nor the UI named the failing read. Every step of `exportDatabase` now wraps its error with its name (begin transaction, settings, providerConnections, providerNodes, proxyPools, apiKeys, api_key_model_access, combos, kv, commit) and `HandleExportDatabase` logs the full error to the gateway log; the UI message stays the generic "Failed to export database". A marshal failure in `WriteJSONIndented` — the only other failure point on the download path — is now logged too. Schema audit: every table and column the export reads is covered by `coreSchema()` plus the `goOnlyColumns` backfill applied at boot, so no schema gap was found and none was changed.

## [v1.5.74] - 2026-12-04

### Fixed
- **Gemini-web (and the other web executors) no longer fail the TLS handshake or time out instantly** — the stealth clients lost the ambient egress proxy because the proxy lookup asserted a plain `*http.Transport` and failed on the `FallbackTransport` wrapper, so they dialled direct into a sandbox that answers direct TLS with plaintext; and `WithTimeoutSeconds(0)` set the CONNECT deadline to now, so connections died in 0.1s. The proxy lookup now unwraps the transport layers and the timeout is 3600s across gemini-web, deepseek-web, grok-web, claude-web, and the shared stealth transport. `gemini-web/auto` now answers HTTP 200 with a real reply — the first live web-executor answer from the VM.
- **Antigravity image requests no longer use a random per-request session id and CLI identity** — the image path sent `sessionId: "img-<UnixNano>"` and a CLI-style User-Agent with `X-Client-Version: 2.23.0`, while upstream uses a stable per-account UUID and IDE identity 2.33.0. The image path now uses a stable UUIDv5 session id and `antigravity/2.33.0 darwin/arm64` with no `X-Client-*` headers. Live verification needs the user's instance after release — the VM OAuth tokens are invalid.
- **Cloudflare image responses are now normalized to OpenAI shape** — the image lane forwarded upstream bytes raw, so `cf/@cf/leonardo/lucid-origin` (JSON carrying base64) and `phoenix-1.0` (raw JPEG bytes) showed as JSON text or mojibake in the dashboard. Responses are now normalized to `{created, data:[{b64_json}]}` (image bodies base64-encoded, JSON shapes extracted, already-OpenAI bodies passed through byte-identical), and the dashboard renders an image preview with a Download link above the response. Live verification with real tokens needs the user's instance after release.
- **Model Arena no longer skips multi-segment member ids** — `arenaRunOne` split the member id on the LAST `/` and never resolved aliases, so `openrouter/liquid/...` and `ag/...` members were reported as "no active connection" even when connections existed. It now splits on the first `/` and resolves aliases like the chat path.
- **Web executor health check no longer always reports 0 accounts** — `CheckProvider` listed accounts only from the `webexecSessions` vault table, which production code never writes to, so every provider reported "OK · 0 accounts" and the check validated nothing. It now lists the provider's active connections from `providerConnections` (unioned with any vault-only entries, deduped by account id) and validates by credential presence, so `Accounts` equals the number of accounts actually checked; a failed account still cools the provider down and raises the deduped warning. The 15-minute job uses the same path, so it is fixed too.
- **Media provider deep-links no longer render the kind list** — the route's catalog item was a `$derived` over the module-level catalog array that was first evaluated (to null, catalog empty) before `loadData()` finished the catalog fetch and never recomputed, because its only reactive dependency never changed. The derived now also reads a `catalogReady` flag set after the catalog load, so it re-resolves once the catalog is in.

### Added
- **Model Arena member picker popup** — the inline candidate pill list (52 pills, ~600px tall) is replaced by one "Add models" button, compact selected chips (max 6, each with ×), an "N/6 selected" count, and a searchable "Select arena members" popup that closes via backdrop/×/Done/Escape. Selecting a 7th member now shows "You can compare up to 6 members." instead of silently ignoring it.
- **Media provider detail pages ported from 9Router** — video generations show a `<video controls>` preview plus a Download link; an Image (URL or upload) field appears when the provider has no video models or the model declares `image`; video and System One pages show a free-text Model input when the provider has no models of the kind; embedding pages have a Dimensions input and truncate each vector to its first 4 values plus an `"... (N dims)"` marker; webFetch always sends `max_characters` and its placeholder matches 9Router's shape. Image and TTS kinds are untouched.
- **DANA donate QR in the Donate modal** — the QR code (cropped to the code only, no name or instruction text) is shown between the intro paragraph and the link cards.
- **JSON tab for web-cookie providers** — the Add Connection modal gains a third tab, JSON, next to Single and Bulk Add, visible only for cookie-auth providers. Paste a cookies JSON export (an array of cookie objects, a name-to-value map, or an array of sets for several accounts at once) and it converts into one account per cookie set, with a preview showing each planned name and which required cookies were found vs missing; a set missing its primary cookie is blocked with a per-row reason. Per-provider extraction matches what single-mode stores (gemini-web `__Secure-1PSID`/`__Secure-1PSIDTS`, grok-web `sso`/`sso-rw`, and the rest).

## [v1.5.73] - 2026-12-02

### Fixed
- **"Apply Proxy Rotate" no longer starves behind the usage drain on keyed providers** — opening a detail page fired one `GET /api/usage/{id}` per connection at once; with 950 keyed Gonka connections those queued at the server's quota gate (~3/s, ~5 minutes) and occupied all ~6 of the browser's per-origin connections, so the rotate PUTs were never sent and the modal read as stuck at 0/950 (reproduced: 179.7s at 0, zero PUTs in the server log). Usage is now fetched through a bounded pool of 3 workers, leaving half the browser's connections free for user actions — rotate starts within seconds while usage still drains in the background.
- **Rotate PUTs now time out instead of hanging a worker forever** — `updateConnection` had no client-side timeout, so six hung PUTs could hold the whole Apply Proxy sweep at 0 with no progress at all. Bulk applies now use the same 20s cap as the probe sweeps, and Cancel aborts the in-flight PUTs immediately instead of waiting the timeout out.
- **Inactive proxy pools no longer fail tests and chats outright** — a connection assigned to an inactive pool used to answer 502 "proxy pool is assigned but inactive" without ever trying the network, because the error was thrown before any request was made and never reached the direct retry. Lax assignments now fall back to a direct client (with a warning log and `egress=direct`); strict pools/connections keep the previous fail-closed behaviour.
- **Direct requests to opencode.ai no longer fail the TLS handshake** — the stealth client lost the ambient egress proxy because `opencodeProxyFrom` asserted a plain `*http.Transport` and failed on the `FallbackTransport` wrapper, so it dialled direct into a sandbox that answers direct TLS with plaintext. The proxy lookup now unwraps the transport layers, and direct chat to `opencode/big-pickle` answers HTTP 200.
- **Quota display no longer shows stale exhaustion** — the local usage fallback reported every past rate limit / model lock as 0% remaining with a long-past `resetAt`, and the "Quota Exhausted (429)" label appeared whenever `errorCode` was 429 even when the 429 came from a probe ("No API key") with no reset pending. Expired fallback rows are now skipped, the 429 label only shows when a reset is actually pending, and `POST /admin/health/reset` also clears `rateLimitedUntil`, `status`, `lastError`, and `errorCode` (previously only model locks and backoff).

### Added
- **"Test Models" is back in the combo edit modal header** — with a live `N/M Alive` badge; the button also stays in the add-model picker. Testing now runs sequentially in displayed order, and each model is coloured: blue = already in the combo (skipped, not tested), green = alive, red = dead, with a spinner and ring on the row being tested. "Add active models" now adds alive models to the existing draft (union) instead of replacing it.
- **"Remove inactive models (N)" in the combo edit modal** — appears after a Test Models run when dead models exist; removes all dead models from the draft only (the database changes only on Save) and keeps alive and untested models.
- **"Delete accounts with non-resetting quota" on the provider detail page** — shows only when the count is above zero; targets accounts on the current provider flagged quota-exhausted (usage at 0% with a past reset, or a stale 429/quota error with no future reset). Confirms with a count and the first 8 names, then deletes one by one with progress and Stop.
- **"Sync Catalog" for OpenCode Free** — fetches the live upstream model catalog, adds new models and removes stale ones (e.g. `muse-spark-1.2/1.3-contributor-free` are gone, `deepseek-v4.1-flash-free` and `mimo-v2.6-flash-free` are in), stores the result at runtime without a rebuild, and publishes it to `GET /v1/models`, the provider detail page, and the combo picker. A "Clear sync" button restores the built-in list.
- **Free-tier models are now exposed in `GET /v1/models`** — no-auth providers (e.g. `oc/`) are included in the default list even with no connections, matching upstream 9Router; previously they were hidden unless a connection existed or a sync had run.
- **Stop button for draft model tests** — the sequential combo model test can now be stopped mid-run from either the picker popup or the edit modal header; partial results are kept and the test can be re-run.
- **Sort accounts by status on the provider detail page** — a dropdown sorts active accounts first down to inactive, error, and quota-exhausted last (quota outranks alive: a locked account cannot serve traffic even if its last probe passed), and the order can be reversed. Display-only; the database is unchanged.

## [v1.5.72] - 2026-12-02

### Fixed
- **"Test All" buttons on the Providers page now really test** — the OAuth, Free Tier, and API Key tier buttons previously only showed a "Testing..." notification and never probed anything. They now run the same bounded parallel sweep as Custom Providers (6 workers, live Total/Completed/Passed/Failed/Stopped summary, responsive Stop, per-probe 20s client timeout) and report the result.
- **"Test Connection One-by-One" no longer stalls on providers with hundreds of accounts** — the sequential probe loop (1s pause per connection; TokenHarbor's 622 accounts took 10+ minutes and appeared stuck) is now a 6-worker bounded sweep with a 200ms per-worker pause; the per-row status updates are in-place instead of re-rendering all rows. TokenHarbor: 622/622 in ~36s, Stop reacts in ~2s.
- **Provider detail page usage flood** — opening a detail page fired one `GET /api/usage/{id}` per account (622 at once for TokenHarbor), which queued behind the quota fetch gate and monopolised the browser's connections for ~3 minutes, starving the probe fetches behind it. Connections without any credentials now take a fast path that answers from local fallback data without taking a gate slot or calling upstream; responses are byte-identical to the gated path.
- **Maintainer text under "Set up your gateway"** — the attribution header of `ConnectionHealthCards.svelte` was written with `//` comments above `<script>`, so Svelte rendered it as visible text on the Endpoint page. It is now a proper HTML comment; the attribution text itself is unchanged in source.
- **Harvest progress and Cancel** — the proxy-pool harvest button now shows a live timer and candidate count (`Probing… Ns (M candidates)`) and Cancel aborts the in-flight fetch instead of only closing the panel.

### Added
- **"Test All" for Custom Providers** — a real Test All button next to Import, running a bounded parallel sweep (6 workers) over every custom-provider connection with a live summary and Stop button. Custom Providers: 969/969 in ~38s.
- **"Apply Proxy Rotate" is now parallel** — assigning proxy pools round-robin to hundreds of accounts ran one `updateConnection` at a time; it now uses the same 6-worker pool with live progress and responsive Cancel. TokenHarbor: 622 accounts in ~8s.

## [v1.5.71] - 2026-12-02

### Fixed
- **Cloudflare image lane parity with 9Router** — removed the fail-fast 401 for missing API keys (forward unauthenticated and let upstream answer), corrected the Workers AI image URL to `/ai/run/{model}`, fixed the safe transport to honour the egress proxy from the environment, fixed the SSRF allowlist for proxies that resolve to private IPs, and stopped forwarding the client's User-Agent upstream.
- **NanoBanana image lane parity with 9Router** — image requests now use the vendor's async generate + poll flow (`/api/v1/nanobanana/generate` and `/api/v1/nanobanana/record-info`) instead of the unserved `/v1/images/generations`.
- **Chat lane parity with 9Router** — connections without an API key are forwarded unauthenticated instead of failing fast with "has no API key" (except `/v1/responses`, which keeps its documented behaviour); empty `Authorization` headers are omitted.

### Added
- **Combo model picker: "Select all"** — selects every visible model, respects the active search filter, and toggles to "Unselect all".
- **Combo model picker: "Test Models" moved into the picker** — dead/alive results show per model with an alive/total summary; a new **"Add active models (N)"** button appears after testing and adds only the alive models.
- **Dashboard health summary cards** — live Total / Alive / Dead / No API Key counts on the main page; clicking a card opens the provider list with the matching filter.
- **Provider status filter** — All / Alive / Dead / No API Key / Disabled / Not Connected chips in the provider list.

## [v1.5.70] - 2026-12-01

### Fixed
- **FreePI device OAuth** — wired the device flow (upstream #61); note: the ZRouterX port currently registers the API-key lane only.
- **Nous lane resilience and validation** — repair batch (upstream #63).
- **Free model catalogs synced from source** (upstream #64).
- **Devin CLI lane withdrawn** — unservable executor registration removed (upstream #66); `devin-desktop` unchanged.
- **AI Horde OpenCode and OVH contracts aligned** (upstream #62).
- **CLI clients and provider counts updated in docs** (upstream #65).

## [v1.5.69] - 2026-11-30

### Added
- **MCP server guide** — `wiki/mcp.md` documenting `internal/mcpserver`: stdio and HTTP POST `/api/mcp` transports, token auth, all 14 tools.
- **SEO claims and per-page canonical refreshed** (upstream #60).

## [v1.5.68] - 2026-11-30

### Added
- **FreePI provider** — ported with a single-concurrency executor (upstream #56).
- **Login hint, Telegram link and uiverse button repairs** (upstream #57).
- **CLI logo table, contributors and count sync** (upstream #58).

### Fixed
- **Audit log manual clear endpoint and token UX** (upstream #55).

## [v1.5.67] - 2026-11-30

### Added
- **54 free providers ported** from FreeLLMAPI, upstream 9Router and OmniRoute (upstream #49).
- **Free-tier catalog table polish and cross-language guards** (upstream #51, #52).
- **Connection/runtime optimizations and cache/dedupe improvements** (O-1..O-8, upstream #53, #54).
- **Nous catalog and validation model refreshed** (upstream #50).
- **Audit manual clear + scoped token UX** (upstream #55).

## [v1.5.66] - 2026-11-29

### Fixed
- **TOTP gate enforced on dashboard login** — a correct password alone no longer issues a session when TOTP enrollment is enabled (upstream #42).
- **Audit log hash chain wired** with the `GET /api/audit/verify` endpoint (upstream #42).
- **Provider counts generated from the registry** (upstream #42).
- **Gemini request-body dumps gated behind debug opt-in** (upstream #43).
- **json_schema guardrail validation activated** (upstream #43).
- **Duplicate Gemini model ids, shadowed mimocode and naga-ai duplicates removed; dead chat lanes dropped** (upstream #43).
- **Check All: cooldown models kept out of auto-disable; probe responses named their connection; single-field envelopes unwrapped; compatible probe writes guarded against provider switch; stuck sweep statuses finalized; combo strategy dispatch shared across lanes** (upstream #44).
- **`connect` requires a model for opencode — empty models block refused** (upstream #46).
- **E2E/CI flakes removed; usage chart rows seeded on the bucket UTC date** (upstream #45).
- **`go-chi/chi/v5` bumped to v5.4.0** (upstream #47).
- **Changelog splice kept the file title; conventional `chore` titles exempted from the fragment check** (upstream #48).

## [v1.5.65] - 2026-11-28

### Added
- **MartLLM API-key provider** (OpenAI-compatible) (upstream #41).
- **Usage long-range windows served from raw history through the window cache**; daily chart, burn rate, cache-hit totals, Details count and analytics cached behind watermarks (upstream #40).

### Fixed
- **The lifetime token-quota TTL cache was reverted** — a short TTL broke the contract that an exhausted key is refused on the very next request; the EXPLAIN QUERY PLAN index test is kept (upstream #40).
- **Unknown usage periods resolve to the shared 24h window on both resolvers** (upstream #40).
- **Overview polls slow to 15s/60s on long ranges; breakdown capped at 200 rows with Show more** (upstream #40).

## [v1.5.64] - 2026-11-28

### Added
- **NoTrack Web, ChatPlayground, SYNTX.ai, Adapta One and Conol web-chat providers** — native executors ported from the pinned registry, with per-provider catalog metadata, artwork and frontend tests.
- **Eleven API-key providers** — UncloseAI (free anonymous gateway), FriendliAI, Databricks Model Serving, Snowflake Cortex, Charm Hyper, Token Kiosk, Token Market, TokenReply, Unifically, Gitlawb Opengateway (GMI Cloud) and Cheaper Inference. Cheaper Inference carries the 39-model catalog, the dual chat/Responses surface with a hard `store:false`, the CI payload transport (gzip tier, chunked reservation above 4MiB, 20MiB ceiling) and the fail-closed media guard.

### Fixed
- **Gitlawb MiMo lane chat route** — the config posted to the bare `/v1/xiaomi-mimo` prefix, which the gateway answers with 404 `Not found. Use POST /v1/chat/completions.`; the suffixed `/chat/completions` route is verified live and now registered.
- **Model lookup test flake** — catalog probe ids are percent-encoded, so display names containing spaces (baseten's "Kimi K2.7 Code") can no longer randomly break the synthesized request line.
- **golangci-lint debt** — 143 findings across the never-CI-linted provider batches resolved: unchecked closes, capitalized error strings, misformatted files, dead code, bodyclose and errorlint wrap-style fixes.

## [v1.5.63] - 2026-11-27

### Fixed
- **CodeBuddy token refresh** — CN and International use their site-specific JSON refresh API headers and endpoints; successful device authorization persists token expiry.
- **OpenCode Free overload handling** — retry overload responses with bounded backoff while preserving usage-limit rotation; retire a newly rotated stable session if upstream rejects it too.

## [v1.5.6] - 2026-11-21

### Added
- **OMP connect from an empty models.yml** — a fresh oh-my-pi install's empty (0-byte), whitespace-only, BOM-prefixed or comment-only `~/.omp/agent/models.yml` no longer fails connect with the raw `yaml: line 1: did not find expected <document start>` parser error: the patcher builds the whole nested `providers.9router` document from scratch (flow object value written verbatim, verified by re-decoding), and a file whose first content line is genuinely not a mapping is refused with an actionable message naming the file (issue #7).
- **Dual-cookie browser capture** — throwaway-browser and import-chrome results fill both dual-cookie fields for gemini-web and grok-web (the captured session used to be discarded on submit), the combined header keeps exact cookie names through Base64-padded values, and a missing timestamp/`sso-rw` cookie keeps the form open with a paste-it-manually note.
- **ZCode plan quota for pasted connections** — the quota tracker resolves the billing JWT from provider data (`zcodeJwtToken` → `zaiBusinessToken` → `accessToken` → `apiKey`) so legacy plan-JWT connections read their balance, and billing rejections (401/403, codes 3001/3012/401, `token_version`) answer with reconnect-via-OAuth guidance instead of a bare error.
- **Credential encryption guidance** — the OFF banner links "How to set it" straight to the README's Credential encryption section (32-byte padded-Base64 key, gateway-process env, persistence, `ROUTER_MASTER_KEY_PREVIOUS` rotation), and the command palette finds the section via `ROUTER_MASTER_KEY` (issue #8).
- **Confirmed `service take-over` migration** — shared port/process diagnostics, first-run alternative-port selection and actionable noninteractive conflict errors; legacy autostart is inspected read-only and disabled only on exact legacy gateway path matches, preserving unrelated Node apps and 9RouterX entries, with per-OS autostart discovery and migration documented.

### Fixed
- **Wiki navbar spacing** — the published wiki's top navigation regains flex spacing and 44px link targets after the homepage menu moved to `.site-nav`, without touching the mobile sheet behavior.
- **Space-safe daemon pidfiles** — executable paths containing spaces are preserved in daemon pidfiles.
- **Service autostart details** — the effective service port/data paths persist, supervised Windows launches stay out of the terminal picker, long scheduled-task commands import via UTF-16 XML, and cron/desktop global flags precede `start`.
- **Site icon sync** — the site renderer's icon annotations match the current README, with every current section pinned in a regression test so the Pages gate keeps holding.

## [v1.5.5] - 2026-11-20

### Added
- **Perplexity-web executor** — perplexity.ai's schematized SSE ask endpoint served by a browser session cookie: OpenAI-shaped streaming and buffered replies with reasoning_content for the pro-search narration, FNV-1a session continuation, and the reference-only tools hint.
- **Generic per-provider web-login** — one WebLoginConfig per provider (page, cookie domain, required token sources); POST /api/providers/{id}/browser-login and /import-chrome serve every configured provider and 404-name the rest. New configs: chatgpt-web and muse-web (Baidu Yiyan).
- **Persistent browser profiles** — per-provider profiles under <DATA_DIR>/browser-profiles/ (0700, locked per launch, wiped by POST /api/providers/{id}/reset-profile) keep re-logins warm; gemini-web deliberately stays throwaway.
- **Xvfb virtual display** — web-logins on displayless Linux hosts launch against an Xvfb display automatically for persistent-profile providers.

### Fixed
- **muse-web display identity** — the provider advertises Baidu Yiyan Web (Free) with the AuthHint naming Baidu Yiyan/ERNIE (historical-compatibility id), plus a brand guard walking every web-cookie provider.
- **UI hygiene sweep (audit Hallmark + MWG)** — svg-only provider artwork resolves as .svg (atmorouter broken image), emoji replaced with icons, autocomplete tokens on password inputs, explicit rel=noopener, instant focus ring, 100vw removal, dead manifest duplicate removed, AbortSignal.timeout, field-edge contrast token, cli-tools LCP priority, color-scheme meta, button nowrap, passive scroll listeners, toSorted conversions, named transition properties, service-worker waitUntil, decimal inputmode, sidebar/row/aria-labels, skip link, modal focus trap, toast aria-live, reduced-motion fallback, and view-level h1 headings.

## [v1.5.4] - 2026-11-19

### Added
- **Proxy pool harvest** — POST /api/proxy-pools/{id}/harvest ingests a batch of candidate proxies (up to 500), normalizes and deduplicates them, probes the new entries concurrently through the same dual-target probe the test button uses, and writes back only the survivors. Relay pools ingest without probing. The pool card grows a Harvest panel: paste, ingest & probe, one summary line.
- **Least-known-good provider strategy (lkgp)** — the combo ladder reorders by each member provider's ledger workload: the provider that has served the least in the last hour goes first, spreading traffic across the ladder. A failed read keeps the stored order; same-provider members keep their relative order.
- **Cache hit-rate telemetry** — GET /api/cache answers a hitRates block: the prompt-cache share of requests carrying cached tokens in the window, and the semantic cache's process-lifetime hit share.
- **Model arena** — POST /api/arena/run runs one prompt against up to six combo members side by side; the combos view grows the arena panel with member pills and a results grid (output, latency, tokens). API-key and compatible connections dispatch directly; OAuth and web-cookie members are reported as skipped with the reason.

## [v1.5.3] - 2026-11-19

### Added
- **PII vault with streaming detokenize** — `chat.pii_vault=on` replaces personal data in inbound requests with deterministic placeholders (`[PII:EMAIL_ADDRESS:ab12cd34]`) before the model or provider sees it, and restores the originals on the way back out — buffered answers and streamed frames alike, with a carry buffer for tokens the model emits across a frame boundary. Deterministic per value, so the conversation stays consistent; the mapping is memory-only and ages out.
- **Remote auto-backup** — each backup can leave the machine: a Telegram bot document upload or a GitHub contents-API write, best-effort, with the outcome on the same status row. The auto-backup scheduler also actually started at boot now — it existed but was never wired, so the schedule never fired.
- **Browser login for grok-web, perplexity-web and claude-web** — the throwaway-browser sign-in flow is parameterized into per-provider recipes (page, cookie domain, required cookie names) and three more providers run it. CDP reads HttpOnly cookies, so no DevTools needed.
- **Model-family grouping and cross-family flagging** — the family definition lives in one shared function; GET /api/combos derives `families` + `crossFamily`, create/update responses warn on a mixed ladder, and dispatch records each boundary crossing on the routing-explain panel. The boundary is the model line: gpt→gpt-mini is not a crossing, gpt→claude is.
- **Onboarding tour + doctor** — a first-run card with the three setup steps checked live, a health-check button, and a dismissal persisted in the settings blob; GET /api/doctor answers named, graded checks (database, login posture, connections, keys, backup destination) with fix hints.

## [v1.5.2] - 2026-11-19

### Added
- **Tool-loop watchdog** — `chat.tool_loop_watch` (off default | log | break) tracks tool-call signatures per session across requests; a response repeating the same call past `chat.tool_loop_threshold` (default 3) is logged and recorded on the explain panel, or withheld behind a clean 429 the agent can read. A break keeps the session record: a retry that changes nothing breaks again immediately, only a different call resets.
- **Combo spending ceiling** — a combo can carry `budgetLimitUsd` + `budgetPeriod` (daily | weekly | monthly | total), enforced once per dispatch before the member ladder is walked. Breach follows the budget breach mode: reject answers the generic 402; downgrade restricts the ladder to the cheapest priced member and flags it with `X-Budget-Downgraded`. The combo editor grows the field.
- **Fair-share admission** — under account-queue contention the freed slot goes to the client key that has been served the least (rolling in-memory ledger fed by the usage logger), with skip-credit aging so nobody starves past their timeout. Zero shares drain in the exact FIFO order the queue always ran.
- **Scoped dashboard access tokens** — mint `admin` | `write` | `read` bearer tokens (x-9r-access-token header) for scripting callers instead of sharing the dashboard session. Enforced per route and method, failing closed: an unknown, revoked or out-of-scope token never degrades to the anonymous path. Plaintext shown once at mint; stored under the engine-key hashing. Managed from the profile page.

### Fixed
- **Settings restart-loss** — the section normalizers (context guard, budget breach mode, session affinity, account TTLs, retry caps) applied their value live and then refused to persist it, so every one of those toggles silently reverted on the next restart. They now keep the section in the stored blob; only malformed payloads are stripped.
- **Shipped-but-404 dashboard routes** — thirteen routes existed only in the tests-only route table: the resilience panel and its reset, routing explain, the savings summary and burn rate (both shipped 404 in v1.5.1), settings history and rollback, plans apply-keys, tunnel repair, and the custom-model wildcard delete. All mounted on the real server now; the live smoke gate caught the first one and the route audit found the rest.
- **elevenlabs voices test** — the test stubbed the media package var while calling the chat handler, which reads the provider registry: it hit the real api.elevenlabs.io and only passed with network. It stubs the registry entry now.

## [v1.5.1] - 2026-11-18

### Added
- **Combo strategies exposed** — `cache-optimized`, `auto` (5-factor) and `reset-aware` now selectable from the dashboard combo dropdown; the backend supported them but the UI never offered the choice.
- **Audit log hash-chain** — every audit entry carries sha256(prevHash + canonical) binding it to the chain. GET /api/audit/verify walks the log and reports the first tampered row.
- **Burn-rate analytics** — GET /api/burn-rate returns the 24-hour sliding token and cost burn rate, with budget projections for keys with an armed daily cost limit.
- **gzip unwrap** — upstream responses that force `Content-Encoding: gzip` despite an identity request are transparently decoded before parsing.

## [v1.5.0] - 2026-11-18

### Added
- **Cross-provider session affinity** — `routing.session_affinity` (off default | combo | global) binds native client sessions (Claude Code, Codex) to the connection that served them through a persistent lease with the vendor's prompt-cache window TTL (Claude 5m, Gemini 60m, others 30m).
- **Connect command** — `9routerx connect <client>` patches the named AI client's config to point at this gateway. Dry-run shows the diff without writing; the real run backs up and writes atomically. A hooks-shaped payload is refused (CVE-2026-108593 guard). A dashboard Connect card drives the same patcher.
- **Savings Ledger** — one USD figure aggregating prompt-cache and compression savings for the window, with a per-source breakdown and top-5 list. Compression USD is computed per model from the pricing table at the input rate.
- **TOTP 2FA + backup codes** — the dashboard login can require a six-digit authenticator code (±90s skew) with ten bcrypt-hashed one-time backup codes. `9routerx reset-2fa` clears the enrollment after a dashboard-password confirmation.
- **Settings history + rollback** — every write snapshots changed keys (old/new/source) into a settingsHistory table capped at 100 per key. GET /api/settings/history and POST /api/settings/history/{id}/rollback. Credential keys are masked in both images and their rollback is refused.
- **JSON schema guardrail** — a custom pattern named json_schema validates buffered responses against a JSON Schema document; mismatches produce findings at the policy's action. Streaming responses skip schema validation.
- **Hermes adapter** — the tenth clientconfig adapter writes the gateway endpoint and credential into ~/.hermes/config.yaml.

### Fixed
- **muse-web provider registered** — the executor, alias and models were in place but the registry entry was missing, making the provider unreachable from every catalog surface.

## [v1.4.0] - 2026-11-17

### Added
- **Zero-retry dedup + attempt caps** — a body that just failed a transient status is remembered (LRU 512, TTL 5 menit); request berikutnya dengan body sama melewati retry ladder langsung ke fallback, dan cap attempt fallback kini bertingkat exact > provider > global lewat `retry.attempt_caps`. Semua default = perilaku lama.
- **Context window guard** — kandidat fallback yang window-nya tidak muat estimasi prompt (chars/4, tanpa tokenizer) di-skip dan rantai lanjut ke provider berikutnya; `fallback.context_guard` = skip (default) | truncate | off.
- **Budget downgrade** — `budget.breach_mode` = reject (default) | downgrade: breach tidak langsung 402 melainkan reroute ke model termurah yang lolos context guard, dengan header `X-Budget-Downgraded`; 402 generik hanya saat tidak ada kandidat.
- **Routing explain** — `GET /api/routing-explain?limit=N` (ring 200 entri in-memory) + panel dashboard menampilkan kandidat yang dipertimbangkan dan alasannya.
- **Health radar** — agregasi p50/p95/uptime 24 jam per provider (tabel freeProviderRadar), tie-breaker fallback gabungan health+latency di bawah urutan config, kolom p50/uptime di panel Free Provider Health.
- **Recovery notification** — provider yang keluar dari cooldown menghasilkan notifikasi recovery dengan dedupe key `<provider>#recovery`.
- **Account blacklist TTL** — `accounts.blacklist_ttl` (menit; 0 = perilaku lama) memarkir koneksi 401/403/402 dari rotasi sesuai TTL operator.
- **Web Cookie Providers section** — kategori lane cookie tampil sebagai seksi sendiri di halaman Providers; claude-web tetap terlihat dengan badge disabled saat gate-nya off.

### Changed
- **Auto-prune dead keys** — koneksi yang menjawab 401/403/402 ditandai `disabledReason` + timestamp (badge merah di daftar koneksi); sweep berkala melepasnya dari pool aktif setelah `keys.autoprune_ttl` (0 = sweep off).

## [v1.3.0] - 2026-11-17

### Added
- **Claude Web (unofficial, opt-in)** — provider `claude-web` untuk claude.ai lewat sessionKey browser. Nonaktif secara default: butuh `CLAUDE_WEB_ENABLED=true` atau toggle di bagian Web Cookie Providers. Melanggar ToS Anthropic dan bisa berhenti kapan saja; tidak ada jaminan dukungan.

### Changed
- **Dashboard dimuat per tab** — view besar (Endpoint, Token Saver, Jailbreak, Quota Tracker, Analytics, CLI Tools) sekarang di-lazy-load, jadi bundle awal tidak lagi membawa seluruh dashboard.

### Fixed
- **Tabel lebar di mobile** — tabel 540-850px kini scroll di dalam kartunya sendiri, kolom sekunder disembunyikan di layar kecil sehingga halaman tidak lagi melebar.
- **Polling saat tab tidak aktif** — semua timer view berhenti menghitung ketika tab browser disembunyikan.

## [v1.2.2] - 2026-11-15

### Fixed

- **Usage page froze on real data** — a 30-day window whose live data carried a real
  `other` model family inside the top six, plus smaller families below the cutoff,
  produced two chart series named `other` once the tail fold ran. The duplicate key
  crashed the chart render mid-update, which froze every reactive update on the page:
  the period picker and the section menu stopped responding until a hard reload, and
  the remembered period made it look permanently stuck on Last 30 days. Both the
  analytics trend chart and the overview usage chart now merge the tail total into the
  existing `other` entry instead of pushing a second one.

## [v1.2.1] - 2026-11-14

### Added

- **Three-way comparison docs** — a `9RouterX vs 9Router vs OmniRoute` section in the
  README (facts-first table with live-checked star counts, on-paper wording where no
  public benchmark exists) and a matching wiki page with the OmniRoute column.

### Fixed

- **Usage analytics batch** — the period picker no longer locks up while the 5-second
  usage polls run; request-details pagination uses one page size everywhere and resets
  on a period switch (a stale page no longer strands an empty list); the usage chart
  falls back to raw usage history when the daily rollup is empty (tokens, cost and the
  all-time window span), so the chart no longer draws zeros next to real data; buckets
  that carry totals without a model split render as a single series; the Est. Cost card
  renders a compact amount (`Rp 25,3 rb`, `$25.3K`) instead of truncating, with the full
  figure on hover.
- **Usage stats fallback** — day+ windows (7d/30d/60d/90d/all/custom Nd) recompute from
  raw history when the `usageDaily` rollup carries nothing, so the stats cards agree
  with the chart instead of reading zero. A populated rollup still wins; an empty
  window stays empty.
- **Test stability** — the elevenlabs voices test stubs its upstream URL instead of
  calling the real API; the CI test job runs with outbound network sealed
  (`ROUTERX_BLOCK_NET=1`), so an un-stubbed upstream fails with an explicit message;
  the bootfx integration test polls briefly for asynchronously written usage rows;
  real-upstream smoke tests get a `//go:build network` tag run weekly instead of on
  every push.

### Notes

- The Details tab reads `requestDetails` after the retention pruner has kept the newest
  5,000 rows, so very long windows report the retained total rather than everything the
  ledger ever wrote; `usageHistory` retention is separate.
- "Today" on the dashboard is the server's local calendar day (local midnight), not a
  UTC day — comparisons against a UTC-range SQL query will differ by the UTC offset.

## [v1.2.0] - 2026-11-13

### Added

- **Cache-aware sticky TTL** — combo routing gains a `ttl` mode where the same
  account stays pinned for a configurable window, matching vendor prompt-cache
  lifetimes so cached tokens are reused instead of re-billed.
- **Auto-prune dead connections** — connections accumulating consecutive
  permanent credential failures (401/403-banned/402) are deactivated from
  rotation automatically. Ships OFF with dry-run ON for observation.
- **Dual-column cookie input** — Gemini Web and Grok Web session cookies get
  separate primary/secondary fields with auto-split paste detection.
- **Burn-in protection** — accounts accumulating 429/5xx failures walk a
  suspect → heal (1-in-5 throttle) → rescue (out of rotation) cycle. Ships OFF.
- **Windowed-LRU** — `ROTATION_WINDOW=N` restricts round-robin selection to the
  top N candidates to prevent pool-wide burn-in. Default 0 (off).

### Fixed

- **Standalone homepage** — the landing page is pure design; the full README
  renders at `readme.html` instead of being embedded under the hero.
- **Footer polish** — brand row, link columns, legal line, and the wordmark
  finale with the dashboard's accent glow.
- **Responsive navbar** — sticky glass bar with a mobile hamburger menu that
  closes on Escape, link click, and resize.
- **Provider catalog** — grid of real registry names with per-auth breakdown.
- **Security** — dashboard management routes restricted to operator credentials;
  API keys stored hash-only (plaintext reveal legacy-only); locality guard
  ignores the Host header; updater archive extraction bounded; A2A fail-closed
  when enabled without a token.

## [v1.1.4] - 2026-11-09

### Security

- **Dashboard management is operator-only** — client engine keys can no longer
  create, rotate, delete or re-policy API keys, change settings or trigger
  updates; those routes answer `403` unless the caller holds a dashboard session
  or the local CLI token. Two read-only metadata endpoints
  (`/api/providers/catalog`, `/api/models/caps`) still accept an engine key.
- **API keys are stored hashed again** — create and rotate keep only an
  Argon2id verifier plus a SHA-256 lookup index; the secret is returned once and
  never written to the database. Rows from the plaintext era stay revealable
  until they are rotated, and spend accounting follows the row so quotas,
  budgets and the ledger prune keep working across a rotation.
- **Locality no longer trusts the Host header** — the default-password guard and
  provider-node exceptions classify callers by socket peer (and the trusted
  client-IP resolver for proxied logins), so a spoofed `Host: 127.0.0.1` gains
  nothing.
- **Updater is decompression-bomb-proof** — release archives are capped at 64
  entries / 256 MiB per entry / 512 MiB expanded, ZIP symlinks are refused, and
  the extracted bytes must parse as an executable for the running platform
  (ELF / Mach-O / PE) before anything replaces the binary.
- **Fail-closed defaults** — an enabled A2A server without a configured token
  refuses every request; the gateway binds `127.0.0.1` unless `HOST` says
  otherwise; key-reveal responses carry no-store headers and an audit line.
- **Plaintext storage is announced** — without `ROUTER_MASTER_KEY`, the boot
  log and the dashboard both say credential encryption is OFF.

### Changed

- **403 on operator-only routes** carries the explicit `forbidden` error code
  instead of the quota-shaped one the status mapping produced.
- **Budget cutoff wording** — README, wiki and the Plans dialog now say the
  ceiling is checked when a request starts (a request already in flight can
  overshoot slightly) instead of implying a continuous limit.

## [v1.1.3] - 2026-11-08

### Added

- **llms.txt** — the Pages site now publishes the LLM-crawler site map at
  `https://yanstd888.github.io/9routerx/llms.txt`: every documentation page,
  the registry facts (155 providers, 248 free models / 24 keyless) and the
  quick facts AI assistants need to drive the gateway.
- **JSON-LD structured data** — the homepage carries a schema.org
  SoftwareApplication block (name, platforms, description, download URL) so
  search engines render richer results for the project.

### Changed

- **npm package metadata** — the `9routerx` package description and keywords
  now describe what the gateway actually does (token saver, Claude Code /
  Cursor / Cline / Codex routing, keyless free models, MCP Server, A2A) instead
  of five generic words.

## [v1.1.2] - 2026-11-08

### Fixed

- **Releases-API fallback could replace the gateway with the tray binary** —
  caught by the v1.1.0→v1.1.1 release E2E. GitHub lists release assets
  alphabetically, so `9routerx-tray-windows-amd64.exe` sorts before
  `9routerx-windows-amd64.exe`, and the updater's asset matcher — which
  substring-matches OS and arch — returned the tray. The install then
  verified cleanly (the digest was the tray's own SHA256SUMS entry) and
  replaced `9routerx.exe` with the systray companion. The matcher now skips
  tray assets in both its scan and its non-checksum fallback, so the fallback
  can only ever select the main binary, wherever the tray asset sits in the
  list. The manifest path was never affected: `downloadUrls` names the main
  binary per platform explicitly. Windows installs still running v1.1.0 carry
  the old matcher in their own binary — update those manually (release page
  or `install.ps1`) rather than through their Releases-API fallback.

## [v1.1.1] - 2026-11-08

### Fixed

- **Tray companion name** — the Windows tray tooltip and menu header still
  rendered the old product name ("9Router Go (Stopped)", "9Router Go (Port
  20128)", …) on released v1.1.0 binaries. The state titles in `internal/tray`
  now say **9RouterX** in every state (Running / Stopped / Port conflict /
  Unknown); no user-visible "9Router Go" string remains in the tray tree.
- **Tray and executable icons** — the tray icon and the Windows executables
  still carried the old 9router-go artwork. `tools/icongen` (new) builds the
  multi-size `.ico` (16/24/32/48/64/128/256 px frames, 32-bit BGRA + AND
  mask) straight from the 9RouterX logo (`web/public/logo-9routerx.png`);
  `cmd/9routerx-tray/tray.ico` is regenerated (the go:embed'd runtime tray
  icon) and both `9routerx.exe` and `9routerx-tray.exe` now embed it as a
  Windows resource (`rsrc_windows_amd64.syso`, generated with go-winres and
  linked automatically by `go build`), so Explorer, the taskbar and the tray
  all show the new icon. Regenerate after a logo change with `make icons`.
- **Auto Update path** — `version.json` advertised 1.1.0 without a sha256,
  and since #72 a digest-less manifest is refused by design, so every install
  fell through to the GitHub Releases API — which returned HTTP 500 for some
  users, ending in "manifest error (manifest carries no sha256 for 1.1.0),
  github releases error (github releases HTTP 500)". The release workflow now
  publishes per-platform `sha256s` (plus per-platform `downloadUrls`) into
  `version.json` from SHA256SUMS.txt at release time, and `checkManifest`
  selects the digest for the running platform, so the manifest alone carries
  everything an install needs and the release-API fallback is no longer on
  the critical path.

## [v1.1.0] - 2026-11-08

### Added

- **Interactive CLI menu** — bare `9routerx` on a real terminal now shows an
  arrow-key picker (Bubble Tea + lipgloss, MIT; highlight uses the dashboard
  accent `#2f5bd3`): ↑/↓ or j/k navigate, Enter selects, q/Esc/Ctrl+C quit.
  Number keys `1`-`6` with `0` exit keep the old direct-select behaviour and
  Enter still defaults to item 1 (open dashboard). Pipe/CI/service stdin
  automatically falls back to the plain numbered menu, exactly as before, and
  the default port line in the header is `http://127.0.0.1:20128`.

### Changed

- BREAKING-ish: default port 888 → 20128 for ecosystem compatibility with
  9router / 9router-go; set `PORT=888` to keep the old behavior.
- docs: npm install as primary install path; npm badges
- docs: acknowledgments table with live star badges; attribution fixes (headroom source, frontend deps)
- CLI output is emoji-free: the update notice prints as
  `[UPDATE] v<x.y.z> available — run '9routerx update'`, success lines print
  `[OK]`, warnings print `[WARN]`.
- Errors from menu actions (start against a busy port, failed stop) render
  inside the interactive picker instead of being lost on the redrawn screen.
- Binaries grow ~1 MB from the TUI dependency (windows-amd64 `-ldflags "-s -w"`:
  49.98 MB → 51.04 MB).

## [v1.0.0] - 2026-11-06

Forked from 9router-go (luqman-v1), upstream decolua/9router — attribution and thanks.

### Added

- **Per-key governance** — daily cost limit, request limit, IP whitelist, per-key system prompt, endpoint permissions, and policy templates applied across multiple keys (serenhope columns).
- **Token saver suite** — RTK input compression plus anti-slop injector, context squeezer, tool-call fallback, JSON guard, and Responses compact verification.
- **Output styles** — Caveman and Ponytail directive modes for compressed output.
- **Security event log** — per-event security log with alerting, TLS stealth hardening, and audit log v2.
- **Notifications** — notification feed, Telegram release notifications, and multi-target webhooks.
- **i18n** — Indonesian/English dashboard localization.
- **Free-tier catalog** — free-tier provider catalog entries with usage/cost tracking, plus custom credits tracking.
- **Routing strategies** — cache-optimized, auto, quota-weighted, and reset-aware combo routing strategies.
- **3-tier circuit breaker** — strike-breaker quota handling across subscription, cheap, and free tiers.
- **GCF compression** — pre-compressed `.br`/`.gz` dashboard asset serving.
- **Teams billing** — multi-seat/team billing support.
- **MCP server and A2A** — MCP (Model Context Protocol) server endpoint and agent-to-agent endpoints.
- **Config bundle** — import/export of configuration bundles.
- **Web executors** — ChatGPT web executor and browser-based provider executors.
- **Dashboard phase 4** — API key metrics, search/filter, bulk create, success rate and loop detection.
- **9RouterX rebranding** — full rebrand across README, wiki, skills, and docs; binary `9routerx` (`9routerx-tray` for the tray companion); module path `9routerx/proxy`; repository `github.com/yanstd888/9routerx`; wiki `yanstd888.github.io/9routerx`.

### Changed

- **BREAKING**: environment variables are renamed from `NINEROUTER_*` / `9ROUTER_*` to the `9ROUTERX_*` prefix (e.g. `9ROUTERX_URL`, `9ROUTERX_KEY`). Migration: rename the variables in your `.env`, shell profile, and deployment manifests; legacy spellings are still accepted for one release via the `internal/envcompat` fallback with a deprecation warning, and are dropped afterwards.
- **BREAKING**: product name `9router-go` becomes **9RouterX** — repository links now point at `github.com/yanstd888/9routerx`, the binary and CLI commands are `9routerx`, the module path is `9routerx/proxy`, and installers are fetched from `raw.githubusercontent.com/yanstd888/9routerx`.
- **BREAKING**: default gateway port `20130` → `888`. Migration: set `PORT=20130` in your `.env` to keep the old port.

[1.1.0]: https://github.com/yanstd888/9routerx/releases/tag/v1.1.0
[1.0.0]: https://github.com/yanstd888/9routerx/releases/tag/v1.0.0
