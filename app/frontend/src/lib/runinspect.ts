// What the run dock shows of a run read against the last green one. The Go side (FlowService.InspectRun) does the
// walk; this turns its answer into rows: where each bar sits, how much slower or faster a step was, which steps to list.
// Before: a failed run showed its failing step and nothing about the earlier step that began the trouble.
import { formatSpan } from './timeline'
import { statusMark } from './statusmark'

export interface DiffLine {
  kind: 'same' | 'add' | 'del'
  text: string
}

export interface InspectedStep {
  id: string
  status: string
  /** Go's answer: the step failed, errored or was aborted. */
  failed: boolean
  startMs: number
  durationMs: number
  baseStatus?: string
  baseStartMs: number
  baseDurationMs: number
  changed: boolean
}

export interface FirstDifference {
  step: string
  what: 'status' | 'sent' | 'received'
  /** Follows the step's name: "it got something else back". */
  text: string
  lines: DiffLine[]
  /** The step is the one that failed: nothing before it differs. */
  failing: boolean
}

/** A named value (a variable, an extracted value, a declared output) beside the same value of the baseline run. */
export interface ValueRow {
  name: string
  value: string
  before: string
  hadBefore: boolean
  changed: boolean
  /** The baseline had it and this run does not. */
  gone: boolean
}

export interface OutcomeRow {
  name: string
  /** The steps the outcome leads to; none when it leads nowhere. */
  to: string[]
  /** A named outcome fired with no step connected to it. */
  dangling: boolean
}

export interface RunInspection {
  runId: string
  baselineId: string
  steps: InspectedStep[]
  first?: FirstDifference
  failure?: { step: string; text: string }
  vars: { name: string; before: string; after: string; hadBefore: boolean; hadAfter: boolean }[]
  /** The flow's declared outputs as the run ended. */
  produced: ValueRow[]
}

export interface StepInspection {
  sent: DiffLine[]
  received: DiffLine[]
  checks: { name: string; detail?: string; passed: boolean }[]
  problems: string[]
  /** The flow's variables as the step left them, beside the baseline's; `hasVars` says the run kept them for the step. */
  vars: ValueRow[]
  hasVars: boolean
  /** Both runs kept the request's headers and body, so `sent` compares them. */
  sentFull: boolean
  /** This run kept the request's headers and body for the step. */
  hasRequest: boolean
  outcomes: OutcomeRow[]
  extracted: ValueRow[]
}

/** A variable a re-run from a step would read from the last run, offered for a change. */
export interface PartInput {
  name: string
  value: string
  /** The last run's value held a secret, which a run does not keep. */
  masked?: boolean
  readers: string[]
}

/** The variables the person changed, by name: only those whose text differs from what the last run ended with. */
export function changedInputs(inputs: PartInput[], draft: Record<string, string>): Record<string, string> {
  return Object.fromEntries(inputs.filter((i) => draft[i.name] !== undefined && draft[i.name] !== i.value).map((i) => [i.name, draft[i.name]]))
}

/** What a re-run says about itself afterwards: "Re-run from create with first_sku = MUG-01." */
export function rerunWords(step: string, edits: Record<string, string>): string {
  const set = Object.entries(edits).map(([name, text]) => `${name} = ${text}`)
  return set.length ? `Re-run from ${step} with ${set.join(', ')}.` : `Re-run from ${step}, nothing changed.`
}

export type DockFilter = 'all' | 'failed' | 'changed'

/** One line of the dock's step list. Left and width are shares of the longer of the two runs. */
export interface DockRow {
  id: string
  status: string
  failed: boolean
  mark: string
  ran: boolean
  left: number
  width: number
  /** Where the last green run's twin of this step ended, as a share of the same axis; null without a baseline. */
  ghostAt: number | null
  /** "212 ms", or "not run". */
  duration: string
  /** "same", "+340 ms" or "−12 ms" against the baseline; "" when there is nothing to say. */
  delta: string
  slower: boolean
  changed: boolean
}


