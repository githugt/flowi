import { describe, expect, it } from 'vitest'
import app from '../../App.svelte?raw'
import { afterClose, stripKey, tabStop } from './stripkeys'

describe('stripKey', () => {
  it('Given Left and Right When pressed Then focus moves along the tabs and wraps round', () => {
    // Before: the arrows did nothing in the strip of open tabs.
    const right = stripKey('ArrowRight', 0, 3)
    const wrapRight = stripKey('ArrowRight', 2, 3)
    const left = stripKey('ArrowLeft', 0, 3)

    expect(right).toEqual({ kind: 'focus', index: 1 })
    expect(wrapRight).toEqual({ kind: 'focus', index: 0 })
    expect(left).toEqual({ kind: 'focus', index: 2 })
  })

  it('Given Home and End When pressed Then focus goes to the first and the last tab', () => {
    const home = stripKey('Home', 2, 4)
    const end = stripKey('End', 1, 4)

    expect(home).toEqual({ kind: 'focus', index: 0 })
    expect(end).toEqual({ kind: 'focus', index: 3 })
  })

  it('Given Delete When pressed Then the tab in focus closes', () => {
    const del = stripKey('Delete', 1, 3)

    expect(del).toEqual({ kind: 'close', index: 1 })
  })

  it('Given a modifier When a key is pressed Then the page keeps it (Ctrl+W and Ctrl+Left are not ours)', () => {
    const ctrl = stripKey('ArrowRight', 0, 3, { ctrl: true })
    const alt = stripKey('ArrowLeft', 0, 3, { alt: true })
    const shiftDelete = stripKey('Delete', 0, 3, { shift: true })
    const ctrlW = stripKey('w', 0, 3, { ctrl: true })

    expect(ctrl).toBeNull()
    expect(alt).toBeNull()
    expect(shiftDelete).toBeNull()
    expect(ctrlW).toBeNull()
  })

  it('Given Enter, Space, Up, Down or a letter When pressed Then the page keeps it', () => {
    // Enter and Space press the focused button, which chooses the tab; the strip does not handle them twice.
    const keys = ['Enter', ' ', 'ArrowUp', 'ArrowDown', 'a', 'Backspace'].map((k) => stripKey(k, 0, 3))

    expect(keys).toEqual([null, null, null, null, null, null])
  })

  it('Given focus outside the tabs or no tabs When a key is pressed Then nothing happens', () => {
    const outside = stripKey('ArrowRight', -1, 3)
    const empty = stripKey('Home', 0, 0)

    expect(outside).toBeNull()
    expect(empty).toBeNull()
  })

  it('Given one tab When Right is pressed Then focus stays on it', () => {
    const only = stripKey('ArrowRight', 0, 1)

    expect(only).toEqual({ kind: 'focus', index: 0 })
  })
})

describe('afterClose', () => {
  it('Given a tab with one after it When it closes Then focus goes to the next, which takes its index', () => {
    const next = afterClose(1, 4)

    expect(next).toBe(2)
  })

  it('Given the last tab When it closes Then focus goes to the one before', () => {
    const before = afterClose(3, 4)

    expect(before).toBe(2)
  })

  it('Given the only tab When it closes Then no tab takes focus', () => {
    const none = afterClose(0, 1)

    expect(none).toBeNull()
  })
})

describe('tabStop', () => {
  it('Given focus in the strip Then the focused tab holds the tab stop', () => {
    const stop = tabStop(['a', 'b', 'c'], 'c', 'a')

    expect(stop).toBe('c')
  })

  it('Given focus outside Then the tab in front holds it', () => {
    const stop = tabStop(['a', 'b', 'c'], null, 'b')

    expect(stop).toBe('b')
  })

  it('Given a screen in front that has no tab here (Home) or a closed tab in focus Then the first tab holds it', () => {
    // Before: no tab had tabindex 0 then, so the strip could not be reached by keyboard at all.
    const home = tabStop(['a', 'b'], null, 'screen:home')
    const gone = tabStop(['a', 'b'], 'x', null)

    expect(home).toBe('a')
    expect(gone).toBe('a')
  })

  it('Given no tabs Then there is no stop', () => {
    const stop = tabStop([], null, null)

    expect(stop).toBeUndefined()
  })
})

describe('the strip in App.svelte', () => {
  it('Given the tabs When drawn Then only one is a tab stop and the close buttons are not', () => {
    // Before: every tab and every Close button was a tab stop.
    expect(app).toContain('tabindex={t.node === stop ? 0 : -1}')
    expect(app).toMatch(/<IconButton icon="close"[^>]*tabindex=\{-1\}/)
    expect(app).toContain('aria-controls={t.node === app.active ? \'doc-body\' : undefined}')
  })
})
