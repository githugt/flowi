import { describe, expect, it } from 'vitest'
import { buildMarks, changedPaths, changeSummary, foldText, lineCount, moreNote, shortSummary } from './diffmarks'
import type { Change, ResponseDiff } from './respdiff'

const diff = (body: Change[], extra: Partial<ResponseDiff> = {}): ResponseDiff => ({
  older: '10:00:00 · 200',
  newer: '10:01:00 · 200',
  same: body.length === 0,
  oldStatus: 200,
  newStatus: 200,
  headers: [],
  body,
  bodyMode: 'json',
  truncated: 0,
  hidden: 0,
  volatile: 0,
  ...extra,
})
const changed = (path: string, old = '1', now = '2'): Change => ({ path, kind: 'changed', old, new: now })
const added = (path: string, now = '1'): Change => ({ path, kind: 'added', old: '', new: now })
const removed = (path: string, old = '1'): Change => ({ path, kind: 'removed', old, new: '' })

describe('buildMarks', () => {
  it('marks a changed value by the path of its row, with what it was', () => {
    const m = buildMarks(diff([changed('$.status', '"pending"', '"paid"')]), '10:00:00')

    expect(m?.marks.get('$.status')).toEqual({ kind: 'changed', was: '"pending"', now: '"paid"' })
    expect([m?.changed, m?.added, m?.removed, m?.total]).toEqual([1, 0, 0, 1])
  })

  it('marks a new value and keeps a gone value by what held it', () => {
    const m = buildMarks(diff([added('$.discount', '5'), removed('$.customer.coupon', '"SPRING10"')]), '10:00:00')

    expect(m?.marks.get('$.discount')?.kind).toBe('added')
    expect(m?.gone.get('$.customer')).toEqual([{ key: 'coupon', path: '$.customer.coupon', mark: { kind: 'removed', was: '"SPRING10"', now: '' } }])
    expect([m?.added, m?.removed, m?.total]).toEqual([1, 1, 2])
  })

  it('counts, for every branch, the marks inside it, so a folded branch can say it holds some', () => {
    const m = buildMarks(diff([changed('$.items[1].qty'), changed('$.items[1].sku'), changed('$.total')]), '10:00:00')

    expect(Object.fromEntries(m?.below ?? [])).toEqual({ $: 3, '$.items': 2, '$.items[1]': 2 })
  })

  it('counts a gone value inside the branch that held it', () => {
    const m = buildMarks(diff([removed('$.items[2]')]), '10:00:00')

    expect(Object.fromEntries(m?.below ?? [])).toEqual({ $: 1, '$.items': 1 })
    expect(m?.gone.get('$.items')?.[0].key).toBe(2)
  })

  it('finds the row of a key the tree and respdiff spell differently', () => {
    // Before: respdiff writes ["x id"], the tree ['x id']: the mark would have found no row.
    const m = buildMarks(diff([changed('$["x id"]'), changed('$.x-id')]), '10:00:00')

    expect([...(m?.marks.keys() ?? [])]).toEqual(["$['x id']", "$['x-id']"])
  })

  it('leaves out an ignored field, and says how many it left out', () => {
    // Before: an id that changes on every send was marked on every send, so the marks stopped being read.
    const m = buildMarks(diff([changed('$.id'), changed('$.items[0].created_at'), changed('$.items[1].created_at'), changed('$.status')]), '10:00:00', ['$.id', '$.items[*].created_at'])

    expect([...(m?.marks.keys() ?? [])]).toEqual(['$.status'])
    expect([m?.total, m?.ignored]).toEqual([1, 3])
    expect(Object.fromEntries(m?.below ?? [])).toEqual({ $: 1 })
  })

  it('leaves out an ignored gone field too', () => {
    const m = buildMarks(diff([removed('$.items[0].tmp')]), '10:00:00', ['$.items[*].tmp'])

    expect([m?.gone.size, m?.total, m?.ignored]).toEqual([0, 0, 1])
  })

  it('has no marks for a body that is not compared by path', () => {
    expect(buildMarks(diff([{ path: 'line 3', kind: 'changed', old: 'a', new: 'b' }], { bodyMode: 'text' }), '10:00:00')).toBeNull()
    expect(buildMarks(diff([], { bodyMode: 'binary' }), '10:00:00')).toBeNull()
  })

  it('passes over a change whose path is not one of the body', () => {
    const m = buildMarks(diff([changed('nonsense'), changed('$.a')]), '10:00:00')

    expect(m?.total).toBe(1)
  })

  it('carries when the baseline came, how many headers differ and how many changes Go did not list', () => {
    const m = buildMarks(diff([changed('$.a')], { headers: [changed('etag'), changed('server')], truncated: 4 }), '09:59:12')

    expect([m?.since, m?.headers, m?.more]).toEqual(['09:59:12', 2, 4])
  })
})

