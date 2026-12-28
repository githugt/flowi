import { describe, expect, it } from 'vitest'
import { credentialVariable, fieldFixedBody, fieldMarks, headerRowsWith, markedWords, msUntil, pinLines, secondsLeft, settingRowsWith, whereWords } from './whyfailed'
import type { Diagnosis, DiagnosisField, DiagnosisFix, KV } from '$lib/app/types'

const body = '{\n  "customer_id": "cus_9999",\n  "items": [\n    { "sku": "MUG-01", "qty": 0 }\n  ]\n}'

const field = (over: Partial<DiagnosisField>): DiagnosisField => ({ field: 'x', message: 'bad', where: 'body', path: ['x'], ...over }) as DiagnosisField
const diagnosis = (fields: DiagnosisField[], kind: Diagnosis['kind'] = 'validation'): Diagnosis => ({ kind, tone: 'bad', title: 't', sub: '', evidence: [], fields, fixes: [], reason: ['t'] })

describe('pinLines', () => {
  it('gives each body field its line, and null for what the editor cannot show', () => {
    const d = diagnosis([
      field({ path: ['items', '0', 'qty'], message: 'must be at least 1' }),
      field({ path: ['customer_id'] }),
      field({ path: ['page'], where: 'query' }),
      field({ path: ['gone'] }),
      field({ path: [] }),
    ])

    expect(pinLines(d, body)).toEqual([4, 2, null, null, null])
  })

  it('has none for no diagnosis', () => {
    expect(pinLines(undefined, body)).toEqual([])
  })
})

describe('fieldMarks', () => {
  it('marks only the fields that were found, each keeping its place in the card', () => {
    const d = diagnosis([field({ path: ['gone'] }), field({ path: ['customer_id'], message: 'no such customer' })])

    expect(fieldMarks(d, body)).toEqual([{ line: 2, text: 'no such customer', index: 1 }])
  })

  it('marks nothing for a failure that is not about fields', () => {
    expect(fieldMarks(diagnosis([field({ path: ['customer_id'] })], 'auth'), body)).toEqual([])
  })

  it('marks nothing when the body is not JSON the editor can follow', () => {
    expect(fieldMarks(diagnosis([field({ path: ['customer_id'] })]), 'customer_id=1')).toEqual([])
  })
})

describe('fieldMarks and the fix', () => {
  const fix = { kind: 'set-value' as const, label: 'Set to 1 and send', value: '1' } as DiagnosisFix

  it('carries the fix label on the mark of a field the editor can fix', () => {
    // Before: the mark was a pill with the message, and the fix was only in the card beside the editor.
    const marks = fieldMarks(diagnosis([field({ path: ['items', '0', 'qty'], message: 'must be at least 1', fix })]), body)

    expect(marks).toEqual([{ line: 4, text: 'must be at least 1', index: 0, fix: 'Set to 1 and send' }])
  })

  it('carries no fix when the number is a {{template}} the editor cannot set', () => {
    const marks = fieldMarks(diagnosis([field({ path: ['items', '0', 'qty'], fix })]), body.replace('"qty": 0', '"qty": {{n}}'))

    expect(marks.every((m) => m.fix === undefined)).toBe(true)
  })
})

describe('markedWords', () => {
  // Before: the card said the server rejected a field and left the person to find it in the body.
  it('says where one mark is', () => {
    expect(markedWords([4, null])).toBe('It is marked on line 4 of your body.')
  })
  it('lists several, and says nothing when none is in the body', () => {
    expect(markedWords([2, 7])).toBe('They are marked on lines 2 and 7 of your body.')
    expect(markedWords([2, 5, 9])).toBe('They are marked on lines 2, 5 and 9 of your body.')
    expect(markedWords([null])).toBe('')
  })
})

describe('fieldFixedBody', () => {
  const fix = { kind: 'set-value' as const, label: 'Set to 1', value: '1' } as DiagnosisFix

  it('sets the number and keeps the rest of the text', () => {
    const f = field({ path: ['items', '0', 'qty'], fix })

    expect(fieldFixedBody(f, body)).toBe(body.replace('"qty": 0', '"qty": 1'))
  })

  it('declines when the editor holds a template there, which is not the number the server saw', () => {
    const f = field({ path: ['items', '0', 'qty'], fix })

    expect(fieldFixedBody(f, body.replace('"qty": 0', '"qty": {{n}}'))).toBeNull()
  })

  it('declines for a field with no fix', () => {
    expect(fieldFixedBody(field({ path: ['customer_id'] }), body)).toBeNull()
  })
})

