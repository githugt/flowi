import { describe, expect, it } from 'vitest'
import { chooseCollection, collectionOfTab, collectionsOf } from './reach'

const roots = [
  { id: 'c:C1', label: 'Shop', kind: 'collection' },
  { id: 'c:C2', label: 'Billing', kind: 'collection' },
  { id: 'c:scratch', label: 'Drafts', kind: 'collection', scratch: true },
  { id: 'g:flows', label: 'Flows', kind: 'group' },
]

describe('which collection a command without a row works on', () => {
  // Before: the chain builder and the review of changes could only be opened from a place that already named the collection.
  it('reads the collection out of a request, flow, page or changes tab', () => {
    expect(collectionOfTab('r:C1:abc')).toBe('C1')
    expect(collectionOfTab('f:C2:xyz')).toBe('C2')
    expect(collectionOfTab('screen:collection:C1')).toBe('C1')
    expect(collectionOfTab('screen:changes:C2')).toBe('C2')
    expect(collectionOfTab('screen:settings')).toBe('')
  })

  it('lists collections but not the Drafts space', () => {
    expect(collectionsOf(roots).map((c) => c.id)).toEqual(['C1', 'C2'])
  })

  it('uses the collection of the open tab, even when there are several', () => {
    expect(chooseCollection('r:C2:abc', roots)).toEqual({ kind: 'use', collection: { id: 'C2', label: 'Billing' } })
  })

  it('uses the only collection when no tab says, asks when there are several, and says when there are none', () => {
    expect(chooseCollection('screen:home', roots.slice(0, 1))).toEqual({ kind: 'use', collection: { id: 'C1', label: 'Shop' } })
    expect(chooseCollection('screen:home', roots)).toMatchObject({ kind: 'ask' })
    expect(chooseCollection('screen:home', [])).toEqual({ kind: 'none' })
  })
})
