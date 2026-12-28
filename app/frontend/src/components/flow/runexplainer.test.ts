import { describe, expect, it } from 'vitest'
import editor from './FlowEditor.svelte?raw'
import panel from './RunExplainer.svelte?raw'
import card from './StepCard.svelte?raw'
import canvas from './Canvas.svelte?raw'
import dock from '../run/RunDock.svelte?raw'

// Before: a failed run was explained in the run inspector in the footer, which opened by itself and sat away from the steps.
describe('a failed run explains itself on the flow', () => {
  it('Given a failed run Then the panel sits under the canvas, not in the footer, and the footer does not open by itself', () => {
    expect(editor).toContain('<RunExplainer {node}')
    expect(editor).not.toContain("A run that went wrong opens the run inspector in the footer")
  })
  it('Given the header Then it names the step the run failed at, its counts, and Run again', () => {
    expect(editor).toContain('Failed at {failedSteps[0]}')
    expect(editor).toContain('inspection.verdict.tally')
    expect(editor).toContain("emit('run')")
  })
  it('Given a baseline Then two panels: the first difference and where it failed, each with its re-run', () => {
    expect(panel).toContain('First difference: <code>')
    expect(panel).toContain('Where it failed: <code>')
    expect(panel).toContain('Re-run from {parts.first.step}')
    expect(panel).toContain('Copy bug report')
  })
  it('Given the first difference is the failing step Then one panel says both', () => {
    expect(panel).toContain('const merged = $derived(parts.first !== null && parts.first.step === failedStep)')
    expect(panel).toContain('First difference, and where it failed')
  })
  it('Given no earlier passing run Then it says so instead of showing a first difference', () => {
    expect(panel).toContain('No earlier run of the whole flow passed')
  })
  it('Given several failed steps Then each can be picked, and the pick is a pressed button', () => {
    expect(panel).toContain('aria-pressed={s === failedStep}')
  })
  it('Given the report Then it is the masked one Go writes, shared with the run inspector', () => {
    expect(panel).toContain('copyRunReport(')
    expect(dock).toContain('copyRunReport(')
  })
  it('Given a step that passed but differs Then its card is amber and says "differs" in words, not by colour alone', () => {
    expect(editor).toContain('differs={differing}')
    expect(canvas).toContain('differs.includes(')
    expect(card).toContain('`${result} · differs`')
    expect(card).toContain('.differs.passed .body { stroke: var(--warn)')
  })
  it('Given the links under the panels Then they open the inspector on the tab they name', () => {
    expect(panel).toContain("seeAll('variables')")
    expect(panel).toContain("seeAll('checks')")
    expect(panel).toContain("seeAll('io')")
  })
})
