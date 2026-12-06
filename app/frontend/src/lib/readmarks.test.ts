import { describe, expect, it } from 'vitest'
import { readsBelow, readsByPath, readTitle, type BodyRead } from './readmarks'

const read = (path: string, kind: string, by: string): BodyRead => ({ path, kind, by })

describe('readsByPath', () => {
  it('keys each reader by the path the tree gives the row', () => {
    const got = readsByPath([read("$['items'][0]['sku']", 'extract', 'sku'), read("$['items'][0]['sku']", 'check', 'body.items[0].sku != empty'), read("$['x-id']", 'outcome', 'seen')])

    expect([...got.keys()]).toEqual(['$.items[0].sku', "$['x-id']"])
    expect(got.get('$.items[0].sku')?.map((r) => r.kind)).toEqual(['extract', 'check'])
  })

  it('leaves out a path it cannot read', () => {
    expect(readsByPath([read('items.sku', 'extract', 'a'), read('', 'check', 'b')]).size).toBe(0)
  })
})

describe('readsBelow', () => {
  it('counts the read values inside each branch, the branch itself not counted', () => {
    const below = readsBelow(readsByPath([read("$['a']['b']", 'check', 'x'), read("$['a']['c']", 'check', 'y')]))

    expect(below.get('$')).toBe(2)
    expect(below.get('$.a')).toBe(2)
    expect(below.get('$.a.b')).toBeUndefined()
  })
})

describe('readTitle', () => {
  it('names what reads the value, once each', () => {
    expect(readTitle([read('', 'extract', 'token'), read('', 'check', 'status == 200'), read('', 'outcome', 'expired'), read('', 'extract', 'token')])).toBe(
      'extracted into token · checked by status == 200 · decides the outcome expired',
    )
  })
})