/** A step that ran: a skipped one, or one the run never reached, did not. */
const didRun = (status: string) => status !== '' && status !== 'skipped'

/** How much longer or shorter a step took than its twin; under 40 ms either way is "same", as it is noise. */
export function deltaWords(ms: number, baseMs: number): { text: string; slower: boolean } {
  const gap = ms - baseMs
  if (Math.abs(gap) < 40) return { text: 'same', slower: false }
  return { text: `${gap > 0 ? '+' : '−'}${formatSpan(Math.abs(gap))}`, slower: gap > 0 }
}

/** The step list of the dock. With `compare` off the baseline is ignored: no ghost ticks, no deltas, no marks. */
export function dockRows(steps: InspectedStep[], compare: boolean): DockRow[] {
  const total = steps.reduce((end, s) => Math.max(end, s.startMs + s.durationMs, compare ? s.baseStartMs + s.baseDurationMs : 0), 0)
  const share = (ms: number) => (total > 0 ? Math.min(100, (ms / total) * 100) : 0)
  return steps.map((s) => {
    const ran = didRun(s.status)
    const hasTwin = compare && ran && didRun(s.baseStatus ?? '') && s.baseDurationMs > 0
    const gap = hasTwin ? deltaWords(s.durationMs, s.baseDurationMs) : null
    return {
      id: s.id,
      status: s.status,
      failed: s.failed,
      mark: statusMark(s.status),
      ran,
      left: ran ? Math.min(share(s.startMs), 99) : 0,
      width: ran ? Math.max(share(s.durationMs), 1) : 0,
      ghostAt: hasTwin ? share(s.baseStartMs + s.baseDurationMs) : null,
      duration: ran ? formatSpan(s.durationMs) : 'not run',
      delta: gap?.text ?? '',
      slower: gap?.slower ?? false,
      changed: compare && s.changed,
    }
  })
}

/** The rows to list: every step, only the ones that went wrong, or those and the ones that differ from the baseline. */
export function filterDockRows(rows: DockRow[], filter: DockFilter): DockRow[] {
  if (filter === 'failed') return rows.filter((r) => r.failed)
  if (filter === 'changed') return rows.filter((r) => r.changed || r.failed)
  return rows
}

/** The step the dock opens on: the canvas selection when the run has it, else the step that failed, else the first. */
export function pickStep(steps: InspectedStep[], selected: string, failure?: { step: string }): string {
  if (steps.some((s) => s.id === selected)) return selected
  if (failure && steps.some((s) => s.id === failure.step)) return failure.step
  return steps[0]?.id ?? ''
}

/** The sentence under the verdict that points at the first difference. `baseline` names the run compared with; `what` says which kind it is. */
export function firstDifferenceWords(first: FirstDifference, baseline: string, what = 'last green run'): string {
  if (first.failing) return `${first.step} is the first step that differs from the ${what} (${baseline}): ${first.text}. Nothing before it does.`
  return `The first difference from the ${what} (${baseline}) is in ${first.step}: ${first.text}.`
}

/** How many of the rows differ from the baseline's. */
export const changedCount = (rows: readonly ValueRow[]) => rows.filter((r) => r.changed).length

/**
 * The variables the Variables tab lists for a step: the flow's variables as that step left them when this run kept them,
 * else the ones the run ended with (which are all a run saved before reports kept them step by step has).
 */
export function variableView(detail: StepInspection | null, ended: RunInspection['vars']): { rows: ValueRow[]; scope: 'step' | 'end' } {
  if (detail?.hasVars) return { rows: detail.vars, scope: 'step' }
  return {
    rows: ended.map((v) => ({ name: v.name, value: v.after, before: v.before, hadBefore: v.hadBefore, changed: true, gone: v.hadBefore && !v.hadAfter })),
    scope: 'end',
  }
}

