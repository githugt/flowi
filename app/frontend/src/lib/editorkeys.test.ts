import { describe, expect, it } from 'vitest'
import { editorKeyAction, isFindKey, type EditorKey } from './editorkeys'

const press = (over: Partial<EditorKey>): EditorKey => ({ key: '', ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, ...over })

describe('editorKeyAction', () => {
  it.each([
    { name: 'Ctrl+L', e: { key: 'l', ctrlKey: true }, want: 'address' },
    { name: 'Cmd+L', e: { key: 'L', metaKey: true }, want: 'address' },
    { name: 'Ctrl+L on a Cyrillic layout', e: { key: 'д', code: 'KeyL', ctrlKey: true }, want: 'address' },
    { name: 'Alt+1', e: { key: '1', altKey: true }, want: 'section-1' },
    { name: 'Alt+9 where Alt types another character', e: { key: '»', code: 'Digit9', altKey: true }, want: 'section-9' },
    { name: 'F6', e: { key: 'F6' }, want: 'pane' },
  ])('should read $name', ({ e, want }) => {
    const got = editorKeyAction(press(e))

    expect(got).toBe(want)
  })

  it.each([
    { name: 'Alt+0', e: { key: '0', code: 'Digit0', altKey: true } },
    { name: 'Ctrl+Alt+1 (the window keeps Ctrl+1 for tabs)', e: { key: '1', ctrlKey: true, altKey: true } },
    { name: 'Ctrl+Shift+L', e: { key: 'l', ctrlKey: true, shiftKey: true } },
    { name: 'a plain letter', e: { key: 'l' } },
    { name: 'Ctrl+L while an input method composes', e: { key: 'l', ctrlKey: true, isComposing: true } },
  ])('should leave $name alone', ({ e }) => {
    const got = editorKeyAction(press(e))

    expect(got).toBe('')
  })
})

describe('isFindKey', () => {
  it('should be Ctrl+F or Cmd+F and nothing else', () => {
    const got = [
      isFindKey(press({ key: 'f', ctrlKey: true })),
      isFindKey(press({ key: 'f', metaKey: true })),
      isFindKey(press({ key: 'f' })),
      isFindKey(press({ key: 'f', ctrlKey: true, shiftKey: true })),
    ]

    expect(got).toEqual([true, true, false, false])
  })
})
