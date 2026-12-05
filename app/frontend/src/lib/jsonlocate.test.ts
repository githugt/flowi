import { describe, expect, it } from 'vitest'
import { locateJsonPath, numberLiteralAt, replaceNumberAt } from './jsonlocate'

const order = '{\n  "customer_id": "cus_9999",\n  "items": [\n    { "sku": "MUG-01", "qty": 0 },\n    { "sku": "TEA-02", "qty": 3 }\n  ]\n}'

describe('locateJsonPath', () => {
  it.each([
    ['a top-level key', ['customer_id'], 2],
    ['an object inside an array', ['items', '0'], 4],
    ['a key inside an array element', ['items', '0', 'qty'], 4],
    ['the second element', ['items', '1', 'qty'], 5],
    ['a key whose value is an array', ['items'], 3],
  ])('finds %s on its line', (_, path, line) => {
    expect(locateJsonPath(order, path)?.line).toBe(line)
  })

  it('gives the span of the value, so it can be replaced', () => {
    const at = locateJsonPath(order, ['items', '0', 'qty'])!

    expect(order.slice(at.from, at.to)).toBe('0')
  })

  it.each([
    ['a key that is not there', ['nope']],
    ['an index past the end', ['items', '2']],
    ['a key looked for inside a string', ['customer_id', 'x']],
    ['no path at all', []],
  ])('finds nothing for %s', (_, path) => {
    expect(locateJsonPath(order, path)).toBeNull()
  })

  it('reads a body whose value is a {{template}}', () => {
    const text = '{\n  "qty": {{count}},\n  "note": "{{x}}",\n  "tag": "a"\n}'

    const at = locateJsonPath(text, ['tag'])!

    expect(at.line).toBe(4)
    expect(text.slice(at.from, at.to)).toBe('"a"')
    expect(text.slice(locateJsonPath(text, ['qty'])!.from, locateJsonPath(text, ['qty'])!.to)).toBe('{{count}}')
  })

  it('is not fooled by braces, quotes and commas inside strings', () => {
    const text = '{"a": "x}, \\"y\\": [", "b": 7}'

    const at = locateJsonPath(text, ['b'])!

    expect(text.slice(at.from, at.to)).toBe('7')
  })

  it('counts lines in CRLF text and finds a key after escapes in an earlier key', () => {
    const text = '{\r\n  "a\\"b": 1,\r\n  "c": 2\r\n}'

    expect(locateJsonPath(text, ['c'])?.line).toBe(3)
    expect(locateJsonPath(text, ['a"b'])?.line).toBe(2)
  })

  it('takes the first of a repeated key, as a person reading down would', () => {
    expect(locateJsonPath('{"a": 1,\n"a": 2}', ['a'])?.line).toBe(1)
  })

  it.each([
    ['text that is not JSON', 'hello'],
    ['an empty text', ''],
    ['an object that never closes', '{"a": [1, 2'],
    ['a key with no colon', '{"a" 1}'],
    ['a string that never closes', '{"a": "x}'],
    ['an unclosed template', '{"a": {{x}'],
    ['a scalar at the top', '42'],
  ])('gives up quietly on %s', (_, text) => {
    expect(locateJsonPath(text, ['a'])).toBeNull()
  })

  it('finds a field in an object that is typed on one line', () => {
    expect(locateJsonPath('{ "range": "last_90_days", "format": "csv" }', ['format'])?.line).toBe(1)
  })
})

describe('replaceNumberAt', () => {
  it('replaces only the number, keeping the text around it exactly', () => {
    const got = replaceNumberAt(order, ['items', '0', 'qty'], '1')

    expect(got).toBe(order.replace('"qty": 0', '"qty": 1'))
  })

  it.each([
    ['a string value', ['customer_id'], '1'],
    ['an object', ['items', '0'], '1'],
    ['a template', ['qty'], '1'],
    ['a field that is not there', ['nope'], '1'],
    ['a replacement that is not a number', ['items', '0', 'qty'], 'one'],
  ])('refuses %s', (_, path, value) => {
    const text = '{\n  "qty": {{n}},\n' + order.slice(2)

    expect(replaceNumberAt(text, path, value)).toBeNull()
  })

  it('reads negative, decimal and exponent literals as numbers', () => {
    const text = '{"a": -1.5, "b": 2e3, "c": 007}'

    expect(numberLiteralAt(text, ['a'])).not.toBeNull()
    expect(numberLiteralAt(text, ['b'])).not.toBeNull()
    expect(numberLiteralAt(text, ['c'])).toBeNull()
  })
})
