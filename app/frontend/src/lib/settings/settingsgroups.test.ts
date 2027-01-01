import { describe, expect, it } from 'vitest'
import { APPEARANCE_GROUPS, appearanceGroup, layerOf, modifiedIn, shortDescription } from './settings'
import screen from '../../components/screens/SettingsScreen.svelte?raw'

describe('Appearance in parts', () => {
  // Before: about thirty rows ran on under one heading.
  it('Given a setting Then it is in the look, in layout and text, or in behaviour', () => {
    expect(appearanceGroup('appearance.theme')).toBe('Look')
    expect(appearanceGroup('language')).toBe('Look')
    expect(appearanceGroup('appearance.font_size')).toBe('Layout and text')
    expect(appearanceGroup('appearance.density')).toBe('Layout and text')
    expect(appearanceGroup('appearance.animations')).toBe('Behaviour')
    expect(appearanceGroup('ui.default_section')).toBe('Behaviour')
    expect(APPEARANCE_GROUPS).toEqual(['Look', 'Layout and text', 'Behaviour'])
  })
  it('Given the screen Then each part is a card under its heading, and the other sections are one card', () => {
    expect(screen).toContain('{#if part.name}<h4>{part.name}</h4>{/if}')
    expect(screen).toContain('<div class="card">')
  })
})

describe('shortDescription', () => {
  it('Given a short text Then it is kept whole', () => {
    expect(shortDescription('Language of the user interface.')).toEqual({ head: 'Language of the user interface.', rest: '' })
  })
  it('Given a long text Then the first sentence is the head and the rest waits behind More', () => {
    const text = 'GUI base font size in points. A whole number from 8 to 48, and the rows and controls scale with it so nothing is cut off at the edges.'

    expect(shortDescription(text)).toEqual({ head: 'GUI base font size in points.', rest: 'A whole number from 8 to 48, and the rows and controls scale with it so nothing is cut off at the edges.' })
  })
  it('Given a long text with no sentence end Then it is kept whole', () => {
    expect(shortDescription('x'.repeat(300)).rest).toBe('')
  })
})

// Before: the section list showed a count only while searching, and no row said whether its value was the default.
describe('what the person changed', () => {
  const f = (name: string, userSet: boolean) => ({ name, userSet })
  it('Given changed settings Then each section counts its own', () => {
    const all = [f('appearance.theme', true), f('appearance.density', true), f('http.timeout', true), f('run.keep', false)]
    expect(modifiedIn(all, 'Appearance')).toBe(2)
    expect(modifiedIn(all, 'Network')).toBe(1)
    expect(modifiedIn(all, 'Flows and runs')).toBe(0)
  })
  it('Given a setting Then its layer is You when changed and Default when not', () => {
    expect(layerOf({ userSet: true }).label).toBe('You')
    expect(layerOf({ userSet: false }).id).toBe('default')
  })
})
