// What the "Try it" of a flow authentication says in a line.
import type { FlowTrial } from '$lib/app/types'

/** "took 0.4 s, used for 59 min", or the reason it did not sign in. */
export function trialSummary(t: FlowTrial, now: Date = new Date()): string {
  const took = t.tookMs >= 1000 ? `${(t.tookMs / 1000).toFixed(1)} s` : `${t.tookMs} ms`
  if (!t.ok) return t.detail || `took ${took}`
  if (!t.expires) return `took ${took}; used until the server refuses it`
  const mins = Math.max(0, Math.round((new Date(t.expires).getTime() - now.getTime()) / 60000))
  const span = mins >= 120 ? `${Math.round(mins / 60)} hours` : `${mins} min`
  return `took ${took}; used for ${span}, then the flow runs again`
}