describe('changedPaths', () => {
  it('lists every mark and what holds it, for the only-changes view', () => {
    const m = buildMarks(diff([changed('$.items[1].qty'), removed('$.meta.tmp')]), '10:00:00')!

    expect([...changedPaths(m)].sort()).toEqual(['$', '$.items', '$.items[1]', '$.items[1].qty', '$.meta'])
  })
})

describe('changeSummary', () => {
  it('says how many changes and since when', () => {
    expect(changeSummary(buildMarks(diff([changed('$.a'), changed('$.b'), added('$.c')]), '12:38:41')!)).toBe('~ 3 changes since 12:38:41')
    expect(changeSummary(buildMarks(diff([changed('$.a')]), '12:38:41')!)).toBe('~ 1 change since 12:38:41')
  })

  it('says when nothing differs', () => {
    expect(changeSummary(buildMarks(diff([]), '12:38:41')!)).toBe('Same as 12:38:41')
    expect(changeSummary(buildMarks(diff([changed('$.id')]), '12:38:41', ['$.id'])!)).toBe('Same as 12:38:41')
  })

  it('says "200+" when Go found more changes than it lists, not a count that is not on screen', () => {
    // Before: 200 marks and 30 unlisted were summed into "230+".
    const listed = Array.from({ length: 200 }, (_, i) => changed(`$.items[${i}].n`))

    expect(changeSummary(buildMarks(diff(listed, { truncated: 30 }), '12:38:41')!)).toBe('~ 200+ changes since 12:38:41')
  })

  it('does not claim a count when every listed change is ignored', () => {
    expect(changeSummary(buildMarks(diff([changed('$.id')], { truncated: 9 }), '12:38:41', ['$.id'])!)).toBe('~ more changes since 12:38:41')
  })

  it('tells how many are not marked', () => {
    const m = buildMarks(diff([changed('$.a'), changed('$.b')], { truncated: 5 }), '12:38:41', ['$.b'])!

    expect(moreNote(m)).toBe('5 more changes are not marked: only the first 2 are listed.')
    expect(moreNote(buildMarks(diff([changed('$.a')]), '12:38:41')!)).toBe('')
  })
})

describe('lineCount', () => {
  it('counts a value and everything in it as the tree shows it', () => {
    expect(lineCount(5)).toBe(1)
    expect(lineCount({ a: 1, b: [1, 2, { c: 3 }] })).toBe(1 + 1 + 1 + 2 + 1 + 1)
    expect(lineCount([])).toBe(1)
  })

  it('stops at the cap, so folding a huge body is cheap', () => {
    expect(lineCount(Array.from({ length: 1000 }, (_, i) => i), 50)).toBe(50)
  })
})

describe('foldText', () => {
  it('says how many lines are folded', () => {
    expect(foldText(1)).toBe('… 1 unchanged line')
    expect(foldText(12)).toBe('… 12 unchanged lines')
    expect(foldText(100000)).toBe('… 100000+ unchanged lines')
  })
})

describe('changes in the headers', () => {
  const etag = changed('etag', 'a1', 'b2')

  it('is not called the same when only a header differs', () => {
    const m = buildMarks(diff([], { headers: [etag] }), '12:38:41')!

    // Before: "Same as 12:38:41", with the header only in the tooltip.
    expect(changeSummary(m)).toBe('~ 1 header changed since 12:38:41')
    expect(shortSummary(m)).toBe('~ 1')
  })

  it('counts the body and the headers apart', () => {
    const m = buildMarks(diff([changed('$.a'), added('$.b')], { headers: [etag, added('vary')] }), '12:38:41')!

    expect(changeSummary(m)).toBe('~ 2 body changes, 2 headers since 12:38:41')
    expect(shortSummary(m)).toBe('~ 4')
  })
})
