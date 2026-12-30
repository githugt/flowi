// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from './app.svelte'
import { ui } from './ui.svelte'
import { editGroup, groupMenuItems, groupNew, requestsOf, tabGroupItems } from './tabgroupmenu'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// What the right-click menus of tabs and tab groups offer, and the questions they ask.

const tab = (node: string, kind = 'request', group?: string) => ({ node, id: node, label: node, kind, group }) as never

beforeEach(() => {
  ui.dialog = null
  app.groups = []
  app.tabs = [tab('r:C1:R1'), tab('r:C1:R2'), tab('f:C1:F1', 'flow')]
})

const labels = (items: { label: string; separator?: boolean }[]) => items.filter((i) => !i.separator).map((i) => i.label)

describe('the tab menu', () => {
  it('Given an ungrouped tab When its menu is built Then it offers a new group and no removal', () => {
    expect(labels(tabGroupItems('r:C1:R1'))).toEqual(['Add to new group…'])
  })

  it('Given a group exists When an ungrouped tab menu is built Then it can join that group, which is named by its tabs when it has no name', () => {
    app.groupTab('r:C1:R2')

    const items = labels(tabGroupItems('r:C1:R1'))

    expect(items).toEqual(['Add to new group…', 'Add to group “1 tab”'])
  })

  it('Given a grouped tab When its menu is built Then it can leave, move to a new group, or join another', () => {
    const own = app.groupTab('r:C1:R1')
    app.setGroup(own, { name: 'Checkout' })
    const other = app.groupTab('r:C1:R2')
    app.setGroup(other, { name: 'Orders' })

    const items = labels(tabGroupItems('r:C1:R1'))

    expect(items).toEqual(['Remove from group', 'Move to new group…', 'Add to group “Orders”'])
  })

  it('Given Add to group is chosen When it runs Then the tab joins that group', () => {
    const g = app.groupTab('r:C1:R2')
    app.setGroup(g, { name: 'Orders' })

    tabGroupItems('r:C1:R1').find((i) => i.label === 'Add to group “Orders”')?.run()

    expect(app.tabs.find((t) => t.node === 'r:C1:R1')?.group).toBe(g)
  })

  it('Given Remove from group is chosen When it runs Then the tab leaves and an emptied group goes away', () => {
    const g = app.groupTab('r:C1:R1')

    tabGroupItems('r:C1:R1').find((i) => i.label === 'Remove from group')?.run()

    expect(app.tabs.find((t) => t.node === 'r:C1:R1')?.group).toBeUndefined()
    expect(app.groups.some((x) => x.id === g)).toBe(false)
  })

  it('Given Add to new group is chosen When it runs Then the name and colour are asked, and answering keeps the group', () => {
    tabGroupItems('r:C1:R1').find((i) => i.label === 'Add to new group…')?.run()

    expect(ui.dialog?.kind).toBe('prompt')
    if (ui.dialog?.kind !== 'prompt') return
    expect(ui.dialog.title).toBe('New group')
    ui.dialog.done('  Checkout  ', '', 'red')
    expect(app.groups.map((g) => [g.name, g.colour])).toEqual([['Checkout', 'red']])
  })
})

describe('editGroup', () => {
  it('Given a group When it is edited Then the dialog starts from its name and its colour first', () => {
    const id = app.groupTab('r:C1:R1')
    app.setGroup(id, { name: 'Checkout', colour: 'green' })

    editGroup(id)

    expect(ui.dialog?.kind).toBe('prompt')
    if (ui.dialog?.kind !== 'prompt') return
    expect(ui.dialog.initial).toBe('Checkout')
    expect(ui.dialog.select?.options[0].id).toBe('green')
    expect(ui.dialog.title).toBe('Name the group')
  })

  it('Given the colour is left empty When the dialog is answered Then the group keeps its colour', () => {
    const id = app.groupTab('r:C1:R1')
    app.setGroup(id, { colour: 'green' })
    editGroup(id)

    if (ui.dialog?.kind === 'prompt') ui.dialog.done('Pay', '', '')

    expect(app.groups[0]).toMatchObject({ name: 'Pay', colour: 'green' })
  })

  it('Given a group that no longer exists When it is edited Then nothing is asked', () => {
    editGroup('g-gone')

    expect(ui.dialog).toBeNull()
  })

  it('Given a dialog is left unanswered When it is dismissed Then the group stays as it was', () => {
    const id = app.groupTab('r:C1:R1')
    groupNew('r:C1:R2')
    ui.dismiss()

    expect(app.groups.find((g) => g.id === id)?.name).toBe('')
  })
})

describe('the menu of a group chip', () => {
  it('Given a group of requests When its menu is built Then it can fold, rename, run, save as a flow, ungroup and close', () => {
    const id = app.groupTab('r:C1:R1')
    app.addToGroup('r:C1:R2', id)

    const items = groupMenuItems(id)

    expect(labels(items)).toEqual(['Collapse group', 'Rename or recolour…', 'Run in Runner', 'Save as a flow…', 'Ungroup', 'Close group'])
    expect(items.find((i) => i.label === 'Run in Runner')?.disabled).toBe(false)
  })

  it('Given a folded group When its menu is built Then the first entry says Expand and unfolds it', () => {
    const id = app.groupTab('r:C1:R1')
    app.setGroup(id, { collapsed: true })

    const first = groupMenuItems(id)[0]
    first.run()

    expect(first.label).toBe('Expand group')
    expect(app.groups[0].collapsed).toBe(false)
  })

  it('Given a group with no request in it When its menu is built Then it cannot be run or saved as a flow', () => {
    const id = app.groupTab('f:C1:F1')

    const items = groupMenuItems(id)

    expect(requestsOf(id)).toEqual([])
    expect(items.find((i) => i.label === 'Run in Runner')?.disabled).toBe(true)
    expect(items.find((i) => i.label === 'Save as a flow…')?.disabled).toBe(true)
  })

  it('Given Ungroup is chosen When it runs Then the tabs stay open and the group is gone', () => {
    const id = app.groupTab('r:C1:R1')

    groupMenuItems(id).find((i) => i.label === 'Ungroup')?.run()

    expect(app.groups).toEqual([])
    expect(app.tabs).toHaveLength(3)
  })

  it('Given a group that does not exist When its menu is built Then it is empty', () => {
    expect(groupMenuItems('g-gone')).toEqual([])
  })

  it('Given requests in a group When they are listed Then they come in the group order and leave out other kinds', () => {
    const id = app.groupTab('r:C1:R2')
    app.addToGroup('r:C1:R1', id)
    app.addToGroup('f:C1:F1', id)

    // A tab joins at the end of its group, so R2 (which started it) comes before R1.
    expect(requestsOf(id)).toEqual(['r:C1:R2', 'r:C1:R1'])
  })
})
