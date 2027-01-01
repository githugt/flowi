// What a test of an authentication says. Go says what it showed (proof): a server signed us in, the credential was only
// worked out here, or nothing can be known before a send.
import type { FlowTrial } from '$lib/app/types'

export function trialHeadline(t: FlowTrial): string {
  if (!t.ok) return 'It did not work'
  if (t.proof === 'built') return 'Ready to send, not yet checked'
  if (t.proof === 'send-only') return 'Not tested'
  return 'Signed in'
}

/** "took 0.4 s; used for 59 min", what was not checked, or the reason it did not sign in. */
export function trialSummary(t: FlowTrial, now: Date = new Date()): string {
  const took = t.tookMs >= 1000 ? `${(t.tookMs / 1000).toFixed(1)} s` : `${t.tookMs} ms`
  if (!t.ok) return t.detail || `took ${took}`
  if (t.proof === 'built') return 'No server was asked. This is what it adds to a request; only a send shows whether the server accepts it.'
  if (t.proof === 'send-only') return t.detail.charAt(0).toUpperCase() + t.detail.slice(1) + '.'
  if (!t.expires) return `took ${took}; used until the server refuses it`
  const mins = Math.max(0, Math.round((new Date(t.expires).getTime() - now.getTime()) / 60000))
  const span = mins >= 120 ? `${Math.round(mins / 60)} hours` : `${mins} min`
  return `took ${took}; used for ${span}, then it signs in again`
}
