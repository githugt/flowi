import { describe, expect, it } from 'vitest'
import { rangeBetween, stepTarget, tabStop, treeKeyAction, type TreeKey } from './treekeys'

const press = (over: Partial<TreeKey>): TreeKey => ({ key: '', ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, ...over })

describe('treeKeyAction', () => {
  it.each([
    { name: 'the Menu key', e: { key: 'ContextMenu' }, want: 'menu' },
    { name: 'Shift+F10', e: { key: 'F10', shiftKey: true }, want: 'menu' },
    { name: 'Space', e: { key: ' ' }, want: 'mark' },
    { name: 'Shift+Down', e: { key: 'ArrowDown', shiftKey: true }, want: 'mark-down' },
    { name: 'Shift+Up', e: { key: 'ArrowUp', shiftKey: true }, want: 'mark-up' },
    { name: 'Alt+Up', e: { key: 'ArrowUp', altKey: true }, want: 'move-up' },
    { name: 'Alt+Down', e: { key: 'ArrowDown', altKey: true }, want: 'move-down' },
  ])('should read $name', ({ e, want }) => {
    const got = treeKeyAction(press(e))

    expect(got).toBe(want)
  })

  it.each([
    { name: 'a plain arrow', e: { key: 'ArrowDown' } },
    { name: 'F10 alone', e: { key: 'F10' } },
    { name: 'Ctrl+Space', e: { key: ' ', ctrlKey: true } },
    { name: 'Alt+Shift+Up', e: { key: 'ArrowUp', altKey: true, shiftKey: true } },
    { name: 'Space while an input method composes', e: { key: ' ', isComposing: true } },
  ])('should leave $name alone', ({ e }) => {
    const got = treeKeyAction(press(e))

    expect(got).toBe('')
  })
})

describe('tabStop', () => {
  it('should be the row the focus was last on, else the open row, else the first', () => {
    const ids = ['a', 'b', 'c']

    expect([tabStop(ids, 'c', 'a'), tabStop(ids, 'gone', 'b'), tabStop(ids, '', ''), tabStop([], 'a', 'a')]).toEqual([2, 1, 0, -1])
  })
})

describe('rangeBetween', () => {
  it('should list the rows between two, whichever comes first', () => {
    const ids = ['a', 'b', 'c', 'd']

    expect([rangeBetween(ids, 'b', 'd'), rangeBetween(ids, 'd', 'b'), rangeBetween(ids, 'x', 'c')]).toEqual([['b', 'c', 'd'], ['b', 'c', 'd'], ['c']])
  })
})

describe('stepTarget', () => {
  it('should move one place and stop at the ends', () => {
    expect([stepTarget(1, 3, true), stepTarget(1, 3, false), stepTarget(0, 3, true), stepTarget(2, 3, false), stepTarget(-1, 3, true)]).toEqual([0, 2, -1, -1, -1])
  })
})
