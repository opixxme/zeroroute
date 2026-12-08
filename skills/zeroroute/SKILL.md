---
name: zeroroute
description: Entry point for ZeroRoute — local/remote AI gateway with OpenAI-compatible REST for chat, image, TTS, embeddings, web search, web fetch. Use when the user mentions ZeroRoute, ZROUTERX_URL, or wants AI without writing provider boilerplate. This skill covers setup + indexes capability skills; fetch the relevant capability SKILL.md from the URLs below when needed.
---

# ZeroRoute

Local/remote AI gateway exposing OpenAI-compatible REST. One key, many providers, auto-fallback.

## Setup

```bash
export ZROUTERX_URL="http://localhost:20128"      # or VPS / tunnel URL
export ZROUTERX_KEY="sk-..."                      # from Dashboard → Keys (only if requireApiKey=true)
```

All requests: `${ZROUTERX_URL}/v1/...` with header `Authorization: Bearer ${ZROUTERX_KEY}` (omit if auth disabled).

Verify: `curl $ZROUTERX_URL/api/health` → `{"ok":true}`

## Discover models

```bash
curl $ZROUTERX_URL/v1/models                  # chat/LLM (default)
curl $ZROUTERX_URL/v1/models/image            # image-gen
curl $ZROUTERX_URL/v1/models/tts              # text-to-speech
curl $ZROUTERX_URL/v1/models/embedding        # embeddings
curl $ZROUTERX_URL/v1/models/web              # web search + fetch (entries have `kind` field)
curl $ZROUTERX_URL/v1/models/stt              # speech-to-text
curl $ZROUTERX_URL/v1/models/image-to-text    # vision
```

Use `data[].id` as `model` field in requests. Combos appear with `owned_by:"combo"`.

Response shape:
```json
{ "object": "list", "data": [
  { "id": "openai/gpt-5", "object": "model", "owned_by": "openai", "created": 1735000000 },
  { "id": "tavily/search", "object": "model", "kind": "webSearch", "owned_by": "tavily", "created": 1735000000 }
]}
```

## Capability skills

When the user needs a specific capability, fetch that skill's `SKILL.md` from its raw URL:

| Capability | Raw URL |
|---|---|
| Chat / code-gen | https://raw.githubusercontent.com/opixxme/zeroroute/refs/heads/main/skills/zeroroute-chat/SKILL.md |
| Image generation | https://raw.githubusercontent.com/opixxme/zeroroute/refs/heads/main/skills/zeroroute-image/SKILL.md |
| Text-to-speech | https://raw.githubusercontent.com/opixxme/zeroroute/refs/heads/main/skills/zeroroute-tts/SKILL.md |
| Speech-to-text | https://raw.githubusercontent.com/opixxme/zeroroute/refs/heads/main/skills/zeroroute-stt/SKILL.md |
| Embeddings | https://raw.githubusercontent.com/opixxme/zeroroute/refs/heads/main/skills/zeroroute-embeddings/SKILL.md |
| Web search | https://raw.githubusercontent.com/opixxme/zeroroute/refs/heads/main/skills/zeroroute-web-search/SKILL.md |
| Web fetch (URL → markdown) | https://raw.githubusercontent.com/opixxme/zeroroute/refs/heads/main/skills/zeroroute-web-fetch/SKILL.md |

## Errors

- 401 → set/refresh `ZROUTERX_KEY` (Dashboard → Keys)
- 400 `Invalid model format` → check `model` exists in `/v1/models/<kind>`
- 503 `All accounts unavailable` → wait `retry-after` or add another provider account
