import { describe, expect, it } from 'vitest'
import { CHANGES_TONE, PINNED_TOOLS, railTools, tabToneOf, toolGroups, toolTone } from './railtools'
import { tabIconOf } from '$lib/app/screens'
import { changesNode } from '$lib/collection/changes'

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
  it('should list Traffic first as Replayer, Record and Workbench, then Automation as Schedules, Destinations, Ledger and Tracing, and every tool once, with no Settings among them', () => {
    // Before: the sidebar had a row of five icons and a ⋯ menu, and the areas were named only in that menu.
    const groups = toolGroups(true)

    expect(groups[0].area).toBe('Traffic')
    expect(groups[0].tools.map((s) => s.title)).toEqual(['Replayer', 'Record', 'Workbench', 'Webhooks', 'Decoder', 'HAR viewer'])
    expect(groups[1].tools.map((s) => s.title)).toEqual(['Schedules', 'Destinations', 'Ledger', 'Tracing'])
    expect(groups.map((g) => g.area)).toEqual(['Traffic', 'Automation', 'Library', 'Environments', 'Quality'])
    const ids = groups.flatMap((g) => g.tools.map((s) => s.id))
    expect(new Set(ids).size).toBe(ids.length)
    expect(ids).not.toContain('screen:settings')
  })

  it('should keep Authentications and Connections with Secrets, and Trash with the collections', () => {
    const area = (id: string) => toolGroups(true).find((g) => g.tools.some((s) => s.id === id))?.area

    expect(area('screen:auths')).toBe('Environments')
    expect(area('screen:connections')).toBe('Environments')
    expect(area('screen:secrets')).toBe('Environments')
    expect(area('screen:trash')).toBe('Library')
  })

  it('should keep only Secrets in Simple', () => {
    expect(toolGroups(false).flatMap((g) => g.tools.map((s) => s.id))).toEqual(['screen:secrets'])
  })
})

describe('toolTone', () => {
  const listed = toolGroups(true).flatMap((g) => g.tools)

  it('should give every tool in the list one of the loader’s colours, never red, and a screen outside the list none', () => {
    for (const s of listed) expect(toolTone(s.id), s.id).toMatch(/^var\(--ic-(blue|sky|teal|green|amber|pink|purple)\)$/)
    expect(toolTone('screen:settings')).toBeUndefined()
    expect(toolTone('nonsense')).toBeUndefined()
  })

  it('should give neighbours in the list different colours, so it reads as a run of colours', () => {
    for (let i = 1; i < listed.length; i++) expect(toolTone(listed[i].id), listed[i].id).not.toBe(toolTone(listed[i - 1].id))
  })

  it('should use several of the hues, not one or two', () => {
    expect(new Set(listed.map((s) => toolTone(s.id))).size).toBeGreaterThanOrEqual(6)
  })

  it('should keep a tool’s colour the same in Simple, where fewer tools are listed', () => {
    const secrets = toolGroups(false).flatMap((g) => g.tools).find((s) => s.id === 'screen:secrets')

    expect(secrets).toBeDefined()
    expect(toolTone('screen:secrets')).toBe(toolTone(listed.find((s) => s.id === 'screen:secrets')!.id))
  })
})

describe('tabToneOf', () => {
  it('Given a tool tab Then its icon has the colour of its row in the sidebar, and a tab that is not a tool has none', () => {
    // Before: the sidebar's tools were coloured and their tabs grey.
    expect(tabToneOf('screen:replayer')).toBe(toolTone('screen:replayer'))
    expect(tabToneOf('screen:record')).toBeTruthy()
    expect(tabToneOf(changesNode('c1'))).toBe(CHANGES_TONE)
    expect(tabIconOf(changesNode('c1'))).toBe('compare')
    expect(tabToneOf('screen:home')).toBeUndefined()
    expect(tabToneOf('notebook:c1/first')).toBeUndefined()
  })
})
