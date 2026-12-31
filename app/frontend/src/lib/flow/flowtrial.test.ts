import { describe, expect, it } from 'vitest'
import { trialHeadline, trialSummary } from './flowtrial'
import type { FlowTrial } from '$lib/app/types'

const base: FlowTrial = { ok: true, proof: 'signed-in', items: [], expires: '', detail: '', tookMs: 420 }
const now = new Date('2030-01-01T00:00:00Z')

describe('trialSummary', () => {
  it('says how long it took and how long the sign-in is used', () => {
    expect(trialSummary({ ...base, expires: '2030-01-01T00:59:00Z' }, now)).toBe('took 420 ms; used for 59 min, then it signs in again')
    expect(trialSummary({ ...base, expires: '2030-01-01T05:00:00Z', tookMs: 1500 }, now)).toBe('took 1.5 s; used for 5 hours, then it signs in again')
  })

  it('says the sign-in is used until the server refuses it when no expiry was given', () => {
    expect(trialSummary(base, now)).toBe('took 420 ms; used until the server refuses it')
  })

  // Before: an API key that no server had seen was headed "It works", "used until the server refuses it".
  it('says no server was asked for a credential that was only worked out here', () => {
    const built = { ...base, proof: 'built', tookMs: 0 }

    expect([trialHeadline(built), trialSummary(built, now)]).toEqual(['Ready to send, not yet checked', 'No server was asked. This is what it adds to a request; only a send shows whether the server accepts it.'])
  })

  // Before: a client certificate, which only a connection can prove, was headed "It works" too.
  it('says it was not tested when only a send can tell', () => {
    const cert = { ...base, proof: 'send-only', detail: 'its certificate is presented when a request connects; only a send proves it' }

    expect([trialHeadline(cert), trialSummary(cert, now)]).toEqual(['Not tested', 'Its certificate is presented when a request connects; only a send proves it.'])
  })

  it('gives the reason when it did not sign in', () => {
    // Before: a failed trial showed only "Did not sign in", and the reason was in a notice that went away.
    expect(trialSummary({ ...base, ok: false, detail: 'the flow auth/sign-in did not pass (status 401)' }, now)).toBe('the flow auth/sign-in did not pass (status 401)')
  })
})
