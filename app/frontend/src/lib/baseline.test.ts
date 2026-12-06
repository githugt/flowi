import { describe, expect, it } from 'vitest'
import { baselineChoices, baselineName, isAnswered, isBaselineCode, labelCode, labelTime, pickBaseline, type ExchangeRef } from './baseline'

// Sends of one request, newest first, labelled the way the picker shows them.
const sends = (...codes: (string | number)[]): ExchangeRef[] =>
  codes.map((code, i) => ({ id: codes.length - i, label: `10:00:${String(59 - i).padStart(2, '0')} · ${code} · 120 ms · 1.2 KB`, current: i === 0 }))

describe('labelCode', () => {
  it('reads the status code the picker label carries', () => {
    expect(labelCode('14:02:11 · 200 · 340 ms · 1.2 KB')).toBe(200)
    expect(labelCode('14:02:11 · 503')).toBe(503)
  })

  it('says nothing for a label with no code', () => {
    expect(labelCode('14:02:11 · error')).toBeNull()
    expect(labelCode('14:02:11 · connected · 3 messages')).toBeNull()
    expect(labelCode('')).toBeNull()
  })
})

describe('labelTime', () => {
  it('is what the label starts with', () => expect(labelTime('14:02:11 · 200 · 340 ms')).toBe('14:02:11'))
})

describe('isBaselineCode', () => {
  it('accepts an answer below 400 and refuses an error or no answer', () => {
    expect([200, 201, 204, 301, '304'].map(isBaselineCode)).toEqual([true, true, true, true, true])
    expect([400, 404, 500, '503', 0, null, undefined, 'error'].map(isBaselineCode)).toEqual([false, false, false, false, false, false, false, false])
  })
})

describe('isAnswered', () => {
  it('is true for a send that got a response, whatever its code', () => {
    expect([isAnswered('14:02:11 · 200 · 340 ms'), isAnswered('14:02:11 · 503'), isAnswered('14:02:11 · connected · 3 messages')]).toEqual([true, true, true])
  })

  it('is false for a send that was cancelled or had no reply', () => {
    // Before: a cancelled send would have counted as arrived: the status popped and its time was taken for how long the request takes.
    expect([isAnswered('14:02:11 · cancelled'), isAnswered('14:02:11 · error'), isAnswered('14:02:11 · aborted'), isAnswered('14:02:11')]).toEqual([false, false, false, false])
  })
})

describe('pickBaseline', () => {
  it('has nothing to compare the first send with', () => {
    expect(pickBaseline(sends(200))).toBeNull()
    expect(pickBaseline([])).toBeNull()
  })

  it('takes the send right before when it was good', () => {
    const picked = pickBaseline(sends(200, 200))

    expect(picked).toEqual({ id: 1, at: '10:00:58' })
  })

  it('passes over an error in the middle, so the next good response is compared with the last good one', () => {
    // Before: Compare with previous took the 500, and the next good reply was "compared" with an error body.
    const picked = pickBaseline(sends(200, 500, 200))

    expect(picked).toEqual({ id: 1, at: '10:00:57' })
  })

  it('passes over several errors in a row', () => {
    expect(pickBaseline(sends(200, 502, 503, 404, 201))?.id).toBe(1)
  })

  it('has no baseline when every earlier send was an error', () => {
    expect(pickBaseline(sends(200, 500, 500))).toBeNull()
  })

  it('works from the response that is shown, not from the newest', () => {
    // The picker shows an older send: it is marked against the good send before that one.
    const list = sends(200, 500, 200, 200).map((e, i) => ({ ...e, current: i === 2 }))

    expect(pickBaseline(list)).toEqual({ id: 1, at: '10:00:56' })
  })

  it('starts from the first send when none says it is the one shown', () => {
    const list = sends(200, 200).map((e) => ({ ...e, current: false }))

    expect(pickBaseline(list)?.id).toBe(1)
  })
})

describe('a baseline the person picked', () => {
  it('is used instead of the nearest good send, even an error or a send of another version', () => {
    // Before: the baseline was always the nearest good send of the same version, whatever the person wanted to compare with.
    const list = sends(200, 200, 500, 200).map((e, i) => ({ ...e, version: i === 3 ? '1' : '2' }))

    const picked = pickBaseline(list, list[2].id)

    expect(picked).toMatchObject({ id: list[2].id, picked: true })
    expect(pickBaseline(list, list[3].id)).toMatchObject({ id: list[3].id, version: '1', picked: true })
  })

  it('stays the baseline while newer responses come in', () => {
    const before = sends(200, 200, 200)
    const pickedId = before[2].id
    const after = [{ id: 9, label: '10:01:00 · 200 · 1 ms', current: true }, ...before.map((e) => ({ ...e, current: false }))]

    expect(pickBaseline(after, pickedId)?.id).toBe(pickedId)
  })

  it('is dropped when it is not older than what is shown, or no longer listed', () => {
    const list = sends(200, 200, 200)
    const olderShown = list.map((e, i) => ({ ...e, current: i === 2 }))

    expect(pickBaseline(olderShown, list[0].id)).toBeNull()
    expect(pickBaseline(list, 4242)).toMatchObject({ id: list[1].id })
    expect(pickBaseline(list, list[0].id)).toMatchObject({ id: list[1].id }) // the shown one itself
  })

  it('is not a send that was cancelled or got no reply', () => {
    const list = [...sends(200, 200)]
    list.splice(1, 0, { id: 7, label: '10:00:30 · cancelled', current: false })

    expect(pickBaseline(list, 7)).toMatchObject({ id: list[2].id })
    expect(pickBaseline(list, 7)?.picked).toBeUndefined()
  })
})

describe('baselineChoices', () => {
  it('lists the answered sends older than the shown one', () => {
    const list = [...sends(200, 500, 200)]
    list.splice(2, 0, { id: 8, label: '10:00:30 · cancelled', current: false })

    expect(baselineChoices(list).map((e) => e.id)).toEqual([list[1].id, list[3].id])
    expect(baselineChoices(list.map((e, i) => ({ ...e, current: i === 1 }))).map((e) => e.id)).toEqual([list[3].id])
  })
})

describe('baselineName', () => {
  it('adds the version only when the baseline is another one than the shown response', () => {
    expect(baselineName({ id: 1, at: '14:02:11', version: '1' }, '2')).toBe('14:02:11 · v1')
    expect(baselineName({ id: 1, at: '14:02:11', version: '2' }, '2')).toBe('14:02:11')
    expect(baselineName({ id: 1, at: '14:02:11' }, '2')).toBe('14:02:11')
  })
})