/** The label of the Variables tab's count: what differs when there is a baseline, else nothing. */
export function variableCount(view: { rows: ValueRow[] }, hasBaseline: boolean): number | undefined {
  return hasBaseline ? changedCount(view.rows) : undefined
}

/** Reads the lines of one side of a diff back as the JSON they were printed from; undefined when they are not JSON. */
function sideOf(lines: DiffLine[], drop: 'add' | 'del'): unknown {
  try {
    return JSON.parse(lines.filter((l) => l.kind !== drop).map((l) => l.text).join('\n'))
  } catch {
    return undefined
  }
}

const isObject = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)

/** The names that differ on every run or say nothing about the flow's logic: a check on them would only be noise. */
const NOISY = /^(id|.*_id|.*Id|.*_at|.*At|time|.*token.*|.*secret.*|.*password.*|date|timestamp|nonce|etag)$/i

/** One changed scalar: where it is in the response (`body.items[0].stock`) and what it was and is. */
export interface Leaf {
  path: string
  before: unknown
  after: unknown
}

/** The first scalar, in document order, whose value differs between two parsed outputs. `path` is rooted at the response. */
export function firstChangedLeaf(before: unknown, after: unknown, path = ''): Leaf | null {
  if (isObject(before) && isObject(after)) {
    for (const key of Object.keys(after)) {
      if (!(key in before)) continue
      const found = firstChangedLeaf(before[key], after[key], path ? `${path}.${key}` : key)
      if (found) return found
    }
    return null
  }
  if (Array.isArray(before) && Array.isArray(after)) {
    for (let i = 0; i < Math.min(before.length, after.length); i++) {
      const found = firstChangedLeaf(before[i], after[i], `${path}[${i}]`)
      if (found) return found
    }
    return null
  }
  const scalar = (v: unknown) => v === null || ['string', 'number', 'boolean'].includes(typeof v)
  return scalar(before) && scalar(after) && before !== after ? { path, before, after } : null
}

/** A check offered at the step where a run first differs from the green one. */
export interface CheckSuggestion {
  line: string
  /** Says why in plain words: "stock was 38 and is 0". */
  why: string
}

const lastKey = (path: string) => path.replace(/\[\d+\]/g, '').split('.').pop() ?? ''

/**
 * A check that would have failed at the step where the run first went different, written from what that step received
 * in the green run and in this one: a number that was positive and is zero must stay positive; a flag or a status word
 * must stay what it was. Anything else (an id, a time, a price) is not offered, since pinning it would fail on every
 * later run. Only what the response holds is read (`status`, `body…`), never its headers. Null when nothing suits.
 */
export function suggestCheck(received: DiffLine[]): CheckSuggestion | null {
  const before = sideOf(received, 'add')
  const after = sideOf(received, 'del')
  const leaf = firstChangedLeaf(before, after)
  if (!leaf || !(leaf.path === 'status' || leaf.path.startsWith('body'))) return null
  const key = lastKey(leaf.path)
  if (NOISY.test(key) && leaf.path !== 'status') return null
  if (leaf.path === 'status') return { line: `status == ${leaf.before}`, why: `the status was ${leaf.before} and is ${leaf.after}` }
  if (typeof leaf.before === 'number' && typeof leaf.after === 'number') {
    return leaf.before > 0 && leaf.after === 0 ? { line: `${leaf.path} > 0`, why: `${key} was ${leaf.before} and is 0` } : null
  }
  if (typeof leaf.before === 'boolean' || /^(status|state|result|outcome|ok|success|error)$/i.test(key)) {
    const lit = typeof leaf.before === 'string' ? (leaf.before.length <= 40 ? JSON.stringify(leaf.before) : null) : String(leaf.before)
    return lit === null ? null : { line: `${leaf.path} == ${lit}`, why: `${key} was ${lit} and is ${JSON.stringify(leaf.after)}` }
  }
  return null
}
