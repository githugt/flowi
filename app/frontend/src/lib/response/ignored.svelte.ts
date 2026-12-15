// The fields each request leaves out of the ambient comparison (lib/response/ignorepaths): kept in the browser's storage, by
// request, so a timestamp ignored once stays ignored after a restart. It is a per-person view of a response, not part of
// the request file, the way the body wrap is (lib/response/bodywrap.svelte); the pane works without storage, for this session only.
import { ignorePattern, parseIgnored, withoutPattern, withPattern } from './ignorepaths'

const KEY = 'flowi.diffIgnore'

function load(): Record<string, string[]> {
  try {
    return parseIgnored(localStorage.getItem(KEY))
  } catch {
    return {}
  }
}

const store = $state<{ byNode: Record<string, string[]> }>({ byNode: load() })

function save() {
  try {
    localStorage.setItem(KEY, JSON.stringify(store.byNode))
  } catch {
    // storage is blocked: the fields stay ignored until the window is closed
  }
}

function set(node: string, list: string[]) {
  if (list.length) store.byNode[node] = list
  else delete store.byNode[node]
  save()
}

/** The patterns this request leaves out. */
export function ignoredFor(node: string): string[] {
  return store.byNode[node] ?? []
}

/** Leaves a field out of this request's comparisons; the pattern it added, or null for a path that is not one of the body. */
export function ignoreField(node: string, path: string): string | null {
  const pattern = ignorePattern(path)
  if (pattern) set(node, withPattern(ignoredFor(node), pattern))
  return pattern
}

/** Compares a field again. */
export function stopIgnoring(node: string, pattern: string) {
  set(node, withoutPattern(ignoredFor(node), pattern))
}

/** Compares every field again. */
export function stopIgnoringAll(node: string) {
  set(node, [])
}
