// The load test of the Run tab: what the person types, as numbers Go takes, and what comes back, as lines and a chart.
// Go holds the test and works the numbers out (lib/load_api.go, internal/bridge/runner_load.go); this file only reads
// what was typed and draws what came back.
import type { LoadView } from '$lib/app/types'

/** What the form asks for, as typed. */
export interface LoadForm {
  vus: string
  ramp: string
  hold: string
  think: string
  /** One limit a line: "p95<500ms", "errors<1%", "create:p99<2s". */
  limits: string
  /** CSV text: a first line naming the flow's inputs, then a row for each turn. */
  data: string
  /** The environment's name, typed, for a protected environment. */
  confirm: string
}

export const loadDefaults: LoadForm = { vus: '10', ramp: '10', hold: '30', think: '500', limits: 'p95<800ms\nerrors<1%', data: '', confirm: '' }

/** A whole number from what was typed, kept between lo and hi; blank or odd text is the fallback. */
export function whole(text: string, lo: number, hi: number, fallback: number): number {
  const n = Math.trunc(Number(text))
  if (!text.trim() || !Number.isFinite(n)) return fallback
  return Math.min(hi, Math.max(lo, n))
}

/** The request Go takes. */
export function loadRequest(f: LoadForm) {
  return {
    vus: whole(f.vus, 1, 200, 10),
    rampSeconds: whole(f.ramp, 0, 3600, 0),
    holdSeconds: whole(f.hold, 1, 3600, 30),
    thinkMillis: whole(f.think, 0, 600000, 0),
    thresholds: f.limits.split('\n').map((l) => l.trim()).filter(Boolean),
    dataCsv: f.data,
    confirmEnv: f.confirm.trim(),
  }
}

/** How long the test takes, from what was typed: "40 s", "2 min 5 s". */
export function lengthText(f: Pick<LoadForm, 'ramp' | 'hold'>): string {
  return durationText(whole(f.ramp, 0, 3600, 0) + whole(f.hold, 1, 3600, 30))
}

export function durationText(seconds: number): string {
  const s = Math.round(seconds)
  if (s < 60) return `${s} s`
  const m = Math.floor(s / 60)
  return s % 60 ? `${m} min ${s % 60} s` : `${m} min`
}

/** A time in milliseconds as it reads best: "84 ms", "1.4 s". */
export function msText(ms: number): string {
  if (!Number.isFinite(ms) || ms <= 0) return '–'
  if (ms < 10) return `${ms.toFixed(1)} ms`
  if (ms < 1000) return `${Math.round(ms)} ms`
  return `${(ms / 1000).toFixed(ms < 10000 ? 1 : 0)} s`
}

/** A share, 0 to 1, as a percentage: "0.4%". */
export function shareText(share: number): string {
  const p = share * 100
  if (p === 0) return '0%'
  return `${p < 10 ? p.toFixed(1) : Math.round(p)}%`
}

/** A threshold verdict's measured value in its own unit. */
export function sawText(v: { saw: number; unit: string }): string {
  return v.unit === 'share' ? shareText(v.saw) : msText(v.saw)
}

/** How a step's p95 moved against the test before: "+12%", "−8%", "same" within 2%; "" without a baseline. */
export function changeText(step: { hasBaseline: boolean; changePct: number }): string {
  if (!step.hasBaseline) return ''
  const p = step.changePct
  if (Math.abs(p) < 2) return 'same'
  return `${p > 0 ? '+' : '−'}${Math.round(Math.abs(p))}%`
}

/** The tone of a change: slower is bad, faster is good, within 2% is neither. */
export function changeTone(step: { hasBaseline: boolean; changePct: number }): 'fail' | 'ok' | '' {
  if (!step.hasBaseline || Math.abs(step.changePct) < 2) return ''
  return step.changePct > 0 ? 'fail' : 'ok'
}

/** The headline of a finished test. */
export function loadHeadline(v: Pick<LoadView, 'result' | 'problem'>): string {
  const r = v.result
  if (!r || v.problem) return v.problem || 'The test did not run.'
  if (r.cancelled) return 'Stopped before it ended.'
  const failed = r.thresholds.filter((t) => !t.passed).length
  if (failed) return `${failed} of ${r.thresholds.length} limits broken.`
  if (!r.passed) return `${r.turns.errors} of ${r.turns.count} turns failed.`
  return r.thresholds.length ? 'Every limit held.' : 'No turn failed.'
}

