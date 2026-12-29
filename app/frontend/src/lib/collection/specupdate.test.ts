import { describe, expect, it } from 'vitest'
import { ackLabel, canUpdate, chanceOf, filterItems, groupRows, moveChange, reachHeading, reachVerb, severityOf, shownChange, visibleRows } from './specupdate'
import type { SpecChangeItem, SpecReach, SpecReview } from '$lib/app/types'

const change = (severity: string, operation: string, reach: SpecReach[] = []): SpecChangeItem => {
  const [method, path] = operation.split(' ')
  return { severity, operation, method, path, text: `${severity} on ${operation}`, reach }
}
const review = (changes: SpecChangeItem[], p: Partial<SpecReview> = {}): SpecReview => ({
  compared: true,
  heading: 'pets',
  breaking: changes.filter((c) => c.severity === 'breaking').length,
  safe: changes.filter((c) => c.severity === 'safe').length,
  info: changes.filter((c) => c.severity === 'info').length,
  changes,
  summary: [],
  action: 'Update',
  done: '',
  ...p,
})
const mixed = review([change('breaking', 'GET /pets'), change('safe', 'GET /pets'), change('breaking', 'POST /pets'), change('info', 'GET /old')])

describe('filterItems', () => {
  it('should count every chip, and All as the three together', () => {
    // Before: the update preview was one list of files, with no way to look at only what breaks.
    expect(filterItems(mixed).map((i) => i.label)).toEqual(['All 4', 'Breaking 2', 'Safe 1', 'Info 1'])
  })
})

describe('visibleRows', () => {
  it('should show every change under All, with a heading where the operation changes', () => {
    // Before: n/a. The review groups changes under the operation they belong to.
    const rows = visibleRows(mixed, 'all')

    expect(rows.map((r) => [r.index, r.heading])).toEqual([[0, true], [1, false], [2, true], [3, true]])
  })

  it('should keep the review index of a change a chip shows, and head each operation again', () => {
    const rows = visibleRows(mixed, 'breaking')

    expect(rows.map((r) => [r.index, r.heading])).toEqual([[0, true], [2, true]])
    expect(visibleRows(mixed, 'info').map((r) => r.index)).toEqual([3])
  })
})

describe('groupRows', () => {
  it('should cut the rows into one group per operation, so a screen reader hears each operation once', () => {
    // Before: n/a. The changes of an operation are one group in the list.
    const groups = groupRows(visibleRows(mixed, 'all'))

    expect(groups.map((g) => g.map((r) => r.index))).toEqual([[0, 1], [2], [3]])
    expect(groupRows([])).toEqual([])
  })
})

describe('moveChange', () => {
  const rows = visibleRows(mixed, 'breaking')

  it('should move to the next and previous change the chip shows, wrapping round', () => {
    // Before: n/a. Arrow keys move through the changes of the review.
    expect(moveChange(rows, 0, 'ArrowDown')).toBe(2)
    expect(moveChange(rows, 2, 'ArrowDown')).toBe(0)
    expect(moveChange(rows, 0, 'ArrowUp')).toBe(2)
  })

  it('should go to the ends with Home and End and ignore other keys and an empty list', () => {
    expect(moveChange(rows, 2, 'Home')).toBe(0)
    expect(moveChange(rows, 0, 'End')).toBe(2)
    expect(moveChange(rows, 0, 'a')).toBeNull()
    expect(moveChange([], 0, 'ArrowDown')).toBeNull()
  })
})

describe('shownChange', () => {
  it('should show the picked change while the chip has it, else the first the chip shows', () => {
    // Before: n/a. Choosing a chip that hides the picked change must not leave the right-hand side empty.
    expect(shownChange(visibleRows(mixed, 'all'), 2)?.index).toBe(2)
    expect(shownChange(visibleRows(mixed, 'safe'), 2)?.index).toBe(1)
    expect(shownChange(visibleRows(review([]), 'all'), 0)).toBeUndefined()
  })
})

describe('ackLabel and canUpdate', () => {
  it('should word the tick with the count of breaking changes', () => {
    // Before: a breaking update was one press of Update, with no sign that anyone had read what it breaks.
    expect(ackLabel(1)).toBe('I have read the 1 breaking change')
    expect(ackLabel(4)).toBe('I have read the 4 breaking changes')
  })

  it('should hold a breaking update until it is ticked, and let one with nothing breaking go', () => {
    expect(canUpdate(mixed, false, false)).toBe(false)
    expect(canUpdate(mixed, true, false)).toBe(true)
    expect(canUpdate(mixed, true, true)).toBe(false)
    expect(canUpdate(review([change('safe', 'GET /pets')]), false, false)).toBe(true)
  })
})

describe('how a change and its reach are worded', () => {
  const reach = (p: Partial<SpecReach>): SpecReach => ({ kind: 'request', name: 'pets/listPets', detail: 'sends no limit', certain: true, ...p })

  it('should say sure for a known reach and might for a value only a run knows', () => {
    // Before: n/a. A {{template}} value cannot say whether the change reaches it.
    expect(chanceOf(reach({}))).toEqual({ word: 'sure', tone: 'ok' })
    expect(chanceOf(reach({ certain: false }))).toEqual({ word: 'might', tone: 'warn' })
  })

  it('should give each severity a word and a tone, and each place a pill', () => {
    expect(severityOf('breaking')).toEqual({ word: 'Breaking', tone: 'bad' })
    expect(severityOf('safe').tone).toBe('ok')
    expect(severityOf('info').tone).toBe('info')
    expect(reachVerb(reach({ kind: 'flow' }), change('breaking', 'GET /pets'))).toBe('FLOW')
    expect(reachVerb(reach({ kind: 'hook' }), change('breaking', 'GET /pets'))).toBe('HOOK')
    expect(reachVerb(reach({}), change('breaking', 'DELETE /pets'))).toBe('DELETE')
  })

  it('should head what a change reaches with the count, or say it reaches nothing', () => {
    expect(reachHeading(change('safe', 'GET /pets'))).toBe('This change reaches nothing of yours')
    expect(reachHeading(change('breaking', 'GET /pets', [reach({}), reach({ kind: 'flow' })]))).toBe('This change reaches 2 places')
  })
})
