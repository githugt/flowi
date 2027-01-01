// What the Destinations screen does with a destination that is not drawing: its form, and the list written back. Which
// fields a kind asks for is Go's to say (DestinationKinds); this only reads it.
import type { Destination, DestinationKind } from '$lib/app/types'

/** What the form of one destination holds until Save. */
export interface DestinationDraft {
  description: string
  kind: string
  url: string
  /** A webhook's headers, one "Name: value" line each. */
  headers: string
  key: string
  request: string
  severity: string
}

export const destinationDraft = (d: Destination): DestinationDraft => ({
  description: d.description, kind: d.kind, url: d.url, headers: d.headers, key: d.key, request: d.request, severity: d.severity,
})

/**
 * The form after another kind is picked: the description stays and every field is emptied. A field is not carried over
 * because the new kind may read it as something else: PagerDuty reads a Slack hook address in `url` as its endpoint,
 * and would send incidents to Slack.
 */
export const withKind = (draft: DestinationDraft, kind: string): DestinationDraft => ({ description: draft.description, kind, url: '', headers: '', key: '', request: '', severity: '' })

/** A row for a destination just named: the kind and a name, the rest to fill in. */
export const newRow = (name: string, kind: string): Destination => ({
  name: name.trim(), description: '', kind, url: '', headers: '', key: '', request: '', severity: '', uses: [], note: '', flows: 0, lastTest: null,
})

/**
 * The destination as the form leaves it: the name stays (a Report step names it). A field the kind does not use is
 * cleared, so changing Slack to PagerDuty does not leave a hook address in the file.
 */
export function draftToRow(d: Destination, draft: DestinationDraft, kinds: DestinationKind[]): Destination {
  const uses = fieldsOf(kinds, draft.kind)
  const keep = (field: string, value: string) => (uses.includes(field) ? value.trim() : '')
  return {
    name: d.name, description: draft.description, kind: draft.kind,
    url: keep('url', draft.url), headers: keep('headers', draft.headers), key: keep('key', draft.key), request: keep('request', draft.request), severity: keep('severity', draft.severity),
    uses: d.uses, note: d.note, flows: d.flows, lastTest: d.lastTest,
  }
}

/** The fields a kind asks for; all of them for a kind that is not known, so nothing is hidden by a mistake. */
export const fieldsOf = (kinds: DestinationKind[], kind: string): string[] => kinds.find((k) => k.kind === kind)?.fields ?? ['url', 'headers', 'key', 'request', 'severity']

/** Whether the form differs from what is stored. */
export function draftChanged(d: Destination, draft: DestinationDraft, kinds: DestinationKind[]): boolean {
  const was = draftToRow(d, destinationDraft(d), kinds)
  const now = draftToRow(d, draft, kinds)
  return (['description', 'kind', 'url', 'headers', 'key', 'request', 'severity'] as const).some((f) => was[f] !== now[f])
}

/** The list with `row` in the place of the destination called `name`. */
export const withRow = (rows: Destination[], name: string, row: Destination): Destination[] => rows.map((r) => (r.name === name ? row : r))

export const withoutRow = (rows: Destination[], name: string): Destination[] => rows.filter((r) => r.name !== name)

/** A destination name as the file takes it: letters, digits, - and _, starting with a letter or digit. */
export const validName = (name: string): boolean => /^[A-Za-z0-9][A-Za-z0-9_-]*$/.test(name.trim())

/** What the Test button says about a result. */
export function testText(name: string, t: { sent: boolean; problem: string }): string {
  return t.sent ? `Sent a test message to ${name}.` : `${name} did not accept the test: ${t.problem || 'no reason was given'}`
}

/** The "Name: value" lines of a headers box, read as Go reads them; a line that is not one is left out. */
export function headerLines(text: string): { name: string; value: string }[] {
  return text.split('\n').flatMap((line) => {
    const at = line.indexOf(':')
    const name = line.slice(0, Math.max(0, at)).trim()
    return name ? [{ name, value: line.slice(at + 1).trim() }] : []
  })
}

/** The draft with one credential field given a new value: "url", "key" or "header:<name>". */
export function withField(draft: DestinationDraft, id: string, value: string): DestinationDraft {
  if (id === 'url' || id === 'key') return { ...draft, [id]: value }
  const header = id.slice('header:'.length)
  const lines = draft.headers.split('\n').map((line) => (line.slice(0, Math.max(0, line.indexOf(':'))).trim() === header ? `${header}: ${value}` : line))
  return { ...draft, headers: lines.join('\n') }
}
