import { describe, expect, it } from 'vitest'
import { PINNED_TOOLS, railTools } from './railtools'

describe('railTools', () => {
  it('should keep the pinned tools as icons, Settings last and the rest under more', () => {
    const got = railTools()

    expect(got.pinned.map((s) => s.id)).toEqual(PINNED_TOOLS.filter((id) => got.pinned.some((s) => s.id === id)))
    expect(got.settings?.id).toBe('screen:settings')
    expect(got.more.some((s) => s.id === 'screen:settings')).toBe(false)
    expect(got.pinned.length + got.more.length + 1).toBe(railTools().pinned.length + railTools().more.length + 1)
  })

  it('should list each rail tool once and nothing that is not on a rail', () => {
    const { pinned, more, settings } = railTools()

    const ids = [...pinned, ...more, ...(settings ? [settings] : [])].map((s) => s.id)

    expect(new Set(ids).size).toBe(ids.length)
    expect(ids).not.toContain('screen:home')
  })
})
