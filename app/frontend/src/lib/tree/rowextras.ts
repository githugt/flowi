// What a row's menu offers besides what Go lists: using an environment, finding a row on disk, and what to do with a
// collection whose folder is gone. Pure: it says which entries a row gets; menus.ts runs them.
// Move to… is on a request and a flow (a flow only within its collection). Before: only the marked-rows bar had it, and a
// flow could only be dragged.
// Before: an environment could not be used from its row, a missing collection's menu was empty, and no row could show its
// folder or copy its path.

export type ExtraKind = 'move-to' | 'rename-collection' | 'use-environment' | 'relocate' | 'unmount' | 'show-in-folder' | 'copy-path'

export interface ExtraRow {
  kind: string
  /** An environment row: its label is the environment's name. */
  label: string
  /** A collection row: the Drafts try-out space has no folder. */
  scratch?: boolean
  draft?: boolean
}

const onDisk = ['request', 'flow', 'folder', 'environment', 'collection']

/** The extra entries of a row's menu, in order. `active` is the environment in use; `many` is true for a marked set. */
export function rowExtras(row: ExtraRow | undefined, active: string, many: boolean): ExtraKind[] {
  if (!row || many) return []
  const out: ExtraKind[] = []
  if (row.kind === 'request' || row.kind === 'flow') out.push('move-to')
  if (row.kind === 'collection' && !row.scratch && !row.draft) out.push('rename-collection')
  if (row.kind === 'environment' && row.label !== active) out.push('use-environment')
  if (row.kind === 'missing') out.push('relocate', 'unmount')
  if (onDisk.includes(row.kind) && !row.scratch && !row.draft) out.push('show-in-folder', 'copy-path')
  return out
}
