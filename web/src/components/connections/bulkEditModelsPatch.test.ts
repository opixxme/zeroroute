// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { test, describe } from 'node:test'
import { strictEqual, deepStrictEqual } from 'node:assert'
import {
  buildCustomModelBulkPatch,
  buildCustomModelRenames,
  type BulkModelForm,
} from './bulkEditModelsPatch'

function form(over: Partial<BulkModelForm> = {}): BulkModelForm {
  return {
    ownedBy: '',
    contextWindow: '',
    inputMultiplier: '',
    outputMultiplier: '',
    targetModel: '',
    ...over,
  }
}

describe('buildCustomModelBulkPatch', () => {
  test('blank fields are omitted, not zeroed', () => {
    const { patch, error } = buildCustomModelBulkPatch(form())
    deepStrictEqual(patch, {})
    strictEqual(error, undefined)
  })

  test('explicit 0 clears a multiplier while other fields apply', () => {
    const { patch, error } = buildCustomModelBulkPatch(
      form({ inputMultiplier: '0', contextWindow: '200000', ownedBy: 'team-a' }),
    )
    deepStrictEqual(patch, { inputMultiplier: 0, contextWindow: 200000, ownedBy: 'team-a' })
    strictEqual(error, undefined)
  })

  test('target model is trimmed', () => {
    const { patch } = buildCustomModelBulkPatch(form({ targetModel: '  openai/gpt-4o  ' }))
    strictEqual(patch.targetModel, 'openai/gpt-4o')
  })

  test('a negative or non-numeric value is a form error', () => {
    strictEqual(buildCustomModelBulkPatch(form({ inputMultiplier: '-1' })).error, 'Input multiplier must be a number of 0 or more')
    strictEqual(buildCustomModelBulkPatch(form({ contextWindow: 'abc' })).error, 'Context window must be a number of 0 or more')
    strictEqual(buildCustomModelBulkPatch(form({ contextWindow: '1.5' })).error, 'Context window must be a number of 0 or more')
  })
})

describe('buildCustomModelRenames', () => {
  const selected = [
    { key: 'nara|glm-5.3|llm', id: 'glm-5.3' },
    { key: 'nara|glm-4.7|llm', id: 'glm-4.7' },
  ]

  test('unchanged names produce no renames', () => {
    const { renames, error } = buildCustomModelRenames(selected, {})
    deepStrictEqual(renames, {})
    strictEqual(error, undefined)
  })

  test('a changed name maps old key to new id', () => {
    const { renames } = buildCustomModelRenames(selected, { 'nara|glm-5.3|llm': 'glm-5.4' })
    deepStrictEqual(renames, { 'nara|glm-5.3|llm': 'glm-5.4' })
  })

  test('an invalid id and a duplicate target are form errors', () => {
    strictEqual(
      buildCustomModelRenames(selected, { 'nara|glm-5.3|llm': 'bad id' }).error,
      '"bad id" is not a valid model name',
    )
    strictEqual(
      buildCustomModelRenames(selected, {
        'nara|glm-5.3|llm': 'glm-9',
        'nara|glm-4.7|llm': 'GLM-9',
      }).error,
      'Two models cannot both be named "GLM-9"',
    )
  })
})
