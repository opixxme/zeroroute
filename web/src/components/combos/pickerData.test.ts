// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import assert from 'node:assert'
import { readFileSync } from 'node:fs'
import { describe, it } from 'node:test'
import { resolve } from 'node:path'
import type { Combo, ProviderConnection, ProviderNode } from '../../api/client'
import { __setProviderCatalogForTest } from '../../lib/providers'
import { parseProviderRegistry } from '../../lib/providers.registry-test'

// The picker resolves catalog groups from PROVIDER_CATALOG, which starts
// empty until the app fetches it. Seed the real registry here (same fixture
// the lib/*.test.ts files use) so this file passes on its own instead of
// only when another test file happened to seed the catalog first.
const root = resolve(import.meta.dirname, '../../../..')
__setProviderCatalogForTest(
  parseProviderRegistry(readFileSync(resolve(root, 'internal/providers/provider_registry.go'), 'utf8')),
)
import {
  isStoppedProbeError,
  removeDeadDraftModels,
  resolveAliveValues,
  resolveFilteredCombos,
  resolveFilteredGroups,
  resolveModelPickerGroups,
  resolveTestSummary,
  resolveVisiblePickerValues,
} from './pickerData'

describe('pickerData', () => {
  it('resolves summary-only provider membership without fabricated accounts', () => {
    const node = { id: 'openai-compatible-local', name: 'Local Relay', type: 'openai-compatible', prefix: 'local' } as ProviderNode
    const groups = resolveModelPickerGroups([{ provider: 'claude' }, { provider: node.id }], [node], {
      customModels: [{ providerAlias: node.id, id: 'local-model', type: 'llm' }],
    })
    assert.ok(groups.find((group) => group.id === 'claude'))
    const local = groups.find((group) => group.id === node.id)
    assert.equal(local?.name, 'Local Relay')
    assert.deepEqual(local?.models.map((model) => model.value), ['local/local-model'])
  })

  it('includes connected providers and no-auth providers regardless of isActive', () => {
    const connections: ProviderConnection[] = [
      {
        id: 'conn-1',
        provider: 'antigravity',
        authType: 'oauth',
        name: 'My Antigravity',
        email: null,
        priority: 1,
        isActive: 1,
        data: '{}',
        createdAt: '',
        updatedAt: '',
      },
      {
        id: 'conn-2',
        provider: 'claude',
        authType: 'oauth',
        name: 'My Claude',
        email: null,
        priority: 1,
        isActive: 0,
        data: '{}',
        createdAt: '',
        updatedAt: '',
      },
    ]

    const groups = resolveModelPickerGroups(connections, [])

    const agGroup = groups.find((g) => g.id === 'antigravity')
    assert.ok(agGroup)
    assert.ok(agGroup.models.length > 0)
    assert.strictEqual(agGroup.models[0].value.startsWith('ag/'), true)

    const ccGroup = groups.find((g) => g.id === 'claude')
    assert.ok(ccGroup)

    const ocGroup = groups.find((g) => g.id === 'opencode')
    assert.ok(ocGroup)
    assert.ok(ocGroup.models.length > 0)
  })

  it('excludes pure media providers and non-llm models from model picker groups', () => {
    const connections: ProviderConnection[] = [
      {
        id: 'c-el',
        provider: 'elevenlabs',
        authType: 'apikey',
        name: null,
        email: null,
        priority: null,
        isActive: 1,
        data: '{}',
        createdAt: '',
        updatedAt: '',
      },
      {
        id: 'c-oai',
        provider: 'openai',
        authType: 'apikey',
        name: null,
        email: null,
        priority: null,
        isActive: 1,
        data: '{}',
        createdAt: '',
        updatedAt: '',
      },
    ]

    const groups = resolveModelPickerGroups(connections, [])
    const elGroup = groups.find((g) => g.id === 'elevenlabs')
    assert.strictEqual(elGroup, undefined)

    const oaiGroup = groups.find((g) => g.id === 'openai')
    assert.ok(oaiGroup)
    assert.ok(oaiGroup.models.some((m) => m.id.includes('gpt')))
    assert.strictEqual(oaiGroup.models.some((m) => m.id === 'dall-e-3'), false)
    assert.strictEqual(oaiGroup.models.some((m) => m.id === 'tts-1'), false)
    assert.strictEqual(oaiGroup.models.some((m) => m.id === 'whisper-1'), false)
    assert.strictEqual(oaiGroup.models.some((m) => m.id === 'text-embedding-3-small'), false)
  })

  it('includes connected compatible nodes with prefix values from aliases', () => {
    const connections: ProviderConnection[] = [
      {
        id: 'conn-node-1',
        provider: 'openai-compatible-chat-abc',
        authType: 'apikey',
        name: 'My Node',
        email: null,
        priority: 1,
        isActive: 1,
        data: '{}',
        createdAt: '',
        updatedAt: '',
        providerSpecificData: { prefix: 'Id' },
      },
    ]
    const nodes = [
      {
        id: 'openai-compatible-chat-abc',
        name: 'Custom OpenAI Node',
        type: 'openai-compatible',
        prefix: 'Id',
      } as unknown as ProviderNode,
    ]

    const groups = resolveModelPickerGroups(connections, nodes, {
      modelAliases: { 'my-alias': 'openai-compatible-chat-abc/gpt-4o' },
      customModels: [
        { providerAlias: 'openai-compatible-chat-abc', id: 'gpt-4o-mini', name: 'gpt-4o-mini', type: 'llm' },
      ],
    })
    const customGroup = groups.find((g) => g.id === 'openai-compatible-chat-abc')
    assert.ok(customGroup)
    assert.strictEqual(customGroup.name, 'Custom OpenAI Node')
    assert.strictEqual(customGroup.models.length, 2)
    assert.strictEqual(customGroup.models[0].value, 'Id/gpt-4o')
    assert.strictEqual(customGroup.models[0].caps.vision, true)
  })

  it('hides unconnected compatible nodes and filters webSearch combos', () => {
    const nodes = [
      {
        id: 'openai-compatible-chat-xyz',
        name: 'Orphan Node',
        type: 'openai-compatible',
        prefix: 'Or',
      } as unknown as ProviderNode,
    ]
    const groups = resolveModelPickerGroups([], nodes, {
      modelAliases: { 'x-alias': 'openai-compatible-chat-xyz/gpt-4o' },
    })
    assert.strictEqual(groups.find((g) => g.id === 'openai-compatible-chat-xyz'), undefined)
    const combos: Combo[] = [
      {
        id: 'c-web',
        name: 'search-combo',
        kind: 'webSearch',
        models: '[]',
        strategy: 'fallback',
        createdAt: '',
        updatedAt: '',
      },
      {
        id: 'c-llm',
        name: 'combo-wombo',
        kind: null,
        models: '[]',
        strategy: 'fallback',
        createdAt: '',
        updatedAt: '',
      },
    ]
    const filtered = resolveFilteredCombos(combos, undefined, '', 'combo')
    assert.strictEqual(filtered.length, 1)
    assert.strictEqual(filtered[0].name, 'combo-wombo')
  })

  // Upstream parity (ModelSelectModal.js 6a1573eb): a local / self-hosted
  // endpoint does not always need a stored API key, so gating the picker on
  // connections hid models the user had already added. A compatible node with
  // registered custom models must be selectable without one; a node with
  // nothing to show must stay hidden.
  it('shows an unconnected compatible node that has custom models', () => {
    const nodes = [
      {
        id: 'openai-compatible-local',
        name: 'Local Relay',
        type: 'openai-compatible',
        prefix: 'Or',
      } as unknown as ProviderNode,
    ]
    const groups = resolveModelPickerGroups([], nodes, {
      customModels: [
        { providerAlias: 'openai-compatible-local', id: 'qwen3-coder', name: 'Qwen3 Coder', type: 'llm' },
      ] as never,
    })
    const group = groups.find((g) => g.id === 'openai-compatible-local')
    assert.ok(group, 'an unconnected compatible node with a custom model must be selectable')
    assert.strictEqual(group.name, 'Local Relay')
    assert.deepStrictEqual(
      group.models.map((m) => m.value),
      ['Or/qwen3-coder'],
    )
  })

  it('still hides an unconnected node with no models of its own', () => {
    const nodes = [
      {
        id: 'openai-compatible-empty',
        name: 'Empty Relay',
        type: 'openai-compatible',
      } as unknown as ProviderNode,
    ]
    const groups = resolveModelPickerGroups([], nodes, {})
    assert.strictEqual(groups.find((g) => g.id === 'openai-compatible-empty'), undefined)
  })

  it('filters combos correctly', () => {
    const combos: Combo[] = [
      {
        id: 'c1',
        name: 'combo-fast',
        kind: null,
        models: JSON.stringify(['ag/gemini-flash']),
        strategy: 'fallback',
        createdAt: '',
        updatedAt: '',
      },
      {
        id: 'c2',
        name: 'combo-smart',
        kind: null,
        models: JSON.stringify(['ag/gemini-pro']),
        strategy: 'fallback',
        createdAt: '',
        updatedAt: '',
      },
    ]

    assert.strictEqual(resolveFilteredCombos(combos, undefined, '', 'combo').length, 2)

    const withoutSelf = resolveFilteredCombos(combos, 'combo-fast', '', 'combo')
    assert.strictEqual(withoutSelf.length, 1)
    assert.strictEqual(withoutSelf[0].name, 'combo-smart')

    const searched = resolveFilteredCombos(combos, undefined, 'smart', 'combo')
    assert.strictEqual(searched.length, 1)
    assert.strictEqual(searched[0].name, 'combo-smart')

    assert.strictEqual(resolveFilteredCombos(combos, undefined, '', 'vision').length, 0)
    assert.strictEqual(resolveFilteredCombos(combos, undefined, '', 'audio').length, 0)
  })

  it('filters groups by search query and capability', () => {
    const groups = resolveModelPickerGroups(
      [
        {
          id: 'conn-1',
          provider: 'antigravity',
          authType: 'oauth',
          name: 'AG',
          email: null,
          priority: 1,
          isActive: 1,
          data: '{}',
          createdAt: '',
          updatedAt: '',
        },
      ],
      []
    )

    const flashGroups = resolveFilteredGroups(groups, 'flash', 'combo')
    assert.ok(flashGroups.length > 0)
    assert.strictEqual(
      flashGroups.every((g) =>
        g.models.every((m) => m.name.toLowerCase().includes('flash') || m.id.toLowerCase().includes('flash'))
      ),
      true
    )

    const visionGroups = resolveFilteredGroups(groups, '', 'vision')
    assert.strictEqual(
      visionGroups.every((g) => g.models.every((m) => m.caps.vision === true)),
      true
    )
  })

  it('marks a model the gateway saw refuse with a 410, and leaves the rest unmarked', () => {
    const groups = resolveModelPickerGroups(
      [
        {
          id: 'conn-ds',
          provider: 'deepseek',
          authType: 'apikey',
          name: null,
          email: null,
          priority: null,
          isActive: 1,
          data: '{}',
          createdAt: '',
          updatedAt: '',
        },
      ],
      [],
      {
        deprecations: {
          // The backend keys every deprecation by a lowercased
          // "<provider>/<model>" (providers.DeprecationKey), so the picker
          // looks that up directly rather than re-normalizing per row.
          'deepseek/deepseek-chat': { status: 'gone', successor: 'deepseek-v4' },
        },
      }
    )

    const dsGroup = groups.find((g) => g.id === 'deepseek')
    assert.ok(dsGroup)
    const chat = dsGroup.models.find((m) => m.id === 'deepseek-chat')
    assert.ok(chat, 'deepseek-chat must still be listed, not hidden')
    assert.strictEqual(chat.deprecated, true)
    assert.strictEqual(
      dsGroup.models.filter((m) => m.id !== 'deepseek-chat').every((m) => !m.deprecated),
      true
    )
  })

  it('filters groups with negation: !gpt excludes gpt models under OpenAI group even when group matches', () => {
    const connections: ProviderConnection[] = [
      {
        id: 'conn-oai',
        provider: 'openai',
        authType: 'apikey',
        name: 'OpenAI',
        email: null,
        priority: 1,
        isActive: 1,
        data: '{}',
        createdAt: '',
        updatedAt: '',
      },
    ]
    const groups = resolveModelPickerGroups(connections, [])
    const oaiGroup = groups.find((g) => g.id === 'openai')
    assert.ok(oaiGroup)
    assert.ok(oaiGroup.models.some((m) => m.id.includes('gpt')))
    assert.ok(oaiGroup.models.some((m) => m.id.includes('o1')))

    // Search !gpt: OpenAI group matches "!gpt" (doesn't contain gpt), but all gpt models should be excluded!
    const filtered = resolveFilteredGroups(groups, '!gpt', 'combo')
    const filteredOai = filtered.find((g) => g.id === 'openai')
    assert.ok(filteredOai, 'OpenAI group should remain because o1 models exist')
    assert.strictEqual(
      filteredOai.models.some((m) => m.id.includes('gpt')),
      false,
      'gpt models must be excluded'
    )
    assert.ok(
      filteredOai.models.some((m) => m.id.includes('o1')),
      'o1 models must remain'
    )
  })

  it('filters combos with negation: !haiku excludes combo-haiku', () => {
    const combos: Combo[] = [
      {
        id: 'c1',
        name: 'combo-sonnet',
        kind: null,
        models: JSON.stringify(['anthropic/claude-3-5-sonnet']),
        strategy: 'fallback',
        createdAt: '',
        updatedAt: '',
      },
      {
        id: 'c2',
        name: 'combo-haiku',
        kind: null,
        models: JSON.stringify(['anthropic/claude-3-5-haiku']),
        strategy: 'fallback',
        createdAt: '',
        updatedAt: '',
      },
    ]

    const filtered = resolveFilteredCombos(combos, undefined, '!haiku', 'combo')
    assert.strictEqual(filtered.length, 1)
    assert.strictEqual(filtered[0].name, 'combo-sonnet')
  })
})

