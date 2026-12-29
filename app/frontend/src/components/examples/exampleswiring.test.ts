import { describe, expect, it } from 'vitest'
import editor from '../request/RequestEditor.svelte?raw'
import tab from './ExamplesTab.svelte?raw'
import list from './ExampleList.svelte?raw'
import example from './ExampleEditor.svelte?raw'
import schema from './ExampleSchema.svelte?raw'
import tryout from './ExampleTry.svelte?raw'
import feed from './ExamplesFeed.svelte?raw'
import replayer from '../screens/ReplayerScreen.svelte?raw'
import { nodeUi, setNodeUi } from '$lib/app/nodeui'

describe('examples wiring', () => {
  it('should show the Examples tab where the stored responses were, for every kind of request', () => {
    // Before: the tab was called Responses and listed saved files with no way to write an example.
    // The sections of every kind come from Go (vm.Sections), whose test checks each has Examples.
    expect(editor).toContain('view.sections.all')
    expect(editor).not.toContain("'Responses'")
    expect(editor).toContain('<ExamplesTab {view} />')
  })

  it('should ask "Try a call" again when the list of examples changes, not only when the sample changes', () => {
    // Before: only a change of the sample asked, so after an example was deleted, starred or added in the panel,
    // "How it picked" and "Answers" went on describing the old files until the tab was reopened.
    expect(list).toContain('<ExampleTry {node} kind={k} listed={list} />')
    expect(tryout).toContain('void listed')
  })

  it('should not call the replayer ready when there is no example, but say what answers instead', () => {
    expect(list).toContain("list.answer === 'saved'")
    expect(list).toContain("list.answer === 'schema'")
    expect(list).toContain("list.answer === 'nothing'")
  })

  it('should tell the replayer feed when an example is changed in the panel, since examples do not change the tree', () => {
    // Before: the feed listed examples once per tree change, so a replayer tab left open kept the old chips.
    for (const src of [list, example]) expect(src).toContain('exampleChanges.noted()')
    expect(feed).toContain('void exampleChanges.count')
  })

  it('should keep the open example and what was typed in it for the node, across a tab switch', () => {
    // Before: a tab switch would have shown the list again and dropped the unsaved edit.
    setNodeUi('r:ex', { example: { name: 'created', draft: null } })

    expect(nodeUi('r:ex').example).toEqual({ name: 'created', draft: null })
    expect(nodeUi('r:other').example).toBeUndefined()
    expect(tab).toContain('setNodeUi(node, { example: open ?? undefined })')
  })

  it('should leave the advanced controls to the Advanced view', () => {
    // Before: there was one view for everyone.
    expect(list).toContain('{#if app.advanced && k.served}<ExampleTry')
    expect(example).toContain('{#if kind.callCard && app.advanced}')
    expect(example).toContain('app.advanced && schemaOpen')
  })

  it('should ask Go for every answer and keep the picking of an example out of the window', () => {
    expect(tryout).toContain('ExamplesService.Try(')
    expect(schema).toContain('ExamplesService.Specify(')
    expect(example).toContain('ExamplesService.Schema(')
    expect(feed).toContain('ExamplesService.Feed()')
    expect(feed).toContain('ExamplesService.GenerateMissing()')
    expect(feed).toContain('ExamplesService.PlanDocumented()')
    expect(feed).toContain('ExamplesService.GenerateDocumented()')
  })

  it('should list what the replayer serves on its own screen', () => {
    expect(replayer).toContain('<ExamplesFeed />')
  })

  it('should keep the examples in the left column under the settings and what the replayer will do, and the calls it answers on the right', () => {
    const left = replayer.slice(replayer.indexOf('<div class="formcol">'), replayer.indexOf('<div class="logcol">'))
    const right = replayer.slice(replayer.indexOf('<div class="logcol">'), replayer.indexOf('</div>\n    </div>\n  </div>\n{/if}'))

    expect(left).toContain('<ExamplesFeed />')
    expect(left.indexOf('What it will do')).toBeLessThan(left.indexOf('<ExamplesFeed />'))
    expect(right).not.toContain('<ExamplesFeed />')
    expect(right).toContain('<TrafficLog')
  })

  it('should not log to the console', () => {
    for (const source of [tab, list, example, schema, tryout, feed]) expect(source).not.toContain('console.')
  })
})
