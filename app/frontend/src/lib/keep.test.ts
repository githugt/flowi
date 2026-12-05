import { describe, expect, it } from 'vitest'
import { extractKeeps, scopeLabel, setKeeps } from './keep'

describe('keep choices', () => {
  it('offers an extract row every place, narrowest first, starting with this send only', () => {
    expect(extractKeeps.map((c) => c.value)).toEqual(['', 'request', 'collection', 'global'])
  })

  it('leaves out the request for a set step, which has none', () => {
    expect(setKeeps.map((c) => c.value)).toEqual(['', 'collection', 'global'])
  })

  it('names a scope for the list, and an unknown one as it is', () => {
    expect(scopeLabel('request')).toBe('this request')
    expect(scopeLabel('collection')).toBe('collection')
    expect(scopeLabel('elsewhere')).toBe('elsewhere')
  })
})