describe('resolveVisiblePickerValues', () => {
  const group = (id: string, values: string[]) => ({
    id,
    name: id,
    models: values.map((value) => ({
      id: value,
      name: value,
      value,
      caps: { vision: false, audioInput: false, reasoning: false },
    })),
  })

  it('lists combo names first, then provider models in display order', () => {
    const values = resolveVisiblePickerValues(
      [{ name: 'combo-a' }, { name: 'combo-b' }],
      [group('openai', ['openai/gpt-4', 'openai/gpt-5']), group('anthropic', ['anthropic/claude-opus'])]
    )
    assert.deepStrictEqual(values, [
      'combo-a',
      'combo-b',
      'openai/gpt-4',
      'openai/gpt-5',
      'anthropic/claude-opus',
    ])
  })

  it('returns an empty list when nothing is visible', () => {
    assert.deepStrictEqual(resolveVisiblePickerValues([], []), [])
    assert.deepStrictEqual(resolveVisiblePickerValues(), [])
  })
})

describe('resolveTestSummary', () => {
  it('counts results of the current run, added or not', () => {
    const results = {
      'openai/gpt-4': { ok: true },
      'openai/gpt-5': { ok: false },
      'anthropic/claude-opus': { ok: true },
    }
    // Every entry is a model probed in this run: the picker run now covers
    // visible models not yet in the combo, not just the added ones.
    assert.deepStrictEqual(resolveTestSummary(results), { alive: 2, total: 3 })
    assert.deepStrictEqual(resolveTestSummary(), { alive: 0, total: 0 })
  })
})

