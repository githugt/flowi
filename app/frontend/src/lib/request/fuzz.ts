import type { FuzzPlan, FuzzPlace, FuzzResult } from '$lib/app/types'

/** What a pass means, as the two choices of the tab. */
export const FUZZ_EXPECTS = [
  { value: 'no_server_error', label: 'The server does not break', hint: 'A 5xx or no answer to a bad body fails.' },
  { value: 'rejected', label: 'The server says no to bad bodies', hint: 'That, and a 2xx or 3xx to a bad body fails too.' },
] as const

export const FUZZ_MAX = 200
export const FUZZ_DEFAULT = 20

/** The number of bad bodies as typed, kept to what the step takes (1 to 200); a blank or odd entry is the default. */
export function fuzzCount(text: string): number {
  const n = Math.trunc(Number(text))
  if (!text.trim() || !Number.isFinite(n) || n < 1) return FUZZ_DEFAULT
  return Math.min(n, FUZZ_MAX)
}

/** The headline of a finished try, in one sentence. */
export function fuzzHeadline(r: Pick<FuzzResult, 'cases' | 'failed' | 'problem'>): string {
  if (r.problem) return r.problem
  if (r.cases === 0) return 'Nothing was sent.'
  if (r.failed === 0) return `All ${r.cases} bad bodies were handled.`
  return `${r.failed} of ${r.cases} bad bodies broke it.`
}

/** The tone of the headline: ok, fail, or '' when there is no verdict. */
export function fuzzTone(r: Pick<FuzzResult, 'cases' | 'failed' | 'problem'>): 'ok' | 'fail' | '' {
  if (r.problem || r.cases === 0) return ''
  return r.failed === 0 ? 'ok' : 'fail'
}

/** A status as a short phrase for the count under the headline: "400 × 18". */
export function statusCount(s: { status: string; count: number }): string {
  return `${s.status === '0' ? 'no answer' : s.status} × ${s.count}`
}

/** A place of the body in the Fuzz tab, with what the person has chosen for it. */
export interface PlaceRow {
  path: string
  /** text, number, true/false, object, list or null; '' for a place the person added that the body does not have. */
  kind: string
  /** How many built-in bad values the place gets. */
  tries: number
  /** Bad values go here. */
  on: boolean
  /** The person's own bad values, one to a line. */
  values: string
  /** Only those, not the built-in ones too. */
  only: boolean
  /** The values box is open. */
  open: boolean
}

/** The lines of a values box that hold a value: a blank line is no value (write "" for the empty text). */
export function valueLines(text: string): string[] {
  return text.split('\n').map((l) => l.replace(/\r$/, '')).filter((l) => l.trim() !== '')
}

/** The places Go takes: a place turned off is skipped, one with values of its own carries them; the rest say nothing. */
export function placesOf(rows: PlaceRow[]): FuzzPlace[] {
  const out: FuzzPlace[] = []
  for (const r of rows) {
    const values = valueLines(r.values)
    if (!r.on) out.push({ path: r.path, values: [], only: false, skip: true })
    else if (values.length) out.push({ path: r.path, values, only: r.only, skip: false })
  }
  return out
}

/** The rows after a new plan: the places of the body in their order, keeping what was chosen for a path that was there
 * before, then the places the person added that the body does not have. */
export function rowsFrom(plan: Pick<FuzzPlan, 'fields'>, before: PlaceRow[]): PlaceRow[] {
  const had = new Map(before.map((r) => [r.path, r]))
  const rows = plan.fields.map((f): PlaceRow => {
    const old = had.get(f.path)
    return { path: f.path, kind: f.kind, tries: f.tries, on: old?.on ?? true, values: old?.values ?? '', only: old?.only ?? false, open: old?.open ?? false }
  })
  const known = new Set(plan.fields.map((f) => f.path))
  return [...rows, ...before.filter((r) => !known.has(r.path) && r.kind === '')]
}

/** A place the person adds by typing its path, for a field the body does not have yet. */
export function addedRow(path: string): PlaceRow {
  return { path: path.trim(), kind: '', tries: 0, on: true, values: '', only: false, open: true }
}

/** What changes the plan, as one string: the plan is asked for again when it changes. */
export function placesKey(places: FuzzPlace[]): string {
  return JSON.stringify(places)
}

/** In words, what a send at this count would do. */
export function sendSummary(plan: Pick<FuzzPlan, 'planned' | 'cases' | 'problem'>, count: number): string {
  if (plan.problem) return ''
  if (plan.planned === 0) return 'Nothing to send: every place is left out.'
  const sent = Math.min(count, plan.planned)
  const reached = new Set(plan.cases.slice(0, sent).map((c) => c.path)).size
  const places = new Set(plan.cases.map((c) => c.path)).size
  const bodies = (n: number) => `${n} bad ${n === 1 ? 'body' : 'bodies'}`
  if (sent >= plan.planned) return `Sends all ${bodies(plan.planned)}, ${reached === 1 ? 'one place' : `${reached} places`}.`
  const of = places > reached ? ` of ${places}` : ''
  return `Sends the first ${bodies(sent)} of ${plan.planned}, which reach ${reached}${of} ${reached === 1 && !of ? 'place' : 'places'}. The rest are not sent.`
}

/** How the person's own values are written, as examples. */
export const VALUE_EXAMPLES = [
  { text: '-1', says: 'a number' },
  { text: 'null', says: 'null' },
  { text: '"12"', says: 'the text 12 (quotes make it text)' },
  { text: '[]', says: 'an empty list (any JSON works)' },
  { text: 'hello', says: 'anything that is not JSON is text as it stands' },
] as const

/** The templates a text value may hold, as the step reads them. */
export const VALUE_TEMPLATES = [
  { text: '${long:5000}', says: '5000 letters in a row (up to a million)' },
  { text: '${repeat:ab:300}', says: 'the text ab, 300 times' },
  { text: '${nul}', says: 'a NUL character (code 0)' },
  { text: '${crlf}', says: 'a line break pair, the end of a header line' },
  { text: '${rtl}', says: 'a right-to-left override that flips what follows' },
  { text: '${emoji}', says: 'a character that takes four bytes' },
] as const

/** The values box with one more line (a template or an example from the help). */
export function withLine(text: string, line: string): string {
  const base = text.replace(/\n+$/, '')
  return base ? `${base}\n${line}` : line
}

/** What trying one bad body again found, in one sentence. */
export function againText(r: Pick<FuzzResult, 'cases' | 'failed' | 'problem' | 'failures'>): string {
  if (r.problem) return r.problem
  if (r.cases === 0) return 'Nothing was sent.'
  if (r.failed === 0) return 'It is handled now.'
  return `It still breaks: ${r.failures[0]?.why ?? 'no reason given'}.`
}
