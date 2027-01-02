import { describe, expect, it } from 'vitest'
import { findAnything, flatHits, recentFinds, type FindEntry } from './find'
import { goToGroup, gotoEntries } from './goto'
import { screens } from '$lib/app/screens'
import type { TreeNode } from '$lib/app/types'

// "Go to" in Find anything: the window's screens found by the words people use for them.
// Before: Find anything searched the workspace only, so Home, Settings, the Replayer and the Trash could not be found in it.

const roots = [{ id: 'c:C1', kind: 'collection', label: 'Petstore', children: [] }] as unknown as TreeNode[]
const first = (query: string, entries: FindEntry[] = gotoEntries(roots)) => flatHits(findAnything(entries, query))[0]?.entry

describe('gotoEntries', () => {
  it('Given the window When listed Then every screen is an entry that opens its own screen, and Activity and review are actions', () => {
    const entries = gotoEntries(roots)

    for (const s of screens) expect(entries.find((e) => e.id === `goto:${s.id}`)?.screen).toBe(s.id)
    expect(entries.find((e) => e.id === 'goto:action:activity')?.action).toBe('activity')
    expect(entries.find((e) => e.id === 'goto:action:review-changes')?.action).toBe('review-changes')
    expect(entries.find((e) => e.id === 'goto:overview:C1')?.screen).toBe('screen:collection:C1')
    expect(entries.every((e) => e.kind === 'goto')).toBe(true)
  })

  it('Given no collection When listed Then there is no overview entry', () => {
    expect(gotoEntries([]).some((e) => e.id.startsWith('goto:overview:'))).toBe(false)
  })
})

describe('finding a screen', () => {
  it.each([
    ['trash', 'screen:trash'],
    ['home', 'screen:home'],
    ['settings', 'screen:settings'],
    ['replayer', 'screen:replayer'],
    ['traffic log', 'screen:replayer'],
    ['schedules', 'screen:schedules'],
    ['secrets', 'screen:secrets'],
    ['environments', 'screen:envmanage'],
    ['deleted', 'screen:trash'],
    ['preferences', 'screen:settings'],
    ['cron', 'screen:schedules'],
  ])('Given the word "%s" When searched Then the first hit opens %s', (word, screen) => {
    expect(first(word)?.screen).toBe(screen)
  })

  it('Given "activity" or "changes" When searched Then the hit is the window action', () => {
    expect(first('activity')?.action).toBe('activity')
    expect(first('review changes')?.action).toBe('review-changes')
  })

  it('Given a request with the same word When searched Then the screen is listed first', () => {
    const request: FindEntry = { id: 'r1', kind: 'request', title: 'Empty the trash', node: 'r:C1:R1' }

    const groups = findAnything([request, ...gotoEntries(roots)], 'trash')

    expect(groups.map((g) => g.kind)).toEqual(['goto', 'request'])
  })

  it('Given a filter like tag: or uses: When searched Then no screen answers it', () => {
    expect(findAnything(gotoEntries(roots), 'tag:smoke')).toEqual([])
    expect(findAnything(gotoEntries(roots), 'uses:token')).toEqual([])
  })
})

describe('the empty box', () => {
  it('Given nothing typed When listed Then Go to leads with Home and Activity and holds the main places, each once', () => {
    const group = goToGroup(gotoEntries(roots))

    const titles = group.flatMap((g) => g.hits.map((h) => h.entry.title))
    expect(group[0].title).toBe('Go to')
    expect(titles.slice(0, 3)).toEqual(['Home', 'Activity', 'Schedules'])
    for (const t of ['Replayer', 'Trash', 'Settings', 'Secrets', 'Review changes']) expect(titles).toContain(t)
    expect(new Set(titles).size).toBe(titles.length)
  })

  it('Given tabs open When the box is empty Then what is open comes before Go to', () => {
    const open: FindEntry = { id: 'r1', kind: 'request', title: 'Login', node: 'r:C1:R1' }

    const groups = [...recentFinds([open], ['r:C1:R1']), ...goToGroup(gotoEntries(roots))]

    expect(groups.map((g) => g.title)).toEqual(['Open now', 'Go to'])
  })
})

describe('what people looked for and did not find', () => {
  // Before: "load", "ci", "help" and "mcp" led nowhere from Find anything.
  it.each([['load', 'Load test'], ['pipeline', 'Run in CI…'], ['mcp', 'Documentation'], ['help', 'Documentation']])('finds %s', (word, title) => {
    const groups = findAnything(gotoEntries(), word)
    expect(groups.flatMap((g) => g.hits).map((h) => h.entry.title)).toContain(title)
  })
})
