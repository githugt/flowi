import { describe, expect, it } from 'vitest'
import { DETAIL_FROM, OVERVIEW_BELOW, zoomLevel } from './detail'
import { hiddenInOverview, rollup } from './groups'
import type { GroupBox } from '$lib/app/types'

describe('zoom levels', () => {
  it('is overview under 42%, structure to 85% and detail from there', () => {
    // Before: the canvas had two levels, tile and full; a flow of eleven steps at 30% was unreadable.
    expect(zoomLevel(0.3)).toBe('overview')
    expect(zoomLevel(OVERVIEW_BELOW)).toBe('structure')
    expect(zoomLevel(0.6)).toBe('structure')
    expect(zoomLevel(DETAIL_FROM)).toBe('detail')
    expect(zoomLevel(3)).toBe('detail')
  })
})

describe('the result a group shows', () => {
  it('counts the steps before a run', () => {
    expect(rollup(['a', 'b'], {})).toEqual({ status: '', text: '2 steps' })
    expect(rollup(['a'], {}).text).toBe('1 step')
  })

  it('reads as the worst of its steps once it ran', () => {
    expect(rollup(['a', 'b', 'c'], { a: 'passed', b: 'passed', c: 'passed' })).toEqual({ status: 'passed', text: '✓ 3 of 3 passed' })
    expect(rollup(['a', 'b', 'c'], { a: 'passed', b: 'failed' })).toEqual({ status: 'failed', text: '✗ 1 of 3 failed' })
    expect(rollup(['a', 'b'], { a: 'passed', b: 'running' })).toEqual({ status: 'running', text: '1 of 2 done' })
  })

  it('says skipped only when every step is skipped', () => {
    expect(rollup(['a', 'b'], { a: 'skipped', b: 'skipped' })).toEqual({ status: 'skipped', text: 'skipped' })
    expect(rollup(['a', 'b'], { a: 'skipped', b: 'passed' }).text).toBe('✓ 1 of 2 passed')
  })
})

describe('what the overview leaves out', () => {
  it('hides every unit of a group, whose block stands for them', () => {
    const g = (units: string[]) => ({ id: units[0], name: 'g', steps: units, units, x: 0, y: 0, w: 1, h: 1 }) as GroupBox
    expect([...hiddenInOverview([g(['a', 'b']), g(['d'])])].sort()).toEqual(['a', 'b', 'd'])
    expect(hiddenInOverview([]).size).toBe(0)
  })
})
