import { describe, expect, it } from 'vitest'
import { contrastRatio } from '$lib/ui/contrast'
import { darkSheet, lightSheet, sheet } from './sheetread'

const NAMES = ['h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'bold', 'italic', 'code']

const hexes = (body: string) => Object.fromEntries([...body.matchAll(/--([a-z0-9-]+):\s*(#[0-9a-fA-F]{6})\b/g)].map((m) => [m[1], m[2]]))
const colours = (css: string) => {
  const at = css.indexOf(':root {\n  --md-h1')
  expect(at).toBeGreaterThan(-1)
  return hexes(css.slice(at, css.indexOf('\n}', at)))
}

/** Each chosen theme's pane and panel colours, and whether it is a light one. */
const themes = [...sheet.matchAll(/^((?:\[data-theme='[^']+'\](?:, )?)+) \{([^}]*)\}/gm)].flatMap((m) =>
  [...m[1].matchAll(/data-theme='([^']+)'/g)].map((n) => ({ name: n[1], ...hexes(m[2]), light: /color-scheme:\s*light/.test(m[2]) }) as Record<string, string> & { name: string; light: boolean }),
)

describe('the colours of written text', () => {
  // Before: every heading was one size and colour, and bold and italics looked like the text around them.
  it('reads at 4.5:1 on the page and the panel of every theme', () => {
    const light = colours(lightSheet)
    const dark = colours(darkSheet)
    const low: string[] = []

    for (const t of themes) {
      for (const name of NAMES) {
        const ink = (t.light ? light : dark)['md-' + name]
        for (const bg of [t.bg, t.panel]) {
          const c = contrastRatio(ink, bg)
          if (c < 4.5) low.push(`${t.name}: md-${name} ${ink} on ${bg} is ${c.toFixed(2)}:1`)
        }
      }
    }

    expect(themes.length).toBeGreaterThanOrEqual(8)
    expect(low).toEqual([])
  })

  it('gives each heading level a colour of its own, in both sets', () => {
    for (const set of [colours(lightSheet), colours(darkSheet)]) {
      expect(new Set(NAMES.slice(0, 6).map((n) => set['md-' + n])).size).toBe(6)
    }
  })
})
