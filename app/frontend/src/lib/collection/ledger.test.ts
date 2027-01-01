import { describe, expect, it } from 'vitest'
import { cleanSum, cleanText, entryKind } from './ledger'

const done = (more: Partial<Parameters<typeof cleanText>[0]>) => ({ removed: 0, failed: 0, skipped: 0, problems: [], error: '', ...more })

describe('ledger wording', () => {
  it('sorts an entry by why it is still there', () => {
    expect(entryKind({ state: 'failed', removable: true })).toBe('failed')
    expect(entryKind({ state: 'pending', removable: true })).toBe('kept')
    // Before: n/a. A secret in the values cannot be sent from a saved run, whatever its state says.
    expect(entryKind({ state: 'failed', removable: false })).toBe('stuck')
  })

  it('says what a removal did and the first reason when something did not go', () => {
    expect(cleanText(done({ removed: 2 }))).toEqual({ text: 'Removed 2 things.', ok: true })
    expect(cleanText(done({ removed: 1, failed: 1, problems: ['o-9: the server answered 500'] }))).toEqual({ text: 'Removed 1 thing, 1 failed. o-9: the server answered 500', ok: false })
    expect(cleanText(done({ skipped: 1 })).ok).toBe(false)
  })

  it('shows an error from Go as it is', () => {
    expect(cleanText(done({ error: 'the saved run r1 could not be read' }))).toEqual({ text: 'the saved run r1 could not be read', ok: false })
  })

  it('adds up the removals of several runs', () => {
    // Before: n/a. Entries of two runs can be ticked together.
    expect(cleanSum([done({ removed: 1 }), done({ removed: 2, failed: 1, problems: ['x: no'] })])).toEqual(done({ removed: 3, failed: 1, problems: ['x: no'] }))
  })
})