/** Seconds left, as "12 s left" (or "" at the end). */
export function leftText(v: Pick<LoadView, 'elapsed' | 'total'>): string {
  const left = Math.max(0, Math.round(v.total - v.elapsed))
  return left ? `${durationText(left)} left` : ''
}

export interface ChartLine {
  /** The points of a polyline, in the chart's own units (0 to w, 0 to h). */
  points: string
  /** The largest value the line was scaled to. */
  max: number
}

/** A line over the series: x by time (0 to total seconds), y by value (0 to its largest, at least min). */
export function chartLine(series: { second: number }[], value: (p: never) => number, total: number, w: number, h: number, min = 1): ChartLine {
  const vals = series.map((p) => value(p as never))
  const max = Math.max(min, ...vals)
  const span = Math.max(1, total, series.at(-1)?.second ?? 1)
  const pts = series.map((p, i) => `${((p.second / span) * w).toFixed(1)},${(h - (vals[i] / max) * h).toFixed(1)}`)
  return { points: pts.join(' '), max }
}

/** What a limit can be made of, as examples the form offers to add: the text to write and what it says in plain words. */
export const LIMIT_EXAMPLES = [
  { text: 'p95<500ms', says: '95 of every 100 turns finish in under half a second' },
  { text: 'p99<2s', says: '99 of every 100 turns finish in under 2 seconds' },
  { text: 'avg<300ms', says: 'the average turn takes under 300 ms' },
  { text: 'max<5s', says: 'no turn takes 5 seconds or more' },
  { text: 'errors<1%', says: 'fewer than 1 turn in 100 fails (a failed check or a 5xx answer)' },
] as const

/** A limit for one step instead of the whole turn: "create:p95<300ms". */
export function stepLimit(node: string, text = 'p95<500ms'): string {
  return `${node}:${text}`
}

/** The limits box with one more line, unless it has that line already. */
export function addLimit(limits: string, line: string): string {
  const lines = limits.split('\n').map((l) => l.trim()).filter(Boolean)
  return lines.includes(line) ? limits : [...lines, line].join('\n')
}

/** A CSV to start from: a column for each input the flow asks for and two rows to change. */
export function csvExample(inputs: string[]): string {
  const names = inputs.length ? inputs : ['user']
  return [names.join(','), names.map((n) => `${n}_1`).join(','), names.map((n) => `${n}_2`).join(',')].join('\n')
}

/** How many rows the CSV holds under its first line, for "3 rows: each turn takes the next". */
export function rowCount(csv: string): number {
  const lines = csv.split('\n').filter((l) => l.trim())
  return Math.max(0, lines.length - 1)
}

export interface ChartRow {
  key: 'p95' | 'rate' | 'users'
  name: string
  /** What the line is, in plain words. */
  about: string
  now: string
  peak: string
  points: string
}

/** The three lines of the chart, each with its own scale from zero to its highest value, and what it says in words. */
export function chartRows(series: { second: number; p95: number; perSecond: number; vus: number }[], total: number, w: number, h: number): ChartRow[] {
  const p95 = chartLine(series, (p: { p95: number }) => p.p95, total, w, h, 1)
  const rate = chartLine(series, (p: { perSecond: number }) => p.perSecond, total, w, h, 1)
  const users = chartLine(series, (p: { vus: number }) => p.vus, total, w, h, 1)
  const last = series.at(-1)
  const turns = (n: number) => (n >= 10 ? String(Math.round(n)) : n.toFixed(1))
  return [
    { key: 'p95', name: 'How long a turn takes (p95)', about: '95 of every 100 turns in that second were faster than this', now: msText(last?.p95 ?? 0), peak: msText(p95.max), points: p95.points },
    { key: 'rate', name: 'Turns finished a second', about: 'how many whole runs of the flow ended each second', now: turns(last?.perSecond ?? 0), peak: turns(rate.max), points: rate.points },
    { key: 'users', name: 'Users running', about: 'virtual users working at that moment', now: String(last?.vus ?? 0), peak: String(users.max), points: users.points },
  ]
}
