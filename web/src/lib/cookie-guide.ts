// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
// Paste-format guide for every cookie-auth provider.
//
// Port of the reference table in serenhope/9router
// `src/shared/constants/cookieGuide.js` (GUIDE + DEFAULTS + STEPS +
// getCookieGuide). The reference keys providers by short id; ZRouterX keys
// them by its own provider id instead, so the short id each entry came from
// is recorded in the comment above it:
//
//   cg       -> chatgpt-web
//   dsw      -> deepseek-web
//   gweb     -> gemini-web
//   gw       -> grok-web
//   mu       -> muse-web
//   pw       -> perplexity-web
//   uc       -> uc-web
//   arena    -> arena-ai
//   cw       -> claude-web
//   cpw      -> copilot-web
//   kweb     -> kimi-web
//   notionw  -> notion-web
//   ybw      -> yuanbao-web
//   zw       -> zai-web
//
// kind:
//   "cookie"  - one `name=value` pair (the named cookie)
//   "value"   - the bare value only; the executor wraps it into the cookie name
//   "header"  - the whole `a=1; b=2; …` Cookie header of the site
//   "storage" - a token read from Local Storage, pasted bare
//
// The guide is data only: it never reads the catalog, so looking up a
// provider the catalog does not serve (chatgpt-web, kimi-web — see
// REGISTRY_LESS_COOKIE_GUIDE_IDS) returns its entry instead of crashing.
// The Add Connection modal shows the panel only for providers it already
// treats as cookie providers; when the catalog gains one of the
// registry-less ids, its panel appears with no code change here.

export type CookieGuideKind = 'cookie' | 'value' | 'header' | 'storage'

export const COOKIE_GUIDE_KINDS: readonly CookieGuideKind[] = ['cookie', 'value', 'header', 'storage']

/** One resolved guide entry, ready to render. */
export interface CookieGuide {
  /** ZRouterX provider id. */
  id: string
  /** Site the credential is copied from. */
  site: string
  kind: CookieGuideKind
  /** Cookie / key names the executor requires. */
  required: string[]
  /** Cookie / key names that help but are not required. */
  optional?: string[]
  /** Paste template, e.g. `name=<value>` or `a=1; b=2; …`. */
  format: string
  /** DevTools steps, in order. */
  steps: string[]
  /** Per-provider traps. */
  notes?: string[]
  /** Where a storage-kind value lives (always "Local Storage" today). */
  storage?: string
}

interface CookieGuideEntry {
  site: string
  kind: CookieGuideKind
  required: string[]
  optional?: string[]
  format?: string
  steps?: string[]
  notes?: string[]
  storage?: string
}

