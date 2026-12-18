import { describe, expect, it } from 'vitest'
import { sheet as css } from './sheetread'
import logo from '../../components/display/Logo.svelte?raw'

// The icon exists as several files (macOS tile, Windows tile, the macOS layer) and as the in-app Logo. They are drawn by hand from one design,
// so a colour or a path changed in one and not the others would ship a mismatched icon. Before: the colours were kept in step by a comment.
const sources = import.meta.glob(['../../../../build/appicon.svg', '../../../../build/appicon-windows.svg', '../../../../build/appicon.icon/Assets/flowi_icon_vector.svg'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>

const token = (name: string) => new RegExp(`--${name}:\\s*(#[0-9a-fA-F]{6})`).exec(css)?.[1].toLowerCase()
const paths = (s: string) => [...s.matchAll(/\bd="([^"]+)"/g)].map((m) => m[1])

describe('the brand icon', () => {
  it('draws the same f and three bars in the in-app Logo and in every icon source', () => {
    const drawn = Object.values(sources)
    const inApp = paths(logo)

    expect(drawn).toHaveLength(3)
    expect(inApp).toHaveLength(4)
    for (const svg of drawn) for (const d of inApp) expect(paths(svg), d).toContain(d)
  })

  it('uses the colours of the brand tokens in every icon source', () => {
    const colours = ['brand-bar-1', 'brand-bar-2', 'brand-bar-3', 'brand-ink'].map((t) => token(t)!)

    for (const c of colours) expect(c).toBeDefined()
    for (const svg of Object.values(sources)) for (const c of colours) expect(svg.toLowerCase(), c).toContain(c)
    // The macOS layer has no tile: Icon Composer paints it from icon.json.
    for (const [file, svg] of Object.entries(sources)) if (!file.includes('/Assets/')) expect(svg.toLowerCase(), file).toContain(token('brand-tile')!)
  })

  it('does not name the old crimson tile or yellow dot anywhere', () => {
    for (const svg of Object.values(sources)) expect(svg.toLowerCase()).not.toMatch(/e11d48|ffe600|c8153f|9f1239/)
    expect(css).not.toMatch(/brand-wave|brand-dot/)
  })
})
