// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
/**
 * The free-tier catalog: what the well-known providers give away, and under
 * which terms, ported from OmniRoute's freeModelCatalog concept.
 *
 * The house rule the catalog inherits: no evidence, no number. Every row
 * carries an `evidence:` comment naming the class the figure came from:
 *   - public-page      — the provider's own published pricing or rate-limit page
 *   - api-public       — a value the provider's API answers with (headers, endpoints)
 *   - console-verified — read off the provider console or this repo's own gating
 * A row whose cap is unpublished carries 0 and says so in its notes; the page
 * renders that as "unpublished" and the headline ignores it.
 *
 * Token figures are ESTIMATES converted from the provider's own published caps
 * at TOKENS_PER_REQUEST_ASSUMPTION below, or the provider's own token-denominated
 * cap where it publishes one. They describe a steady month of full use, not a
 * guarantee; the footer says so and the curation date bounds the claim.
 */

export type FreeTierRegime = 'recurring-daily' | 'recurring-monthly' | 'recurring-credit' | 'recurring-uncapped' | 'keyless'

export type FreeTierTos = 'ok' | 'caution' | 'avoid'

export interface FreeTierRow {
  /** Provider as the dashboard names it. */
  provider: string
  /**
   * Rows that draw from one capacity pool share a poolKey. The headline sums
   * recurring rows pool-deduped: a pool counts once, at its largest member,
   * because stacking two halves of one wallet double-counts the same tokens.
   * Today each row owns its own pool; the field exists so the dedup is already
   * in place when a row is split into conditions.
   */
  poolKey: string
  /**
   * The gateway provider id the tier routes through — the key
   * GET /api/free-tier/live books usage under. Absent for a tier the gateway
   * does not route (the keyless web sessions), which is why those rows never
   * show a live counter.
   */
  providerId?: string
  /** The models the tier covers, as the provider names them. */
  models: string[]
  /** Estimated steady-monthly tokens. 0 = the provider publishes no token cap. */
  monthlyTokens: number
  freeType: FreeTierRegime
  tos: FreeTierTos
  notes: string
}

/** Average tokens per request the estimates assume; stated so it can be argued with. */
export const TOKENS_PER_REQUEST_ASSUMPTION = 4_000

/** The day the figures were last read off their sources. */
export const CATALOG_CURATED_AT = '2026-11-30'

const DAY = 30 // steady-month convention: 30 days of the published daily cap

