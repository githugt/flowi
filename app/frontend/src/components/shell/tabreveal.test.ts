import { describe, expect, it } from 'vitest'
import app from '../../App.svelte?raw'

describe('the tab strip follows a tab that opens', () => {
  it('Given a new tab grows in from nothing Then the strip stays on it until its own growth ends, not for a fixed time', () => {
    const follow = app.slice(app.indexOf('function followActive'), app.indexOf('$effect(() => {\n    void app.active'))
    expect(follow).toContain('new ResizeObserver(revealActive)')
    expect(follow).toContain("addEventListener('introend'")
    // A timer that ended the watch early left the tab out of sight in a window that draws slowly.
    expect(follow).not.toMatch(/SETTLE|setTimeout\(\(\) => stopFollowing\(\), \d{1,3}\)/)
  })

  it('Given the active tab or the number of tabs changes Then it is revealed at once and then followed, and the watch is let go on cleanup', () => {
    const effect = app.slice(app.indexOf('$effect(() => {\n    void app.active'), app.indexOf('// A mouse wheel turns vertically'))
    expect(effect).toContain('void app.active')
    expect(effect).toContain('void app.tabs.length')
    expect(effect).toContain('revealActive()')
    expect(effect).toContain('followActive()')
    expect(effect).toContain('return () => stopFollowing()')
  })
})
