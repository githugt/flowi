// What a group of steps shows about how its steps went, and which of them are drawn at a zoom.

import type { GroupBox } from '$lib/app/types'

// From best to worst: a group reads as the worst of its steps.
const RANK = ['', 'skipped', 'passed', 'running', 'cancelled', 'failed', 'error', 'aborted']

export interface Rollup {
  status: string // the worst status among the steps ('' before a run)
  text: string // "2 steps", "✓ 3 of 3 passed", "✗ 1 of 3 failed"
}

/** How a group's steps went, from the status of each of its steps. */
export function rollup(steps: readonly string[], statuses: Readonly<Record<string, string | undefined>>): Rollup {
  let worst = ''
  let passed = 0
  let failed = 0
  let skipped = 0
  for (const s of steps) {
    const st = statuses[s] ?? ''
    if (RANK.indexOf(st) > RANK.indexOf(worst)) worst = st
    if (st === 'passed') passed++
    else if (st === 'skipped') skipped++
    else if (RANK.indexOf(st) >= RANK.indexOf('failed')) failed++
  }
  const n = steps.length
  const count = `${n} ${n === 1 ? 'step' : 'steps'}`
  if (!worst) return { status: '', text: count }
  if (skipped === n) return { status: 'skipped', text: 'skipped' }
  if (failed) return { status: worst, text: `✗ ${failed} of ${n} failed` }
  if (worst === 'running') return { status: worst, text: `${passed} of ${n} done` }
  return { status: worst, text: `✓ ${passed} of ${n} passed` }
}

/** The units not drawn at the overview: every unit inside a group, since its block stands for them. */
export function hiddenInOverview(groups: readonly GroupBox[]): Set<string> {
  const out = new Set<string>()
  for (const g of groups) for (const u of g.units) out.add(u)
  return out
}
