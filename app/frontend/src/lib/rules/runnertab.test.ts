import { describe, expect, it } from 'vitest'
import screen from '../../components/screens/RunnerScreen.svelte?raw'
import app from '$lib/app/app.svelte.ts?raw'
import overlays from '../../components/overlays/Overlays.svelte?raw'
import state from '$lib/run/runnerstate.svelte.ts?raw'
import { elapsedText, tabTitle } from '$lib/run/runner'
import { screenOf, screens } from '$lib/app/screens'

// Before: the Run window was a dialog, so nothing else could be done while a run went, and its only button afterwards
// was "Back to settings".
describe('the Run tab', () => {
  it('is a tab with its own icon, and not a place to go to without something to run', () => {
    expect(screenOf('screen:runner')?.icon).toBe('play')
    expect(screens.some((s) => s.id === 'screen:runner')).toBe(false)
    expect(overlays).not.toContain('Runner')
  })

  it('offers Close, New run and Run again after a run', () => {
    expect(screen).toContain('>Close</Button>')
    expect(screen).toContain('>New run</Button>')
    expect(screen).toContain("case 'rerun':")
    expect(screen).not.toContain('Back to settings')
  })

  it('does not close the run when the screen is taken down, only when the tab is closed', () => {
    expect(screen).not.toContain('RunnerService.Close')
    expect(app).toContain('if (node === runnerScreen.id) runner.forget()')
    expect(app).toContain("ui.confirm('Stop the run?'")
  })

  it('does not let an older answer replace a newer event', () => {
    expect(state).toContain('if (this.view && v.rev < this.view.rev) return')
  })

  it('names the tab after what runs and counts how long a step has been going', () => {
    expect(tabTitle('Shop › orders')).toBe('Run · orders')
    expect(tabTitle('')).toBe('Run')
    expect(elapsedText(1000, 1500)).toBe('')
    expect(elapsedText(1000, 13_000)).toBe('12 s')
    expect(elapsedText(1000, 76_000)).toBe('1 min 15 s')
    expect(elapsedText(0, 13_000)).toBe('')
  })
})
