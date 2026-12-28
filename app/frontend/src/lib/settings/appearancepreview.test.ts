import { describe, expect, it } from 'vitest'
import { SettingView } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
import { previewInfluences } from './appearancepreview'

const field = (name: string, value: string) => new SettingView({ name, description: '', kind: 'string', value, source: 'default', userSet: false })

describe('previewInfluences', () => {
  // Before: the preview named no setting, so which one moved which part was a guess.
  it('lists each setting the picture follows with its value, and calls an empty one built-in', () => {
    const got = previewInfluences([field('appearance.theme', 'nord'), field('appearance.accent', ''), field('appearance.font_size', '15')])

    expect(got.find((i) => i.name === 'appearance.theme')).toMatchObject({ label: 'Theme', value: 'nord' })
    expect(got.find((i) => i.name === 'appearance.accent')?.value).toBe('built-in')
    expect(got.find((i) => i.name === 'appearance.font_size')?.value).toBe('15')
    expect(got.map((i) => i.label)).toEqual(['Theme', 'Accent', 'Send button', 'Density', 'Font', 'Code font', 'Font size'])
  })

  it('never names a setting the page does not have', () => {
    expect(previewInfluences([]).every((i) => i.value === 'built-in')).toBe(true)
  })
})
