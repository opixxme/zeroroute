// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
// Theme mode + accent color preferences.
//
// Dark is the shipped default and stays the default: nothing here reads
// prefers-color-scheme, and an install with no stored preference renders
// exactly the dark theme it always did. The TopBar sun/moon toggle and this
// module share the same localStorage keys, so the two can never disagree.
//
// The accent is an override, not a second theme: when one is stored it
// rebinds the accent tokens (--9x-accent, --app-primary, --app-info) on
// <html> in BOTH themes, so primary buttons, links, active states and
// highlights follow it in dark and in light. With no accent stored the
// per-theme literals in index.css apply untouched — the dark default is
// pixel-identical to before this module existed.
const THEME_KEY = 'zrouterx-theme'
const THEME_KEY_LEGACY = 'theme'
const ACCENT_KEY = 'zrouterx-accent'

export type ThemeMode = 'dark' | 'light'

/** Bright accent presets. The hex values are the accent itself; the hover
 *  tone and the text ink on it are derived per theme (see applyAccent). */
export const ACCENT_PRESETS: { id: string; label: string; hex: string }[] = [
  { id: 'blue', label: 'Blue', hex: '#3b82f6' },
  { id: 'green', label: 'Green', hex: '#22c55e' },
  { id: 'violet', label: 'Violet', hex: '#8b5cf6' },
  { id: 'orange', label: 'Orange', hex: '#f97316' },
  { id: 'pink', label: 'Pink', hex: '#ec4899' },
]

/** The per-theme default accents in index.css (:root #2f5bd3, .dark #3b82f6).
 *  Kept here so tests and the Settings "Default" swatch can name them. */
export const DEFAULT_ACCENT_LIGHT = '#2f5bd3'
export const DEFAULT_ACCENT_DARK = '#3b82f6'

/** Ink on an accent fill. White on the electric dark-blue is only 3.7:1 and
 *  on the coral error tone 2.6:1, so the glyph theme carries near-black ink
 *  there instead; white only clears 4.5:1 on deep accents. The 0.18
 *  relative-luminance split reproduces both shipped defaults (light #2f5bd3
 *  -> white, dark #3b82f6 -> near-black) and every preset below it. */
const ACCENT_INK_DARK = '#0a0c10'
const ACCENT_INK_LIGHT = '#ffffff'
const ACCENT_INK_LUMINANCE_SPLIT = 0.18

