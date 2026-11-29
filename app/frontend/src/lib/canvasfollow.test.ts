import { describe, expect, it } from 'vitest'
import { addedSteps, runningStep } from './canvasfollow.svelte'

describe('runningStep', () => {
  it.each<{ name: string; statuses: Record<string, string>; want: string }>([
    { name: 'no step running', statuses: { a: 'passed', b: 'pending' }, want: '' },
    { name: 'one running', statuses: { a: 'passed', b: 'running' }, want: 'b' },
    { name: 'several in parallel: the last listed', statuses: { a: 'running', b: 'running', c: 'passed' }, want: 'b' },
    { name: 'nothing at all', statuses: {}, want: '' },
  ])('should find $name', ({ statuses, want }) => {
    const got = runningStep(statuses)

    expect(got).toBe(want)
  })
})

describe('addedSteps', () => {
  it('should be the new steps, and nothing on the first look', () => {
    const got = [addedSteps(null, ['a', 'b']), addedSteps(new Set(['a']), ['a', 'b', 'c']), addedSteps(new Set(['a', 'b']), ['a'])]

    expect(got).toEqual([[], ['b', 'c'], []])
  })
})
