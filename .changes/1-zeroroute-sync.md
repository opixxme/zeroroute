### ZeroRoute 1.5.91

- Dashboard Recent errors resolves configured provider names and links to provider settings and the latest request detail. Groups cover the newest 100 retained failures within 24 hours. HTTP summaries omit free-form response text. SQLite fixtures cover grouping, case-sensitive links, malformed JSON and index use. Provider naming follows `decolua/9router@e6214d7` (`src/app/api/usage/providers/route.js`).

- Port selected changes through zaiyin/zrouterx@bcb68baa: per-key hourly and daily limits, rolling quotas, monitoring, IP controls, proxy unbinding, model probes, rotation and combo editing. Search keeps original member indices. Admin links to the existing paginated Key Management page.
- Port yanstd888/9routerx#529 settings serialization and #524 NVIDIA TTS error handling. SQLite reserves the write lock before reading settings. Failed synthesis now returns an explicit response, with a default 120-second timeout (`ZROUTERX_NVIDIA_TTS_TIMEOUT` in seconds), 504 for deadline expiry and 499 for cancellation.
- Regression coverage includes a second database handle and local HTTP fixtures for delayed headers, stalled error bodies and cancelled requests. See `docs/ROADMAP-1.5.90.md` for the verification record and deferred changes.
