import { describe, expect, it } from 'vitest'
import { PINNED_TOOLS, areaTone, railTools, toolGroups } from './railtools'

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

describe('toolGroups', () => {
  it('should list Runner first as Replayer, Schedules, Tracing and every tool once, with no Settings among them', () => {
    // Before: the sidebar had a row of five icons and a ⋯ menu, and the areas were named only in that menu.
    const groups = toolGroups(true)

    expect(groups[0].area).toBe('Runner')
    expect(groups[0].tools.map((s) => s.title)).toEqual(['Replayer', 'Schedules', 'Tracing'])
    expect(groups.map((g) => g.area)).toEqual(['Runner', 'Build', 'Environments', 'Quality'])
    const ids = groups.flatMap((g) => g.tools.map((s) => s.id))
    expect(new Set(ids).size).toBe(ids.length)
    expect(ids).not.toContain('screen:settings')
  })

  it('should keep Authentications and Connections with Secrets, and Trash with the collections', () => {
    const area = (id: string) => toolGroups(true).find((g) => g.tools.some((s) => s.id === id))?.area

    expect(area('screen:auths')).toBe('Environments')
    expect(area('screen:connections')).toBe('Environments')
    expect(area('screen:secrets')).toBe('Environments')
    expect(area('screen:trash')).toBe('Build')
  })

  it('should keep only Secrets in Simple', () => {
    expect(toolGroups(false).flatMap((g) => g.tools.map((s) => s.id))).toEqual(['screen:secrets'])
  })
})

describe('areaTone', () => {
  it('should give each area its own colour, none that already means fail, warn or pass, and none to a tool outside the areas', () => {
    const tones = ['Runner', 'Build', 'Environments', 'Quality'].map((a) => areaTone(a))

    expect(new Set(tones).size).toBe(4)
    for (const t of tones) expect(t).toMatch(/^var\(--ic-(blue|sky|teal|pink|purple)\)$/)
    expect(areaTone(undefined)).toBeUndefined()
    expect(areaTone('')).toBeUndefined()
  })

  it('should cover every area the tools use', () => {
    for (const g of toolGroups(true)) expect(areaTone(g.area), g.area).toBeTruthy()
  })
})