export const FREE_TIER_CATALOG: FreeTierRow[] = [
  {
    provider: 'Google AI Studio',
    poolKey: 'google-ai-studio',
    providerId: 'gemini',
    models: ['gemini-2.5-flash', 'gemini-2.5-flash-lite'],
    monthlyTokens: 250 * DAY * TOKENS_PER_REQUEST_ASSUMPTION,
    freeType: 'recurring-daily',
    tos: 'ok',
    notes: 'Free tier: 250 req/day on 2.5 Flash (1,000 on Flash-Lite), 10-15 RPM. Per-project per-model caps.',
    // evidence: public-page — ai.google.dev/gemini-api/docs/rate-limits
  },
  {
    provider: 'Groq',
    poolKey: 'groq',
    providerId: 'groq',
    models: ['llama-3.3-70b-versatile', 'llama-3.1-8b-instant'],
    monthlyTokens: 1_000 * DAY * TOKENS_PER_REQUEST_ASSUMPTION,
    freeType: 'recurring-daily',
    tos: 'ok',
    notes: 'Free tier: ~1,000 req/day on 70B-class models, ~14,400 req/day on 8B-class. Prompt/candidate caching included.',
    // evidence: public-page — console.groq.com/docs/rate-limits
  },
  {
    provider: 'Cerebras',
    poolKey: 'cerebras',
    providerId: 'cerebras',
    models: ['llama-3.3-70b', 'qwen-3-32b'],
    monthlyTokens: 1_000_000 * DAY,
    freeType: 'recurring-daily',
    tos: 'ok',
    notes: 'Free tier publishes a token-denominated cap: ~1M tokens/day at 30 RPM / 60k TPM.',
    // evidence: public-page — cerebras.ai inference pricing/rate-limit docs
  },
  {
    provider: 'Mistral La Plateforme',
    poolKey: 'mistral',
    providerId: 'mistral',
    models: ['mistral-small-latest', 'codestral-latest'],
    monthlyTokens: 1_000_000_000,
    freeType: 'recurring-monthly',
    tos: 'caution',
    notes: 'Experiment plan: 1B tokens/month at 4 RPM. Free tier may train on your data unless opted out.',
    // evidence: public-page — docs.mistral.ai deployment types/tier table
  },
  {
    provider: 'OpenRouter :free',
    poolKey: 'openrouter-free',
    providerId: 'openrouter',
    models: ['deepseek/deepseek-r1:free', 'meta-llama/llama-3.3-70b-instruct:free'],
    monthlyTokens: 50 * DAY * TOKENS_PER_REQUEST_ASSUMPTION,
    freeType: 'recurring-daily',
    tos: 'caution',
    notes: '50 req/day below $10 lifetime credits (1,000 req/day once crossed). Publishers of :free variants may train on prompts.',
    // evidence: public-page — openrouter.ai/docs/api-reference/limits
  },
  {
    provider: 'Cloudflare Workers AI',
    poolKey: 'cloudflare-workers-ai',
    providerId: 'cloudflare-ai',
    models: ['llama-3.2-3b', 'flux-1-schnell'],
    monthlyTokens: 80_000 * DAY,
    freeType: 'recurring-daily',
    tos: 'ok',
    notes: '10,000 neurons/day free. Neuron cost varies per model; figure assumes Llama-class text generation (~80k tokens/day equivalent).',
    // evidence: public-page — developers.cloudflare.com/workers-ai/platform/pricing
  },
  {
    provider: 'NVIDIA NIM',
    poolKey: 'nvidia-nim',
    providerId: 'nvidia',
    models: ['open AI catalog at build.nvidia.com'],
    monthlyTokens: 1_000 * TOKENS_PER_REQUEST_ASSUMPTION,
    freeType: 'recurring-credit',
    tos: 'ok',
    notes: '1,000 API credits per personal account (1 credit = 1 call), valid 18 months. One-off, not monthly.',
    // evidence: public-page — build.nvidia.com terms/credits
  },
  {
    provider: 'HuggingFace Inference Providers',
    poolKey: 'hf-inference-providers',
    providerId: 'huggingface',
    models: ['routed to partner providers (Groq, Cerebras, ...)'],
    monthlyTokens: 500_000,
    freeType: 'recurring-credit',
    tos: 'caution',
    notes: 'Free accounts carry a small monthly inference credit (~$0.10); PRO raises it. Routed spend draws the partner pool too.',
    // evidence: public-page — huggingface.co/docs/inference-providers pricing
  },
  {
    provider: 'Together AI',
    poolKey: 'together',
    providerId: 'together',
    models: ['llama-3.3-70b (free variant lineup)'],
    monthlyTokens: 2_000_000,
    freeType: 'recurring-credit',
    tos: 'caution',
    notes: 'Free-variant models at tight RPM plus a signup credit; the free lineup rotates without notice.',
    // evidence: public-page — docs.together.ai free-model rate limits
  },
  {
    provider: 'Z.AI (GLM-4-Flash)',
    poolKey: 'zai-glm-flash',
    providerId: 'glm',
    models: ['glm-4-flash'],
    monthlyTokens: 50_000_000,
    freeType: 'recurring-monthly',
    tos: 'ok',
    notes: 'GLM-4-Flash is free on the open platform, concurrency-limited with no published token cap; estimate assumes a busy single key.',
    // evidence: public-page — open.bigmodel.cn pricing (flash listed free)
  },
  {
    provider: 'Consumer web sessions',
    poolKey: 'consumer-web-sessions',
    models: ['gemini web', 'chatgpt web', 'deepseek web'],
    monthlyTokens: 0,
    freeType: 'keyless',
    tos: 'avoid',
    notes: 'Cookie-session automation of consumer chat products. No published cap to cite, and automating the consumer UI sits outside provider TOS. ZeroRoute ships these executors OFF.',
    // evidence: console-verified — this repo gates web executors behind ENABLE_WEB_EXECUTORS (executor/web_gate.go), off by default
  },
  {
    provider: 'CheapLLM',
    poolKey: 'cheapllm',
    providerId: 'cheapllm',
    models: ['deepseek-v4.1-flash-1017'],
    monthlyTokens: 600000000,
    freeType: 'recurring-daily',
    tos: 'caution',
    notes: 'At least 5,000 input + 1,000 output tokens per rolling hour after beta; reasoning model can queue instead of 429.',
    // evidence: public-page — freellmapi/server/src/providers/index.ts:214-225
  },
  {
    provider: 'PowerTokens',
    poolKey: 'powertokens',
    providerId: 'powertokens',
    models: ['glm-4.7-flash'],
    monthlyTokens: 0,
    freeType: 'recurring-daily',
    tos: 'caution',
    notes: 'Free GLM-4.7-Flash route; keys may be restricted per model (403 token_model_forbidden). No published token cap.',
    // evidence: public-page — freellmapi/server/src/providers/index.ts:197-210
  },
  {
    provider: 'AMD Radeon',
    poolKey: 'radeon',
    providerId: 'radeon',
    models: ['Qwen3.8-Flash-Next', 'DeepSeek-V4-Flash'],
    monthlyTokens: 0,
    freeType: 'recurring-daily',
    tos: 'caution',
    notes: 'Experimental AMD developer gateway; long reasoning up to ten minutes, parallel tool calls rejected. No published token cap.',
    // evidence: public-page — freellmapi/server/src/providers/index.ts:249-257
  },
  {
    provider: 'Pollinations Direct',
    poolKey: 'pollinations-direct',
    providerId: 'pollinations-direct',
    models: ['openai/gpt-oss-120b'],
    monthlyTokens: 96000,
    freeType: 'recurring-daily',
    tos: 'caution',
    notes: 'One pollen per IP per hour on the official gen.pollinations.ai endpoint; separate from the g4f.space proxy lane.',
    // evidence: public-page — freellmapi/server/src/providers/index.ts:395-401
  },
  {
    provider: 'Kios API',
    poolKey: 'kiosapi',
    providerId: 'kiosapi',
    models: ['meta/llama-3.1-8b', 'qwen/qwen3-30b'],
    monthlyTokens: 6000000,
    freeType: 'recurring-daily',
    tos: 'caution',
    notes: '50 shared free requests/day across the catalog.',
    // evidence: public-page — freellmapi/server/src/providers/kiosapi.ts:30
  },
  {
    provider: 'IteraCompute',
    poolKey: 'iteracompute',
    providerId: 'iteracompute',
    models: ['qwen/qwen3.8-27b'],
    monthlyTokens: 30000000,
    freeType: 'recurring-monthly',
    tos: 'caution',
    notes: '30M tokens/month, 160,000 TPM, reset 00:00 UTC on the 1st.',
    // evidence: public-page — freellmapi/server/src/providers/iteracompute.ts:8-10
  },
  {
    provider: 'Silvr',
    poolKey: 'silvr',
    providerId: 'silvr',
    models: [],
    monthlyTokens: 0,
    freeType: 'recurring-daily',
    tos: 'caution',
    notes: '$3.50/day shared across the catalog; no key validation, first completion establishes validity. No published token cap.',
    // evidence: public-page — freellmapi/server/src/providers/silvr.ts:11
  },
  {
    provider: 'Plugsky',
    poolKey: 'plugsky',
    providerId: 'plugsky',
    models: [],
    monthlyTokens: 0,
    freeType: 'recurring-daily',
    tos: 'caution',
    notes: 'Permanent free aliases catalog-managed; /models public. No published token cap.',
    // evidence: public-page — freellmapi/server/src/providers/plugsky.ts:6-12
  },
  {
    provider: 'Outcrawl',
    poolKey: 'outcrawl',
    providerId: 'outcrawl',
    models: [],
    monthlyTokens: 4000000,
    freeType: 'recurring-monthly',
    tos: 'caution',
    notes: '1,000 free search/fetch credits per month, no card.',
    // evidence: public-page — freellmapi/server/src/providers/outcrawl.ts:7-9
  },
  {
    provider: 'Meta Llama API',
    poolKey: 'meta-llama',
    providerId: 'meta-llama',
    models: [],
    monthlyTokens: 0,
    freeType: 'recurring-daily',
    tos: 'caution',
    notes: 'Official Meta Llama API OpenAI-compatible endpoint. No published free-token cap in the source contract.',
    // evidence: public-page — omniroute/open-sse/config/providers/registry/meta-llama/index.ts
  },
  {
    provider: 'FreePI',
    poolKey: 'freepi',
    providerId: 'freepi',
    models: ['particle', 'deepseek-v4.1-flash', 'glm-5.3-flash', 'deepseek-v4-flash'],
    monthlyTokens: 0,
    freeType: 'recurring-credit',
    tos: 'caution',
    notes: 'Ad-supported credits, not a fixed monthly token cap; one stream at a time per account. Verified live 2026-11-30: 3 models flagged free plus the default model.',
    // evidence: public-page — freepi.ai
  },
  {
    provider: 'agnes',
    poolKey: 'agnes',
    providerId: 'agnes',
    models: ['agnes-2.0-flash', 'agnes-2.5-flash', 'agnes-3.0-flash'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'antigravity',
    poolKey: 'antigravity',
    providerId: 'antigravity',
    models: ['claude-opus-4-6-thinking', 'claude-sonnet-4-6', 'gemini-3.1-flash-lite', 'gemini-3.1-pro-low', 'gemini-3.7-flash-high', 'gemini-3.7-flash-low', 'gemini-3.7-flash-medium', 'gemini-pro-agent', 'gpt-oss-120b-medium'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'api-airforce',
    poolKey: 'api-airforce',
    providerId: 'api-airforce',
    models: ['anthropic/claude-3.7-sonnet', 'deepseek/deepseek-v3', 'google/gemini-2.5-flash', 'moonshot/kimi-k2.6', 'qwen/qwen3-32b', 'x-ai/grok-2-1212', 'x-ai/grok-3'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'baidu',
    poolKey: 'baidu',
    providerId: 'baidu',
    models: ['ernie-4.0-8k'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'bazaarlink',
    poolKey: 'bazaarlink',
    providerId: 'bazaarlink',
    models: ['auto:free', 'claude-haiku-4.5', 'claude-opus-4.7', 'claude-sonnet-4.6', 'deepseek-v3.2', 'gemini-3-flash-preview', 'gemini-3.1-flash-lite-preview', 'gemini-3.1-pro-preview', 'gemma-4-26b-a4b-it', 'gemma-4-31b-it', 'glm-5', 'glm-5.1', 'gpt-5.4', 'gpt-5.4-mini', 'gpt-5.4-nano', 'gpt-5.5', 'grok-4.20', 'grok-4.3', 'kimi-k2.5', 'kimi-k2.6', 'llama-3.3-70b-instruct', 'llama-4-maverick', 'llama-4-scout', 'mimo-v2.5', 'mimo-v2.5-pro', 'minimax-m2.5', 'minimax-m2.7', 'mistral-large-2512', 'mistral-medium-3.1', 'mistral-small-2603', 'nemotron-3-super-120b-a12b', 'qwen3.6-plus'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'blackbox',
    poolKey: 'blackbox',
    providerId: 'blackbox',
    models: ['blackboxai', 'blackboxai-pro', 'claude-sonnet-4', 'deepseek-v3', 'gemini-2.5-flash', 'gpt-4o'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'bluesminds',
    poolKey: 'bluesminds',
    providerId: 'bluesminds',
    models: ['claude-haiku-4-5', 'claude-opus-4-5', 'claude-sonnet-4-5', 'deepseek-chat', 'deepseek-reasoner', 'gemini-2.0-flash', 'gemini-2.0-flash-exp', 'gemini-2.5-pro', 'glm-4-flash', 'glm-4.7', 'gpt-4.1', 'gpt-4.1-mini', 'gpt-4.1-nano', 'gpt-4o', 'gpt-4o-mini', 'grok-3', 'kimi-k2', 'kimi-k2-thinking', 'minimax-m2.5', 'qwen-max', 'qwen-plus', 'qwen-turbo'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'cohere',
    poolKey: 'cohere',
    providerId: 'cohere',
    models: ['command-a-03-2025', 'command-a-reasoning-08-2025', 'command-a-vision-07-2025', 'command-r-08-2024', 'command-r-plus-08-2024', 'command-r7b-12-2024'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'deepseek',
    poolKey: 'deepseek',
    providerId: 'deepseek',
    models: ['deepseek-v4-flash', 'deepseek-v4-pro'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'fireworks',
    poolKey: 'fireworks',
    providerId: 'fireworks',
    models: ['deepseek-v4-flash', 'deepseek-v4-pro', 'glm-5p1', 'gpt-oss-120b', 'gpt-oss-20b', 'kimi-k2p5', 'kimi-k2p6', 'minimax-m2p5', 'minimax-m2p7', 'qwen3p6-plus'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'fish-audio',
    poolKey: 'fish-audio',
    providerId: 'fish-audio',
    models: ['s2.1-pro-free'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'glm-cn',
    poolKey: 'glm-cn',
    providerId: 'glm-cn',
    models: ['glm-4-flash', 'glm-4.5-flash', 'glm-4.7-flash', 'glm-signup-bonus'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'hyperbolic',
    poolKey: 'hyperbolic',
    providerId: 'hyperbolic',
    models: ['NousResearch/Hermes-3-Llama-3.1-70B', 'Qwen/QwQ-32B', 'Qwen/Qwen2.5-72B-Instruct', 'Qwen/Qwen2.5-Coder-32B-Instruct', 'deepseek-ai/DeepSeek-R1', 'deepseek-ai/DeepSeek-V3', 'meta-llama/Llama-3.2-3B-Instruct', 'meta-llama/Llama-3.3-70B-Instruct'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'kilo-gateway',
    poolKey: 'kilo-gateway',
    providerId: 'kilo-gateway',
    models: ['cohere/north-mini-code:free', 'kilo-auto/free', 'kwaipilot/kat-coder-pro-v2.5:free', 'nvidia/nemotron-3-nano-omni-30b-a3b-reasoning:free', 'nvidia/nemotron-3-super-120b-a12b:free', 'nvidia/nemotron-3-ultra-550b-a55b:free', 'nvidia/nemotron-3.5-content-safety:free', 'openrouter/free', 'poolside/laguna-m.1:free', 'poolside/laguna-xs-2.1:free', 'stepfun/step-3.7-flash:free', 'tencent/hy3:free'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'kiro',
    poolKey: 'kiro',
    providerId: 'kiro',
    models: ['claude-haiku-4.5', 'claude-sonnet-4.5', 'deepseek-3.2', 'glm-5', 'minimax-m2.1', 'minimax-m2.5', 'qwen3-coder-next'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'llm7',
    poolKey: 'llm7',
    providerId: 'llm7',
    models: ['deepseek-r1-0528', 'gpt-4.1-nano-2025-04-14', 'gpt-4o-mini-2024-07-18', 'qwen2.5-coder-32b-instruct'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'morph',
    poolKey: 'morph',
    providerId: 'morph',
    models: ['morph-v3-fast', 'morph-v3-large'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'nebius',
    poolKey: 'nebius',
    providerId: 'nebius',
    models: ['meta-llama/Llama-3.3-70B-Instruct'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'nous',
    poolKey: 'nous',
    providerId: 'nous',
    models: ['meituan/longcat-2.0:free', 'meituan/longcat-2.5-preview:free', 'poolside/laguna-s-2.1:free', 'poolside/laguna-xs-2.1:free', 'stepfun/step-3.7-flash:free', 'stepfun/step-5-preview:free', 'upstage/solar-mini4:free'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'ollama',
    poolKey: 'ollama',
    providerId: 'ollama',
    models: ['deepseek-v4-flash', 'deepseek-v4-pro', 'gemma4:31b', 'glm-5.1', 'kimi-k2.6', 'minimax-m2.7', 'nemotron-3-super', 'qwen3.5:397b'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'opencode',
    poolKey: 'opencode',
    providerId: 'opencode',
    models: ['big-pickle', 'exo-free', 'fledge-alpha-free', 'flint-40b-free', 'hy4-flash-free', 'iceman-free', 'inkling-2-small-free', 'ling-3.0-flash-fin-free', 'longcat-2.5-free', 'mimo-v2.5-free', 'mimo-v2.6-flash-free', 'muse-spark-1.2-contributor-free', 'muse-spark-1.3-contributor-free', 'nemotron-3-ultra-free', 'nemotron-3.5-lightning-free', 'space-bunny-free', 'tidepool-alpha-free'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'opencode-zen',
    poolKey: 'opencode-zen',
    providerId: 'opencode-zen',
    models: ['beam-free', 'big-pickle', 'deepseek-v4-flash-free', 'deepseek-v4.1-flash-free', 'glm-5.3-flash-free', 'jev-1.13-free', 'ling-3.0-flash-fin-free', 'longcat-2.5-preview-free', 'mimo-v2.5-free', 'mimo-v2.6-flash-free', 'minimax-m3.1-flash-free', 'muse-spark-1.2-contributor-free', 'muse-spark-1.3-contributor-free', 'nemotron-3-ultra-free', 'nemotron-3.5-lightning-free', 'nemotron-3.5-super-vl-free'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'qoder',
    poolKey: 'qoder',
    providerId: 'qoder',
    models: ['deepseek-v4-flash', 'deepseek-v4-pro', 'glm-5.2', 'kimi-k2.7-code', 'kimi-k3', 'minimax-m3', 'qwen3.7-max', 'qwen3.7-plus', 'qwen3.8-max-preview'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'sambanova',
    poolKey: 'sambanova',
    providerId: 'sambanova',
    models: ['DeepSeek-V3.1', 'DeepSeek-V3.2', 'Meta-Llama-3.3-70B-Instruct', 'gemma-4-31B-it', 'gpt-oss-120b'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'sensenova',
    poolKey: 'sensenova',
    providerId: 'sensenova',
    models: ['sensechat'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'tencent',
    poolKey: 'tencent',
    providerId: 'tencent',
    models: ['hunyuan-pro'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'tokenharbor',
    poolKey: 'tokenharbor',
    providerId: 'tokenharbor',
    models: ['deepseek-v4.1-flash:free', 'mimo-v2.6-flash:free'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
  {
    provider: 'tokenrouter',
    poolKey: 'tokenrouter',
    providerId: 'tokenrouter',
    models: ['moonshotai/kimi-k3-free', 'z-ai/glm-5.3-free'],
    monthlyTokens: 0,
    freeType: 'recurring-uncapped',
    tos: 'caution',
    notes: 'Source-backed free model rows; quota unpublished.',
    // evidence: source-catalog — internal/providers/freemodels.go
  },
]

/**
 * The headline figure: the token sum a steady month of full use could reach.
 * Only recurring regimes count (a credit is one-off, a keyless session has no
 * citable cap), and pools count once at their largest member.
 */
export function combinedSteadyMonthlyTokens(rows: FreeTierRow[] = FREE_TIER_CATALOG): number {
  const byPool = new Map<string, number>()
  for (const row of rows) {
    if (row.freeType !== 'recurring-daily' && row.freeType !== 'recurring-monthly') continue
    const current = byPool.get(row.poolKey) ?? 0
    byPool.set(row.poolKey, Math.max(current, row.monthlyTokens))
  }
  let total = 0
  for (const value of byPool.values()) total += value
  return total
}

/** "1.2B", "340M", "800K" — the same shape the usage charts print. */
export function formatTokenEstimate(n: number): string {
  if (n >= 1e9) return `${(n / 1e9).toFixed(1)}B`
  if (n >= 1e6) return `${(n / 1e6).toFixed(1)}M`
  if (n >= 1e3) return `${(n / 1e3).toFixed(1)}K`
  return String(n)
}

export const REGIME_LABELS: Record<FreeTierRegime, string> = {
  'recurring-daily': 'daily reset',
  'recurring-monthly': 'monthly reset',
  'recurring-credit': 'one-off credit',
  'recurring-uncapped': 'uncapped rate-limited',
  keyless: 'no key',
}

export const TOS_LABELS: Record<FreeTierTos, string> = {
  ok: 'TOS clear',
  caution: 'read TOS',
  avoid: 'TOS risk',
}
