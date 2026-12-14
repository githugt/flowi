import { describe, expect, it } from 'vitest'
import { splitCodes } from './errorcode'

describe('splitCodes', () => {
  it.each([
    { name: 'one code', text: 'FLW-WRITE-002: cannot move (pick another path)', body: 'cannot move (pick another path)', codes: ['FLW-WRITE-002'] },
    { name: 'a message without one', text: 'Could not start: disk full', body: 'Could not start: disk full', codes: [] },
    { name: 'a line per diagnostic', text: 'FLW-A-001: one\nFLW-B-002: two', body: 'one\ntwo', codes: ['FLW-A-001', 'FLW-B-002'] },
    { name: 'the same code twice', text: 'FLW-A-001: one\nFLW-A-001: again', body: 'one\nagain', codes: ['FLW-A-001'] },
    { name: 'a code in the middle of a line', text: 'see FLW-A-001: here', body: 'see FLW-A-001: here', codes: [] },
    // Before: Go put the code first; it now ends the line, and the toast must still take it off.
    { name: 'a trailing code', text: 'cannot move (pick another path) [FLW-WRITE-002]', body: 'cannot move (pick another path)', codes: ['FLW-WRITE-002'] },
    { name: 'a trailing code per line', text: 'one [FLW-A-001]\ntwo [FLW-B-002]', body: 'one\ntwo', codes: ['FLW-A-001', 'FLW-B-002'] },
    { name: 'a code with words', text: 'nothing to keep [FLW-RUN-EXTRACT-EMPTY]', body: 'nothing to keep', codes: ['FLW-RUN-EXTRACT-EMPTY'] },
    { name: 'brackets in the middle', text: 'list [FLW-A-001] here', body: 'list [FLW-A-001] here', codes: [] },
  ])('should split $name', ({ text, body, codes }) => {
    const got = splitCodes(text)

    expect(got).toEqual({ body, codes })
  })
})
