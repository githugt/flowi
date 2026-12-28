import { describe, expect, it } from 'vitest'
import { ICONS } from '$lib/ui/icons'

const files = import.meta.glob(['../../App.svelte', '../../components/**/*.svelte'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>

// The names an `<Icon name=…>` is given in the markup: the plain ones, and every quoted word of an expression such as
// `name={ok ? 'check' : 'cross'}`.
function iconNames(text: string): string[] {
  const out: string[] = []
  for (const m of text.matchAll(/<Icon\s+name=(?:"([^"{}]+)"|\{([^}]*)\})/g)) {
    if (m[1]) out.push(m[1])
    else for (const q of (m[2] ?? '').replace(/[!=]==?\s*'[^']*'/g, '').matchAll(/'([a-z0-9-]+)'/g)) out.push(q[1]) // a word compared with is not a name
  }
  return out
}

describe('icon names', () => {
  // Before: the load test and the fuzz run asked for an icon called "x", which does not exist. An unknown name is not an error:
  // it draws a one-pixel dot, so a failed limit showed a dot where a cross belonged and nothing said why.
  it('names only icons that are drawn', () => {
    const unknown = Object.entries(files).flatMap(([file, text]) => iconNames(text).filter((n) => !(n in ICONS)).map((n) => `${file.slice(3)}: ${n}`))

    expect(unknown).toEqual([])
  })

  it('reads plain and conditional names', () => {
    expect(iconNames(`<Icon name="alert" size="sm" /> <Icon name={ok ? 'check' : 'x'} />`)).toEqual(['alert', 'check', 'x'])
    expect(iconNames(`<Icon name={s === 'done' ? 'check' : s !== 'a' ? 'clock' : 'refresh'} />`)).toEqual(['check', 'clock', 'refresh'])
  })
})