function readStored(key: string): string | null {
  if (typeof localStorage === 'undefined') return null
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

function writeStored(key: string, value: string): void {
  if (typeof localStorage === 'undefined') return
  try {
    localStorage.setItem(key, value)
  } catch {
    // Private mode / full storage: the preference just doesn't persist.
  }
}

/** Normalizes a user-supplied accent to lowercase #rrggbb, or null when it
 *  is not a color (empty string, 'default', garbage, a named color). */
export function normalizeAccentColor(value: unknown): string | null {
  if (typeof value !== 'string') return null
  const raw = value.trim().replace(/^#/, '')
  if (/^[0-9a-fA-F]{3}$/.test(raw)) {
    return (
      '#' +
      raw
        .split('')
        .map((c) => c + c)
        .join('')
        .toLowerCase()
    )
  }
  if (/^[0-9a-fA-F]{6}$/.test(raw)) return '#' + raw.toLowerCase()
  return null
}

/** Relative luminance (WCAG 2.1) of a #rrggbb color, 0..1. */
export function relativeLuminance(hex: string): number {
  const r = parseInt(hex.slice(1, 3), 16) / 255
  const g = parseInt(hex.slice(3, 5), 16) / 255
  const b = parseInt(hex.slice(5, 7), 16) / 255
  const linear = (c: number) => (c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4))
  return 0.2126 * linear(r) + 0.7152 * linear(g) + 0.0722 * linear(b)
}

/** The readable ink for text on an accent fill of this color. */
export function accentInkFor(hex: string): string {
  return relativeLuminance(hex) > ACCENT_INK_LUMINANCE_SPLIT
    ? ACCENT_INK_DARK
    : ACCENT_INK_LIGHT
}

/** Mixes a #rrggbb color toward another by `amount` (0..1). */
export function mixHex(hex: string, toward: string, amount: number): string {
  const mix = (a: number, b: number) => Math.round(a + (b - a) * amount)
  const parts = [1, 3, 5].map((i) =>
    mix(parseInt(hex.slice(i, i + 2), 16), parseInt(toward.slice(i, i + 2), 16)),
  )
  return '#' + parts.map((v) => v.toString(16).padStart(2, '0')).join('')
}

/** The stored theme mode. No stored value (and no .dark class to read) means
 *  dark: the shipped default, never the OS preference. */
export function getThemeMode(): ThemeMode {
  const stored = readStored(THEME_KEY) ?? readStored(THEME_KEY_LEGACY)
  if (stored === 'light' || stored === 'dark') return stored
  if (typeof document !== 'undefined') {
    return document.documentElement.classList.contains('dark') ? 'dark' : 'light'
  }
  return 'dark'
}

/** The stored accent as a normalized #rrggbb, or null for the theme default. */
export function getAccent(): string | null {
  return normalizeAccentColor(readStored(ACCENT_KEY))
}

/** Applies the theme mode to <html> (dark/light classes + browser-chrome
 *  color) and persists it. Re-applies the stored accent afterwards so its
 *  hover tone follows the new mode. Safe to call at boot. */
export function setThemeMode(mode: ThemeMode): void {
  writeStored(THEME_KEY, mode)
  writeStored(THEME_KEY_LEGACY, mode)
  applyThemeMode(mode)
}

export function applyThemeMode(mode: ThemeMode = getThemeMode()): void {
  if (typeof document === 'undefined') return
  const root = document.documentElement
  root.classList.toggle('dark', mode === 'dark')
  root.classList.toggle('light', mode !== 'dark')
  // The browser-chrome color follows the theme too, so the toggle reaches
  // 100% of the surface (values mirror --9x-bg in index.css).
  const meta = document.querySelector('meta[name="theme-color"]')
  if (meta) meta.setAttribute('content', mode === 'dark' ? '#0e0f11' : '#f6f6f3')
  applyAccent(getAccent())
}

export function toggleThemeMode(): ThemeMode {
  const next: ThemeMode = getThemeMode() === 'dark' ? 'light' : 'dark'
  setThemeMode(next)
  return next
}

/**
 * Applies an accent override to <html> as inline custom properties, so it
 * wins over the per-theme literals in index.css in both themes. The hover
 * tone is mixed toward white in dark mode (the shipped dark hover is the
 * lighter step) and toward black in light mode; the ink comes from the
 * accent's own luminance. Passing null removes the overrides, restoring the
 * per-theme defaults exactly. Safe to call at boot.
 */
export function applyAccent(hex: string | null): void {
  if (typeof document === 'undefined') return
  const root = document.documentElement
  const vars = ['--9x-accent', '--app-primary', '--app-info', '--9x-accent-ink', '--app-primary-hover']
  if (hex === null) {
    for (const name of vars) root.style.removeProperty(name)
    return
  }
  const dark = root.classList.contains('dark')
  root.style.setProperty('--9x-accent', hex)
  root.style.setProperty('--app-primary', hex)
  root.style.setProperty('--app-info', hex)
  root.style.setProperty('--9x-accent-ink', accentInkFor(hex))
  root.style.setProperty(
    '--app-primary-hover',
    mixHex(hex, dark ? '#ffffff' : '#000000', dark ? 0.22 : 0.16),
  )
}

/** Persists an accent choice (null = theme default) and applies it. */
export function setAccent(hex: string | null): void {
  const normalized = hex === null ? null : normalizeAccentColor(hex)
  if (normalized === null) {
    if (typeof localStorage !== 'undefined') {
      try {
        localStorage.removeItem(ACCENT_KEY)
      } catch {
        // Non-persistent storage: nothing to clear.
      }
    }
  } else {
    writeStored(ACCENT_KEY, normalized)
  }
  applyAccent(normalized)
}

/** Applies the stored mode + accent. Call once at boot (main.ts), before
 *  the app mounts; index.html already applied the same values pre-paint. */
export function applyThemePrefs(): void {
  applyThemeMode()
}
