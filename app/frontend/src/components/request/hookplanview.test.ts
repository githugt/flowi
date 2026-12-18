import { describe, expect, it } from 'vitest'
import editor from './RequestEditor.svelte?raw'
import plan from './HookPlan.svelte?raw'

describe('the Hooks section', () => {
  it('is the plan, with or without hooks, and no longer a bare list of "pre · request · inline"', () => {
    expect(editor.match(/<HookPlan \{view\} \/>/g)).toHaveLength(2)
    expect(editor).not.toContain('view.hookChain as h')
  })

  it('says where each step was written, orders them, and keeps the built-in step’s switch', () => {
    expect(plan).toContain('levelWord(s.level)')
    expect(plan).toContain('{from + i + 1}')
    expect(plan).toContain('RequestService.SetSchemasInfer(view.node, paused)')
  })

  it('shows how a step went in the last send, and nothing for one that has not run', () => {
    for (const state of ['passed', 'failed', 'not-run']) expect(plan).toContain(`s.state === '${state}'`)
    expect(plan).not.toContain("s.state === 'idle'")
  })

  it('shows what a step does and, for a folder’s or the collection’s, the file it lives in and that it is changed there', () => {
    expect(plan).toContain('{#if s.summary}')
    expect(plan).toContain('{#if s.inherited && s.source}')
    expect(plan).toContain('change it there')
  })

  it('adds a hook blueprint from here and saved at once, asking before comments are dropped and saying when the hooks editor is open', () => {
    expect(plan).toContain('HooksService.AddBlueprintNow(view.node, key, dropping)')
    expect(plan).toContain("r === 'drops-comments'")
    expect(plan).toContain("r === 'editor-open'")
  })
})
