import { describe, expect, it } from 'vitest'
import { cleanText, runSummary, stateWord, totalLeft } from './ledger'
import type { LedgerRun } from '$lib/app/types'

const entry = (removable = true) => ({ label: 'o', request: 'orders/delete', with: 'id=o', state: 'pending', detail: '', removable })
const run = (entries = [entry()]): LedgerRun => ({ run: 'r1', flow: 'F1', flowName: 'Orders', env: 'staging', at: '2026-12-28 10:00', entries, removable: entries.some((e) => e.removable) })

describe('ledger wording', () => {
  it('counts what is left and names what cannot be removed now', () => {
    expect(runSummary(run([entry()]))).toBe('1 thing left')
    // Before: n/a. A secret in the values cannot be sent from a saved run; the line says so instead of offering it.
    expect(runSummary(run([entry(), entry(false)]))).toBe('2 things left, 1 holds a secret and cannot be removed now')
  })

  it('says what a removal did and the first reason when something did not go', () => {
    expect(cleanText({ removed: 2, failed: 0, skipped: 0, problems: [], error: '' })).toEqual({ text: 'Removed 2 things.', ok: true })
    expect(cleanText({ removed: 1, failed: 1, skipped: 0, problems: ['o-9: the server answered 500'], error: '' })).toEqual({ text: 'Removed 1 thing, 1 failed. o-9: the server answered 500', ok: false })
    expect(cleanText({ removed: 0, failed: 0, skipped: 1, problems: [], error: '' }).ok).toBe(false)
  })

  it('shows an error from Go as it is', () => {
    expect(cleanText({ removed: 0, failed: 0, skipped: 0, problems: [], error: 'the saved run r1 could not be read' })).toEqual({ text: 'the saved run r1 could not be read', ok: false })
  })

  it('totals the entries of every run of every collection', () => {
    expect(totalLeft([{ runs: [run([entry(), entry()]), run()] }, { runs: [] }])).toBe(3)
  })

  it('words the two states', () => {
    expect(stateWord('failed')).toBe('removal failed')
    expect(stateWord('pending')).toBe('kept')
  })
})
