// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { afterEach, describe, expect, it } from 'bun:test'
import { get } from 'svelte/store'
import { maskEmail, formatEmailLabel, submittedConnectionName } from './privacy'

describe('emailPrivacy persisted preference compatibility', () => {
  const canonicalKey = 'zrouterx_mask_email'
  const legacyKey = '9routerx_mask_email'
  const previousGlobals = ['window', 'localStorage'].map(
    (key) => [key, Object.getOwnPropertyDescriptor(globalThis, key)] as const
  )
  let moduleCase = 0

  afterEach(() => {
    for (const [key, descriptor] of previousGlobals) {
      if (descriptor) Object.defineProperty(globalThis, key, descriptor)
      else Reflect.deleteProperty(globalThis, key)
    }
  })

  async function loadPreference(initial: Record<string, string> = {}, failWrites = false) {
    const values = new Map(Object.entries(initial))
    const writes: [string, string][] = []
    const listeners: ((event: { key: string; newValue: string | null }) => void)[] = []
    Object.defineProperty(globalThis, 'localStorage', {
      configurable: true,
      value: {
        getItem: (key: string) => values.get(key) ?? null,
        setItem(key: string, value: string) {
          if (failWrites) throw new Error('storage write blocked')
          writes.push([key, value])
          values.set(key, value)
        },
      },
    })
    Object.defineProperty(globalThis, 'window', {
      configurable: true,
      value: {
        addEventListener(type: string, listener: (event: { key: string; newValue: string | null }) => void) {
          if (type === 'storage') listeners.push(listener)
        },
      },
    })
    // Each import gets fresh initialization without changing the public store API.
    const { emailPrivacy } = await import(`./privacy.ts?compat=${++moduleCase}`)
    return {
      emailPrivacy,
      values,
      writes,
      fireStorage(key: string, newValue: string | null) {
        for (const listener of listeners) listener({ key, newValue })
      },
    }
  }

  for (const value of ['true', 'false']) {
    it(`reads and migrates legacy ${value} when the canonical key is absent`, async () => {
      const h = await loadPreference({ [legacyKey]: value })
      expect(get(h.emailPrivacy)).toBe(value === 'true')
      expect(h.values.get(canonicalKey)).toBe(value)
      expect(h.values.get(legacyKey)).toBe(value)
      expect(h.writes).toEqual([[canonicalKey, value]])
    })

    it(`preserves explicit canonical ${value} over the opposite legacy value`, async () => {
      const h = await loadPreference({
        [canonicalKey]: value,
        [legacyKey]: String(value !== 'true'),
      })
      expect(get(h.emailPrivacy)).toBe(value === 'true')
      expect(h.values.get(canonicalKey)).toBe(value)
      expect(h.writes).toEqual([])
    })
  }

  it('keeps the default false without creating a preference when neither key exists', async () => {
    const h = await loadPreference()
    expect(get(h.emailPrivacy)).toBe(false)
    expect(h.writes).toEqual([])
  })

  it('retains legacy masking in memory if the migration write fails', async () => {
    const h = await loadPreference({ [legacyKey]: 'true' }, true)
    expect(get(h.emailPrivacy)).toBe(true)
    expect(h.values.has(canonicalKey)).toBe(false)
  })

  it('persists set and toggle using only the canonical key after migration', async () => {
    const h = await loadPreference({ [legacyKey]: 'true' })
    h.emailPrivacy.set(false)
    expect(get(h.emailPrivacy)).toBe(false)
    h.emailPrivacy.toggle()
    expect(get(h.emailPrivacy)).toBe(true)
    expect(h.writes).toEqual([
      [canonicalKey, 'true'],
      [canonicalKey, 'false'],
      [canonicalKey, 'true'],
    ])
    expect(h.values.get(legacyKey)).toBe('true')
  })

  it('still applies canonical storage events after migration', async () => {
    const h = await loadPreference({ [legacyKey]: 'true' })
    h.fireStorage(canonicalKey, 'false')
    expect(get(h.emailPrivacy)).toBe(false)
    h.fireStorage(canonicalKey, 'true')
    expect(get(h.emailPrivacy)).toBe(true)
    h.fireStorage(canonicalKey, null)
    h.fireStorage('unrelated', 'false')
    expect(get(h.emailPrivacy)).toBe(true)
    expect(h.writes).toEqual([[canonicalKey, 'true']])
  })
})

