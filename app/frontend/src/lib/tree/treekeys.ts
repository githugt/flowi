// Keys of the sidebar tree that need no mouse: one tab stop that moves with the focus, Space and Shift+Arrow to mark
// rows, Alt+Up and Alt+Down to move a row, and the Menu key or Shift+F10 for a row's menu.
// Before: every row was a tab stop, the headings were skipped by the arrows, and marking, reordering and the row menu
// could only be done with the pointer.

export interface TreeKey {
  key: string
  ctrlKey: boolean
  metaKey: boolean
  altKey: boolean
  shiftKey: boolean
  isComposing?: boolean
}

/** What a press on a row means: 'menu', 'mark' (Space), 'mark-up', 'mark-down', 'move-up', 'move-down', or '' for none. */
export function treeKeyAction(e: TreeKey): string {
  if (e.isComposing || e.ctrlKey || e.metaKey) return ''
  if (e.key === 'ContextMenu' || (e.shiftKey && !e.altKey && e.key === 'F10')) return 'menu'
  if (e.key === ' ' && !e.altKey && !e.shiftKey) return 'mark'
  if (e.shiftKey && !e.altKey && e.key === 'ArrowUp') return 'mark-up'
  if (e.shiftKey && !e.altKey && e.key === 'ArrowDown') return 'mark-down'
  if (e.altKey && !e.shiftKey && e.key === 'ArrowUp') return 'move-up'
  if (e.altKey && !e.shiftKey && e.key === 'ArrowDown') return 'move-down'
  return ''
}

/**
 * The index of the one tab stop among rows (the ids in on-screen order): the row the focus was last on, else the open
 * row, else the first. -1 when there are no rows.
 */
export function tabStop(ids: string[], last: string, active: string): number {
  if (!ids.length) return -1
  const at = ids.indexOf(last)
  if (at >= 0) return at
  return Math.max(ids.indexOf(active), 0)
}

/** The ids from `from` to `to` in the list, both ends included, in list order; just `to` when either is not in it. */
export function rangeBetween(ids: string[], from: string, to: string): string[] {
  const a = ids.indexOf(from)
  const b = ids.indexOf(to)
  if (a < 0 || b < 0) return [to]
  return ids.slice(Math.min(a, b), Math.max(a, b) + 1)
}

/** The place a row moved by one step lands in, or -1 when it is already at that end: `names` is its siblings' order. */
export function stepTarget(index: number, count: number, up: boolean): number {
  const to = index + (up ? -1 : 1)
  return index < 0 || to < 0 || to >= count ? -1 : to
}

/** The ids of the rows that can be marked, in on-screen order. */
export function markableRows(): string[] {
  return [...document.querySelectorAll<HTMLElement>('[data-tree-row][data-markable]')].map((r) => r.dataset.treeRow!)
}
