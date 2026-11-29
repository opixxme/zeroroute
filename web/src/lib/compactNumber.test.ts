// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { afterEach, beforeEach, describe, expect, it } from 'bun:test'
import { fmtTokens, isCompactUnitsEnabled, setCompactUnits } from './compactNumber'

// Bun has no DOM storage; compactNumber guards on `typeof localStorage`, so a
// stub is installed per test and the previous descriptor is restored after
// (other suites such as api/client.test.ts keep their own stub on globalThis).
let entries: Record<string, string> = {}
const storageStub = {
  getItem: (key: string) => entries[key] ?? null,
  setItem: (key: string, value: string) => {
    entries[key] = value
  },
  removeItem: (key: string) => {
    delete entries[key]
  },
  clear: () => {
    entries = {}
  },
}
const previousDescriptor = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')

beforeEach(() => {
  entries = {}
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    writable: true,
    value: storageStub,
  })
})

afterEach(() => {
  if (previousDescriptor) {
    Object.defineProperty(globalThis, 'localStorage', previousDescriptor)
  } else {
    Reflect.deleteProperty(globalThis, 'localStorage')
  }
})

describe('compactUnits setting', () => {
  it('defaults to enabled when no stored value exists', () => {
    expect(isCompactUnitsEnabled()).toBe(true)
  })

  it('persists off via setCompactUnits and back on again', () => {
    setCompactUnits(false)
    expect(isCompactUnitsEnabled()).toBe(false)
    setCompactUnits(true)
    expect(isCompactUnitsEnabled()).toBe(true)
  })
})

describe('fmtTokens', () => {
  it('abbreviates thousands, millions and billions when enabled', () => {
    setCompactUnits(true)
    expect(fmtTokens(1500)).toBe('1.5K')
    expect(fmtTokens(2_400_000)).toBe('2.4M')
    expect(fmtTokens(3_100_000_000)).toBe('3.1B')
  })

  it('leaves sub-thousand values unabbreviated', () => {
    setCompactUnits(true)
    expect(fmtTokens(999)).toBe('999')
  })

  it('shows full thousand-separated numbers when disabled', () => {
    setCompactUnits(false)
    expect(fmtTokens(2_400_000)).toBe((2_400_000).toLocaleString())
  })

  it('force abbreviates even when the switch is off', () => {
    setCompactUnits(false)
    expect(fmtTokens(2_400_000, 'en', true)).toBe('2.4M')
  })
})
