// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { afterEach, beforeEach, describe, expect, it } from 'bun:test'
import {
  ACCENT_PRESETS,
  DEFAULT_ACCENT_DARK,
  DEFAULT_ACCENT_LIGHT,
  accentInkFor,
  getAccent,
  getThemeMode,
  mixHex,
  normalizeAccentColor,
  relativeLuminance,
  setAccent,
  setThemeMode,
} from './themePrefs'

// Bun has no DOM storage; themePrefs guards on `typeof localStorage`, so a
// stub is installed per test and the previous descriptor is restored after
// (same shape as displayPrefs.test.ts).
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

describe('normalizeAccentColor', () => {
  it.each([
    ['#3b82f6', '#3b82f6'],
    ['3B82F6', '#3b82f6'],
    ['  #22c55e  ', '#22c55e'],
    ['#f60', '#ff6600'],
    ['f60', '#ff6600'],
    ['#ABC', '#aabbcc'],
  ])('normalizes %s to %s', (input, expected) => {
    expect(normalizeAccentColor(input)).toBe(expected)
  })

  it.each([
    [''],
    ['default'],
    ['red'],
    ['#12'],
    ['#12345'],
    ['#1234567'],
    ['#gggggg'],
    [null],
    [undefined],
    [42],
    ['rgb(1,2,3)'],
  ])('rejects %s', (input) => {
    expect(normalizeAccentColor(input)).toBeNull()
  })
})

describe('relativeLuminance', () => {
  it('is 0 for black and 1 for white', () => {
    expect(relativeLuminance('#000000')).toBeCloseTo(0, 6)
    expect(relativeLuminance('#ffffff')).toBeCloseTo(1, 6)
  })

  it('matches the shipped defaults around the ink split', () => {
    // Light default #2f5bd3 sits below the split (white ink), dark default
    // #3b82f6 above it (near-black ink) — the split reproduces index.css.
    expect(relativeLuminance(DEFAULT_ACCENT_LIGHT)).toBeLessThan(0.18)
    expect(relativeLuminance(DEFAULT_ACCENT_DARK)).toBeGreaterThan(0.18)
  })
})

describe('accentInkFor', () => {
  it('picks white ink for the deep light default', () => {
    expect(accentInkFor(DEFAULT_ACCENT_LIGHT)).toBe('#ffffff')
  })

  it('picks near-black ink for the electric dark default', () => {
    expect(accentInkFor(DEFAULT_ACCENT_DARK)).toBe('#0a0c10')
  })

  it('picks near-black ink for every bright preset (white would fail 4.5:1)', () => {
    for (const preset of ACCENT_PRESETS) {
      expect(accentInkFor(preset.hex)).toBe('#0a0c10')
    }
  })

  it('picks white ink for a deep violet', () => {
    expect(accentInkFor('#4c1d95')).toBe('#ffffff')
  })
})

describe('mixHex', () => {
  it('mixes toward white and black at the endpoints', () => {
    expect(mixHex('#3b82f6', '#ffffff', 0)).toBe('#3b82f6')
    expect(mixHex('#3b82f6', '#ffffff', 1)).toBe('#ffffff')
    expect(mixHex('#3b82f6', '#000000', 1)).toBe('#000000')
  })

  it('mixes halfway', () => {
    expect(mixHex('#000000', '#ffffff', 0.5)).toBe('#808080')
  })
})

describe('theme mode persistence', () => {
  it('defaults to dark with nothing stored', () => {
    expect(getThemeMode()).toBe('dark')
  })

  it('reads the stored mode, and the legacy key', () => {
    entries['zrouterx-theme'] = 'light'
    expect(getThemeMode()).toBe('light')
    delete entries['zrouterx-theme']
    entries['theme'] = 'light'
    expect(getThemeMode()).toBe('light')
  })

  it('treats garbage as dark', () => {
    entries['zrouterx-theme'] = 'banana'
    expect(getThemeMode()).toBe('dark')
  })

  it('writes both keys on set', () => {
    setThemeMode('light')
    expect(entries['zrouterx-theme']).toBe('light')
    expect(entries['theme']).toBe('light')
    expect(getThemeMode()).toBe('light')
  })
})

describe('accent persistence', () => {
  it('defaults to null (theme default)', () => {
    expect(getAccent()).toBeNull()
  })

  it('round-trips a normalized hex', () => {
    setAccent('#F97316')
    expect(entries['zrouterx-accent']).toBe('#f97316')
    expect(getAccent()).toBe('#f97316')
  })

  it('clears the stored value for null or an invalid color', () => {
    entries['zrouterx-accent'] = '#22c55e'
    setAccent(null)
    expect(entries['zrouterx-accent']).toBeUndefined()
    expect(getAccent()).toBeNull()
    entries['zrouterx-accent'] = '#22c55e'
    setAccent('not-a-color')
    expect(entries['zrouterx-accent']).toBeUndefined()
    expect(getAccent()).toBeNull()
  })
})
