import { describe, expect, it } from 'vitest'
import sequence from './RunnerSequence.svelte?raw'
import list from './RunnerList.svelte?raw'
import settings from './RunnerSettings.svelte?raw'

describe('the Run window shows what happened in order', () => {
  it('Given a request in the sequence is pressed again Then it is shut, and any other opens in its place', () => {
    expect(sequence).toContain('if (shown?.seq === r.seq) return void (runner.picked = \'\')')
    expect(list).toContain("runner.picked = runner.picked === id ? '' : id")
  })

  it('Given a call is open Then it is drawn by the response panel, as a read-only response', () => {
    expect(sequence).toContain('<ResponsePane view={callView(shown.name, response)} readonly />')
  })

  it('Given a run ends Then the first failed step opens once, so a request that was shut stays shut', () => {
    expect(settings).toContain('openedFor === view.runNo')
  })

  it('Given a step row Then all of it is the button: its name stretches over the row and the error line is inside it', () => {
    expect(list).toContain(".nm :global(button)::after { content: ''; position: absolute; inset: 0; }")
    expect(list).toMatch(/<p class="why"[^>]*>[^<]*\{res\.problem\}[\s\S]*?<\/li>/)
  })
})
