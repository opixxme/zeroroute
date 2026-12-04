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

export type FreeTierRegime = 'recurring-daily' | 'recurring-monthly' | 'recurring-credit' | 'keyless'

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
    notes: 'Cookie-session automation of consumer chat products. No published cap to cite, and automating the consumer UI sits outside provider TOS. ZRouterX ships these executors OFF.',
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
  keyless: 'no key',
}

export const TOS_LABELS: Record<FreeTierTos, string> = {
  ok: 'TOS clear',
  caution: 'read TOS',
  avoid: 'TOS risk',
}
