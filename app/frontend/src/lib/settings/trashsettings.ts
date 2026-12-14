// The settings the Trash tab and the Settings screen share. Both read them from the one settings view the window
// keeps (app.settings) and write them through SettingsService, so a change in either shows in the other at once.
import type { SettingView, SettingsView } from '$lib/app/types'

export const TRASH_SETTINGS = ['ui.drafts_trash_over_enabled', 'ui.drafts_trash_over', 'ui.drafts_trash_after', 'ui.trash_purge_after'] as const

/** The trash settings in the order the Trash tab shows them; a name the view lacks is left out. */
export function trashFields(view: SettingsView | null): SettingView[] {
  const all = (view?.groups ?? []).flatMap((g) => g.fields)
  return TRASH_SETTINGS.map((n) => all.find((f) => f.name === n)).filter((f): f is SettingView => !!f)
}

/** One text that changes whenever a value of a trash setting does: the window sweeps again when it does. */
export function trashRules(view: SettingsView | null): string {
  return trashFields(view)
    .map((f) => `${f.name}=${f.value}`)
    .join(';')
}

// How the four settings read as two choices. The settings keep their names and their Go types (a flag, a count and
// two durations), so what is stored already stays valid; the screen shows each pair as one drop-down with its number.
// Before: four raw fields, two of them durations to type as "720h" with examples in milliseconds and seconds.

/** What clears Scratch by itself: nothing, the oldest beyond a number of requests, or whatever sat unused for a time. */
export type CleanupMode = 'never' | 'count' | 'age'
/** What empties the Trash by itself: nothing, or what has been there for a time. */
export type EmptyMode = 'never' | 'age'
export type AgeUnit = 'days' | 'months'

export const DEFAULT_COUNT = 20
export const DEFAULT_CLEANUP_DAYS = 30
export const DEFAULT_EMPTY_DAYS = 30
/** Longest a count may be: the bound the setting has in Go. */
export const MAX_COUNT = 100000
const DAYS_IN: Record<AgeUnit, number> = { days: 1, months: 30 }
const HOURS_IN: Record<string, number> = { h: 1, m: 1 / 60, s: 1 / 3600, ms: 1 / 3.6e6, us: 1 / 3.6e9, 'µs': 1 / 3.6e9, ns: 1 / 3.6e12 }

/** A Go duration as text ("720h0m0s", "0s", "36h") in hours; null when it is not one. */
export function durationHours(text: string): number | null {
  const t = text.trim()
  if (!/^(\d+(\.\d+)?(ns|us|µs|ms|s|m|h))+$/.test(t)) return null
  let hours = 0
  for (const m of t.matchAll(/(\d+(?:\.\d+)?)(ns|us|µs|ms|s|m|h)/g)) hours += Number(m[1]) * HOURS_IN[m[2]]
  return hours
}

/** The mode of the Scratch clean-up from the two settings that hold it. A time wins when both are on. */
export function cleanupMode(overOn: boolean, after: string): CleanupMode {
  if ((durationHours(after) ?? 0) > 0) return 'age'
  return overOn ? 'count' : 'never'
}

/** The mode of the Trash emptying from the setting that holds it. */
export function emptyMode(purgeAfter: string): EmptyMode {
  return (durationHours(purgeAfter) ?? 0) > 0 ? 'age' : 'never'
}

/** A time in days or months: whole months when it divides evenly and is two or more, else days. null for none. */
export function ageParts(text: string): { n: number; unit: AgeUnit } | null {
  const hours = durationHours(text)
  if (!hours || hours <= 0) return null
  const days = hours / 24
  if (Number.isInteger(days) && days >= 2 * DAYS_IN.months && days % DAYS_IN.months === 0) return { n: days / DAYS_IN.months, unit: 'months' }
  return { n: Math.round(days * 100) / 100, unit: 'days' }
}

/** n of unit as the duration text the setting stores: 30 days is "720h". */
export function ageText(n: number, unit: AgeUnit): string {
  return `${Math.round(n * DAYS_IN[unit] * 24)}h`
}

/** The whole number typed, or null when it is not one from 1 to max. */
export function wholeNumber(text: string, max = MAX_COUNT): number | null {
  const t = text.trim()
  if (!/^\d+$/.test(t)) return null
  const n = Number(t)
  return n >= 1 && n <= max ? n : null
}

/** "1 day", "30 days", "2 months": a stored time said the way the screen says it. '' for none. */
export function ageWords(text: string): string {
  const p = ageParts(text)
  if (!p) return ''
  const one = p.n === 1
  return `${p.n} ${p.unit === 'days' ? (one ? 'day' : 'days') : one ? 'month' : 'months'}`
}
