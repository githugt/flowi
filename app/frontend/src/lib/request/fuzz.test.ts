import { describe, expect, it } from 'vitest'
import { addedRow, fuzzCount, fuzzHeadline, fuzzTone, placesKey, placesOf, rowsFrom, sendSummary, statusCount, valueLines, withLine, type PlaceRow, againText } from './fuzz'

// Before: bad inputs could only be tried by building a flow with a fuzz step around the request.
describe('the Fuzz tab', () => {
  it('Given a typed count Then it is kept to what the step takes', () => {
    expect(fuzzCount('50')).toBe(50)
    expect(fuzzCount('')).toBe(20)
    expect(fuzzCount('abc')).toBe(20)
    expect(fuzzCount('0')).toBe(20)
    expect(fuzzCount('-3')).toBe(20)
    expect(fuzzCount('9999')).toBe(200)
    expect(fuzzCount('7.9')).toBe(7)
  })
  it('Given a result Then the headline says what happened', () => {
    expect(fuzzHeadline({ cases: 20, failed: 0, problem: '' })).toBe('All 20 bad bodies were handled.')
    expect(fuzzHeadline({ cases: 20, failed: 3, problem: '' })).toBe('3 of 20 bad bodies broke it.')
    expect(fuzzHeadline({ cases: 0, failed: 0, problem: 'the request has no JSON body' })).toBe('the request has no JSON body')
    expect(fuzzHeadline({ cases: 0, failed: 0, problem: '' })).toBe('Nothing was sent.')
  })
  it('Given a result Then the tone is green, red or none', () => {
    expect(fuzzTone({ cases: 20, failed: 0, problem: '' })).toBe('ok')
    expect(fuzzTone({ cases: 20, failed: 1, problem: '' })).toBe('fail')
    expect(fuzzTone({ cases: 0, failed: 0, problem: 'x' })).toBe('')
  })
  it('Given a status count Then no answer is said in words', () => {
    expect(statusCount({ status: '400', count: 18 })).toBe('400 × 18')
    expect(statusCount({ status: '0', count: 2 })).toBe('no answer × 2')
  })
})

const row = (path: string, over: Partial<PlaceRow> = {}): PlaceRow => ({ path, kind: 'text', tries: 9, on: true, values: '', only: false, open: false, ...over })

// Before: the tab asked only "how many bad bodies", and nothing said where they went, what they were, or whether the
// number was for each field or in all.
describe('the places of the body', () => {
  it('Given rows Then a place turned off is skipped, one with values carries them, and the rest say nothing', () => {
    const places = placesOf([row('a', { on: false }), row('b', { values: '-1\n\n"7"\n' , only: true }), row('c')])
    expect(places).toEqual([
      { path: 'a', values: [], only: false, skip: true },
      { path: 'b', values: ['-1', '"7"'], only: true, skip: false },
    ])
  })
  it('Given values typed with blank lines Then only the lines with something in them are values', () => {
    expect(valueLines('a\r\n\n  \nb ')).toEqual(['a', 'b '])
  })
  it('Given a new plan Then what was chosen for a path stays, and an added place the body lacks is kept', () => {
    const before = [row('a', { on: false, values: 'x' }), addedRow('extra.flag'), row('gone')]
    const rows = rowsFrom({ fields: [{ path: 'a', kind: 'text', tries: 8 }, { path: 'b', kind: 'number', tries: 5 }] }, before)
    expect(rows.map((r) => r.path)).toEqual(['a', 'b', 'extra.flag'])
    expect(rows[0]).toMatchObject({ on: false, values: 'x', tries: 8 })
    expect(rows[1]).toMatchObject({ on: true, kind: 'number' })
    expect(rows[2].kind).toBe('')
  })
  it('Given the same places Then the key is the same, and it changes with them', () => {
    const a = placesOf([row('a', { values: '1' })])
    expect(placesKey(a)).toBe(placesKey(placesOf([row('a', { values: '1' })])))
    expect(placesKey(a)).not.toBe(placesKey(placesOf([row('a', { values: '2' })])))
  })
  it('Given a template or example Then it is added as a line of the box', () => {
    expect(withLine('', '${nul}')).toBe('${nul}')
    expect(withLine('1\n\n', 'null')).toBe('1\nnull')
  })
})

describe('what a send would do', () => {
  const cases = (paths: string[]) => paths.map((path, i) => ({ name: `${path}: ${i}`, path, what: 'w', shown: 's', mine: false }))
  it('Given a count below the plan Then it says the count is the total and how many places it reaches', () => {
    const plan = { planned: 40, problem: '', cases: cases(['a', 'b', 'c', 'a', 'b', 'c', 'a']) }
    expect(sendSummary(plan, 3)).toBe('Sends the first 3 bad bodies of 40, which reach 3 places. The rest are not sent.')
    expect(sendSummary({ ...plan, cases: cases(['a', 'b', 'a', 'b']) }, 2)).toBe('Sends the first 2 bad bodies of 40, which reach 2 places. The rest are not sent.')
  })
  it('Given a count that reaches only some places Then both numbers are said', () => {
    const plan = { planned: 40, problem: '', cases: cases(['a', 'b', 'c', 'd']) }
    expect(sendSummary(plan, 2)).toBe('Sends the first 2 bad bodies of 40, which reach 2 of 4 places. The rest are not sent.')
  })
  it('Given a count at or past the plan Then it sends all', () => {
    expect(sendSummary({ planned: 2, problem: '', cases: cases(['a', 'a']) }, 20)).toBe('Sends all 2 bad bodies, one place.')
  })
  it('Given no plan Then it says what is wrong or stays quiet', () => {
    expect(sendSummary({ planned: 0, problem: '', cases: [] }, 20)).toBe('Nothing to send: every place is left out.')
    expect(sendSummary({ planned: 0, problem: 'no JSON body', cases: [] }, 20)).toBe('')
  })
})

// Before: a failure could not be tried again on its own, so there was nothing to say about it.
describe('againText', () => {
  it('says whether the one bad body still breaks it', () => {
    const failed = { cases: 1, failed: 1, problem: '', failures: [{ case: 'email: null', status: 500, why: 'the server failed (500)', body: '', response: '', report: '' }] }
    expect(againText(failed)).toBe('It still breaks: the server failed (500).')
    expect(againText({ cases: 1, failed: 0, problem: '', failures: [] })).toBe('It is handled now.')
    expect(againText({ cases: 0, failed: 0, problem: 'no longer planned', failures: [] })).toBe('no longer planned')
  })
})
