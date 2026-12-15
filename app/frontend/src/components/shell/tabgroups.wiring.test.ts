import { describe, expect, it } from 'vitest'
import app from '../../App.svelte?raw'
import chip from './TabGroupChip.svelte?raw'
import menu from '../../lib/app/tabgroupmenu.ts?raw'
import state from '../../lib/app/app.svelte.ts?raw'
import runnerState from '../../lib/run/runnerstate.svelte.ts?raw'
import runnerSettings from '../run/RunnerSettings.svelte?raw'
import runnerScreen from '../screens/RunnerScreen.svelte?raw'

describe('tab groups are wired into the window', () => {
  it('Given the tab bar Then it draws chips and the tabs of the groups that are not folded, and keeps the groups with the tabs', () => {
    expect(app).toContain('barOf(app.tabs, app.groups, app.active)')
    expect(app).toContain('<TabGroupChip')
    expect(app).toContain('SessionService.SaveTabGroups')
    expect(app).toContain('saveGroups.flush')
    expect(state).toContain('SessionService.RestoreTabGroups()')
  })
  it('Given a group is folded Then the open tab stays on the bar, and nothing opens a group or changes the open tab', () => {
    expect(app).toContain('barOf(app.tabs, app.groups, app.active)')
    expect(app).not.toContain('toggleGroup')
    expect(state).not.toContain('toggleGroup')
    expect(state).not.toContain('frontAfterFold')
  })
  it('Given a drag Then the place is worked out among the tabs that are drawn, and a chip is a place to drop onto', () => {
    expect(app).toContain('dropIndex(app.tabs')
    expect(app).toContain('data-chip')
    expect(app).toContain('app.addToGroup(tabDrag.node, tabDrag.into)')
    expect(app).toContain('app.dropGroup(tabDrag.group, tabDrag.to)')
  })
  it('Given a tab is dragged over a tab of a group Then it joins that group at that place, and the chip lights', () => {
    expect(app).toContain('const join = into ? undefined')
    expect(app).toContain("tabDrag.join ?? ''")
    expect(app).toContain('tabDrag.join === item.group.id')
    expect(state).toContain('this.tabs = putIn(this.tabs, node, into)')
  })
  it('Given the right-click menus Then a tab offers its groups and a chip offers the group actions', () => {
    expect(app).toContain('...tabGroupItems(node)')
    expect(app).toContain('groupMenuItems(id)')
    for (const label of ['Add to new group…', 'Remove from group', 'Rename or recolour…', 'Run in Runner', 'Save as a flow…', 'Ungroup', 'Close group']) expect(menu).toContain(label)
  })
  it('Given the chip Then it uses the shared button, not one of its own', () => {
    expect(chip).toContain("import Button from '../ui/Button.svelte'")
    expect(chip).not.toContain('<button')
  })
  it('Given a group is run Then the Runner opens on its requests in tab order and "Save as a flow" lands on the name field', () => {
    expect(state).toContain('runner.openGroup(rows')
    expect(runnerState).toContain('RunnerService.OpenGroup(rows, title, mode)')
    expect(state).toContain("if (mode === 'flow') runner.keepFocus = true")
    expect(runnerSettings).toContain('runner.keepFocus')
  })
  it('Given the Runner refuses something Then the reason is shown, not kept silent', () => {
    expect(runnerScreen).toContain('view?.notice')
  })
})
