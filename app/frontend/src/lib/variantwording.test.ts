import { describe, expect, it } from 'vitest'
import editor from '../RequestEditor.svelte?raw'
import picker from '../VersionPicker.svelte?raw'
import settings from '../SettingsScreen.svelte?raw'
import home from '../HomeScreen.svelte?raw'
import about from '../AboutScreen.svelte?raw'
import { footerLabel } from './footer'

// Before: "Version" meant four things: a request's version, the file format's, the build number and a spec's.
describe('Variants and the build number', () => {
  it('Given the request editor and its picker Then a request has variants', () => {
    expect(editor).toContain("label: 'Save as new variant…'")
    expect(editor).toContain("label: 'Delete this variant…'")
    expect(picker).toContain("Versions: 'Variants'")
    expect(picker).toContain("label: 'New variant…'")
  })
  it('Given the footer Then it says Variant', () => {
    expect(footerLabel('2', '', 3)).toBe('Variant 2')
  })
  it('Given Settings and Home Then the build number is not there: it is in About', () => {
    expect(settings).not.toMatch(/Flowi v\{version\}/)
    expect(home).not.toMatch(/Version \{version\}/)
    expect(about).toContain('Version {version}')
  })
})
