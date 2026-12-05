import { describe, expect, it } from 'vitest'
import { breakdownText, explainsReporting, greeting, hiddenCount, needsNote, hiddenNeeds, rowsToAdd, runningAfter, visibleIdeas, visibleNeeds, type Idea, type NeedsYouItem } from './home'

const idea = (id: string): Idea => ({ id, title: id, why: '', action: 'screen:x', label: 'Go' })

describe('visibleIdeas', () => {
  it('leaves out the dismissed ones and keeps the order', () => {
    const got = visibleIdeas([idea('a'), idea('b'), idea('c')], new Set(['b']), 5)
    expect(got.shown.map((i) => i.id)).toEqual(['a', 'c'])
  })

  it('shows at most the limit and says how many more there are', () => {
    const got = visibleIdeas([idea('a'), idea('b'), idea('c'), idea('d'), idea('e')], new Set(), 3)
    expect(got.shown.map((i) => i.id)).toEqual(['a', 'b', 'c'])
    expect(got.more).toBe(2)
  })

  it('does not count dismissed ideas as more', () => {
    expect(visibleIdeas([idea('a'), idea('b')], new Set(['a', 'b']), 3)).toEqual({ shown: [], more: 0 })
  })
})

describe('breakdownText', () => {
  it('names the kinds of request that exist, and only those', () => {
    expect(breakdownText({ http: 12, messaging: 2, grpc: 0, datasets: 1 })).toBe('12 HTTP · 2 messaging · 1 data')
  })

  it('is empty when there are no requests', () => {
    expect(breakdownText({ http: 0, messaging: 0, grpc: 0, datasets: 0 })).toBe('')
  })
})

describe('hiddenCount', () => {
  it('counts the dismissed ideas that are still on offer', () => {
    expect(hiddenCount([idea('a'), idea('b'), idea('c')], new Set(['a', 'c']))).toBe(2)
  })

  it('ignores a dismissed idea that is no longer offered', () => {
    // The user has since used the feature, so the rule stopped suggesting it: there is nothing to bring back.
    expect(hiddenCount([idea('a')], new Set(['gone']))).toBe(0)
  })
})

const need = (id: string, patch: Partial<NeedsYouItem> = {}): NeedsYouItem => ({ id, kind: 'failed', level: 'fail', title: id, detail: '', at: '', schedule: '', node: '', run: '', env: '', missing: [], ...patch })

describe('visibleNeeds and hiddenNeeds', () => {
  it('leaves out the dismissed items, keeps Go\'s order, and counts only dismissed items that are still true', () => {
    const items = [need('failed:R2'), need('missing:a'), need('failed:R3')]
    const dismissed = new Set(['missing:a', 'failed:OLD'])

    expect(visibleNeeds(items, dismissed).map((i) => i.id)).toEqual(['failed:R2', 'failed:R3'])
    // A dismissed id whose run was replaced by a newer one is not a hidden problem: there is nothing to bring back.
    expect(hiddenNeeds(items, dismissed)).toBe(1)
  })
})

describe('rowsToAdd', () => {
  it('adds a row for each value the environment has no row for, and none when every row exists', () => {
    const lacking = { env: 'prod', missing: [{ name: 'token', secret: true, declared: true }, { name: 'region', secret: false, declared: false }] }
    const declaredOnly = { env: 'prod', missing: [{ name: 'token', secret: true, declared: true }] }

    expect(rowsToAdd(lacking)).toEqual([{ name: 'region', secret: false }])
    expect(rowsToAdd(declaredOnly)).toEqual([])
  })
})

describe('runningAfter', () => {
  // Before: the Home list was read when the page opened and never again, so it kept last night's result while a run that
  // changes it was going, and after it ended.
  it('adds a node that began running and drops one that ended', () => {
    expect(runningAfter([], 'f:a', true)).toEqual(['f:a'])
    expect(runningAfter(['f:a', 'f:b'], 'f:a', false)).toEqual(['f:b'])
  })
  it('returns the same list when a run only changes a step, so nothing is read again', () => {
    const list = ['f:a']

    expect(runningAfter(list, 'f:a', true)).toBe(list)
    expect(runningAfter(list, 'f:z', false)).toBe(list)
  })
})

describe('explainsReporting', () => {
  const h = (schedules: number, collections = 1) => ({ collections, schedules })

  it('Given a workspace with no schedule and nothing to report Then the page explains itself, once the report is read', () => {
    expect(explainsReporting(h(0), true, 0)).toBe(true)
    expect(explainsReporting(h(0), false, 0)).toBe(false)
    expect(explainsReporting(null, true, 0)).toBe(false)
  })

  it('Given schedules, items that need the person, or no collection Then it does not', () => {
    expect(explainsReporting(h(2), true, 0)).toBe(false)
    expect(explainsReporting(h(0), true, 1)).toBe(false)
    expect(explainsReporting(h(0, 0), true, 0)).toBe(false)
  })
})

describe('needsNote', () => {
  const need = (id: string, title: string) => ({ ...({} as NeedsYouItem), id, title })

  it('Given nothing that needs the person, or all of it dismissed Then there is no note', () => {
    expect(needsNote([], new Set())).toBe('')
    expect(needsNote([need('a', 'x failed')], new Set(['a']))).toBe('')
  })

  it('Given one item Then the note is its title, and given several Then it counts them', () => {
    expect(needsNote([need('a', 'nightly failed')], new Set())).toBe('nightly failed.')
    expect(needsNote([need('a', 'nightly failed'), need('b', 'b'), need('c', 'c')], new Set())).toBe('3 things need you: nightly failed, and 2 more.')
    expect(needsNote([need('a', 'nightly failed'), need('b', 'b')], new Set(['b']))).toBe('nightly failed.')
  })
})

describe('greeting', () => {
  it('says morning until noon, afternoon until six and evening after', () => {
    // Before: the page opened on the workspace's name, which said nothing about the day.
    const at = (h: number) => greeting(new Date(2026, 11, 5, h, 30))

    expect([at(0), at(11), at(12), at(17), at(18), at(23)]).toEqual(['Good morning', 'Good morning', 'Good afternoon', 'Good afternoon', 'Good evening', 'Good evening'])
  })
})
