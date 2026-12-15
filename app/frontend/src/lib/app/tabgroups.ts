// Tab groups: a few tabs held together under a name and a colour, which can be folded to one chip on the tab bar. Plain
// rules over the tab list, so the window repeats none of them. The tabs of a group always sit next to each other: every
// function here returns a list in which that still holds.

/** A group as the tab bar draws it. Which tabs belong to it is in the tabs themselves (`Tab.group`). */
export interface TabGroup {
  id: string
  name: string
  /** A name of the palette in `envcolours.ts`. */
  colour: string
  /** Its tabs are hidden and its chip stands for them. */
  collapsed: boolean
}

/** What of a tab the rules need. */
export interface Grouped {
  node: string
  group?: string
}

/** What is kept of a group for the next session: its look, and which of the restored tabs are in it, in order. */
export interface SavedGroup extends TabGroup {
  rows: string[]
}

/** The colours a group may have, in the order they are given out. */
export const GROUP_COLOURS = ['blue', 'red', 'yellow', 'green', 'purple', 'aqua', 'orange', 'gray'] as const

/** The colours as a choice for a dialog, the group's own first (the dialog starts on the first). */
export function colourChoices(current: string): { id: string; label: string }[] {
  const all = [current, ...GROUP_COLOURS.filter((c) => c !== current)]
  return all.map((c) => ({ id: c, label: c.charAt(0).toUpperCase() + c.slice(1) }))
}

/** The colour for the next group: the first one no group has, else the one used least. */
export function nextColour(groups: TabGroup[]): string {
  const count = (c: string) => groups.filter((g) => g.colour === c).length
  return [...GROUP_COLOURS].sort((a, b) => count(a) - count(b) || GROUP_COLOURS.indexOf(a) - GROUP_COLOURS.indexOf(b))[0]
}

/** An id for a group that no other has. `taken` are the ids in use. */
export function newGroupId(taken: string[], salt = Math.random()): string {
  let n = Math.floor(salt * 1e6)
  while (taken.includes(`g${n}`)) n++
  return `g${n}`
}

/** The text of a chip: the name, or a stand-in while it has none (a group is made before it is named). */
export function groupLabel(g: Pick<TabGroup, 'name'>, count: number): string {
  return g.name.trim() || `${count} ${count === 1 ? 'tab' : 'tabs'}`
}

/** The nodes of a group's tabs, in tab order. */
export function nodesOf<T extends Grouped>(tabs: T[], id: string): string[] {
  return tabs.filter((t) => t.group === id).map((t) => t.node)
}

/** The index just past the last tab of the group, or -1 when it has none. */
function endOf<T extends Grouped>(tabs: T[], id: string): number {
  const last = tabs.findLastIndex((t) => t.group === id)
  return last < 0 ? -1 : last + 1
}

/** The tabs with `node` in group `id`, next to the group's other tabs (after the last of them). */
export function joined<T extends Grouped>(tabs: T[], node: string, id: string): T[] {
  const from = tabs.findIndex((t) => t.node === node)
  if (from < 0) return tabs
  if (tabs[from].group === id) return tabs
  const rest = tabs.filter((_, i) => i !== from)
  const at = endOf(rest, id)
  const tab = { ...tabs[from], group: id }
  if (at < 0) return [...rest.slice(0, from), tab, ...rest.slice(from)] // a group of one: where the tab is
  return [...rest.slice(0, at), tab, ...rest.slice(at)]
}

/** The tabs with `node` out of its group, left where it is when it is at an end of the group, else moved after the group. */
export function left<T extends Grouped>(tabs: T[], node: string): T[] {
  const from = tabs.findIndex((t) => t.node === node)
  const id = tabs[from]?.group
  if (from < 0 || !id) return tabs
  const out = tabs.map((t, i) => (i === from ? { ...t, group: undefined } : t))
  const before = out[from - 1]?.group === id
  const after = out[from + 1]?.group === id
  if (!before || !after) return out // an end of the group: it steps out in place
  const rest = out.filter((_, i) => i !== from)
  const at = endOf(rest, id)
  return [...rest.slice(0, at), out[from], ...rest.slice(at)] // from the middle: the group stays whole, so it goes after it
}

/**
 * The tabs after `node` was dragged to where it is: a tab between two tabs of one group joins it, and a tab of a group that is
 * no longer next to any of the group's tabs is out of it. A tab at the edge of a group stays as it was.
 */
export function settled<T extends Grouped>(tabs: T[], node: string): T[] {
  const i = tabs.findIndex((t) => t.node === node)
  if (i < 0) return tabs
  const before = tabs[i - 1]?.group
  const after = tabs[i + 1]?.group
  const own = tabs[i].group
  let to = own
  if (before && before === after) to = before
  else if (own && own !== before && own !== after) to = undefined
  if (to === own) return tabs
  return tabs.map((t, j) => (j === i ? { ...t, group: to } : t))
}

/** The tabs with `node` out of its group, where it stands: for a tab dropped on a tab that is in no group, which is out whatever it is next to. */
export function outOf<T extends Grouped>(tabs: T[], node: string): T[] {
  if (!tabs.some((t) => t.node === node && t.group)) return tabs
  return tabs.map((t) => (t.node === node ? { ...t, group: undefined } : t))
}

