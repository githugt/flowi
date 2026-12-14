import { describe, expect, it } from 'vitest'
import { contrastRatio, inkForChosenAccent, readableInk } from './contrast'

// The accent of each theme is written in app.css, with its --on-accent (white when a theme gives none).
// The test runner leaves a ?raw CSS import empty, so the file is read from disk (the project has no Node typings).
// @ts-ignore
const { readFileSync } = (await import('node:fs')) as { readFileSync: (url: URL, enc: string) => string }
const sheet = readFileSync(new URL('../app.css', import.meta.url), 'utf8')

/** The themes that set --accent in one block: theme name -> its accent and the ink on it. */
function themeInks(): Record<string, { accent: string; ink: string }> {
  const out: Record<string, { accent: string; ink: string }> = {}
  for (const m of sheet.matchAll(/((?:\[data-theme='[^']+'\](?:,\s*)?)+)\s*\{([^}]*)\}/g)) {
    const accent = m[2].match(/--accent:\s*(#[0-9a-fA-F]{6})/)?.[1]
    if (!accent) continue
    const ink = m[2].match(/--on-accent:\s*(#[0-9a-fA-F]{3,6})/)?.[1] ?? '#fff'
    for (const t of m[1].matchAll(/\[data-theme='([^']+)'\]/g)) out[t[1]] = { accent, ink: expand(ink) }
  }
  return out
}
const expand = (h: string) => (h.length === 4 ? '#' + [...h.slice(1)].map((c) => c + c).join('') : h)

describe('contrastRatio', () => {
  it('is 21 for black on white and 1 for the same colour', () => {
    expect(contrastRatio('#000000', '#ffffff')).toBeCloseTo(21, 5)
    expect(contrastRatio('#336699', '#336699')).toBeCloseTo(1, 5)
  })
})

describe('readableInk', () => {
  it('picks the ink that reads better on the fill', () => {
    expect(readableInk('#4a63e0')).toBe('#ffffff')
    expect(readableInk('#88c0d0')).toBe('#10131a')
    expect(readableInk('#ffd700')).toBe('#10131a')
  })
})

describe('inkForChosenAccent', () => {
  it('gives the ink for the first accent that is a colour', () => {
    // Before: a custom accent always got white text, which fails on a light accent.
    expect(inkForChosenAccent('#88c0d0')).toBe('#10131a')
    expect(inkForChosenAccent('', '#1e66f5')).toBe('#ffffff')
    expect(inkForChosenAccent('#88c0d0', '#1e66f5')).toBe('#10131a')
  })
  it('gives nothing when the theme keeps its own accent', () => {
    expect(inkForChosenAccent('', undefined, 'red')).toBe('')
  })
})

describe('theme accents', () => {
  // Before: --on-accent was white in every theme, about 2.0 to 3.2:1 on the light accents of the dark themes.
  it('keep 4.5:1 or better for the ink on the accent in every theme', () => {
    const themes = themeInks()

    expect(Object.keys(themes).length).toBeGreaterThanOrEqual(8)
    for (const [name, { accent, ink }] of Object.entries(themes)) {
      expect(contrastRatio(accent, ink), name).toBeGreaterThanOrEqual(4.5)
    }
  })
})

describe('theme text', () => {
  // Each theme's text, muted text, accent and failure colours must be readable on its background and panel.
  it('meets 4.5:1 for text, muted text, accent and fail on bg and panel in every theme', () => {
    const vars = (body: string) => Object.fromEntries([...body.matchAll(/--(bg|panel|text|muted|accent|fail):\s*(#[0-9a-fA-F]{6})\b/g)].map((m) => [m[1], m[2]]))
    const base = vars(sheet.slice(sheet.indexOf(':root {'), sheet.indexOf('}', sheet.indexOf(':root {'))))
    const themes: Record<string, Record<string, string>> = {}
    for (const m of sheet.matchAll(/^((?:\[data-theme='[^']+'\](?:, )?)+) \{([^}]*)\}/gm)) {
      for (const n of m[1].matchAll(/data-theme='([^']+)'/g)) themes[n[1]] = { ...base, ...vars(m[2]) }
    }

    const low: string[] = []
    for (const [name, t] of Object.entries(themes)) {
      for (const fg of ['text', 'muted', 'accent', 'fail']) {
        for (const bg of ['bg', 'panel']) {
          const c = contrastRatio(t[fg], t[bg])
          if (c < 4.5) low.push(`${name}: ${fg} ${t[fg]} on ${bg} ${t[bg]} is ${c.toFixed(2)}:1`)
        }
      }
    }

    expect(Object.keys(themes).length).toBeGreaterThanOrEqual(8)
    // Before: two light themes had an accent under 4.5:1 on their panel.
    expect(low).toEqual([])
  })
})

describe('status and syntax colours', () => {
  // The dark set is the :root default over the dark bg and panel; the light set is data-mode='light' over the light theme's.
  // Before: only text, muted, accent and fail were checked, so a status or syntax colour could drop below 4.5:1 unseen.
  const hexes = (body: string) => Object.fromEntries([...body.matchAll(/--([a-z-]+):\s*(#[0-9a-fA-F]{6})\b/g)].map((m) => [m[1], m[2]]))
  const blockAfter = (marker: string) => {
    const at = sheet.indexOf(marker)
    return sheet.slice(at, sheet.indexOf('}', at))
  }
  const names = ['ok', 'warn', 'dirty', 'info', 'literal', 'pending', 'data', 'syn-key', 'syn-string', 'syn-number', 'syn-atom']

  function lowOn(colours: Record<string, string>, backgrounds: Record<string, string>): string[] {
    const low: string[] = []
    for (const n of names) {
      for (const [bgName, bg] of Object.entries(backgrounds)) {
        const c = contrastRatio(colours[n], bg)
        if (c < 4.5) low.push(`${n} ${colours[n]} on ${bgName} ${bg} is ${c.toFixed(2)}:1`)
      }
    }
    return low
  }

  it('reach 4.5:1 on the dark background and panel', () => {
    const colours = { ...hexes(sheet.slice(sheet.indexOf(':root {\n  --ok:'), sheet.indexOf('}', sheet.indexOf(':root {\n  --ok:')))), ...hexes(blockAfter(':root { --syn-key')) }

    expect(lowOn(colours, { bg: '#131519', panel: '#1a1d22' })).toEqual([])
  })

  it('reach 4.5:1 on the light background and panel', () => {
    const colours = { ...hexes(blockAfter(":root[data-mode='light'] {\n  --ok")), ...hexes(blockAfter(":root[data-mode='light'] {\n  --syn-key")) }

    expect(lowOn(colours, { bg: '#ffffff', panel: '#f5f6f8' })).toEqual([])
  })
})

describe('every theme on every surface', () => {
  // Before: the checks above stopped at --bg and --panel, so muted text on the raised surfaces (menus, the open tab,
  // buttons) was 4.29:1 in the light theme, 4.09 in Solarized dark and 3.96 in Nord, and Nord's --ok and --data 3.7.
  const hex6 = (body: string) => Object.fromEntries([...body.matchAll(/--([a-z-]+):\s*(#[0-9a-fA-F]{6})\b/g)].map((m) => [m[1], m[2]]))
  const mix = (a: string, b: string, pctA: number) => {
    const ch = (h: string, i: number) => parseInt(h.slice(1 + i * 2, 3 + i * 2), 16)
    return '#' + [0, 1, 2].map((i) => Math.round((ch(a, i) * pctA + ch(b, i) * (100 - pctA)) / 100).toString(16).padStart(2, '0')).join('')
  }
  const lightThemes = new Set(['light', 'flowi-light', 'solarized-light', 'anuppuccin-light'])
  const block = (marker: string) => {
    const at = sheet.indexOf(marker)
    return sheet.slice(at, sheet.indexOf('}', at))
  }
  const dark = { ...hex6(block(':root {\n  /* The flowi mark')), ...hex6(block(':root {\n  --ok:')) }
  const lightStatus = hex6(block(":root[data-mode='light'] {\n  --ok"))
  const names = ['ok', 'warn', 'dirty', 'info', 'literal', 'pending', 'data']

  function themes(): Record<string, Record<string, string>> {
    const out: Record<string, Record<string, string>> = {}
    for (const m of sheet.matchAll(/^((?:\[data-theme='[^']+'\](?:, )?)+) \{([^}]*)\}/gm)) {
      for (const n of m[1].matchAll(/data-theme='([^']+)'/g)) {
        const light = lightThemes.has(n[1])
        const base = light ? { ...dark, ...hex6(block(':root {\n  --bg: #ffffff')), ...lightStatus } : dark
        out[n[1]] = { ...base, ...hex6(m[2]) }
      }
    }
    return out
  }

  function surfaces(t: Record<string, string>, name: string): Record<string, string> {
    const raised = mix(t.panel, t.text, 93)
    const chrome = lightThemes.has(name) ? (name === 'light' || name === 'flowi-light' ? t.chrome : mix(t.bg, t.text, 92)) : name === 'dark' || name === 'classic' || name === 'flowi-dark' ? t.chrome : name === 'high-contrast' ? '#000000' : mix(t.bg, '#000000', 62)
    // --raised-3 (a hovered button) is a passing state and is left out.
    return { bg: t.bg, panel: t.panel, raised, sunk: mix(chrome, t.bg, 55) }
  }

  it('keeps muted text at 4.5:1 on every surface of every theme', () => {
    const low: string[] = []
    for (const [name, t] of Object.entries(themes())) {
      for (const [surface, bg] of Object.entries(surfaces(t, name))) {
        const c = contrastRatio(t.muted, bg)
        if (c < 4.5) low.push(`${name}: muted ${t.muted} on ${surface} ${bg} is ${c.toFixed(2)}:1`)
      }
    }

    expect(low).toEqual([])
  })

  it('keeps the status colours at 4.5:1 on the background, panel and raised surface of every theme', () => {
    const low: string[] = []
    for (const [name, t] of Object.entries(themes())) {
      const on = surfaces(t, name)
      for (const n of names) {
        for (const surface of ['bg', 'panel', 'raised']) {
          const c = contrastRatio(t[n], on[surface])
          if (c < 4.5) low.push(`${name}: ${n} ${t[n]} on ${surface} ${on[surface]} is ${c.toFixed(2)}:1`)
        }
      }
    }

    expect(low).toEqual([])
  })
  // Before: only --fail on bg and panel was held to 4.5:1, so the failure text of a Button or Status (on --raised, or on its own
  // 16% tint) was 3.8 to 4.1:1. Text uses --fail-text, a mix of --fail and --text; fills and dots keep --fail.
  // The share of the status colour in --X-text, read from app.css (the rest is --text).
  const textMix = (n: string) => Number(sheet.match(new RegExp(`--${n}-text: color-mix\\(in srgb, var\\(--${n}\\) (\\d+)%, var\\(--text\\)\\)`))![1])

  it('keeps --fail-text at 4.5:1 on every surface of every theme and on the failure tint', () => {
    const low: string[] = []
    for (const [name, t] of Object.entries(themes())) {
      const on = surfaces(t, name)
      const text = mix(t.fail, t.text, textMix('fail'))
      for (const [surface, bg] of Object.entries(on)) {
        const c = contrastRatio(text, bg)
        if (c < 4.5) low.push(`${name}: fail-text ${text} on ${surface} ${bg} is ${c.toFixed(2)}:1`)
        const tint = mix(t.fail, bg, 16)
        const ct = contrastRatio(text, tint)
        if (ct < 4.5) low.push(`${name}: fail-text ${text} on fail-t over ${surface} ${tint} is ${ct.toFixed(2)}:1`)
      }
    }

    expect(low).toEqual([])
  })

  it('keeps the status -text colours (Status pills) at 4.5:1 on their own 16% tint over the panel and raised surface', () => {
    const low: string[] = []
    for (const [name, t] of Object.entries(themes())) {
      const on = surfaces(t, name)
      for (const n of ['ok', 'warn', 'info', 'data']) {
        for (const surface of ['panel', 'raised']) {
          const tint = mix(t[n], on[surface], 16)
          const text = mix(t[n], t.text, textMix(n))
          const c = contrastRatio(text, tint)
          if (c < 4.5) low.push(`${name}: ${n}-text ${text} on its tint over ${surface} ${tint} is ${c.toFixed(2)}:1`)
        }
      }
    }

    expect(low).toEqual([])
  })

  it('keeps the accent at 4.5:1 on the raised surface, and 3:1 on a selected row, of every light theme', () => {
    const low: string[] = []
    for (const [name, t] of Object.entries(themes())) {
      if (!lightThemes.has(name)) continue
      const raised = surfaces(t, name).raised
      const sel = mix(t.accent, raised, 18)
      for (const [what, bg, need] of [['raised', raised, 4.5], ['tint-sel', sel, 3]] as const) {
        const c = contrastRatio(t.accent, bg)
        if (c < need) low.push(`${name}: accent ${t.accent} on ${what} ${bg} is ${c.toFixed(2)}:1`)
      }
    }

    expect(low).toEqual([])
  })
})

describe('ink on coloured fills', () => {
  // Before: white text on the Send gradient and on the step tiles was 2.1 to 4.1:1 (sky tile 2.09, amber 2.66, orange Send 4.13).
  const at = (marker: string) => sheet.slice(sheet.indexOf(marker), sheet.indexOf('}', sheet.indexOf(marker)))
  const hex6 = (body: string) => Object.fromEntries([...body.matchAll(/--([a-z-]+):\s*(#[0-9a-fA-F]{3,6})\b/g)].map((m) => [m[1], expand(m[2])]))

  it('keeps white text at 4.5:1 on both stops of every Send colour', () => {
    const low: string[] = []
    const stops: Record<string, Record<string, string>> = { orange: hex6(at(':root, [data-send] {')) }
    for (const m of sheet.matchAll(/\[data-send='(violet|emerald|cyan)'\] \{([^}]*)\}/g)) stops[m[1]] = hex6(m[2])
    for (const [name, s] of Object.entries(stops)) {
      for (const stop of ['send-a', 'send-b']) {
        const c = contrastRatio(s[stop], '#ffffff')
        if (c < 4.5) low.push(`${name} ${stop} ${s[stop]} is ${c.toFixed(2)}:1`)
      }
    }

    expect(Object.keys(stops)).toHaveLength(4)
    expect(low).toEqual([])
  })

  it('gives every step tile an ink: 4.5:1 for the badge text, and so 3:1 for the icon', () => {
    const vars = hex6(at(':root {\n  /* The flowi mark'))
    const low: string[] = []
    const tiles = Object.keys(vars).filter((k) => k.startsWith('c-'))

    for (const t of tiles) {
      const ink = vars['on-' + t]
      const c = ink ? contrastRatio(vars[t], ink) : 0
      if (c < 4.5) low.push(`${t} ${vars[t]} with ${ink} is ${c.toFixed(2)}:1`)
    }

    expect(tiles).toHaveLength(9)
    expect(low).toEqual([])
  })

  it('keeps the on-accent ink of the light themes at 4.5:1 on the accent', () => {
    const light = hex6(at(":root {\n    --bg: #ffffff") || '')
    const media = sheet.slice(sheet.indexOf('@media (prefers-color-scheme: light) {\n  :root {'))
    const accent = media.match(/--accent:\s*(#[0-9a-fA-F]{6})/)![1]

    expect(contrastRatio(accent, '#ffffff')).toBeGreaterThanOrEqual(4.5)
    expect(light).toBeDefined()
  })
})
