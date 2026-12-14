// Where "Build a flow that reaches this request" and "Review changes" take their collection from when they are asked for
// without a row to point at: the command palette and the menu. The open tab says which collection it is about; with
// none, a workspace of one collection means that one, and with several the person is asked.
// Before: both were reachable only from a place that already named the collection (a missing-value bar, a footer chip that
// shows only when something differs).
import { CHANGES_PREFIX } from '$lib/collection/changes'
import { PAGE_PREFIX, collectionOfRow } from '$lib/collection/collectionpage'

/** The collection a tab's node belongs to: a request, a flow, a collection's page, its changes; '' for any other tab. */
export function collectionOfTab(node: string): string {
  const row = /^[rf]:([^:]+):/.exec(node)
  if (row) return row[1]
  if (node.startsWith(PAGE_PREFIX)) return node.slice(PAGE_PREFIX.length)
  if (node.startsWith(CHANGES_PREFIX)) return node.slice(CHANGES_PREFIX.length)
  return ''
}

export interface CollectionChoice {
  id: string
  label: string
}

/** The collections the workspace holds, as the tree lists them. The Drafts space is not one: it is not in a repository. */
export function collectionsOf(roots: { id: string; label: string; kind: string; scratch?: boolean }[]): CollectionChoice[] {
  return roots.filter((n) => n.kind === 'collection' && !n.scratch).map((n) => ({ id: collectionOfRow(n), label: n.label }))
}

/** What to do for a command that needs one collection: use this one, ask which, or say there is none. */
export type CollectionAnswer = { kind: 'use'; collection: CollectionChoice } | { kind: 'ask'; from: CollectionChoice[] } | { kind: 'none' }

export function chooseCollection(activeNode: string, roots: { id: string; label: string; kind: string; scratch?: boolean }[]): CollectionAnswer {
  const all = collectionsOf(roots)
  const here = collectionOfTab(activeNode)
  const own = all.find((c) => c.id === here)
  if (own) return { kind: 'use', collection: own }
  if (all.length === 1) return { kind: 'use', collection: all[0] }
  return all.length ? { kind: 'ask', from: all } : { kind: 'none' }
}
