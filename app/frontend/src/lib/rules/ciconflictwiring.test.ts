import { describe, expect, it } from 'vitest'
import { filterShortcuts, shortcutGroups, shortcutSheet } from '$lib/keys/shortcuts'
import ci from '../../components/run/RunInCiDialog.svelte?raw'
import conflict from '../../components/dialogs/ConflictDialog.svelte?raw'
import overlays from '../../components/overlays/Overlays.svelte?raw'
import runMenu from '../../components/run/RunMenu.svelte?raw'
import tree from '../../components/shell/TreeItem.svelte?raw'
import manager from '../../components/screens/ManagerScreen.svelte?raw'
import chips from '../../components/flow/Chips.svelte?raw'
import app from '$lib/app/app.svelte.ts?raw'
import commands from '$lib/menu/commands.ts?raw'

// Before: the CI handoff was a "Copy as flowi command" item in the Run chevron.
describe('Run in CI…', () => {
  it('Given the dialog Then it shows the command, the JUnit report, both job files and the secret names', () => {
    expect(ci).toContain('CIService.Plan(nodes, env)')
    for (const part of ['<h4>Command</h4>', 'With a JUnit report', 'GitHub Actions', 'GitLab CI', 'Secrets the job needs']) expect(ci).toContain(part)
    expect(ci).toContain('never the values')
  })
  it('Given the Run menu, the palette and the native menu action Then each reaches the dialog', () => {
    expect(runMenu).toContain("label: 'Run in CI…'")
    expect(commands).toContain("act('run-in-ci'")
    expect(app).toContain("action === 'run-in-ci'")
    expect(overlays).toContain("import('../run/RunInCiDialog.svelte')")
  })
})

// Before: a click on a conflicted file said "Fix the file in a text editor" and offered nothing.
describe('the unreadable file dialog', () => {
  it('Given a broken row Then a click opens the dialog, not a toast', () => {
    expect(tree).toContain('ui.conflict = node.id')
    expect(tree).not.toContain('Fix the file in a text editor')
    expect(overlays).toContain("import('../dialogs/ConflictDialog.svelte')")
  })
  it('Given the dialog Then it offers the editor, mine, theirs and the merge driver', () => {
    for (const label of ['Open in editor', 'Keep mine', 'Keep theirs', 'Install merge driver']) expect(conflict).toContain(label)
    expect(conflict).toContain('GitService.Keep(node, side)')
  })
  it('Given the repository advice about saved examples Then it offers Add to .gitignore', () => {
    expect(manager).toContain('Add to .gitignore')
    expect(manager).toContain('GitService.AddToGitignore(id)')
  })
})

describe('polish', () => {
  it('Given the flow header chips Then the orange "Flowi steps" chip is not drawn', () => {
    expect(chips).toContain("filter((c) => c.kind !== 'warning')")
    expect(chips).toContain('{#each shown as c')
  })
  it('Given the shortcut sheet Then it has Ctrl+S, the canvas shortcuts and can be searched', () => {
    const groups = shortcutGroups(false)

    expect(shortcutSheet(false)).toContain('Ctrl+S   Save')
    // Before: the window's keys were one long block.
    expect(groups.map((g) => g.title)).toEqual(['In the window', 'Requests, flows and responses', 'In the sidebar', 'On the flow canvas'])
    expect(filterShortcuts(groups, 'group').flatMap((g) => g.lines).join('\n')).toContain('Ctrl+G')
    expect(filterShortcuts(groups, 'save every').flatMap((g) => g.lines)).toHaveLength(1)
    expect(filterShortcuts(groups, 'zzzz')).toEqual([])
    expect(app).toContain('ui.shortcuts = !ui.shortcuts')
  })
})