describe('headerRowsWith', () => {
  const kv = (Key: string, Value: string, Disabled?: boolean): KV => ({ Key, Value, Description: '', Disabled: Disabled ?? false })

  it('changes the row of that name whatever its case, and switches it on', () => {
    const got = headerRowsWith([kv('Accept', 'x'), kv('content-type', 'text/plain', true)], 'Content-Type', 'application/json')

    expect(got).toEqual([kv('Accept', 'x', false), { Key: 'content-type', Value: 'application/json', Description: '', Disabled: false }])
  })

  it('adds the header when the request has none, also from no rows at all', () => {
    expect(headerRowsWith(null, 'Content-Type', 'application/json')).toEqual([{ Key: 'Content-Type', Value: 'application/json', Description: '', Disabled: false }])
  })

  it('does not change the rows it was given', () => {
    const rows = [kv('content-type', 'text/plain')]

    headerRowsWith(rows, 'Content-Type', 'application/json')

    expect(rows[0].Value).toBe('text/plain')
  })
})

describe('settingRowsWith', () => {
  it('replaces or adds the setting and leaves the others', () => {
    expect(settingRowsWith([{ key: 'timeout', raw: '30s' }, { key: 'x', raw: '1' }], 'timeout', '120s')).toEqual([{ key: 'timeout', raw: '120s' }, { key: 'x', raw: '1' }])
    expect(settingRowsWith([{ key: 'x', raw: '1' }], 'timeout', '60s')).toEqual([{ key: 'x', raw: '1' }, { key: 'timeout', raw: '60s' }])
  })
})

describe('the wait', () => {
  const now = Date.parse('2026-12-03T12:36:00Z')

  it('counts down to the moment and stops at zero', () => {
    expect(msUntil('2026-12-03T12:36:06Z', now)).toBe(6000)
    expect(msUntil('2026-12-03T12:35:00Z', now)).toBe(0)
  })

  it('reads a missing or broken time as no wait', () => {
    expect(msUntil(undefined, now)).toBe(0)
    expect(msUntil('soon', now)).toBe(0)
  })

  it('rounds up, so it never says 0 while there is time left', () => {
    expect(secondsLeft(1)).toBe(1)
    expect(secondsLeft(6000)).toBe(6)
    expect(secondsLeft(0)).toBe(0)
  })
})

describe('credentialVariable', () => {
  const h = (Key: string, Value: string, Disabled = false): KV => ({ Key, Value, Description: '', Disabled: Disabled ?? false })

  it.each([
    ['a bearer token from a variable', [h('Authorization', 'Bearer {{token}}')], undefined, 'token'],
    ['the header in any case', [h('authorization', 'Bearer {{ access }}')], undefined, 'access'],
    ['a bearer value of the Auth tab', [], { kind: 'bearer', value: '{{jwt}}' }, 'jwt'],
    ['a secret, which no request returns', [h('Authorization', 'Bearer {{secret.api}}')], undefined, ''],
    ['an environment value', [h('Authorization', 'Bearer {{env.token}}')], undefined, ''],
    ['an expression, not a plain name', [h('Authorization', 'Bearer {{ base64(user) }}')], undefined, ''],
    ['a token typed in', [h('Authorization', 'Bearer abc')], undefined, ''],
    ['a header that is switched off', [h('Authorization', 'Bearer {{token}}', true)], undefined, ''],
    ['no headers', null, undefined, ''],
  ])('finds %s', (_, headers, auth, want) => {
    expect(credentialVariable(headers as KV[] | null, auth)).toBe(want)
  })
})

describe('whereWords', () => {
  it('says where a field the body editor cannot show lives', () => {
    expect(whereWords(field({ where: 'query' }))).toBe('in the query')
    expect(whereWords(field({ where: 'body' }))).toBe('in the body')
  })
})
