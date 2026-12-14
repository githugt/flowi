// @vitest-environment happy-dom
import { beforeEach, describe, expect, it } from 'vitest'
import { advancedShown, ADVANCED_SECTIONS, isAdvancedSection, offeredSections } from './requestsections'
import { advancedSections, setAdvancedSections } from './advancedsections.svelte'
import editor from '../../components/request/RequestEditor.svelte?raw'

const all = ['Params', 'Headers', 'Body', 'Auth', 'Extract', 'Assert', 'Outcomes', 'Variables', 'Settings', 'Hooks', 'Docs']

// Before: every request showed sixteen sections, Outcomes (a flow concept) among them, and Variables, Settings, Hooks,
// Schema and Cookies were as prominent as Body.
describe('offeredSections', () => {
  it('Given a request no flow uses and without outcomes Then Outcomes is left out', () => {
    expect(offeredSections(all, { usedInFlow: false, hasOutcomes: false })).not.toContain('Outcomes')
  })
  it('Given a request a flow uses Then Outcomes is offered', () => {
    expect(offeredSections(all, { usedInFlow: true, hasOutcomes: false })).toContain('Outcomes')
  })
  it('Given a request that already has outcomes Then Outcomes is offered', () => {
    expect(offeredSections(all, { usedInFlow: false, hasOutcomes: true })).toContain('Outcomes')
  })
  it('Given Outcomes is the open section Then it stays, so the section never vanishes under the person', () => {
    expect(offeredSections(all, { usedInFlow: false, hasOutcomes: false, outcomesOpen: true })).toContain('Outcomes')
  })
  it('Given any facts Then no other section is dropped', () => {
    expect(offeredSections(all, { usedInFlow: false, hasOutcomes: false })).toEqual(all.filter((s) => s !== 'Outcomes'))
  })
})

describe('the Advanced sections', () => {
  it('names the sections few requests need', () => {
    expect(ADVANCED_SECTIONS).toEqual(['Variables', 'Settings', 'Hooks', 'Schema', 'Cookies'])
    expect(isAdvancedSection('Body')).toBe(false)
    expect(isAdvancedSection('Hooks')).toBe(true)
  })
  it('shows the strip when it was opened, or when the open section is one of its own', () => {
    expect(advancedShown(false, all, 'Body')).toBe(false)
    expect(advancedShown(true, all, 'Body')).toBe(true)
    expect(advancedShown(false, all, 'Hooks')).toBe(true)
  })
  it('shows nothing for a request that has none of them', () => {
    expect(advancedShown(true, ['Params', 'Body'], 'Body')).toBe(false)
  })
})

describe('the remembered Advanced state', () => {
  beforeEach(() => localStorage.clear())

  it('keeps the choice in storage', () => {
    setAdvancedSections(true)

    expect(advancedSections.open).toBe(true)
    expect(localStorage.getItem('flowi.advancedSections')).toBe('open')

    setAdvancedSections(false)

    expect(localStorage.getItem('flowi.advancedSections')).toBe('closed')
  })
})

describe('the request editor', () => {
  it('Given the section tabs Then the Advanced sections have a disclosure and no tab or More entry', () => {
    expect(editor).toContain('offeredSections(allSections')
    expect(editor).toContain('const tabbable = $derived(ordered.filter((s) => !isAdvancedSection(s)))')
    expect(editor).toContain('aria-controls="advanced-sections"')
    expect(editor).toContain('setAdvancedSections(!advancedOn)')
  })
})