describe('privacy email masking', () => {
  it('masks standard email addresses', () => {
    expect(maskEmail('jane.doe@example.com')).toBe('j***e@example.com')
    expect(maskEmail('john.doe@sub.example.co.uk')).toBe('j***e@sub.example.co.uk')
  })

  it('masks short username emails safely', () => {
    expect(maskEmail('a@domain.com')).toBe('a***@domain.com')
    expect(maskEmail('ab@domain.com')).toBe('a***@domain.com')
  })

  it('leaves non-email strings intact', () => {
    expect(maskEmail('My Anthropic Account')).toBe('My Anthropic Account')
    expect(maskEmail('OAuth Account Slot 1')).toBe('OAuth Account Slot 1')
    expect(maskEmail('')).toBe('')
    expect(maskEmail(null)).toBe('')
  })

  it('masks email embedded inside a display name', () => {
    expect(maskEmail('Account (test@example.com)')).toBe('Account (t***t@example.com)')
    // A trailing address-like run keeps the regex from ending at the ")", so
    // this cannot pass with the replace callback doing nothing.
    expect(maskEmail('Account (test@example.com)/v2')).toBe('Account (t***t@example.com)/v2')
  })

  it('masks every address in a label, not just the first', () => {
    // The regex is global; without /g the second address would be shown in
    // the clear, which defeats the point of masking during a screen share.
    expect(maskEmail('a@x.com and b@y.com')).toBe('a***@x.com and b***@y.com')
    expect(maskEmail('a@x.com, b@y.com, c@z.com')).toBe('a***@x.com, b***@y.com, c***@z.com')
  })

  it('is idempotent, so a stored masked name is not masked twice', () => {
    expect(maskEmail(maskEmail('jane.doe@example.com'))).toBe('j***e@example.com')
    expect(maskEmail('j***e@example.com')).toBe('j***e@example.com')
  })

  it('formatEmailLabel respects isMasked flag', () => {
    expect(formatEmailLabel('user@gmail.com', false)).toBe('user@gmail.com')
    expect(formatEmailLabel('user@gmail.com', true)).toBe('u***r@gmail.com')
    expect(formatEmailLabel('Normal Name', true)).toBe('Normal Name')
  })
})

// A masked label shown in an edit form must never be written back as the
// connection's real name. These are the exact inputs that reach the save
// handler; each one previously had a path to persist "j***e@example.com".
describe('submittedConnectionName', () => {
  const original = 'jane.doe@example.com'
  const seeded = formatEmailLabel(original, true)

  it('submits nothing when a masked field is untouched', () => {
    expect(submittedConnectionName(seeded, original, seeded)).toBeUndefined()
  })

  it('submits nothing when masking is toggled off while the form is open', () => {
    // The field still shows the mask even though the store now says off, so
    // comparing against a freshly derived (unmasked) value would see a rename.
    expect(submittedConnectionName(seeded, original, seeded)).toBeUndefined()
  })

  it('submits nothing for a stored name padded with whitespace', () => {
    const padded = '  john.doe@gmail.com  '
    const paddedSeed = formatEmailLabel(padded, true)
    expect(submittedConnectionName(paddedSeed, padded, paddedSeed)).toBeUndefined()
  })

  it('submits nothing for a name that is not an email', () => {
    expect(submittedConnectionName('Prod Key 1', 'Prod Key 1', 'Prod Key 1')).toBeUndefined()
  })

  it('submits nothing for an email embedded in a longer name', () => {
    const label = 'Account (test@example.com)'
    const labelSeed = formatEmailLabel(label, true)
    expect(submittedConnectionName(labelSeed, label, labelSeed)).toBeUndefined()
  })

  it('leaves an already-masked stored name alone', () => {
    expect(submittedConnectionName('j***e@example.com', 'j***e@example.com', 'j***e@example.com'))
      .toBeUndefined()
  })

  it('submits a genuine rename', () => {
    expect(submittedConnectionName('Work Account', original, seeded)).toBe('Work Account')
  })

  it('submits a genuine rename typed over a masked value', () => {
    expect(submittedConnectionName('Work Account', seeded, seeded)).toBe('Work Account')
  })

  it('treats a whitespace-only edit as unchanged', () => {
    expect(submittedConnectionName('  Work Account  ', 'Work Account', 'Work Account'))
      .toBeUndefined()
  })
})
