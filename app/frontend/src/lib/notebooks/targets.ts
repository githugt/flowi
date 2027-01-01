// The requests and flows a notebook block can run, as a list to pick from.
import type { NotebookTarget } from '$lib/app/types'

/** What names a target in a list of picks: a request and a flow may share a path. */
export const targetKey = (t: Pick<NotebookTarget, 'kind' | 'path'>): string => `${t.kind}:${t.path}`

/** Whether a target answers a search: every word is in its name, its path or its method. */
export function targetMatches(t: NotebookTarget, query: string): boolean {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  const hay = `${t.label} ${t.path} ${t.method} ${t.kind}`.toLowerCase()
  return words.every((w) => hay.includes(w))
}

/** The pick toggled: taken out when it is in, added last when it is not. A list that makes one choice (`many` false) is that one. */
export function toggled(picked: string[], key: string, many: boolean): string[] {
  if (!many) return picked.length === 1 && picked[0] === key ? [] : [key]
  return picked.includes(key) ? picked.filter((k) => k !== key) : [...picked, key]
}
