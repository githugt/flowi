import { describe, expect, it } from 'vitest'
import { applyLabelChange, changes } from './labelsmany'

describe('applyLabelChange', () => {
  it.each([
    { name: 'add a tag', row: { tags: ['a'], status: '' }, change: { add: ['b'], remove: [] }, want: { tags: ['a', 'b'], status: '' } },
    { name: 'add a tag it has', row: { tags: ['a'], status: 'wip' }, change: { add: ['a'], remove: [] }, want: { tags: ['a'], status: 'wip' } },
    { name: 'remove a tag', row: { tags: ['a', 'b'], status: '' }, change: { add: [], remove: ['a'] }, want: { tags: ['b'], status: '' } },
    { name: 'set a status', row: { tags: ['a'], status: '' }, change: { add: [], remove: [], status: 'done' }, want: { tags: ['a'], status: 'done' } },
    { name: 'clear a status', row: { tags: [], status: 'wip' }, change: { add: [], remove: [], status: '' }, want: { tags: [], status: '' } },
    { name: 'clean a typed tag', row: { tags: [], status: '' }, change: { add: ['Needs Review'.toLowerCase()], remove: [] }, want: { tags: ['needs-review'], status: '' } },
  ])('should $name', ({ row, change, want }) => {
    const got = applyLabelChange(row, change)

    expect(got).toEqual(want)
  })
})

describe('changes', () => {
  it('should be false until something is asked for', () => {
    const got = [changes({ add: [], remove: [] }), changes({ add: [' '], remove: [] }), changes({ add: ['x'], remove: [] }), changes({ add: [], remove: [], status: '' })]

    expect(got).toEqual([false, false, true, true])
  })
})
