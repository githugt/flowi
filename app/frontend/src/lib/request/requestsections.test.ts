// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { ADVANCED_SECTIONS, isAdvancedSection, offeredSections } from './requestsections'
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
    expect(ADVANCED_SECTIONS).toEqual(['Trace', 'Variables', 'Settings', 'Hooks', 'Schema', 'Fuzz', 'Cookies'])
    expect(isAdvancedSection('Body')).toBe(false)
    // Before: Fuzz stood among the everyday tabs and took a tab of its own as soon as the row was wide enough.
    expect(isAdvancedSection('Fuzz')).toBe(true)
    expect(isAdvancedSection('Hooks')).toBe(true)
  })
})

describe('the request editor', () => {
  it('Given the section tabs Then the Advanced sections are the last entries under More, and there is no Advanced button', () => {
    // Before: an Advanced button opened a second row of them, and More was a second place to look.
    expect(editor).toContain('offeredSections(allSections')
    expect(editor).toContain('const tabbable = $derived(ordered)')
    expect(editor).toContain("{ separator: true, value: '', label: '' }")
    expect(editor).not.toContain('advanced-sections')
    expect(editor).not.toContain('setAdvancedSections')
  })

  it('Given the Simple view Then it gets as many tabs as fit, so Assertions is not run out of the row', () => {
    expect(editor).toContain('fitTabs(row, room - beside, widthOf, [...KEPT_TABS, section])')
    expect(editor).toContain('<span class="tname">{titleOf(sec)}</span>')
  })
})