/** The tabs with `node` put in group `id` where it stands: for a tab dropped next to the group's tabs, which keeps the group whole. */
export function putIn<T extends Grouped>(tabs: T[], node: string, id: string): T[] {
  if (!tabs.some((t) => t.node === node && t.group !== id)) return tabs
  return gathered(tabs.map((t) => (t.node === node ? { ...t, group: id } : t)))
}

/** The tabs of group `id` moved as one to index `to` of the list the others make; another group is not split by it. */
export function groupMoved<T extends Grouped>(tabs: T[], id: string, to: number): T[] {
  const mine = tabs.filter((t) => t.group === id)
  if (!mine.length) return tabs
  const rest = tabs.filter((t) => t.group !== id)
  const at = Math.max(0, Math.min(to, rest.length))
  return gathered([...rest.slice(0, at), ...mine, ...rest.slice(at)])
}

/**
 * Where a drop lands in the whole list. The bar draws only the tabs that are not folded away, so the place the pointer is at
 * (`slot`, among the visible tabs without the dragged ones) is not an index of the list. `dragged` are the nodes being moved
 * (a tab, or all the tabs of a group); `visible` the other tabs the bar draws, in order. The answer is an index in the list
 * of the tabs that are not dragged: just before the tab at the slot, or after the last one when the slot is past them.
 */
export function dropIndex(tabs: Grouped[], dragged: string[], visible: string[], slot: number): number {
  const rest = tabs.filter((t) => !dragged.includes(t.node))
  if (!visible.length) return rest.length
  if (slot < visible.length) return Math.max(0, rest.findIndex((t) => t.node === visible[Math.max(0, slot)]))
  return rest.findIndex((t) => t.node === visible[visible.length - 1]) + 1
}

/** The tabs with every tab of a group out of it. */
export function dissolved<T extends Grouped>(tabs: T[], id: string): T[] {
  return tabs.map((t) => (t.group === id ? { ...t, group: undefined } : t))
}

/** The groups that still have a tab, in the order of their first tab. */
export function pruned(groups: TabGroup[], tabs: Grouped[]): TabGroup[] {
  const order = new Map<string, number>()
  tabs.forEach((t, i) => t.group && !order.has(t.group) && order.set(t.group, i))
  return groups.filter((g) => order.has(g.id)).sort((a, b) => order.get(a.id)! - order.get(b.id)!)
}

/** The tabs with the tabs of each group next to each other, at the place of the group's first tab. */
export function gathered<T extends Grouped>(tabs: T[]): T[] {
  const out: T[] = []
  const done = new Set<string>()
  for (const t of tabs) {
    if (!t.group) {
      out.push(t)
      continue
    }
    if (done.has(t.group)) continue
    done.add(t.group)
    out.push(...tabs.filter((u) => u.group === t.group))
  }
  return out
}

/** One thing on the bar: a tab, or the chip that opens a group (before its first tab). */
export type BarItem<T extends Grouped> = { kind: 'chip'; group: TabGroup; count: number } | { kind: 'tab'; tab: T; group: TabGroup | undefined }

/**
 * What the bar draws, left to right. The tabs of a folded group are not drawn; its chip stands for them, except the tab that
 * is open (`active`), which stays where it is so what is on screen always has its tab on the bar.
 */
export function barOf<T extends Grouped>(tabs: T[], groups: TabGroup[], active = ''): BarItem<T>[] {
  const byId = new Map(groups.map((g) => [g.id, g]))
  const out: BarItem<T>[] = []
  const seen = new Set<string>()
  for (const tab of tabs) {
    const group = tab.group ? byId.get(tab.group) : undefined
    if (group && !seen.has(group.id)) {
      seen.add(group.id)
      out.push({ kind: 'chip', group, count: tabs.filter((t) => t.group === group.id).length })
    }
    if (group?.collapsed && tab.node !== active) continue
    out.push({ kind: 'tab', tab, group })
  }
  return out
}

/** What to keep of the groups, for the tabs worth keeping (`keep` says which). A group left with no such tab is not kept. */
export function savedOf(tabs: Grouped[], groups: TabGroup[], keep: (node: string) => boolean): SavedGroup[] {
  const out: SavedGroup[] = []
  for (const g of groups) {
    const rows = tabs.filter((t) => t.group === g.id && keep(t.node)).map((t) => t.node)
    if (rows.length) out.push({ id: g.id, name: g.name, colour: g.colour, collapsed: g.collapsed, rows })
  }
  return out
}

/** Puts the saved groups on the tabs that came back; a row that did not come back is dropped from its group. */
export function restoredOn<T extends Grouped>(tabs: T[], saved: SavedGroup[]): { tabs: T[]; groups: TabGroup[] } {
  const owner = new Map<string, string>()
  const groups: TabGroup[] = []
  const open = new Set(tabs.map((t) => t.node))
  for (const g of saved) {
    const rows = g.rows.filter((r) => open.has(r) && !owner.has(r))
    if (!rows.length) continue
    for (const r of rows) owner.set(r, g.id)
    groups.push({ id: g.id, name: g.name, colour: g.colour, collapsed: g.collapsed })
  }
  const marked = tabs.map((t) => (owner.has(t.node) ? { ...t, group: owner.get(t.node) } : t))
  return { tabs: gathered(marked), groups }
}
