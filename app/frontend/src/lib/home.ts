// What the home page works out from what Go sends: the journal's days and filter, what the start box holds, the line
// about schedules, and how to say what kinds of request there are.

import { recognise } from './paste'

export interface Home {
  collections: number
  requests: number
  http: number
  messaging: number
  grpc: number
  datasets: number
  flows: number
  environments: number
  secretVars: number
  schedules: number
  blueprints: number
  overlays: number
  withHooks: number
  tracingOn: boolean
  /** The try-out requests and flows, kept in no collection and so not counted above. */
  drafts: Draft[]
}

/** A try-out request or flow. */
export interface Draft {
  node: string
  kind: 'request' | 'flow'
  verb: string
  title: string
}

/** "12 HTTP · 2 messaging": the kinds of request there are, skipping the kinds there are none of. */
export function breakdownText(h: Pick<Home, 'http' | 'messaging' | 'grpc' | 'datasets'>): string {
  const parts: [number, string][] = [[h.http, 'HTTP'], [h.messaging, 'messaging'], [h.grpc, 'gRPC'], [h.datasets, 'data']]
  return parts.filter(([n]) => n > 0).map(([n, name]) => `${n} ${name}`).join(' · ')
}

/** A value a schedule's flow reads that its environment lacks. */
export interface MissingValue {
  name: string
  secret: boolean
  /** The environment has the row already and only the value is missing: there is nothing to add, only to type. */
  declared: boolean
}

/** One thing that needs the person, as Go words it. */
export interface NeedsYouItem {
  /** The same while the same thing is wrong, so a dismissal holds until something new happens. */
  id: string
  kind: 'failed' | 'unfinished' | 'missing' | 'no-flow'
  level: 'fail' | 'warn'
  title: string
  detail: string
  /** When the run started, local time ("2026-10-22 03:00"); "" for what is not a run. */
  at: string
  schedule: string
  /** The flow's tree node, "" when none. */
  node: string
  /** The run to open in the run inspector, "" when none. */
  run: string
  env: string
  missing: MissingValue[]
}

/** The items not dismissed, in Go's order (worst first). */
export function visibleNeeds(items: NeedsYouItem[], dismissed: Set<string>): NeedsYouItem[] {
  return items.filter((i) => !dismissed.has(i.id))
}

/** How many items were dismissed and are still true, so the page can say there are some to bring back. */
export function hiddenNeeds(items: NeedsYouItem[], dismissed: Set<string>): number {
  return items.filter((i) => dismissed.has(i.id)).length
}

/** The rows "Set in <environment>…" adds: the values the environment does not have a row for yet. */
export function rowsToAdd(item: Pick<NeedsYouItem, 'missing'>): { name: string; secret: boolean }[] {
  return item.missing.filter((m) => !m.declared).map((m) => ({ name: m.name, secret: m.secret }))
}

/** What the flows did since the person was last here, as Go counts and words it. */
export interface Since {
  /** The moment asked about, local time; "" when none is known. */
  at: string
  /** No run was saved since. */
  quiet: boolean
  chips: { text: string; level: 'fail' | 'warn' | 'ok' | '' }[]
}

/**
 * The nodes whose flow is running, after one more update from Go. Returns the same array when nothing changed, so a run's
 * many updates (each step finishing) do not make the page read its run reports again.
 */
export function runningAfter(running: string[], node: string, isRunning: boolean): string[] {
  const has = running.includes(node)
  if (isRunning === has) return running
  return isRunning ? [...running, node] : running.filter((n) => n !== node)
}

/** The page's first word by the hour of the day: "Good morning" until noon, "Good afternoon" until six, then "Good evening". */
export function greeting(now: Date): string {
  const h = now.getHours()
  return h < 12 ? 'Good morning' : h < 18 ? 'Good afternoon' : 'Good evening'
}

/**
 * The line of the notice shown at start-up when the window opened on restored tabs (not on Home) and something needs the
 * person; '' when nothing does. Counts only what was not dismissed.
 */
export function needsNote(items: NeedsYouItem[], dismissed: Set<string>): string {
  const open = visibleNeeds(items, dismissed)
  if (!open.length) return ''
  if (open.length === 1) return `${open[0].title}.`
  return `${open.length} things need you: ${open[0].title}, and ${open.length - 1} more.`
}

