import { describe, expect, it } from 'vitest'
import replayBar from '../examples/ReplayBar.svelte?raw'
import replayerScreen from '../screens/ReplayerScreen.svelte?raw'
import recordScreen from '../screens/RecordScreen.svelte?raw'
import recordBar from '../record/RecordBar.svelte?raw'
import recordRequests from '../record/RecordRequests.svelte?raw'
import activityList from '../shell/ActivityList.svelte?raw'
import button from './Button.svelte?raw'
import iconButton from './IconButton.svelte?raw'
import matrix from '../request/RequestMatrix.svelte?raw'

describe('button API', () => {
  it('has loading and pressed, a spinner that keeps the label, and no click while loading', () => {
    // Before: no loading, icon-only or pressed form: "Sending…" was plain text and every screen did its own.
    expect(button).toContain('loading?: boolean')
    expect(button).toContain('pressed?: boolean')
    expect(button).toContain('aria-busy={loading || undefined}')
    // Before: loading set `disabled`, which drops the keyboard focus; it is aria-disabled with a click guard now.
    expect(button).toContain('aria-disabled={loading || undefined}')
    expect(button).toContain('if (loading) {')
    expect(button).not.toContain('disabled={rest.disabled || loading}')
    expect(button).toContain('class="spin"')
    expect(button).toContain('aria-pressed={pressed}')
  })

  // Before: `class:danger` was false for variant="danger" and switched the class off again, so a confirm that said
  // Delete or Remove was never drawn in the danger colour.
  it('draws variant="danger" in the danger colour, not only the danger modifier', () => {
    expect(button).toContain("class:danger={danger || variant === 'danger'}")
  })

  it('has an icon-only button whose label cannot be left out', () => {
    expect(iconButton).toContain('label: string')
    expect(iconButton).not.toContain('label?:')
  })

  it('is used for the matrix Run while it sends', () => {
    expect(matrix).toContain('loading={busy}')
  })

  // Before: Stop on the recorder and the replayer, and Remove in the recorder, used danger, which is only red-tinted text,
  // and the red was the orange of the Send button.
  it('has a solid red stop, used where something live ends, in a red that is not the orange of Send', () => {
    expect(button).toContain('.stop:not(:disabled) { background: var(--stop-fill)')
    expect(iconButton).toContain('.stop:not(:disabled) { background: var(--stop-fill)')
    for (const src of [replayerScreen, recordScreen, recordRequests]) expect(src).toContain('variant="stop"')
    for (const src of [replayBar, recordBar, activityList]) expect(src).toContain('<IconButton stop icon="stop"')
  })
})
