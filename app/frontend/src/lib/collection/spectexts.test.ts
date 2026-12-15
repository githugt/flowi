import { describe, expect, it } from 'vitest'
import { changesOf, draftKey, itemMark, matching, shown } from './spectexts'
import type { SpecText } from '$lib/app/types'

const texts: SpecText[] = [
  { item: 'info', label: 'The API', operationId: '', fields: [
    { name: 'title', value: 'Pets', original: 'Pets', edited: false },
    { name: 'description', value: 'Mine', original: '', edited: true },
  ] },
  { item: 'GET /pets', label: 'GET /pets', operationId: 'listPets', fields: [
    { name: 'summary', value: 'List', original: 'List', edited: false },
    { name: 'description', value: '', original: '', edited: false },
  ] },
]

describe('shown', () => {
  it('should prefer the draft, even an empty one, and fall back to the saved text', () => {
    // Before: the editor had no drafts, so a text could not be cleared and saved with the others.
    expect(shown(texts, {}, 'info', 'title')).toBe('Pets')
    expect(shown(texts, { [draftKey('info', 'title')]: '' }, 'info', 'title')).toBe('')
    expect(shown(texts, {}, 'GET /nowhere', 'summary')).toBe('')
  })
})

describe('changesOf', () => {
  it('should list only drafts that differ, in the description order', () => {
    const drafts = { [draftKey('GET /pets', 'summary')]: 'All pets', [draftKey('info', 'title')]: 'Pets', [draftKey('info', 'description')]: 'New' }

    expect(changesOf(texts, drafts)).toEqual([
      { item: 'info', field: 'description', value: 'New' },
      { item: 'GET /pets', field: 'summary', value: 'All pets' },
    ])
  })
})

describe('itemMark', () => {
  it('should say unsaved before edited, and nothing for a text nobody touched', () => {
    expect(itemMark(texts[0], {})).toBe('edited')
    expect(itemMark(texts[0], { [draftKey('info', 'title')]: 'X' })).toBe('unsaved')
    expect(itemMark(texts[1], {})).toBe('')
  })
})

describe('matching', () => {
  it('should find an operation by its label, its id or what it says', () => {
    expect(matching(texts, '')).toHaveLength(2)
    expect(matching(texts, 'listpets').map((t) => t.item)).toEqual(['GET /pets'])
    expect(matching(texts, 'mine').map((t) => t.item)).toEqual(['info'])
    expect(matching(texts, 'zzz')).toEqual([])
  })
})
