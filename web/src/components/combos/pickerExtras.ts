// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { parseCustomModelsResponse, parseDisabledModelsMap, type CustomModelEntry } from '../../lib/customModels'
import type { SyncedModelEntry, SyncedModelSnapshot } from '../../api/client'

export interface PickerExtrasSource {
  getModelAliases: (signal?: AbortSignal) => Promise<{ aliases?: Record<string, string> } | null>
  getCustomModels: (signal?: AbortSignal) => Promise<unknown>
  getDisabledModels: (signal?: AbortSignal) => Promise<unknown>
  getModelDeprecations: (provider?: string, signal?: AbortSignal) => Promise<{ deprecations?: Record<string, unknown> } | null>
  getSyncedModels: (provider?: string, signal?: AbortSignal) => Promise<{ synced?: Record<string, SyncedModelSnapshot> } | null>
}

export interface ResolvedPickerExtras {
  modelAliases: Record<string, string>
  customModels: CustomModelEntry[]
  disabledModels: Record<string, string[]>
  /** Models the gateway saw refuse with a 410, keyed "<provider>/<model>". */
  deprecations: Record<string, unknown>
  /** Stored catalog syncs, keyed by canonical provider id. */
  syncedModels: Record<string, SyncedModelEntry[]>
}

export const EMPTY_PICKER_EXTRAS: ResolvedPickerExtras = {
  modelAliases: {},
  customModels: [],
  disabledModels: {},
  deprecations: {},
  syncedModels: {},
}

/** Tolerates a missing or malformed sync payload: a provider with no sync simply has no entry. */
export function parseSyncedModels(res: unknown): Record<string, SyncedModelEntry[]> {
  const out: Record<string, SyncedModelEntry[]> = {}
  const synced = (res as { synced?: unknown } | null)?.synced
  if (!synced || typeof synced !== 'object') return out
  for (const [provider, snap] of Object.entries(synced as Record<string, unknown>)) {
    const models = (snap as { models?: unknown })?.models
    if (!Array.isArray(models)) continue
    const entries: SyncedModelEntry[] = []
    for (const m of models) {
      if (m && typeof m === 'object' && typeof (m as { id?: unknown }).id === 'string') {
        entries.push(m as SyncedModelEntry)
      }
    }
    if (entries.length > 0) out[provider] = entries
  }
  return out
}

/**
 * Fetch the model-metadata endpoints in one batch and hand back one
 * object, so the picker can publish it in a single state write.
 *
 * The modal used to chain three independent `.then()` callbacks, each writing
 * its own `$state`. Every settle re-ran `resolveModelPickerGroups` and
 * re-rendered the whole pill list — three full passes per open even when the
 * payload had not changed, which is most of the cost behind issue #61.
 *
 * Each endpoint catches on its own: one failing request must not discard the
 * two that succeeded.
 */
export async function loadPickerExtras(source: PickerExtrasSource, signal?: AbortSignal): Promise<ResolvedPickerExtras> {
  const [aliasRes, customRes, disabledRes, deprecationRes, syncedRes] = await Promise.all([
    source.getModelAliases(signal).catch(() => null),
    source.getCustomModels(signal).catch(() => null),
    source.getDisabledModels(signal).catch(() => null),
    source.getModelDeprecations(undefined, signal).catch(() => null),
    source.getSyncedModels(undefined, signal).catch(() => null),
  ])

  return {
    modelAliases: aliasRes?.aliases || {},
    customModels: parseCustomModelsResponse(customRes),
    disabledModels: parseDisabledModelsMap(disabledRes),
    deprecations: deprecationRes?.deprecations || {},
    syncedModels: parseSyncedModels(syncedRes),
  }
}