import { describe, expect, it } from 'vitest'
// @ts-ignore
import inspector from '../Inspector.svelte?raw'

// Before: with Edit off, "Open request ↗" and the links to the neighbouring steps sat inside the disabled fieldset, so
// they were greyed out with the fields although going to another step edits nothing. These tests read the source, as a
// disabled fieldset cannot be told from the outside without a browser: the links must be drawn outside it.
const source: string = inspector

describe('Inspector in read-only mode', () => {
  const nav = source.indexOf('{#if readonly}\n      <div class="nav">')
  const stepPaneEnd = source.lastIndexOf('</fieldset>', nav)

  it('should draw the links to a step target and to the steps around it after the step fieldset has closed', () => {
    expect(nav).toBeGreaterThan(-1)
    expect(stepPaneEnd).toBeGreaterThan(-1)
    // Nothing between the fieldset's end and the strip but the comment that explains it.
    const between = source.slice(stepPaneEnd + '</fieldset>'.length, nav).replace(/<!--[\s\S]*?-->/g, '').trim()
    expect(between).toBe('')
  })

  it('should have in the strip the Open link of the main section and the Go to links of the run section', () => {
    const strip = source.slice(nav, source.indexOf('{:else}', nav))

    expect(strip).toContain("section === 'main' && step.call?.ref")
    expect(strip).toContain('@render openLink(step.id, step.call.kind)')
    expect(strip).toContain("section === 'run'")
    expect(strip).toContain('Go to {step.previous} ↗')
    expect(strip).toContain('Go to {id} ↗')
  })

  it('should not draw the same links inside the fieldset a second time while the flow is read-only', () => {
    expect(source).toContain('{#if step.call.ref && !readonly}<span class="open-target">')
  })
})
