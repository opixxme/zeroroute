# Changelog

All notable changes to **9RouterX** are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Release history up to the fork point is archived in the upstream repo's
[CHANGELOG.md](https://github.com/luqman-v1/9router-go/blob/main/CHANGELOG.md).

## [Unreleased]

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