describe('resolveAliveValues', () => {
  it('returns alive models in probe order', () => {
    const results = {
      'openai/gpt-4': { ok: true },
      'openai/gpt-5': { ok: false },
      'anthropic/claude-opus': { ok: true },
    }
    assert.deepStrictEqual(resolveAliveValues(results), [
      'openai/gpt-4',
      'anthropic/claude-opus',
    ])
    assert.deepStrictEqual(resolveAliveValues(), [])
  })
})

describe('removeDeadDraftModels', () => {
  it('drops dead draft entries (both copies of a duplicate) and prunes only their results', () => {
    const models = ['openai/gpt-4', 'openai/gpt-5', 'openai/gpt-5', 'anthropic/claude-opus', 'unprobed/model']
    const results = {
      'openai/gpt-4': { ok: true, latencyMs: 120 },
      'openai/gpt-5': { ok: false, latencyMs: 0, error: 'boom' },
      'anthropic/claude-opus': { ok: true, latencyMs: 90 },
      // Probed in the picker but never added to the draft: stays.
      'picker-only/dead': { ok: false, latencyMs: 0, error: 'boom' },
    }
    const out = removeDeadDraftModels(models, results)
    assert.deepStrictEqual(out.models, ['openai/gpt-4', 'anthropic/claude-opus', 'unprobed/model'])
    assert.strictEqual(out.removed, 2)
    assert.deepStrictEqual(Object.keys(out.results).sort(), [
      'anthropic/claude-opus',
      'openai/gpt-4',
      'picker-only/dead',
    ])
  })

  it('is a no-op when nothing dead is in the draft', () => {
    const models = ['openai/gpt-4']
    const results = { 'openai/gpt-4': { ok: true, latencyMs: 120 } }
    const out = removeDeadDraftModels(models, results)
    assert.deepStrictEqual(out, { models, results, removed: 0 })
    assert.deepStrictEqual(removeDeadDraftModels(), { models: [], results: {}, removed: 0 })
  })
})

