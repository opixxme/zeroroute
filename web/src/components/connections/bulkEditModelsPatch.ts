// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
// Pure builders for the "Edit N models" bulk dialog (PATCH
// /api/models/custom/bulk). Kept out of the Svelte component so `bun test`
// can drive them: a blank field means "leave unchanged", an explicit 0
// clears a multiplier, and a non-number is a form error, not a 400 from the
// server after the operator already pressed Apply.
import type { CustomModelBulkPatch } from '../../api/client'

export interface BulkModelForm {
  ownedBy: string
  contextWindow: string
  inputMultiplier: string
  outputMultiplier: string
  targetModel: string
}

function parseNonNegative(raw: string, field: string, integer: boolean): { value?: number; error?: string } {
  const trimmed = raw.trim()
  if (trimmed === '') return {}
  const n = Number(trimmed)
  if (!Number.isFinite(n) || n < 0 || (integer && !Number.isInteger(n))) {
    return { error: `${field} must be a number of 0 or more` }
  }
  return { value: n }
}

/** Builds the shared patch from the dialog's string fields. Blank = omit. */
export function buildCustomModelBulkPatch(form: BulkModelForm): {
  patch: CustomModelBulkPatch
  error?: string
} {
  const patch: CustomModelBulkPatch = {}
  const ownedBy = form.ownedBy.trim()
  if (ownedBy !== '') patch.ownedBy = ownedBy
  const targetModel = form.targetModel.trim()
  if (targetModel !== '') patch.targetModel = targetModel
  const contextWindow = parseNonNegative(form.contextWindow, 'Context window', true)
  if (contextWindow.error) return { patch, error: contextWindow.error }
  if (contextWindow.value !== undefined) patch.contextWindow = contextWindow.value
  const input = parseNonNegative(form.inputMultiplier, 'Input multiplier', false)
  if (input.error) return { patch, error: input.error }
  if (input.value !== undefined) patch.inputMultiplier = input.value
  const output = parseNonNegative(form.outputMultiplier, 'Output multiplier', false)
  if (output.error) return { patch, error: output.error }
  if (output.value !== undefined) patch.outputMultiplier = output.value
  return { patch }
}

/**
 * Builds the renames map (old kv key -> new bare id) from the dialog's
 * per-model name fields. A field left at the current id is no rename; an
 * invalid id is a form error naming the model.
 */
export function buildCustomModelRenames(
  selected: Array<{ key: string; id: string }>,
  newIds: Record<string, string>,
): { renames: Record<string, string>; error?: string } {
  const renames: Record<string, string> = {}
  const seen = new Set<string>()
  for (const model of selected) {
    const next = (newIds[model.key] ?? model.id).trim()
    if (next === model.id) continue
    if (!/^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}(\/[a-zA-Z0-9][a-zA-Z0-9._-]{0,63})*$/.test(next)) {
      return { renames, error: `"${next}" is not a valid model name` }
    }
    const lower = next.toLowerCase()
    if (seen.has(lower)) {
      return { renames, error: `Two models cannot both be named "${next}"` }
    }
    seen.add(lower)
    renames[model.key] = next
  }
  return { renames }
}
