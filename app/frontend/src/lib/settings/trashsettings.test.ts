import { describe, expect, it } from 'vitest'
import settingsScreen from '../../components/screens/SettingsScreen.svelte?raw'
import trashScreen from '../../components/screens/TrashScreen.svelte?raw'
import trashSettings from '../../components/screens/TrashSettings.svelte?raw'
import { ageParts, ageText, ageWords, cleanupMode, durationHours, emptyMode, trashFields, trashRules, wholeNumber } from './trashsettings'
import { SettingView } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models.js'
import type { SettingsView } from '$lib/app/types'

const field = (name: string, value: string): SettingView => new SettingView({ name, description: '', kind: 'string', value, source: 'default', userSet: false })
const view = (...fields: SettingView[]) => ({ groups: [{ name: 'Appearance', fields }], appearance: {} }) as unknown as SettingsView

describe('the trash settings', () => {
  it('should list the four rules in the order the Trash tab shows them, and skip other settings', () => {
    const v = view(field('ui.trash_purge_after', '720h'), field('appearance.theme', 'dark'), field('ui.drafts_trash_over', '20'), field('ui.drafts_trash_over_enabled', 'false'), field('ui.drafts_trash_after', '0s'))

    expect(trashFields(v).map((f) => f.name)).toEqual(['ui.drafts_trash_over_enabled', 'ui.drafts_trash_over', 'ui.drafts_trash_after', 'ui.trash_purge_after'])
    expect(trashFields(null)).toEqual([])
  })

  it('should change the rules text when a value changes, and only then', () => {
    const before = trashRules(view(field('ui.drafts_trash_over', '20'), field('appearance.theme', 'dark')))
    const sameTrash = trashRules(view(field('ui.drafts_trash_over', '20'), field('appearance.theme', 'light')))
    const changed = trashRules(view(field('ui.drafts_trash_over', '30')))

    expect(sameTrash).toBe(before)
    expect(changed).not.toBe(before)
  })

  it('should be edited on the Trash tab and in Settings through the same source and the same calls', () => {
    // One source: both read app.settings (the settings view Go sends) and write with SettingsService.Set.
    expect(trashScreen).toContain('<TrashSettings card />')
    expect(settingsScreen).toContain('<TrashSettings />')
    expect(trashSettings).toContain('trashFields(app.settings)')
    expect(trashSettings).toContain('SettingsService.Set(name, value)')
    expect(settingsScreen).toContain('app.settings')
    expect(settingsScreen).toContain('SettingsService.Set(f.name')
    expect(trashSettings).not.toContain('localStorage')
  })
})

describe('the trash settings as two choices', () => {
  it('should read what is stored as one of Never, a count or a time, a time winning when both are on', () => {
    expect(cleanupMode(false, '0s')).toBe('never')
    expect(cleanupMode(true, '0s')).toBe('count')
    expect(cleanupMode(false, '720h0m0s')).toBe('age')
    expect(cleanupMode(true, '168h')).toBe('age')
    expect(emptyMode('0s')).toBe('never')
    expect(emptyMode('720h0m0s')).toBe('age')
    expect(emptyMode('not a duration')).toBe('never')
  })

  it('should read Go durations of any shape in hours', () => {
    expect(durationHours('720h0m0s')).toBe(720)
    expect(durationHours('36h')).toBe(36)
    expect(durationHours('90m')).toBe(1.5)
    expect(durationHours('0s')).toBe(0)
    expect(durationHours('30d')).toBeNull()
    expect(durationHours('')).toBeNull()
  })

  it('should show a stored time in days, or in months when it is whole months of two or more, never in hours or seconds', () => {
    expect(ageParts('720h0m0s')).toEqual({ n: 30, unit: 'days' })
    expect(ageParts('1440h')).toEqual({ n: 2, unit: 'months' })
    expect(ageParts('2160h')).toEqual({ n: 3, unit: 'months' })
    expect(ageParts('168h')).toEqual({ n: 7, unit: 'days' })
    expect(ageParts('36h')).toEqual({ n: 1.5, unit: 'days' })
    expect(ageParts('0s')).toBeNull()
    expect(ageWords('24h')).toBe('1 day')
    expect(ageWords('720h')).toBe('30 days')
    expect(ageWords('1440h')).toBe('2 months')
    expect(ageWords('0s')).toBe('')
  })

  it('should store days and months as hours the Go setting parses', () => {
    expect(ageText(30, 'days')).toBe('720h')
    expect(ageText(2, 'months')).toBe('1440h')
    expect(ageText(1, 'days')).toBe('24h')
  })

  it('should accept only whole numbers in range', () => {
    expect(wholeNumber('20')).toBe(20)
    expect(wholeNumber(' 7 ')).toBe(7)
    expect(wholeNumber('0')).toBeNull()
    expect(wholeNumber('2.5')).toBeNull()
    expect(wholeNumber('500ms')).toBeNull()
    expect(wholeNumber('3651', 3650)).toBeNull()
  })

  it('should be drop-downs with days and months, and never name ms, s or h to the person', () => {
    expect(trashSettings).toContain('<Select id="trash-cleanup"')
    expect(trashSettings).toContain('<Select id="trash-empty"')
    expect(trashSettings).toContain('<option value="never">Never automatically</option>')
    expect(trashSettings).toContain('<option value="months">months</option>')
    expect(trashSettings).not.toMatch(/500ms|\b2s\b|seconds|milliseconds/)
    expect(trashSettings).not.toContain('<button')
    // The card of the Trash tab is the same component, so a rule reads the same in both places.
    expect(trashSettings).toContain('{#if fields.length && card}')
    expect(settingsScreen).toContain('isTrash(f)')
  })
})
