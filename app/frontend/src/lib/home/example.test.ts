import { describe, expect, it } from 'vitest'
import { hasCollections } from './example'

describe('hasCollections', () => {
  it.each([
    { name: 'no rows', roots: [], want: false },
    { name: 'only the Drafts space', roots: [{ kind: 'collection', scratch: true }], want: false },
    { name: 'a collection', roots: [{ kind: 'collection', scratch: true }, { kind: 'collection' }], want: true },
    { name: 'a missing one', roots: [{ kind: 'missing' }], want: false },
    { name: 'nothing known yet', roots: undefined, want: false },
  ])('should be $want for $name', ({ roots, want }) => {
    const got = hasCollections(roots)

    expect(got).toBe(want)
  })
})
