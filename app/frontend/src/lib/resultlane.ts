// The result lane under the response: what a request's checks, extractions and outcome rules would do with the
// response on screen (Go's TryResult, with nothing sent). This is the words for it, and the rule a clicked value turns
// into. Before: the checks were tried on the response, but an extraction or an outcome rule was learned by sending.
import type { Starter } from './assertstarters'
import { valueCheck } from './assertstarters'
import type { BodyRead } from './readmarks'

/** The sections of a request's results: its checks, what it extracts, and its outcomes. */
export type Section = 'checks' | 'extract' | 'outcomes'

/** The shape of the Go ResultTryView. */
export interface ResultTry {
  at: string
  passed: boolean
  checks: { line: string; verdict: string; note: string }[]
  extracts: { name: string; found: boolean; value: string; note: string }[]
  outcomes: { name: string; rule: string; verdict: string; note: string; routes: { flow: string; from: string; to: string }[] }[]
  taken: string[]
  /** The values of a JSON body that the extractions, checks and outcome rules read (marked in the response tree). */
  reads?: BodyRead[]
}

export interface LaneSummary {
  /** "2/3 checks"; "" when the request has none. */
  checks: string
  checksTone: 'ok' | 'bad' | ''
  /** "sets token, id"; "token not found" for one that matched nothing; "" when it extracts nothing. */
  extracts: string
  extractsOk: boolean
  /** "routes to success, not-found"; "routes to nothing" when no outcome holds. */
  outcomes: string
}

// A check the send could not read counts as failed. One that was neither run by the send nor can be tried without one
// (added since, and it reads a variable) is not run: it must not read as passing.
// Before: both counted as neither, so "0/1" was drawn green and the panel said "The check passes".
export function checkCounts(checks: ResultTry['checks']): { passed: number; failed: number; unrun: number; tone: 'ok' | 'bad' | '' } {
  const passed = checks.filter((c) => c.verdict === 'passed').length
  const failed = checks.filter((c) => c.verdict === 'failed' || c.verdict === 'error').length
  const unrun = checks.length - passed - failed
  return { passed, failed, unrun, tone: failed ? 'bad' : unrun || !checks.length ? '' : 'ok' }
}

/** The one-line summary: the part of each section a person looks at first. */
export function laneSummary(t: ResultTry): LaneSummary {
  const { passed, tone } = checkCounts(t.checks)
  const found = t.extracts.filter((e) => e.found)
  const lost = t.extracts.filter((e) => !e.found && e.name)
  let extracts = ''
  if (found.length && !lost.length) extracts = `sets ${found.map((e) => e.name).join(', ')}`
  else if (lost.length) extracts = `${lost.map((e) => e.name).join(', ')} not found${found.length ? `, sets ${found.map((e) => e.name).join(', ')}` : ''}`
  return {
    checks: t.checks.length ? `${passed}/${t.checks.length} ${t.checks.length === 1 ? 'check' : 'checks'}` : '',
    checksTone: tone,
    extracts,
    extractsOk: lost.length === 0,
    outcomes: t.taken.length ? `routes to ${t.taken.join(', ')}` : 'routes to nothing',
  }
}

/** What the response header's chip and the footer's Results tab say of the results: "Results · 1/1 checks · 2 extracted". */
export interface ResultsChip {
  /** The chip in the response header. */
  text: string
  /** The same in a narrow pane. */
  short: string
  /** The mark on the footer tab: "1/1", or "" when the request has no checks. */
  mark: string
  /** How many checks wait for a send. */
  unrun: number
  tone: 'ok' | 'bad' | ''
}

/** The chip and the tab mark for what the rules did with the response on screen; just "Results" before that is known. */
export function resultsChip(t: ResultTry | null): ResultsChip {
  if (!t) return { text: 'Results', short: 'Results', mark: '', unrun: 0, tone: '' }
  const { passed, unrun, tone } = checkCounts(t.checks)
  const found = t.extracts.filter((e) => e.found).length
  const lost = t.extracts.filter((e) => !e.found && e.name).length
  const checks = t.checks.length ? `${passed}/${t.checks.length}` : ''
  const parts = [checks ? `${checks} checks` : '', found ? `${found} extracted` : '', lost ? `${lost} not found` : ''].filter(Boolean)
  return {
    text: ['Results', ...parts].join(' · '),
    short: checks ? `Results · ${checks}` : 'Results',
    mark: checks,
    unrun,
    tone: lost ? 'bad' : tone,
  }
}

/**
 * The verdict a flow would reach with this response: which outcomes it has, and which of them an arrow uses. An outcome
 * a flow does not use says so, so a rule written for nothing is seen at once.
 */
export function laneVerdict(t: ResultTry): string {
  if (!t.taken.length) return 'No outcome holds for this response, so a flow would not go on from this step.'
  const used = t.outcomes.filter((o) => t.taken.includes(o.name) && o.routes.length)
  const unused = t.taken.filter((n) => !used.some((o) => o.name === n))
  const where = used.map((o) => `${o.name} → ${o.routes.map((r) => r.to).join(', ')}`).join('; ')
  const first = `This response has ${t.taken.length === 1 ? 'the outcome' : 'the outcomes'} ${t.taken.join(' and ')}.`
  if (!used.length) return `${first} No arrow of a flow uses ${t.taken.length === 1 ? 'it' : 'them'}.`
  return `${first} A flow would go on: ${where}.${unused.length ? ` No arrow uses ${unused.join(', ')}.` : ''}`
}

