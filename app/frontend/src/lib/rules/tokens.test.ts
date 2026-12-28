import { describe, expect, it } from 'vitest'

// Colours live in app.css as theme tokens. A hex colour in a component would look
// right in one theme and wrong in the others, so none may come back.
const components = import.meta.glob(['../../App.svelte', '../../components/**/*.svelte'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>

describe('component styles', () => {
  it('use theme tokens, not hex colours', () => {
    const offenders = Object.entries(components).flatMap(([file, text]) =>
      [...text.matchAll(/#[0-9a-fA-F]{3}(?:[0-9a-fA-F]{3})?\b/g)].map((m) => `${file}: ${m[0]}`),
    )

    expect(Object.keys(components).length).toBeGreaterThan(20) // the glob still finds them
    expect(offenders).toEqual([])
  })
})

describe('type scale', () => {
  // The test runner leaves a ?raw CSS import empty, so the file is read from disk (the project has no Node typings).
  it('follows the font size setting: every --fs-* token is built from --font-size', async () => {
    // @ts-ignore
    const { readFileSync } = (await import('node:fs')) as { readFileSync: (url: URL, enc: string) => string }
    const sheet = readFileSync(new URL('../../app.css', import.meta.url), 'utf8')

    const scale = [...sheet.matchAll(/(--fs-(?:xs|sm|md|lg|xl)):\s*([^;]+);/g)]

    expect(scale.map((m) => m[1])).toEqual(['--fs-xs', '--fs-sm', '--fs-md', '--fs-lg', '--fs-xl'])
    // Before: the scale was fixed pixels (11, 12, 13, 15, 20), so the setting changed only the body text.
    for (const [, name, value] of scale) expect(value, name).toContain('var(--font-size')
  })
})

describe('reduced motion', () => {
  it('stops every looping animation, not only the toast and the dialog', async () => {
    // @ts-ignore
    const { readFileSync } = (await import('node:fs')) as { readFileSync: (url: URL, enc: string) => string }
    const sheet = readFileSync(new URL('../../app.css', import.meta.url), 'utf8')
    const block = sheet.slice(sheet.indexOf('@media (prefers-reduced-motion: reduce)'))

    // Before: only Toasts.svelte and Overlays.svelte had a reduced-motion rule; the canvas arcs looped for ever.
    expect(block).toMatch(/animation-iteration-count:\s*1\s*!important/)
    expect(block).toMatch(/\*, \*::before, \*::after/)
  })
})

describe('native controls', () => {
  it('take the accent colour', async () => {
    // @ts-ignore
    const { readFileSync } = (await import('node:fs')) as { readFileSync: (url: URL, enc: string) => string }
    const sheet = readFileSync(new URL('../../app.css', import.meta.url), 'utf8')

    // Before: checkboxes and radios drew in the browser's blue whatever the theme.
    expect(sheet).toMatch(/:root\s*\{\s*accent-color:\s*var\(--accent\)/)
  })
})

describe('system settings', () => {
  it('follows more-contrast under "system" and has thin themed scrollbars', async () => {
    // @ts-ignore
    const { readFileSync } = (await import('node:fs')) as { readFileSync: (url: URL, enc: string) => string }
    const sheet = readFileSync(new URL('../../app.css', import.meta.url), 'utf8')

    // Before: neither existed; the High contrast theme had to be chosen by hand and the scrollbars were the system's wide ones.
    expect(sheet).toMatch(/@media \(prefers-contrast: more\)\s*\{\s*:root:not\(\[data-theme\]\)/)
    expect(sheet).toMatch(/scrollbar-width:\s*thin/)
    expect(sheet).toMatch(/::-webkit-scrollbar-thumb/)
  })
})

describe('custom properties', () => {
  // A var(--name) that nothing defines is silently empty: the rule it sits in does nothing, in every theme.
  it('every var(--name) used in a component or lib file is defined somewhere', () => {
    const files = {
      ...(import.meta.glob(['../../App.svelte', '../../components/**/*.svelte'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>),
      ...(import.meta.glob(['../**/*.ts', '!../**/*.test.ts'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>),
    }
    // The theme sheet is read from disk (a ?raw CSS import is empty under the test runner).
    const defined = new Set<string>()
    const used: { file: string; name: string }[] = []
    const add = (text: string, file: string, sheet: boolean) => {
      for (const m of text.matchAll(/(--[a-zA-Z0-9-]+)\s*:/g)) defined.add(m[1])
      for (const m of text.matchAll(/style:(--[a-zA-Z0-9-]+)/g)) defined.add(m[1])
      for (const m of text.matchAll(/['"`](--[a-zA-Z0-9-]+)['"`]/g)) defined.add(m[1])
      if (sheet) return
      for (const m of text.matchAll(/var\((--[a-zA-Z0-9-]+)/g)) if (!m[1].endsWith('-')) used.push({ file, name: m[1] })
    }
    return (async () => {
      // @ts-ignore
      const { readFileSync } = (await import('node:fs')) as { readFileSync: (url: URL, enc: string) => string }
      add(readFileSync(new URL('../../app.css', import.meta.url), 'utf8'), 'app.css', true)
      for (const [file, text] of Object.entries(files)) if (!file.endsWith('.test.ts')) add(text, file, false)

      // Before: FlowiOverlayEditor and MessageFeed used var(--hover), which no theme defines, so their row hover did nothing.
      const missing = used.filter((u) => !defined.has(u.name)).map((u) => `${u.file}: ${u.name}`)
      expect(missing).toEqual([])
    })()
  })
})

// A ratchet, like the raw-<button> count in designsystem.test.ts: these literals are being moved to tokens (--fs-*,
// --r-*, --mono), so each count may go down and must never go up. When one drops, lower the number here.
// Before: the check covered hex colours only, so pixel radii, pixel font sizes and monospace stacks crept back.
describe('literal sizes and fonts in components', () => {
  const count = (re: RegExp) => Object.values(components).reduce((n, text) => n + [...text.matchAll(re)].length, 0)

  it('has no more pixel font sizes than the current baseline', () => {
    expect(count(/font-size:\s*[0-9.]+px/g)).toBeLessThanOrEqual(12)
  })

  it('has no more pixel border radii than the current baseline', () => {
    expect(count(/border-radius:\s*[0-9.]+px/g)).toBeLessThanOrEqual(29)
  })

  it('has no more literal monospace stacks than the current baseline', () => {
    expect(count(/font(?:-family)?:[^;}]*\b(?:ui-monospace|Menlo|monospace)\b/g)).toBeLessThanOrEqual(13)
  })
})

// Wave 3, visual design (review section 5, items 4, 5, 7, 9, 10, 12, 13, 14).
describe('visual tokens', async () => {
  const { sheet: css } = await import('./sheetread')
  const { splitMark } = await import('$lib/format/glyphs')
  const raw = import.meta.glob(['../../App.svelte', '../../components/**/*.svelte'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>
  const styleOf = (text: string) => [...text.matchAll(/<style[^>]*>([\s\S]*?)<\/style>/g)].map((m) => m[1]).join('\n')
  const markup = (text: string) => text.replace(/<script[\s\S]*?<\/script>/g, '').replace(/<style[\s\S]*?<\/style>/g, '')

  it('has the spacing, icon, weight and letter-spacing tokens', () => {
    // Before: the scale had 1, 2, 3, 4 and 6, so a 2, 6 or 10 px gap was a literal (`gap: 6px` alone appeared 111 times).
    for (const name of ['--sp-0-5: 2px', '--sp-1-5: 6px', '--sp-2-5: 10px', '--ic-xs: 12px', '--ic-sm: 14px', '--ic-md: 16px', '--ic-lg: 20px', '--fw-normal: 400', '--fw-strong: 600', '--fw-bold: 700', '--ls-caps: 0.05em']) {
      expect(css, name).toContain(name)
    }
    expect(css).toMatch(/\.eyebrow \{[^}]*text-transform: uppercase[^}]*letter-spacing: var\(--ls-caps\)/)
    expect(css).toMatch(/\.num \{ font-variant-numeric: tabular-nums; \}/)
  })

  it('writes no px literal of 2 px or more in a gap, margin or padding, and no raw font weight or letter-spacing', () => {
    const offenders: string[] = []
    for (const [file, text] of Object.entries(raw)) {
      for (const m of styleOf(text).matchAll(/(?<![\w-])(gap|row-gap|column-gap|margin[a-z-]*|padding[a-z-]*)\s*:\s*([^;}{]*)/g)) {
        if (/(?<![\w.])([2-9]|[1-9][0-9]+)(\.[0-9]+)?px/.test(m[2])) offenders.push(`${file}: ${m[0]}`)
      }
      for (const m of styleOf(text).matchAll(/font-weight:\s*(\d+|bold)\b/g)) offenders.push(`${file}: ${m[0]}`)
    }

    expect(offenders).toEqual([])
  })

  it('uses 11 px (--fs-xs) only for bold or capital text', () => {
    // Before: --fs-xs was used 291 times for body and secondary text; 11 px is for labels that are bold or in capitals.
    const offenders: string[] = []
    for (const [file, text] of Object.entries(raw)) {
      for (const m of styleOf(text).matchAll(/\{([^{}]*)\}/g)) {
        const body = m[1]
        if (!/var\(--(fs|cv)-xs\)/.test(body)) continue
        const strong = /text-transform:\s*uppercase|font-weight:\s*var\(--fw-(strong|bold)\)|font:\s*(var\(--fw-(strong|bold)\)|[6-9]00\b)/.test(body)
        if (!strong) offenders.push(`${file}: ${body.trim().slice(0, 80)}`)
      }
    }

    expect(offenders).toEqual([])
  })

  it('defines each light/dark colour once: no data-mode copy and no second light set under a media query', () => {
    // Before: the status, syntax, verb and development-status colours were written twice (system light, and data-mode light).
    expect(css).not.toContain('data-mode')
    expect(css).not.toMatch(/prefers-color-scheme: light\) \{ :root:not\(\[data-theme\]\) \{ --(ok|syn|v-|st-)/)
    for (const name of ['--ok', '--syn-key', '--v-GET', '--st-gray', '--v-FLOW']) expect(css, name).toMatch(new RegExp(`${name}:\\s*light-dark\\(`))
  })

  it('paints the select chevron with a mask in --muted, not a colour written into an image', () => {
    const select = raw['../../components/ui/Select.svelte']

    expect(select).toMatch(/mask:\s*url\(/)
    expect(select).toContain('background: var(--muted)')
    expect(css).not.toMatch(/select \{[^}]*background-image/)
  })

  it('keeps the chevron on the select: the select fills the wrapper that draws it', () => {
    // Before: in a form column the wrapper stretched to the full row while the select kept its own width, so the
    // chevron sat at the far right, away from the box (the Schedules and Kafka forms).
    const select = raw['../../components/ui/Select.svelte']

    expect(select).toMatch(/\n\s*select \{[^}]*flex: 1;[^}]*min-width: 0;/)
  })

  it('draws ✓ ✗ ⚠ as icons: no such glyph is left in a template or a Status', () => {
    // Before: ⚠ may render as a colour emoji and ✓ is a different weight in every typeface.
    // A glyph is allowed only where it is handed to <Mark g=...> (which draws it as an icon), or in a title or label (plain text).
    const unmarked = Object.entries(raw)
      .filter(([file]) => file !== '../../components/display/Mark.svelte')
      .flatMap(([file, text]) => [...markup(text).matchAll(/.*[✓✗✕⚠].*/g)].filter((m) => !/<Mark\b|'[✓✗✕⚠]|title=|aria-label|\{#if|class:/.test(m[0])).map((m) => `${file}: ${m[0].trim().slice(0, 80)}`))

    expect(unmarked).toEqual([])
    expect(splitMark('✓ 3 of 3 passed')).toEqual({ icon: 'check', rest: '3 of 3 passed' })
    expect(splitMark('⚠ careful').icon).toBe('alert')
    expect(splitMark('✗ no').icon).toBe('close')
    expect(splitMark('plain')).toEqual({ icon: '', rest: 'plain' })
  })

  it('gives the Icon its sizes as tokens, and the app no px icon size but the odd one', () => {
    const icons = Object.values(raw).flatMap((text) => [...text.matchAll(/<(?:Icon|IconButton|StatusIcon)\b[^<]*?\ssize=\{(\d+)\}/g)].map((m) => m[1]))

    // Before: 10 sizes (10 to 20) were written as numbers in 80 places.
    expect(icons.length).toBeLessThan(5)
  })

  it('shows the failure of a flow, a drift check and an environment comparison with a shape, and puts the Fail port\'s cross on the canvas', () => {
    expect(raw['../../components/flow/FlowTools.svelte']).toContain('<Status tone={d.fails ? \'bad\' : \'warn\'} plain>')
    expect(raw['../../components/screens/EnvCompareScreen.svelte']).toContain('<Status tone="warn" plain>missing</Status>')
    expect(raw['../../components/flow/FlowEditor.svelte']).toContain('<Status tone={failedSteps.length ? \'bad\' : \'ok\'} plain>')
    expect(raw['../../components/flow/FlowEditor.svelte']).toContain('<Icon name="close" size="xs" /> Failed at')
    expect(raw['../../components/flow/StepCard.svelte']).toContain("{#if p.tone === 'fail'}<path class=\"portmark\"")
  })

  it('puts the canvas cards in the tab order, with the arrow keys between them', () => {
    // Before: every card was tabindex -1, so the canvas could not be reached from the keyboard.
    const canvas = raw['../../components/flow/Canvas.svelte']

    expect(canvas).toContain('tabindex={u.id === rovingId ? 0 : -1}')
    expect(canvas).toContain('onkeydown={(e) => onunitkey(e, u)}')
    expect(canvas).toMatch(/e\.key\.startsWith\('Arrow'\)/)
    expect(canvas).toContain("if (e.target !== e.currentTarget")
  })
})