describe('isStoppedProbeError', () => {
  const abortError = Object.assign(new Error('The operation was aborted.'), { name: 'AbortError' })

  it('is true only for an AbortError raised while stopping', () => {
    assert.strictEqual(isStoppedProbeError(abortError, true), true)
  })

  it('is false for an AbortError when nothing was stopped (e.g. a probe timeout)', () => {
    assert.strictEqual(isStoppedProbeError(abortError, false), false)
  })

  it('is false for a genuine probe failure even while stopping', () => {
    assert.strictEqual(isStoppedProbeError(new Error('upstream 401'), true), false)
    assert.strictEqual(isStoppedProbeError(new Error('upstream 401'), false), false)
  })

  it('is false for non-errors', () => {
    assert.strictEqual(isStoppedProbeError(null, true), false)
    assert.strictEqual(isStoppedProbeError('AbortError', true), false)
  })
})

describe('catalog sync override', () => {
  const syncedOpencode = {
    opencode: [
      { id: 'big-pickle', kind: 'chat' },
      { id: 'deepseek-v4.1-flash-free', kind: 'chat' },
      { id: 'mimo-v2.6-flash-free', kind: 'chat' },
      // A decision model stays in the snapshot but out of chat lists.
      { id: 'jev-1.13-free', kind: 'decision' },
    ],
  }

  it('replaces the shipped list with the synced one for that provider only', () => {
    const before = resolveModelPickerGroups([], [])
    const ocBefore = before.find((g) => g.id === 'opencode')
    assert.ok(ocBefore)
    assert.ok(ocBefore.models.some((m) => m.value === 'oc/muse-spark-1.2-contributor-free'))

    const after = resolveModelPickerGroups([], [], { syncedModels: syncedOpencode })
    const ocAfter = after.find((g) => g.id === 'opencode')
    assert.ok(ocAfter)
    const ids = ocAfter.models.map((m) => m.value)
    assert.ok(ids.includes('oc/big-pickle'))
    assert.ok(ids.includes('oc/deepseek-v4.1-flash-free'))
    assert.ok(ids.includes('oc/mimo-v2.6-flash-free'))
    assert.ok(!ids.includes('oc/muse-spark-1.2-contributor-free'))
    assert.ok(!ids.includes('oc/muse-spark-1.3-contributor-free'))
    assert.ok(!ids.includes('oc/jev-1.13-free'))
  })

  it('still appends custom models on top of a synced list', () => {
    const after = resolveModelPickerGroups([], [], {
      syncedModels: syncedOpencode,
      // No display name: the picker only shows a custom model alongside a
      // shipped list when its name equals its id (the "Add Model" pattern).
      customModels: [{ providerAlias: 'oc', id: 'hy4-flash-free', type: 'llm' }],
    })
    const oc = after.find((g) => g.id === 'opencode')
    assert.ok(oc)
    const ids = oc.models.map((m) => m.value)
    assert.ok(ids.includes('oc/hy4-flash-free'))
    assert.ok(ids.includes('oc/mimo-v2.6-flash-free'))
  })

  it('keeps other providers on their shipped lists', () => {
    // Claude needs a connection to appear (it is not a noAuth provider).
    const connections: ProviderConnection[] = [
      {
        id: 'c-claude',
        provider: 'claude',
        authType: 'oauth',
        name: 'My Claude',
        email: null,
        priority: 1,
        isActive: 1,
        data: '{}',
        createdAt: '',
        updatedAt: '',
      },
    ]
    const after = resolveModelPickerGroups(connections, [], { syncedModels: syncedOpencode })
    const claude = after.find((g) => g.id === 'claude')
    assert.ok(claude)
    assert.ok(claude.models.length > 0)
    // And the synced provider itself is the only one whose list changed.
    const oc = after.find((g) => g.id === 'opencode')
    assert.ok(oc)
    assert.ok(!oc.models.some((m) => m.value === 'oc/muse-spark-1.2-contributor-free'))
  })
})
