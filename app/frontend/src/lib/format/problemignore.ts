// What a problem can be ignored by, in the words of the menu that offers it. The collection keeps the choice in
// ignored-problems.yaml; this only says what each choice is called and what it sends.
import type { ProblemIgnore } from '$lib/app/types'

export interface IgnoreChoice {
  /** The menu entry. */
  label: string
  /** What goes to the collection: a file narrows the choice to that file, a host to problems about that host. */
  file: string
  host: string
  /** The end of "Ignoring FLW-… …", for the toast that says it was done. */
  scope: string
}

const THIS: Record<ProblemIgnore['kind'], string> = { request: 'this request', flow: 'this flow', description: 'this description', file: 'this file' }

/** The ways to ignore a problem with `code`, narrowest first: in its file, for its host, in its whole collection. */
export function ignoreChoices(code: string, t: ProblemIgnore): IgnoreChoice[] {
  const here = THIS[t.kind] ?? THIS.file
  const out: IgnoreChoice[] = [{ label: `Ignore ${code} in ${here}`, file: t.file, host: '', scope: `in ${here}` }]
  if (t.host) out.push({ label: `Ignore ${code} for ${t.host}`, file: '', host: t.host, scope: `for ${t.host} in ${t.name}` })
  out.push({ label: `Ignore ${code} in all of ${t.name}`, file: '', host: '', scope: `in all of ${t.name}` })
  return out
}

/** One ignored problem of a collection, as its page lists it: "FLW-LINT-005 in requests/a.req.yaml". */
export function ignoredText(r: { code: string; file: string; host: string }): string {
  const where = [r.file && `in ${r.file}`, r.host && `for ${r.host}`].filter(Boolean).join(' ')
  return where ? `${r.code} ${where}` : `${r.code} everywhere`
}
