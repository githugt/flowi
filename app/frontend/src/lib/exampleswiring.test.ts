import { describe, expect, it } from 'vitest'
import editor from '../RequestEditor.svelte?raw'
import tab from '../ExamplesTab.svelte?raw'
import list from '../ExampleList.svelte?raw'
import example from '../ExampleEditor.svelte?raw'
import schema from '../ExampleSchema.svelte?raw'
import tryout from '../ExampleTry.svelte?raw'
import feed from '../ExamplesFeed.svelte?raw'
import replayer from '../ReplayerScreen.svelte?raw'
import { asyncSections } from './asyncsections'
import { nodeUi, setNodeUi } from './nodeui'
import type { RequestView } from './types'

describe('examples wiring', () => {
  it('should show the Examples tab where the stored responses were, for every kind of request', () => {
    // Before: the tab was called Responses and listed saved files with no way to write an example.
    expect(editor.match(/'Examples'/g)?.length).toBeGreaterThanOrEqual(3)
    expect(editor).not.toContain("'Responses'")
    expect(editor).toContain('<ExamplesTab {view} />')
    expect(asyncSections({ async: { block: { Protocol: 'kafka' }, credentials: [] } } as unknown as RequestView)).toContain('Examples')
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
  })

  it('should list what the replayer serves on its own screen', () => {
    expect(replayer).toContain('<ExamplesFeed />')
  })

  it('should not log to the console', () => {
    for (const source of [tab, list, example, schema, tryout, feed]) expect(source).not.toContain('console.')
  })
})
