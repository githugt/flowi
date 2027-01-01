import { describe, expect, it } from 'vitest'
import { countText, oneLine, progressPercent, progressText, recordedText, recordingSummary, reportText, resultText, resultTone, timeText, wholeNumber } from './capture'

describe('the words of a recording', () => {
  // Before: n/a. A live feed could not be recorded, so there were no words for it.
  it('Given a running recording Then the count and the time are said against their limits', () => {
    expect(countText({ count: 37, max: 100 })).toBe('37 of 100 messages')
    expect(countText({ count: 1, max: 1 })).toBe('1 of 1 message')
    expect(timeText({ elapsed: 12, forSeconds: 30 })).toBe('12 s of 30 s')
    expect(timeText({ elapsed: 12, forSeconds: 0 })).toBe('12 s')
  })

  it('Given a finished recording Then it says how many and why it stopped', () => {
    expect(recordedText({ count: 100, stoppedText: 'stopped at the count' })).toBe('Recorded 100 messages (stopped at the count)')
    expect(recordedText({ count: 1, stoppedText: '' })).toBe('Recorded 1 message')
  })

  it('Given edits Then the summary counts them beside the file', () => {
    expect(recordingSummary({ file: 'captures/orders.csv', count: 3, edited: 1, added: 2 })).toBe('captures/orders.csv · 3 messages · 1 edited · 2 added')
    expect(recordingSummary({ file: '', count: 3, edited: 0, added: 0 })).toBe('3 messages')
  })

  it('Given typed text Then a whole number is read and anything else gives the fallback', () => {
    expect(wholeNumber(' 50 ', 100)).toBe(50)
    expect(wholeNumber('0', 30)).toBe(0)
    expect(['', 'abc', '-3', '2.5'].map((t) => wholeNumber(t, 7))).toEqual([7, 7, 7, 7])
  })

  it('Given a line of a send Then the result column says what happened and in what tone', () => {
    expect(resultText({ result: 'would', why: '' })).toBe('would send')
    expect(resultText({ result: 'skipped', why: 'holds a masked secret' })).toBe('skipped: holds a masked secret')
    expect(resultText({ result: 'invalid', why: 'not valid JSON' })).toBe('skipped: not valid JSON')
    expect(resultText({ result: 'failed', why: 'refused' })).toBe('failed: refused')
    expect(resultText({ result: 'not', why: '' })).toBe('not sent')
    expect([resultTone({ result: 'failed' }), resultTone({ result: 'skipped' }), resultTone({ result: 'invalid' }), resultTone({ result: 'sent' })]).toEqual(['fail', 'warn', 'warn', 'plain'])
  })

  it('Given a send or a dry run Then one sentence says how many went, were skipped and failed', () => {
    expect(reportText({ dry: false, to: 'Orders sink', sent: 99, skipped: 1, invalid: 0, failed: 0, left: 0 })).toBe('Sent 99 of 100 to Orders sink. 1 skipped (holds a masked secret), 0 failed.')
    expect(reportText({ dry: true, to: 'Orders sink', sent: 2, skipped: 0, invalid: 0, failed: 0, left: 0 })).toBe('2 of 2 messages would be sent to Orders sink. 0 failed.')
    expect(reportText({ dry: false, to: 'X', sent: 1, skipped: 0, invalid: 0, failed: 0, left: 2 })).toBe('Sent 1 of 3 to X. 0 failed, 2 not reached.')
  })

  it('Given messages not valid for the destination Then the sentence counts them apart from the secrets', () => {
    // Before: a dry run could not say that a message was not valid for the destination.
    expect(reportText({ dry: true, to: 'JSON sink', sent: 1, skipped: 0, invalid: 2, failed: 0, left: 0 })).toBe('1 of 3 messages would be sent to JSON sink. 2 skipped (not valid for the destination), 0 failed.')
  })

  it('Given a send under way Then the progress says how many were sent, or checked for a dry run, and how far', () => {
    // Before: a real send had no progress, only Stop.
    expect(progressText({ busy: 'sending', sentDone: 12, sentOf: 40 })).toBe('Sent 12 of 40')
    expect(progressText({ busy: 'checking', sentDone: 3, sentOf: 4 })).toBe('Checked 3 of 4')
    expect(progressText({ busy: 'sending', sentDone: 0, sentOf: 0 })).toBe('')
    expect([progressPercent({ sentDone: 12, sentOf: 40 }), progressPercent({ sentDone: 0, sentOf: 0 })]).toEqual([30, 0])
  })

  it('Given a message over several lines Then the list shows it on one', () => {
    expect(oneLine('{\n  "id": 1,\n  "ok": true\n}')).toBe('{ "id": 1, "ok": true }')
  })
})
