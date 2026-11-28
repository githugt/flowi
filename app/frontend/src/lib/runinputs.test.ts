import { describe, expect, it } from 'vitest'
import { inputsToSend, lastInputs, missingInputs, rememberedFor, rememberInputs, requiredKeys } from './runinputs'

describe('inputsToSend', () => {
  it('leaves out a blank box so the default applies', () => {
    expect(inputsToSend({ a: 'x', b: '' }, [])).toEqual({ a: 'x' })
  })
  it('sends an input marked empty as the empty text', () => {
    // Before: the empty box was dropped, so "empty email" could not be sent.
    expect(inputsToSend({ email: '', name: 'Ann' }, ['email'])).toEqual({ name: 'Ann', email: '' })
  })
  it('lets the empty mark win over typed text', () => {
    expect(inputsToSend({ email: 'a@b' }, ['email'])).toEqual({ email: '' })
  })
})

describe('lastInputs', () => {
  it('gives the values of the last run of that flow, for the inputs it still has', () => {
    rememberInputs('f:signup', { email: 'a@b', old: 'x' }, ['name', 'gone'])

    // Before: the dialog started blank each time.
    expect(lastInputs('f:signup', ['email', 'name'])).toEqual({ values: { email: 'a@b' }, empty: ['name'] })
  })
  it('gives nothing for a flow that has not run', () => {
    expect(lastInputs('f:never', ['a'])).toEqual({ values: {}, empty: [] })
  })
  it('keeps a copy, so editing the dialog does not change what was remembered', () => {
    const v = { a: '1' }
    rememberInputs('f:copy', v, [])
    v.a = '2'

    expect(lastInputs('f:copy', ['a']).values.a).toBe('1')
  })
})

describe('requiredKeys', () => {
  it('names the inputs that have no default', () => {
    expect(requiredKeys([{ key: 'email', value: '' }, { key: 'plan', value: 'free' }])).toEqual(['email'])
  })
})

describe('missingInputs', () => {
  it('lists a required input that is blank and not marked empty', () => {
    // Before: a blank required input was dropped and the run refused with a small red line beside the button.
    expect(missingInputs(['a', 'b', 'c'], { a: 'x', b: '' }, ['c'])).toEqual(['b'])
  })
  it('lists nothing when every required input has a value or is sent empty', () => {
    expect(missingInputs(['a', 'b'], { a: 'x' }, ['b'])).toEqual([])
  })
})

describe('rememberedFor', () => {
  it('keeps the remembered values of required inputs only', () => {
    const kept = { values: { email: 'a@b', plan: 'pro', blank: '' }, empty: ['name', 'plan'] }

    expect(rememberedFor(['email', 'name', 'blank'], kept)).toEqual({ values: { email: 'a@b' }, empty: ['name'] })
  })
  it('lets a plain Run skip the dialog once every required input was given before', () => {
    // Before: any input without a default opened the dialog on every Run.
    const again = rememberedFor(['email'], { values: { email: 'a@b' }, empty: [] })

    expect(missingInputs(['email'], again.values, again.empty)).toEqual([])
    expect(inputsToSend(again.values, again.empty)).toEqual({ email: 'a@b' })
  })
  it('still needs the dialog for an input nothing was given for', () => {
    const again = rememberedFor(['email', 'code'], { values: { email: 'a@b' }, empty: [] })

    expect(missingInputs(['email', 'code'], again.values, again.empty)).toEqual(['code'])
  })
})
