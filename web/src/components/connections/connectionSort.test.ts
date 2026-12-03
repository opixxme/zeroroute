// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { describe, expect, it } from 'bun:test'
import { connectionStatusRank, sortConnectionsByStatus } from './connectionSort'

describe('connectionStatusRank', () => {
  it('ranks active first', () => {
    expect(connectionStatusRank({ alive: true, dead: false, quotaExhausted: false })).toBe(0)
  })

  it('ranks other inactive after active', () => {
    expect(connectionStatusRank({ alive: false, dead: false, quotaExhausted: false })).toBe(1)
  })

  it('ranks error after other inactive', () => {
    expect(connectionStatusRank({ alive: false, dead: true, quotaExhausted: false })).toBe(2)
  })

  it('ranks quota exhausted last', () => {
    expect(connectionStatusRank({ alive: false, dead: true, quotaExhausted: true })).toBe(3)
  })

  it('quota beats alive: a locked account cannot serve traffic right now', () => {
    expect(connectionStatusRank({ alive: true, dead: false, quotaExhausted: true })).toBe(3)
  })
})

describe('sortConnectionsByStatus', () => {
  const byName = (name: string) => ({ name })
  const ranks: Record<string, number> = {
    aliveA: 0,
    aliveB: 0,
    idle: 1,
    errorA: 2,
    errorB: 2,
    quotaA: 3,
    quotaB: 3,
  }
  const mixed = ['quotaA', 'errorA', 'aliveB', 'idle', 'quotaB', 'aliveA', 'errorB'].map(byName)

  it('sorts active first, quota exhausted last', () => {
    const sorted = sortConnectionsByStatus(mixed, (c) => ranks[c.name], 'active-first')
    expect(sorted.map((c) => c.name)).toEqual([
      'aliveB',
      'aliveA',
      'idle',
      'errorA',
      'errorB',
      'quotaA',
      'quotaB',
    ])
  })

  it('reversing flips the rank groups only, ties keep their order', () => {
    const sorted = sortConnectionsByStatus(mixed, (c) => ranks[c.name], 'inactive-first')
    expect(sorted.map((c) => c.name)).toEqual([
      'quotaA',
      'quotaB',
      'errorA',
      'errorB',
      'idle',
      'aliveB',
      'aliveA',
    ])
  })

  it('toggling twice restores the original list', () => {
    const once = sortConnectionsByStatus(mixed, (c) => ranks[c.name], 'inactive-first')
    const twice = sortConnectionsByStatus(once, (c) => ranks[c.name], 'active-first')
    const original = sortConnectionsByStatus(mixed, (c) => ranks[c.name], 'active-first')
    expect(twice.map((c) => c.name)).toEqual(original.map((c) => c.name))
  })

  it('does not mutate the input array', () => {
    const input = [...mixed]
    sortConnectionsByStatus(input, (c) => ranks[c.name], 'active-first')
    expect(input.map((c) => c.name)).toEqual(mixed.map((c) => c.name))
  })

  it('handles an empty list', () => {
    expect(sortConnectionsByStatus([], () => 0, 'active-first')).toEqual([])
  })
})
