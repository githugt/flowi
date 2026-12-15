import { describe, expect, it } from 'vitest'
import codeview from './CodeView.svelte?raw'
import flow from './FlowEditor.svelte?raw'
import runmenu from '../run/RunMenu.svelte?raw'
import app from '$lib/app/app.svelte.ts?raw'

// Before: text typed in a flow's Code view was invisible to Save, Run and closing the tab until Apply was pressed.
describe('typed code in a flow counts for Save, Run and closing the tab', () => {
  it('should be told to the rest of the window while it is not applied', () => {
    expect(codeview).toContain('codeEdits.set(node, edited ? settle : null)')
  })

  it('should make Save available and apply the code first', () => {
    expect(flow).toContain('const unsaved = $derived(view.dirty || codeEdits.has(node))')
    expect(flow).toContain('disabled={!unsaved} onclick={() => app.save(node)}')
    expect(flow).toContain('void app.save(node)')
    expect(app).toMatch(/if \(!\(await codeEdits\.settle\(node\)\)\) return/)
  })

  it('should make the tab unsaved so closing it asks', () => {
    expect(app).toContain('this.flows[id]?.dirty || codeEdits.has(id)')
  })

  it('should apply it before a run, and not run the old flow when it has problems', () => {
    expect(runmenu).toMatch(/if \(!\(await codeEdits\.settle\(node\)\)\) return ui\.toast/)
  })
})
