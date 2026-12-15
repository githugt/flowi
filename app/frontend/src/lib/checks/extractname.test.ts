import { describe, expect, it } from 'vitest'
import { extractNameHint } from './extractname'

describe('extractNameHint', () => {
  it('says nothing for names that can follow a dot', () => {
    for (const n of ['token', 'example_id', '_x', 'Café', 'id2', '']) expect(extractNameHint(n), n).toBe('')
  })
  it('says nothing while the row is still empty or only has spaces', () => expect(extractNameHint('  ')).toBe(''))
  it('explains a hyphen and offers both fixes, read through nodes.<step>', () => {
    const hint = extractNameHint('example-id')
    expect(hint).toContain('minus sign')
    expect(hint).toContain('Name it example_id to write {{ nodes.<step>.example_id }}')
    expect(hint).toContain('{{ nodes.<step>["example-id"] }}')
    // Before: the hint told people to write {{ example_id }} or {{ vars["example-id"] }}; neither reads an extracted value.
    expect(hint).not.toContain('vars[')
  })
  it('suggests a name for other characters and for a leading digit', () => {
    expect(extractNameHint('order id')).toContain('Name it order_id')
    expect(extractNameHint('a.b')).toContain('Name it a_b')
    expect(extractNameHint('2fa')).toContain('Name it _2fa')
  })
  it('still gives the bracket form when no plain name can be made', () => {
    const hint = extractNameHint('---')
    expect(hint).not.toContain('Name it')
    expect(hint).toContain('{{ nodes.<step>["---"] }}')
  })
})