const GUIDES: Record<string, CookieGuideEntry> = {
  // serenhope short id: cg
  'chatgpt-web': {
    site: 'chatgpt.com',
    kind: 'cookie',
    required: ['__Secure-next-auth.session-token'],
    optional: ['__cf_bm', 'cf_clearance', '_puid', 'oai-client-auth-session'],
    notes: [
      'Large sessions are chunked: copy __Secure-next-auth.session-token.0 and .1 (and .2) as separate pairs — the executor joins them.',
      'A full Playwright storage-state JSON is also accepted instead of a cookie; so is the bare session-token JWT value.',
    ],
  },
  // serenhope short id: dsw
  'deepseek-web': {
    site: 'chat.deepseek.com',
    kind: 'storage',
    required: ['userToken'],
    storage: 'Local Storage',
    notes: ['Paste the value only — no name=, no quotes. Email login and Google login both write userToken.'],
  },
  // serenhope short id: gweb — the only entry with explicit steps in the
  // reference; the rest use the per-kind generated steps below.
  'gemini-web': {
    site: 'gemini.google.com',
    kind: 'cookie',
    required: ['__Secure-1PSID'],
    optional: ['__Secure-1PSIDTS'],
    format: '__Secure-1PSID=<value>; __Secure-1PSIDTS=<value>',
    steps: [
      'Open gemini.google.com and sign in.',
      'Press F12 → Application (Chrome/Edge) or Storage (Firefox) → Cookies → gemini.google.com.',
      'Copy the Value of “__Secure-1PSID” (required) and “__Secure-1PSIDTS” (optional, keeps the session alive).',
      'In the Gemini form paste the values into the two fields; in the generic cookie field paste them as name=value pairs joined with “; ”.',
    ],
    notes: [
      '__Secure-1PSID alone authenticates; __Secure-1PSIDTS only keeps the session alive when Google rotates it.',
      'Export from Firefox if possible: Chrome binds the session to the device, so a Chrome-exported cookie often dies within ~30 minutes.',
      'A bare PSID value still authenticates — the executor wraps it into the cookie name.',
    ],
  },
  // serenhope short id: gw
  'grok-web': {
    site: 'grok.com',
    kind: 'header',
    required: ['sso'],
    optional: ['cf_clearance'],
    notes: ['cf_clearance is required for image / video generation; plain chat works with sso alone.', 'Paste the entire Cookie header, not one value.'],
  },
  // serenhope short id: mu
  'muse-web': {
    site: 'muse.ai',
    kind: 'header',
    required: ['hatch_sess', 'hatch_gw', 'hatch_vml', 'hatch_native_auth_device'],
    notes: ['hatch_sess is the only long-lived cookie — hatch_gw / hatch_vml rotate, so copy the jar fresh from a logged-in tab.'],
  },
  // serenhope short id: pw
  'perplexity-web': {
    site: 'perplexity.ai',
    kind: 'value',
    required: ['__Secure-next-auth.session-token'],
    notes: [
      'Paste the cookie value only — the executor prepends __Secure-next-auth.session-token= for you.',
      'If the cookie is split, paste the .0 / .1 chunks joined with nothing (no separators).',
      'Pro/Max plans only.',
    ],
  },
  // serenhope short id: uc
  'uc-web': {
    site: 'uncensored.com',
    kind: 'header',
    required: ['__client'],
    notes: ['The __client cookie must be inside the header or the request is rejected.', 'Image + video are unmetered on the web plan.'],
  },
  // serenhope short id: arena
  'arena-ai': {
    site: 'arena.ai',
    kind: 'value',
    required: ['evaluation_session'],
    notes: ['Paste the bare token, or evaluation_session=<token>. Both are accepted; the executor also sets agentic_session from it.'],
  },
  // serenhope short id: cw
  'claude-web': {
    site: 'claude.ai',
    kind: 'cookie',
    required: ['sessionKey'],
    notes: [
      'Paste the whole pair exactly as `sessionKey=<value>` — the registry hint sends the cookie header verbatim.',
      'Cloudflare may add cf_clearance; it is not required for API calls.',
    ],
  },
  // serenhope short id: cpw
  'copilot-web': {
    site: 'copilot.microsoft.com',
    kind: 'cookie',
    required: ['_U'],
    notes: [
      '_U is the only cookie needed. Paste it as `_U=<value>` — the transport forwards the Cookie header verbatim.',
      'Omni/tone settings live server-side; the same cookie works for every Copilot web model.',
    ],
  },
  // serenhope short id: kweb
  'kimi-web': {
    site: 'www.kimi.ai',
    kind: 'storage',
    required: ['access_token'],
    storage: 'Local Storage',
    notes: ['Paste the value only. The token is long-lived but dies on logout — re-copy after signing out.'],
  },
  // serenhope short id: notionw
  'notion-web': {
    site: 'www.notion.so',
    kind: 'cookie',
    required: ['token_v2'],
    notes: ['Token v2 is workspace-scoped: copy it from the workspace you want the connection to use.'],
  },
  // serenhope short id: ybw
  'yuanbao-web': {
    site: 'yuanbao.tencent.com',
    kind: 'header',
    required: ['hy_user', 'hy_token'],
    optional: ['hy_source'],
    notes: ['Paste the whole Cookie header — the login pair (hy_user / hy_token) must be present.'],
  },
  // serenhope short id: zw
  'zai-web': {
    site: 'chat.z.ai',
    kind: 'storage',
    required: ['token'],
    storage: 'Local Storage',
    notes: ['Paste the raw token value; the executor sends it as a Bearer token.'],
  },
}

