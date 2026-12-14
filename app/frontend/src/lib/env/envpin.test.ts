import { describe, expect, it } from 'vitest'
import { collectionOfAnyRow, envOnEntering, loadPins, pinCaution, savePins, withPin } from './envpin'

const store = (initial: string | null = null) => {
  let v = initial
  return { getItem: () => v, setItem: (_k: string, x: string) => void (v = x), read: () => v }
}

describe('pins', () => {
  it('are kept and read back, with anything that is not a name left out', () => {
    const s = store()
    savePins(s, { c1: 'staging', c2: 'prod' })

    expect(loadPins(s)).toEqual({ c1: 'staging', c2: 'prod' })
    expect(loadPins(store('{"c1":"a","c2":3,"":"x"}'))).toEqual({ c1: 'a' })
    expect(loadPins(store('not json'))).toEqual({})
    expect(loadPins(store('[1]'))).toEqual({})
  })

  it('are set and taken away without changing the object they came from', () => {
    const before = { c1: 'a' }

    const pinned = withPin(before, 'c2', 'b')
    const unpinned = withPin(pinned, 'c1', '')

    expect(before).toEqual({ c1: 'a' })
    expect(pinned).toEqual({ c1: 'a', c2: 'b' })
    expect(unpinned).toEqual({ c2: 'b' })
  })
})

describe('envOnEntering', () => {
  const envs = ['dev', 'staging', 'prod']

  it('is the pin of the collection that comes to the front', () => {
    expect(envOnEntering('c1', { c1: 'staging' }, {}, envs, 'dev')).toBe('staging')
  })

  it('is what was chosen for it this session, not the pin: a request is not put back on the pin', () => {
    // Before: the environment was one choice for the whole window, and had to be set again on every switch.
    expect(envOnEntering('c1', { c1: 'staging' }, { c1: 'dev' }, envs, 'prod')).toBe('dev')
  })

  it('is nothing when there is no pin, the environment is the one in use, or it no longer exists', () => {
    expect(envOnEntering('c2', { c1: 'staging' }, {}, envs, 'dev')).toBeUndefined()
    expect(envOnEntering('c1', { c1: 'staging' }, {}, envs, 'staging')).toBeUndefined()
    expect(envOnEntering('c1', { c1: 'gone' }, {}, envs, 'dev')).toBeUndefined()
  })

  it('can ask for no environment when that is what was chosen', () => {
    // "No environment" is a choice (the empty name), so it is not mistaken for no choice.
    expect(envOnEntering('c1', { c1: 'staging' }, { c1: '' }, envs, 'dev')).toBe('')
  })

  it('names the choice whatever is in use when nothing is given to compare with (the start of a run)', () => {
    expect(envOnEntering('c1', { c1: 'staging' }, {}, envs)).toBe('staging')
  })
})

describe('pinCaution', () => {
  it('speaks only for an environment that asks before changing data', () => {
    expect(pinCaution('prod', ['prod'], 'Shop')).toMatch(/Shop/)
    expect(pinCaution('dev', ['prod'], 'Shop')).toBe('')
  })
})

describe('collectionOfAnyRow', () => {
  it.each([
    ['c:C1', 'C1'],
    ['c:C1/requests/a/b', 'C1'],
    ['r:C1:R1', 'C1'],
    ['f:C1:F1', 'C1'],
    ['screen:home', ''],
    ['e:/x/y.yaml', ''],
  ])('reads %s as collection %j', (row, want) => {
    expect(collectionOfAnyRow(row)).toBe(want)
  })
})
