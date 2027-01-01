// The window's side of "Why it failed": what Go's diagnosis (vm.Diagnose) becomes on the screen. Go reads the response
// and says what the evidence shows; this turns each field error into a line of the body editor, each fix into the
// edit it makes to the request, and a rate limit into a wait. It decides nothing about the cause.

import { locateJsonPath, replaceNumberAt } from './jsonlocate'
import type { Diagnosis, DiagnosisField, KV } from '$lib/app/types'

/** A rejected field's message drawn at its line of the body editor. `index` is the field's place in the diagnosis. */
export interface FieldMark {
  line: number
  text: string
  index: number
  /** The label of the one-click fix that edits this line and sends again; absent when there is none the editor can make. */
  fix?: string
}

/** The body line of each rejected field, in the order the diagnosis lists them; null for one that is not in the body or not found in it. */
export function pinLines(d: Diagnosis | undefined, bodyText: string): (number | null)[] {
  return (d?.fields ?? []).map((f) => (f.where === 'body' && f.path.length ? (locateJsonPath(bodyText, f.path)?.line ?? null) : null))
}

/** The marks for the body editor: one for each rejected field that has a line. Nothing for another kind of failure. */
export function fieldMarks(d: Diagnosis | null | undefined, bodyText: string): FieldMark[] {
  if (d?.kind !== 'validation') return []
  const lines = pinLines(d, bodyText)
  const out: FieldMark[] = []
  d.fields.forEach((f, index) => {
    const line = lines[index]
    if (line == null) return
    const fixable = f.fix && fieldFixedBody(f, bodyText) !== null
    out.push({ line, text: f.message, index, ...(fixable ? { fix: f.fix!.label } : {}) })
  })
  return out
}

/** Where the marks are, for the sentence under the diagnosis's title: "It is marked on line 4 of your body." Empty when nothing is marked. */
export function markedWords(lines: (number | null)[]): string {
  const at = lines.filter((n): n is number => n !== null)
  if (!at.length) return ''
  if (at.length === 1) return `It is marked on line ${at[0]} of your body.`
  const list = at.length === 2 ? `${at[0]} and ${at[1]}` : `${at.slice(0, -1).join(', ')} and ${at[at.length - 1]}`
  return `They are marked on lines ${list} of your body.`
}

/** Where a field is, in words, for one the body editor cannot show: "in the query", "in a header", "in the body". */
export function whereWords(f: DiagnosisField): string {
  switch (f.where) {
    case 'query': return 'in the query'
    case 'header': return 'in a header'
    case 'path': return 'in the path'
    case 'cookie': return 'in a cookie'
  }
  return 'in the body'
}

/** The body text after a field's set-value fix, or null when the editor's text does not hold a plain number there (a {{template}}, a string). */
export function fieldFixedBody(f: DiagnosisField, bodyText: string): string | null {
  return f.fix?.kind === 'set-value' && f.fix.value ? replaceNumberAt(bodyText, f.path, f.fix.value) : null
}

/** A header row as the editor's service takes it: every field present. */
export type HeaderRow = KV & { Disabled: boolean }

/** The header rows with name set to value: the row of that name (any case) changed and switched on, or a new one at the end. */
export function headerRowsWith(rows: KV[] | null | undefined, name: string, value: string): HeaderRow[] {
  const list = (rows ?? []).map((r) => ({ ...r, Disabled: r.Disabled ?? false }))
  const at = list.findIndex((r) => r.Key.toLowerCase() === name.toLowerCase())
  if (at < 0) return [...list, { Key: name, Value: value, Description: '', Disabled: false }]
  list[at] = { ...list[at], Value: value, Disabled: false }
  return list
}

/** The setting rows with key set to raw: the row of that key changed, or a new one at the end. */
export function settingRowsWith(rows: { key: string; raw: string }[], key: string, raw: string): { key: string; raw: string }[] {
  const list = rows.map((r) => ({ ...r }))
  const at = list.findIndex((r) => r.key === key)
  if (at < 0) return [...list, { key, raw }]
  list[at] = { key, raw }
  return list
}

/** How long until a moment, in milliseconds: 0 once it has come, and 0 for one that cannot be read. */
export function msUntil(at: string | undefined, now: number): number {
  const t = at ? Date.parse(at) : NaN
  return Number.isNaN(t) ? 0 : Math.max(0, t - now)
}

/** The wait as the card shows it: whole seconds, rounded up, so "0" only appears when it is over. */
export function secondsLeft(ms: number): number {
  return Math.ceil(ms / 1000)
}

const TEMPLATE = /\{\{\s*([^}]+?)\s*\}\}/

/**
 * The variable a request's credential comes from, when it is one plain {{name}} (not a secret, not the environment's):
 * the name a chain can be built to fill. "" when the credential is typed in, a secret, or there is none.
 * Looks at an Authorization header and at a bearer or basic value.
 */
export function credentialVariable(headers: KV[] | null | undefined, auth: { kind: string; value: string } | undefined): string {
  const candidates = [...(headers ?? []).filter((h) => !h.Disabled && h.Key.toLowerCase() === 'authorization').map((h) => h.Value)]
  if (auth && (auth.kind === 'bearer' || auth.kind === 'basic')) candidates.push(auth.value)
  for (const text of candidates) {
    const m = TEMPLATE.exec(text)
    if (!m) continue
    const name = m[1]
    if (/^(secret|env)\./.test(name) || /[\s(]/.test(name)) continue
    return name
  }
  return ''
}

/** What the window says of a send that produced no response, in the card's plain register: the reason follows it. */
export const SEND_FAILED = 'This send did not go through.'

/** The banner over a response when the send before it did not produce one: what to say, and what to leave out. */
export interface SendBanner {
  /** "This send did not go through."; "" when the diagnosis card already says what went wrong. */
  heading: string
  /** The reason from Go; "" when the card shows, so the same fact is not told twice. */
  error: string
  /** Which response is under it, dated. */
  note: string
}

/**
 * The banner for a send that failed while an older response is shown, or null when the last send did not fail.
 * `cardShows` is true while the "Why it failed" card is on screen: it already gives the cause, so the banner keeps only
 * its line about the older response.
 * Before: the banner said "The last send failed." and the reason, above a card that said it again.
 */
export function sendBanner(sendError: string | undefined, cardShows: boolean, at?: string): SendBanner | null {
  if (!sendError) return null
  const note = `Below is the previous response${at ? `, from ${at}` : ''}.`
  return cardShows ? { heading: '', error: '', note } : { heading: SEND_FAILED, error: sendError, note }
}
