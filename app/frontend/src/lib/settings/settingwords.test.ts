import { describe, expect, it } from 'vitest'
import { helpText, optionLabel, themeChoices } from './settingwords'

describe('settings words', () => {
  // Before: the screen showed the values and keys of settings.yaml.
  it('names a value and the settings a description mentions', () => {
    expect(optionLabel('solarized-light')).toBe('Solarized light')
    expect(optionLabel('en')).toBe('English')
    const names = new Set(['appearance.palette_file'])
    expect(helpText({ name: 'x', description: 'Read by appearance.palette_file, not by example.com.' }, names)).toBe('Read by “Palette file”, not by example.com.')
  })

  it('lists a theme once, and keeps the chosen one', () => {
    const all = ['system', 'classic', 'dark', 'flowi-dark', 'light', 'flowi-light']
    expect(themeChoices(all, 'system')).toEqual(['system', 'dark', 'light'])
    expect(themeChoices(all, 'flowi-light')).toEqual(['system', 'dark', 'light', 'flowi-light'])
  })
})
