import { describe, expect, it } from 'vitest'
import search from '../../components/ui/SearchField.svelte?raw'
import checkbox from '../../components/ui/Checkbox.svelte?raw'
import inline from '../../components/ui/InlineName.svelte?raw'

describe('the labels of a tool screen', () => {
  // Before: every label in a tool screen was stacked into a column, so the search box had its magnifier above the words.
  it('are stacked, except the shared controls that lay themselves out in a row', async () => {
    // @ts-ignore
    const { readFileSync } = (await import('node:fs')) as { readFileSync: (url: URL, enc: string) => string }
    const toolkit = readFileSync(new URL('../../toolkit.css', import.meta.url), 'utf8')
    const stacked = toolkit.split('\n').find((l) => l.startsWith('.tk label') && l.includes('flex-direction: column'))
    for (const [source, name] of [[search, 'search'], [checkbox, 'check'], [inline, 'inline']]) {
      expect(source, name).toContain(`<label class="${name}"`)
      expect(stacked, name).toContain(`.${name}`)
    }
  })
})
