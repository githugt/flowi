import { describe, expect, it } from 'vitest'
import overlays from './Overlays.svelte?raw'
import editor from '../request/RequestEditor.svelte?raw'

describe('the "i" in the New variant box', () => {
  it('is drawn beside the dialog title when the prompt brings an explanation, with a tip and no native title doubling it', () => {
    expect(overlays).toContain("badge={ui.dialog.kind === 'prompt' && ui.dialog.info ? info : undefined}")
    expect(overlays).toContain('<IconButton icon="info"')
    expect(overlays).toContain('hint=""')
    expect(overlays).toContain('<Tip width={320}>')
  })

  it('explains what a variant is and what an overlay is', () => {
    const i = editor.indexOf('const VARIANT_INFO')
    const text = editor.slice(i, editor.indexOf('function newVersion'))
    expect(text).toContain('A variant is')
    expect(text).toContain('An overlay')
    expect(editor).toContain("title: 'New variant', label: 'Label', initial: '', info: VARIANT_INFO")
  })
})