/** One send or flow run of the journal, as Go words it. */
export interface JournalEntry {
  id: string
  kind: 'request' | 'flow'
  /** The heading it stands under: "Today", "Yesterday", "Saturday", "2 December". */
  day: string
  /** Local time, "15:42". */
  time: string
  verb: string
  title: string
  where: string
  status: string
  level: 'ok' | 'warn' | 'fail'
  /** Why it went wrong; "" when it did not. */
  reason: string
  /** The tree node of the request or flow. */
  node: string
  /** The run to open in the run inspector; "" for a send. */
  run: string
}

/** The entries under their day headings, in the order given (newest first). */
export function journalDays(entries: JournalEntry[]): { day: string; entries: JournalEntry[] }[] {
  const out: { day: string; entries: JournalEntry[] }[] = []
  for (const e of entries) {
    const last = out[out.length - 1]
    if (last?.day === e.day) last.entries.push(e)
    else out.push({ day: e.day, entries: [e] })
  }
  return out
}

/** The entries that hold every word typed, in their name, place, verb, status, reason or day. */
export function filterJournal(entries: JournalEntry[], typed: string): JournalEntry[] {
  const words = typed.toLowerCase().split(/\s+/).filter(Boolean)
  return entries.filter((e) => {
    const text = [e.title, e.where, e.verb, e.status, e.reason, e.day].join(' ').toLowerCase()
    return words.every((w) => text.includes(w))
  })
}

/** What the start box holds: something to make a request from, something to import, words to look for, or nothing. */
export type Start = 'url' | 'curl' | 'http' | 'import' | 'search' | ''

// An address with a scheme, one that starts with a variable, or a host with a top-level name, localhost or an IP, with
// an optional port and path. Anything with a space is words.
const ADDRESS = /^(https?:\/\/|\{\{)\S+$|^(localhost|\d{1,3}(\.\d{1,3}){3}|[\w-]+(\.[\w-]+)*\.[a-z]{2,})(:\d+)?(\/\S*)?$/i

export function startOf(typed: string): Start {
  const t = typed.trim()
  if (!t) return ''
  const kind = recognise(t)
  if (kind) return kind.id === 'curl' || kind.id === 'http' ? kind.id : 'import'
  return ADDRESS.test(t) ? 'url' : 'search'
}

/** What the line about schedules says, and the strip it ends with; null when nothing is scheduled. */
export function scheduleLine(view: {
  runner?: { upcoming?: { name: string; at: string }[] }
  schedules?: { name: string; disabled: boolean; last?: { at: string; status: string; bad: boolean } | null; history: { run: string; status: string; at: string }[] }[]
}): { count: string; next: string; last: string; bad: boolean; history: { run: string; status: string; at: string }[] } | null {
  const all = view.schedules ?? []
  if (!all.length) return null
  const up = view.runner?.upcoming?.[0]
  // "2026-12-05 03:00" sorts as it reads, so the newest last run is the greatest.
  const ran = all.filter((s) => s.last).sort((a, b) => b.last!.at.localeCompare(a.last!.at))[0]
  return {
    count: all.length === 1 ? '1 schedule' : `${all.length} schedules`,
    next: up ? `next: ${up.name} at ${up.at.slice(11) || up.at}` : '',
    last: ran ? `${ran.name} last ${ran.last!.status}` : 'no run yet',
    bad: !!ran?.last!.bad,
    history: ran?.history ?? [],
  }
}

/** The drafts the journal has nothing of: never sent or run. `typed` narrows them as it narrows the journal. */
export function unsentDrafts(drafts: Draft[], entries: JournalEntry[], typed = ''): Draft[] {
  const sent = new Set(entries.map((e) => e.node))
  const words = typed.toLowerCase().split(/\s+/).filter(Boolean)
  return drafts.filter((d) => {
    const text = `${d.title} ${d.verb} drafts`.toLowerCase()
    return !sent.has(d.node) && words.every((w) => text.includes(w))
  })
}

/** Whether there is nothing here yet: no collection, no draft, and nothing sent or run. */
export function startsBlank(h: Pick<Home, 'collections' | 'drafts'> | null, entries: JournalEntry[]): boolean {
  return !!h && h.collections === 0 && !h.drafts?.length && !entries.length
}
