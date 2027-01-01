import { describe, expect, it } from 'vitest'
import { contrastRatio } from '$lib/ui/contrast'

import { sheet, darkSheet, lightSheet } from './sheetread'

const hexes = (line: string, prefix: string) => Object.fromEntries([...line.matchAll(new RegExp(`--${prefix}-([A-Za-z]+):\\s*(#[0-9a-fA-F]{6})\\b`, 'g'))].map((m) => [m[1], m[2]]))
const lineWith = (start: string, css = sheet) => css.split('\n').find((l) => l.startsWith(start)) ?? ''

describe('verb colours', () => {
  // Before: only text, muted, accent, fail, status and syntax colours were checked; a verb (GET, SQL…) is drawn as text
  // on the panel, and the light SQL colour was 4.41:1 there.
  const dark = hexes(lineWith(':root { --v-GET', darkSheet), 'v')
  const light = hexes(lineWith(':root { --v-GET', lightSheet), 'v')

  it('are read from both sets', () => {
    expect(Object.keys(dark).length).toBeGreaterThan(20)
    expect(Object.keys(light)).toEqual(Object.keys(dark))
  })

  it('reach 4.5:1 on the dark background and panel', () => {
    const low = Object.entries(dark).flatMap(([n, c]) => ['#131519', '#1a1d22'].filter((bg) => contrastRatio(c, bg) < 4.5).map((bg) => `${n} ${c} on ${bg}`))

    expect(low).toEqual([])
  })

  it('reach 4.5:1 on the light background and panel', () => {
    const low = Object.entries(light).flatMap(([n, c]) => ['#ffffff', '#f7f8fa'].filter((bg) => contrastRatio(c, bg) < 4.5).map((bg) => `${n} ${c} on ${bg}`))

    expect(low).toEqual([])
  })
})

describe('verb pills in every theme', () => {
  // A pill is the verb's colour on a 16% tint of itself over the page or a panel (display/Verb.svelte).
  // Before: only the stock light and dark were checked; on Nord's panel the DELETE, NATS and MARIADB pills were under 3:1.
  const mix = (v: string, under: string) => '#' + [1, 3, 5].map((i) => Math.round(0.16 * parseInt(v.slice(i, i + 2), 16) + 0.84 * parseInt(under.slice(i, i + 2), 16)).toString(16).padStart(2, '0')).join('')
  const light = hexes(lineWith(':root { --v-GET', lightSheet), 'v')
  const dark = hexes(lineWith(':root { --v-GET', darkSheet), 'v')
  const themes = [...sheet.matchAll(/^\[data-theme='([a-z-]+)'\][^{\n]*\{([^}]*--panel:[^}]*)\}/gm)].map((m) => ({ name: m[1], body: m[2] }))

  it('reads the themes', () => {
    expect(themes.map((t) => t.name)).toContain('nord')
    expect(themes.length).toBeGreaterThan(5)
  })

  it('reach 3:1 on each theme background and panel', () => {
    const low = themes.flatMap(({ name, body }) => {
      const own = hexes(sheet.split('\n').find((l) => l.startsWith(`:root[data-theme='${name}'] { --v-`)) ?? '', 'v')
      const verbs = { ...(/color-scheme:\s*light/.test(body) ? light : dark), ...own }
      const unders = [...body.matchAll(/--(?:bg|panel):\s*(#[0-9a-fA-F]{6})/g)].map((m) => m[1])
      return unders.flatMap((bg) => Object.entries(verbs).filter(([, c]) => contrastRatio(c, mix(c, bg)) < 3).map(([n, c]) => `${name} ${n} ${c} on ${bg}`))
    })

    expect(low).toEqual([])
  })
})

describe('the Send button', () => {
  // The label is white (--on-send) on a gradient between two stops per colour choice. Under 4.5:1 is a known gap in
  // the stock colours (a bold 13 px label is not "large text"); the list may not grow, and nothing may fall under 3:1.
  const stops = (block: string) => [...block.matchAll(/--send-([ab]):\s*(#[0-9a-fA-F]{6})/g)].map((m) => m[2])
  const choices: Record<string, string[]> = {
    default: stops(lineWith('  --send-a: #')),
    violet: stops(lineWith("[data-send='violet']")),
    emerald: stops(lineWith("[data-send='emerald']")),
    cyan: stops(lineWith("[data-send='cyan']")),
  }
  const KNOWN_UNDER_4_5 = ['default #d4541a', 'violet #5a78ee', 'violet #8a63d8', 'emerald #1f9e70', 'cyan #0f8fb0']

  it('reads every colour choice from app.css', () => {
    for (const [name, s] of Object.entries(choices)) expect(s, name).toHaveLength(2)
  })

  it('keeps white on every stop at 3:1 or better, and the stops under 4.5:1 to the known ones', () => {
    const under3: string[] = []
    const under45: string[] = []
    for (const [name, s] of Object.entries(choices)) {
      for (const c of s) {
        const r = contrastRatio('#ffffff', c)
        if (r < 3) under3.push(`${name} ${c} ${r.toFixed(2)}`)
        if (r < 4.5) under45.push(`${name} ${c}`)
      }
    }

    expect(under3).toEqual([])
    expect(under45.filter((x) => !KNOWN_UNDER_4_5.includes(x))).toEqual([])
  })
})