/** Every provider id this guide covers. */
export const COOKIE_GUIDE_IDS: string[] = Object.keys(GUIDES)

/**
 * Guide ids with a ProviderRegistry entry (internal/providers/
 * provider_registry.go), so the dashboard catalog can serve them.
 */
export const REGISTRY_COOKIE_GUIDE_IDS: string[] = [
  'deepseek-web',
  'gemini-web',
  'grok-web',
  'muse-web',
  'perplexity-web',
  'uc-web',
  'arena-ai',
  'claude-web',
  'copilot-web',
  'notion-web',
  'yuanbao-web',
  'zai-web',
]

/**
 * Guide ids with NO ProviderRegistry entry — the guide still covers them,
 * and looking one up must never crash the modal:
 * - chatgpt-web: only in KnownProviders (internal/providers/providers.go)
 *   plus the `cweb` alias (internal/providers/aliases.go).
 * - kimi-web: a wire-compat alias to `kimi` (internal/providers/aliases.go),
 *   not a provider of its own.
 */
export const REGISTRY_LESS_COOKIE_GUIDE_IDS: string[] = ['chatgpt-web', 'kimi-web']

function defaultFormat(entry: CookieGuideEntry): string {
  switch (entry.kind) {
    case 'cookie':
      return `${entry.required[0]}=<value>`
    case 'value':
      return '<value> only'
    case 'header':
      return 'a=1; b=2; …'
    case 'storage':
      return '<value> only'
  }
}

function defaultSteps(entry: CookieGuideEntry): string[] {
  const names = entry.required.map((n) => `“${n}”`).join(' / ')
  switch (entry.kind) {
    case 'cookie':
      return [
        `Open ${entry.site} and sign in.`,
        'Press F12 → Application (Chrome/Edge) or Storage (Firefox) → Cookies.',
        `Find ${names} and copy its Value.`,
        `Paste as ${entry.required[0]}=<value>.`,
      ]
    case 'value':
      return [
        `Open ${entry.site} and sign in.`,
        'Press F12 → Application (Chrome/Edge) or Storage (Firefox) → Cookies.',
        `Copy the Value of “${entry.required[0]}”.`,
        'Paste the value only — no name=, no quotes.',
      ]
    case 'storage':
      return [
        `Open ${entry.site} and sign in.`,
        `Press F12 → Application (Chrome/Edge) or Storage (Firefox) → ${entry.storage || 'Local Storage'}.`,
        `Copy the Value of the “${entry.required[0]}” key.`,
        'Paste the value only — no quotes, no JSON wrapper.',
      ]
    case 'header':
      return [
        `Open ${entry.site} and sign in.`,
        'Press F12 → Network, then reload the page.',
        'Click any request to the site → Headers → Request Headers → Cookie.',
        'Copy the entire line (every a=1; b=2 pair) and paste it here.',
      ]
  }
}

/**
 * The paste-format guide for one provider, with format and steps resolved.
 * Returns undefined for an unknown id — the caller hides the panel rather
 * than rendering a generic guess.
 */
export function getCookieGuide(providerId: string): CookieGuide | undefined {
  const entry = GUIDES[providerId]
  if (!entry) return undefined
  return {
    id: providerId,
    site: entry.site,
    kind: entry.kind,
    required: [...entry.required],
    ...(entry.optional ? { optional: [...entry.optional] } : {}),
    format: entry.format ?? defaultFormat(entry),
    steps: entry.steps ? [...entry.steps] : defaultSteps(entry),
    ...(entry.notes ? { notes: [...entry.notes] } : {}),
    ...(entry.storage ? { storage: entry.storage } : {}),
  }
}
