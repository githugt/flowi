import { describe, expect, it } from 'vitest'
import editor from './RequestEditor.svelte?raw'
import { ICONS } from '$lib/ui/icons'

// Before: Assert, Trace and Outcomes were drawn with one icon, and Trace took a tab of its own in a wide row.
describe('the sections of a request', () => {
  it('Given Assert, Trace and Outcomes Then each has its own icon', () => {
    const icons = ['Assert', 'Trace', 'Outcomes'].map((s) => editor.match(new RegExp(`${s}: '([a-z]+)'`))?.[1])

    expect(icons.every(Boolean)).toBe(true)
    expect(new Set(icons).size).toBe(3)
    for (const i of icons) expect(ICONS, String(i)).toHaveProperty(i as string)
  })
  it('Given a wide row Then the rarely used sections (Trace among them) are tabs last, so they stay under More', () => {
    expect(editor).toContain('...rest.filter((s) => !isAdvancedSection(s)), ...rest.filter(isAdvancedSection)')
  })
})
