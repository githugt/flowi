import { describe, expect, it } from 'vitest'
import { plan, startingChoices, type Place } from './plan'

const places: Place[] = [
  { environment: 'local', colour: '', state: 'empty' },
  { environment: 'staging', colour: '', state: 'stored' },
  { environment: 'prod', colour: '', state: 'absent' },
  { environment: 'ci', colour: '', state: 'provider' },
]

describe('the secret picker', () => {
  // Before: n/a. A value must never reach an environment nobody picked.
  it('starts by giving a typed value to the environment in use only, and nothing when nothing was typed', () => {
    expect(startingChoices(places, 'staging', true)).toEqual({ local: 'skip', staging: 'same', prod: 'skip', ci: 'skip' })
    expect(Object.values(startingChoices(places, 'staging', false))).toEqual(['skip', 'skip', 'skip', 'skip'])
  })

  it('stores the shared value or an environment’s own, and says what is replaced and what is left without one', () => {
    const got = plan(places, { local: 'own', staging: 'same', ci: 'same' }, 'fake-shared', { local: 'fake-local' }, 'staging')

    expect(got.values).toEqual([{ environment: 'local', value: 'fake-local' }, { environment: 'staging', value: 'fake-shared' }])
    expect(got.problem).toBe('')
    expect(got.warnings).toEqual([
      'Replaces the value already stored in staging. The old one cannot be recovered.',
      'Not saved in prod: a send there stops and says the value is missing.',
    ])
  })

  it('warns that the environment in use will have no value, and asks for a value that is missing', () => {
    expect(plan(places, {}, '', {}, 'local').warnings[0]).toBe('local, the environment in use, will have no value: a send with it stops and says so.')
    expect(plan(places, { prod: 'own' }, '', {}, 'prod').problem).toBe('Type the value for prod.')
    expect(plan(places, { prod: 'same' }, '', {}, 'prod').problem).toBe('Type the value.')
  })
})
