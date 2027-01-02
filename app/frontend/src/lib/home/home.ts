// What the home page works out from what Go sends: the journal's days and filter, what the start box holds, the line
// about schedules, and how to say what kinds of request there are.

import { recognise } from '$lib/request/paste'
import type * as bridge from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models.js'

export type Home = bridge.HomeView

export type Draft = bridge.DraftView

/** "12 HTTP · 2 messaging": the kinds of request there are, skipping the kinds there are none of. */
export function breakdownText(h: Pick<Home, 'http' | 'messaging' | 'grpc' | 'datasets'>): string {
  const parts: [number, string][] = [[h.http, 'HTTP'], [h.messaging, 'messaging'], [h.grpc, 'gRPC'], [h.datasets, 'data']]
  return parts.filter(([n]) => n > 0).map(([n, name]) => `${n} ${name}`).join(' · ')
}

export type MissingValue = bridge.MissingValueView

export type NeedsYouItem = bridge.NeedsYouItemView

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

export type Since = bridge.SinceView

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

export type JournalEntry = bridge.JournalEntryView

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

/** A journal line: an entry, or the same request sent several times in a row with the same answer. */
export type JournalRow = JournalEntry & { count: number; since: string }

/**
 * The entries of one day with each run of repeats as one line, under the newest: the same request, the same status and
 * nothing wrong to read. A failure and a warning each keep a line of their own.
 */
export function foldRepeats(entries: JournalEntry[]): JournalRow[] {
  const out: JournalRow[] = []
  for (const e of entries) {
    const last = out[out.length - 1]
    if (last && last.kind === e.kind && (e.kind === 'flow' || !e.run) && e.level === 'ok' && !e.reason && last.node === e.node && last.where === e.where && last.status === e.status && last.level === 'ok' && !last.reason) {
      last.count++
      last.since = e.time
    } else out.push({ ...e, count: 1, since: e.time })
  }
  return out
}
