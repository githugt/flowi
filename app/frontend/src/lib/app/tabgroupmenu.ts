// What the right-click menus of tabs and tab groups offer, and the questions they ask. The rules of grouping are in
// tabgroups.ts; this joins them to the window.
import { app } from './app.svelte'
import { ui, type MenuItem } from './ui.svelte'
import { colourChoices, groupLabel, nodesOf } from './tabgroups'

/** Asks for a group's name and colour. Leaving it unanswered leaves the group as it is. */
export function editGroup(id: string, heading = 'Name the group') {
  const g = app.groups.find((x) => x.id === id)
  if (!g) return
  ui.prompt({
    title: heading,
    label: 'A name for the group (it may be left empty)',
    initial: g.name,
    select: { label: 'Colour', options: colourChoices(g.colour) },
    done: (text, _protocol, colour) => app.setGroup(id, { name: text.trim(), colour: colour || g.colour }),
  })
}

/** Puts a tab in a group of its own and asks what to call it. */
export function groupNew(node: string) {
  editGroup(app.groupTab(node), 'New group')
}

/** What a tab's menu adds for groups: put it in a new group or an existing one, or take it out. */
export function tabGroupItems(node: string): MenuItem[] {
  const own = app.tabs.find((t) => t.node === node)?.group
  const items: MenuItem[] = []
  if (own) items.push({ label: 'Remove from group', run: () => app.removeFromGroup(node) })
  else items.push({ label: 'Add to new group…', run: () => groupNew(node) })
  const others = app.groups.filter((g) => g.id !== own)
  if (own) items.push({ label: 'Move to new group…', run: () => { app.removeFromGroup(node); groupNew(node) } })
  for (const g of others) items.push({ label: `Add to group “${groupLabel(g, nodesOf(app.tabs, g.id).length)}”`, run: () => app.addToGroup(node, g.id) })
  return items
}

/** The requests of a group, in tab order: what the Runner can run. */
export function requestsOf(id: string): string[] {
  return nodesOf(app.tabs, id).filter((n) => app.tabs.find((t) => t.node === n)?.kind === 'request')
}

/** The menu of a group's chip. */
export function groupMenuItems(id: string): MenuItem[] {
  const g = app.groups.find((x) => x.id === id)
  if (!g) return []
  const runnable = requestsOf(id).length > 0
  return [
    { label: g.collapsed ? 'Expand group' : 'Collapse group', run: () => app.setGroup(id, { collapsed: !g.collapsed }) },
    { label: 'Rename or recolour…', run: () => editGroup(id, 'Edit the group') },
    { separator: true, label: '', run: () => {} },
    { label: 'Run in Runner', disabled: !runnable, run: () => void app.openGroupRunner(id, '') },
    { label: 'Save as a flow…', disabled: !runnable, run: () => void app.openGroupRunner(id, 'flow') },
    { separator: true, label: '', run: () => {} },
    { label: 'Ungroup', run: () => app.ungroup(id) },
    { label: 'Close group', run: () => void app.closeGroup(id) },
  ]
}
