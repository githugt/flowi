// @vitest-environment happy-dom
import { afterEach, describe, expect, it } from 'vitest'
import { ignoredFor, ignoreField, stopIgnoring, stopIgnoringAll } from './ignored.svelte'

afterEach(() => {
  stopIgnoringAll('r:c:one')
  stopIgnoringAll('r:c:two')
})

const stored = (): Record<string, string[]> => JSON.parse(localStorage.getItem('flowi.diffIgnore') ?? '{}')

describe('ignored fields of a request', () => {
  it('ignores a field for that request only, as a pattern over every list position', () => {
    // Before: there was no way to say "this id changes every time", so it was marked on every send.
    const pattern = ignoreField('r:c:one', '$.items[0].id')

    expect(pattern).toBe('$.items[*].id')
    expect(ignoredFor('r:c:one')).toEqual(['$.items[*].id'])
    expect(ignoredFor('r:c:two')).toEqual([])
  })

  it('ignores a field once however often it is clicked', () => {
    ignoreField('r:c:one', '$.id')
    ignoreField('r:c:one', '$.id')

    expect(ignoredFor('r:c:one')).toEqual(['$.id'])
  })

  it('keeps the choice in the browser storage, by request', () => {
    ignoreField('r:c:one', '$.created_at')

    expect(stored()['r:c:one']).toEqual(['$.created_at'])
  })

  it('compares a field again when it is no longer ignored, and forgets an empty list', () => {
    ignoreField('r:c:one', '$.a')
    ignoreField('r:c:one', '$.b')

    stopIgnoring('r:c:one', '$.a')
    expect(ignoredFor('r:c:one')).toEqual(['$.b'])

    stopIgnoring('r:c:one', '$.b')
    expect(ignoredFor('r:c:one')).toEqual([])
    expect(stored()['r:c:one']).toBeUndefined()
  })

  it('compares every field again at once', () => {
    ignoreField('r:c:one', '$.a')
    ignoreField('r:c:one', '$.b')

    stopIgnoringAll('r:c:one')

    expect(ignoredFor('r:c:one')).toEqual([])
  })

  it('refuses a path that is not one of the body', () => {
    expect(ignoreField('r:c:one', 'line 4')).toBeNull()
    expect(ignoredFor('r:c:one')).toEqual([])
  })
})
