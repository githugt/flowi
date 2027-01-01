import { describe, expect, it } from 'vitest'
import { AREAS, areaTitle, screens, screensOf } from '$lib/app/screens'
import { areaHeading, byArea, railTools } from '$lib/tree/railtools'
import { mainItems } from '$lib/menu/mainmenu'
import { commandList } from '$lib/menu/commands'
import rail from '../../components/shell/Rail.svelte?raw'
import sidebar from '../../components/shell/Sidebar.svelte?raw'
import tools from '../../components/shell/ToolsList.svelte?raw'

// Before: about twenty destinations stood in one flat list, in a different order in the rail, the menus and the palette,
// and the same screen had two names (Telemetry and Usage reporting).
describe('the five areas', () => {
  it('Given the screens Then each tool belongs to Traffic, Automation, Library, Environments or Quality, or to none', () => {
    for (const s of screens) expect(s.area === undefined || AREAS.includes(s.area)).toBe(true)
    expect(AREAS).toEqual(['Traffic', 'Automation', 'Library', 'Environments', 'Quality'])
  })
  it('Given every tool of the rail Then it is in an area, so none is left outside the grouping', () => {
    const loose = screens.filter((s) => s.rail && s.id !== 'screen:settings' && !s.area)

    expect(loose.map((s) => s.id)).toEqual([])
  })
  it('Given one name per thing Then Usage reporting is the only name of that screen and API coverage & contract of the checks screen', () => {
    expect(screens.find((s) => s.id === 'screen:telemetry')?.title).toBe('Usage reporting')
    expect(screens.find((s) => s.id === 'screen:checks')?.title).toBe('API coverage & contract')
    expect(screens.some((s) => s.title === 'Telemetry' || s.title === 'Checks')).toBe(false)
  })
  it('Given the rail Then the tools come in area order and the ⋯ menu names each area', () => {
    const { more } = railTools()
    const headings = more.map((_, i) => areaHeading(more, i)).filter(Boolean)

    expect(byArea(more).map((s) => s.id)).toEqual(more.map((s) => s.id))
    expect(headings.every((h) => AREAS.includes(h as never))).toBe(true)
    expect(new Set(headings).size).toBe(headings.length)
    expect(rail).toContain('areaTitle(t as Screen)')
    // The sidebar lists them in its Tools section, each row naming its area on hover.
    expect(sidebar).toContain('<ToolsList />')
    expect(tools).toContain('areaTitle(t)')
  })
  it('Given the Linux menu Then it lists the areas, each with the names of its screens', () => {
    for (const area of AREAS) {
      const first = mainItems.findIndex((i) => i.heading === area)
      expect(first, area).toBeGreaterThan(-1)
      for (const [n, s] of screensOf(area).entries()) expect(mainItems[first + n]).toMatchObject({ label: s.title + '…', action: s.menu })
    }
  })
  it('Given the palette Then each tool of an area is named with its area, as the menus group it', () => {
    const list = commandList(() => {}, { environments: [], selected: '', themes: [], theme: '', canSend: false, selectEnvironment: () => {}, setTheme: () => {} })

    for (const s of screens.filter((x) => x.area)) expect(list.find((c) => c.id === s.menu)?.title).toBe(areaTitle(s))
    expect(areaTitle(screens.find((s) => s.id === 'screen:checks')!)).toBe('Quality: API coverage & contract')
  })
  it('Given the palette Then every destination of the rail is still reachable', () => {
    const ids = new Set(commandList(() => {}, { environments: [], selected: '', themes: [], theme: '', canSend: false, selectEnvironment: () => {}, setTheme: () => {} }).map((c) => c.id))

    for (const s of screens) expect(ids.has(s.menu), s.menu).toBe(true)
    expect(ids.has('run-in-ci')).toBe(true)
  })
})
