import { describe, expect, it } from 'vitest'
import { highlightLine } from './linehl'

// The run inspector's diff lines in colour: the text is the line, and only the pieces that matter carry a class.
describe('highlightLine', () => {
  const joined = (line: string) => highlightLine(line).map((p) => p.t).join('')

  it('Given a JSON line When read Then the key, the string and the number are told apart', () => {
    // Before: every line of the inspector's diff was one colour.
    expect(highlightLine('  "sku": "A-100",')).toEqual([{ t: '  ' }, { t: '"sku"', c: 'k' }, { t: ': ' }, { t: '"A-100"', c: 's' }, { t: ',' }])
    expect(highlightLine('"qty": 2,')).toEqual([{ t: '"qty"', c: 'k' }, { t: ': ' }, { t: '2', c: 'n' }, { t: ',' }])
  })

  it('Given true, false and null When read Then they are atoms', () => {
    expect(highlightLine('"paid": true')).toContainEqual({ t: 'true', c: 'a' })
    expect(highlightLine('"x": null')).toContainEqual({ t: 'null', c: 'a' })
  })

  it('Given the first line of a message When read Then it is bold as a whole', () => {
    expect(highlightLine('POST https://shop.example.test/orders')).toEqual([{ t: 'POST https://shop.example.test/orders', c: 'b' }])
    expect(highlightLine('HTTP 422 Unprocessable')).toEqual([{ t: 'HTTP 422 Unprocessable', c: 'b' }])
  })

  it('Given any line When the pieces are joined Then the line is whole again, so a copy is unchanged', () => {
    for (const line of ['', '{', '  "a": [1, 2.5, -3e2],', '  "s": "quote \\" inside": 1', 'plain words true here']) expect(joined(line)).toBe(line)
  })
})