/**
 * The expression-language path of a body value the tree picked: the tree's `$.items[0].sku` is `body.items[0].sku`
 * there, and a key that is not a plain name goes in brackets (`body["x-id"]`). "" for a path that is not one of the
 * tree's (an XML one), which has no such reading.
 */
export function bodyPathOf(picked: string): string {
  if (!picked.startsWith('$')) return ''
  let out = 'body'
  let rest = picked.slice(1)
  while (rest) {
    let m = /^\.([A-Za-z_][A-Za-z0-9_]*)/.exec(rest)
    if (m) out += `.${m[1]}`
    else if ((m = /^\[(\d+)\]/.exec(rest))) out += `[${m[1]}]`
    else if ((m = /^\['((?:[^'\\]|\\.)*)'\]/.exec(rest))) out += `[${JSON.stringify(m[1].replace(/\\'/g, "'"))}]`
    else return ''
    rest = rest.slice(m[0].length)
  }
  return out
}

/** The check a clicked value suggests ("body.items[0].sku == \"A1\""), or null for a value with no body path. */
export function checkFromValue(picked: string, value: unknown): Starter | null {
  const path = bodyPathOf(picked)
  if (!path || value === undefined) return null
  const line = valueCheck(path, value)
  return line ? { label: line, line } : null
}

/** A name for an outcome made from a clicked value: the last word of its path, in words ("sku" for body.items[0].sku). */
export function outcomeNameFrom(picked: string): string {
  const words = picked.match(/[A-Za-z_][A-Za-z0-9_]*/g) ?? []
  const last = words[words.length - 1]
  return last && last !== 'body' ? last.replace(/_/g, '-') : ''
}

/** The shape of the Go RouteChoiceView: an arrow "Route it" could add. */
export interface RouteChoice {
  flowNode: string
  flowLabel: string
  from: string
  fromName: string
  to: string
  toName: string
}

/** One entry of the Route it menu: the step to go on to, under the heading of the flow and step it leaves from. */
export interface RouteEntry {
  label: string
  /** Starts a group: "In checkout, after Pay". */
  heading?: string
  title: string
  choice: RouteChoice
}

/**
 * The entries of the Route it menu, grouped by the step the arrow leaves from, in the order Go listed them. A request
 * that no flow sends has none.
 */
export function routeEntries(choices: readonly RouteChoice[], outcome: string): RouteEntry[] {
  const out: RouteEntry[] = []
  let group = ''
  for (const c of choices) {
    const id = `${c.flowNode}\n${c.from}`
    out.push({
      label: `Go on to ${c.toName}`,
      heading: id === group ? undefined : `In ${c.flowLabel}, after ${c.fromName}`,
      title: `Adds an arrow: ${c.toName} runs when ${c.fromName} ends with ${outcome}. It is written to the flow's file.`,
      choice: c,
    })
    group = id
  }
  return out
}

/** What the toast says once the arrow is in the flow. */
export function routedText(outcome: string, c: RouteChoice): string {
  return `Arrow added in ${c.flowLabel}: ${c.toName} runs when ${c.fromName} ends with ${outcome}.`
}

/** What to say when there is nothing to route to. */
export const NO_ROUTE = 'No flow has a step after this request that is not routed from this outcome already. Add the request to a flow to route it.'

/** What an outcome's verdict looks like beside its row in the Outcomes section: a mark, a short word and the sentence for the tooltip. */
export interface VerdictChip {
  mark: string
  text: string
  title: string
}

const VERDICTS: Record<string, VerdictChip> = {
  matches: { mark: '✓', text: 'matches', title: 'This response has this outcome' },
  misses: { mark: '✗', text: 'no match', title: 'This response does not have this outcome' },
  off: { mark: '–', text: 'off', title: 'Switched off: it never matches' },
  unknown: { mark: '?', text: 'needs a send', title: 'The rule reads something only a send has (a variable, the environment)' },
  error: { mark: '!', text: 'rule error', title: 'The rule cannot be read' },
}

/** The chip of the outcome at position i of the editor's list, named name; null when the lane has no verdict for that row (a row typed after the response was tried). */
export function outcomeChip(tried: ResultTry | null | undefined, i: number, name: string): VerdictChip | null {
  const o = tried?.outcomes[i]
  if (!o || o.name !== name) return null
  const chip = VERDICTS[o.verdict]
  return chip ? { ...chip, title: o.note && o.verdict !== 'matches' ? `${chip.title}: ${o.note}` : chip.title } : null
}

/** The chip of the extraction at position i of the editor's list, named name: the value it takes now, or that nothing matched. Null when there is no verdict for that row. */
export function extractLive(tried: ResultTry | null | undefined, i: number, name: string): { state: 'ok' | 'none'; text: string; title: string } | null {
  const e = tried?.extracts[i]
  if (!e || e.name !== name || !name.trim()) return null
  if (!e.found) return { state: 'none', text: 'no match', title: e.note ? `Nothing taken from this response: ${e.note}` : 'Nothing taken from this response' }
  return { state: 'ok', text: e.value === '' ? '(empty)' : e.value, title: 'What this response gives, tried now without sending' }
}
