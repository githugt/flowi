import { describe, expect, it } from 'vitest'
import { fitTabs } from './tabfit'

const names = ['Params', 'Headers', 'Body', 'Auth', 'Assert', 'Extract']
const ten = () => 10

describe('fitTabs', () => {
  it('shows every tab when there is room', () => {
    expect(fitTabs(names, 60, ten, ['Assert'])).toEqual(names)
  })

  // Before: Assertions was the first to go under More when badges widened the other tabs.
  it('keeps the kept tab and drops others from the last one back', () => {
    expect(fitTabs(names, 40, ten, ['Assert'])).toEqual(['Params', 'Headers', 'Body', 'Assert'])
    expect(fitTabs(names, 30, ten, ['Assert', 'Extract'])).toEqual(['Params', 'Assert', 'Extract'])
  })

  it('shows one tab in no room at all', () => {
    expect(fitTabs(names, 0, ten, [])).toEqual(['Params'])
  })
})
