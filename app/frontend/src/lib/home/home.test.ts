import { describe, expect, it } from 'vitest'
import { breakdownText, filterJournal, greeting, journalDays, needsNote, hiddenNeeds, rowsToAdd, runningAfter, scheduleLine, startOf, visibleNeeds, type JournalEntry, type NeedsYouItem } from './home'

describe('breakdownText', () => {
  it('names the kinds of request that exist, and only those', () => {
    expect(breakdownText({ http: 12, messaging: 2, grpc: 0, datasets: 1 })).toBe('12 HTTP · 2 messaging · 1 data')
  })

  it('is empty when there are no requests', () => {
    expect(breakdownText({ http: 0, messaging: 0, grpc: 0, datasets: 0 })).toBe('')
  })
})

const need = (id: string, patch: Partial<NeedsYouItem> = {}): NeedsYouItem => ({ id, kind: 'failed', level: 'fail', title: id, detail: '', at: '', schedule: '', node: '', notebook: '', run: '', env: '', missing: [], ...patch })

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

const entry = (patch: Partial<JournalEntry> = {}): JournalEntry => ({ id: 'send:1', kind: 'request', day: 'Today', time: '15:42', verb: 'POST', title: 'Create an order', where: 'Demo shop / orders', status: '422', level: 'fail', reason: 'sku: is out of stock', node: 'r:C1:R1', run: '', address: '', took: '', steps: [], ...patch })

describe('journalDays', () => {
  it('puts the entries under their day headings in the order given', () => {
    const got = journalDays([entry({ id: 'a' }), entry({ id: 'b' }), entry({ id: 'c', day: 'Saturday' })])

    expect(got.map((d) => [d.day, d.entries.map((e) => e.id)])).toEqual([['Today', ['a', 'b']], ['Saturday', ['c']]])
  })
})

describe('filterJournal', () => {
  it('keeps the entries that hold every word, wherever each is', () => {
    const entries = [entry({ id: 'a' }), entry({ id: 'b', title: 'Login', where: 'Demo shop / auth', status: '200', level: 'ok', reason: '' })]

    expect(filterJournal(entries, 'ORDERS stock').map((e) => e.id)).toEqual(['a'])
    expect(filterJournal(entries, 'shop').map((e) => e.id)).toEqual(['a', 'b'])
    expect(filterJournal(entries, 'shop 500')).toEqual([])
  })
})

describe('startOf', () => {
  it.each([
    ['', ''],
    ['https://api.example.com/orders?page=2', 'url'],
    ['api.example.com/orders', 'url'],
    ['localhost:8080/health', 'url'],
    ['127.0.0.1:3000', 'url'],
    ['{{base}}/orders', 'url'],
    ["curl -X POST https://api.example.com -d '{}'", 'curl'],
    ['create an order', 'search'],
    ['422', 'search'],
    ['items[0].sku', 'search'],
  ])('reads %j as %j', (typed, kind) => expect(startOf(typed)).toBe(kind))
})

describe('scheduleLine', () => {
  const ran = (name: string, at: string, bad: boolean) => ({ name, disabled: false, last: { at, status: bad ? 'failed' : 'passed', bad }, history: [{ run: name, status: bad ? 'failed' : 'passed', at }] })

  it('says nothing when nothing is scheduled', () => expect(scheduleLine({ schedules: [] })).toBeNull())

  it('counts them, names the next one, and says how the latest run went', () => {
    const got = scheduleLine({ runner: { upcoming: [{ name: 'nightly', at: '2026-12-10 03:00' }] }, schedules: [ran('nightly', '2026-12-09 03:00', true), ran('morning', '2026-12-09 08:00', false)] })

    expect(got).toMatchObject({ count: '2 schedules', next: 'next: nightly at 03:00', last: 'morning last passed', bad: false })
  })
})
