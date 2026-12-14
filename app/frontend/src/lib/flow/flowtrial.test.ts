import { describe, expect, it } from 'vitest'
import { trialSummary } from './flowtrial'
import type { FlowTrial } from '$lib/app/types'

const base: FlowTrial = { ok: true, items: [], expires: '', detail: '', tookMs: 420 }
const now = new Date('2030-01-01T00:00:00Z')

describe('trialSummary', () => {
  it('says how long it took and how long the sign-in is used', () => {
    expect(trialSummary({ ...base, expires: '2030-01-01T00:59:00Z' }, now)).toBe('took 420 ms; used for 59 min, then the flow runs again')
    expect(trialSummary({ ...base, expires: '2030-01-01T05:00:00Z', tookMs: 1500 }, now)).toBe('took 1.5 s; used for 5 hours, then the flow runs again')
  })

  it('says the sign-in is used until the server refuses it when no expiry was given', () => {
    expect(trialSummary(base, now)).toBe('took 420 ms; used until the server refuses it')
  })

  it('gives the reason when it did not sign in', () => {
    // Before: a failed trial showed only "Did not sign in", and the reason was in a notice that went away.
    expect(trialSummary({ ...base, ok: false, detail: 'the flow auth/sign-in did not pass (status 401)' }, now)).toBe('the flow auth/sign-in did not pass (status 401)')
  })
})
