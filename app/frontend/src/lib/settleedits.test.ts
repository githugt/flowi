// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { debounced } from './debounce'
import { settleEdits, watchEdits } from './settleedits'

function field(value = ''): HTMLInputElement {
  const el = document.createElement('input')
  el.value = value
  document.body.appendChild(el)
  return el
}

afterEach(() => {
  document.body.innerHTML = ''
  vi.useRealTimers()
})

describe('settleEdits', () => {
  it('should give the focused field its change event when its text differs from when it was entered', async () => {
    // Before: Ctrl+Enter sent the request with the value the field had before it was typed in.
    watchEdits()
    const el = field('old')
    const seen: string[] = []
    el.addEventListener('change', () => seen.push(el.value))
    el.focus()
    el.value = 'new'

    await settleEdits()

    expect(seen).toEqual(['new'])
    expect(document.activeElement).toBe(el)
  })

  it('should not commit a field whose text did not change', async () => {
    watchEdits()
    const el = field('same')
    const seen: string[] = []
    el.addEventListener('change', () => seen.push(el.value))
    el.focus()

    await settleEdits()

    expect(seen).toEqual([])
  })

  it('should commit a field only once', async () => {
    watchEdits()
    const el = field('a')
    let n = 0
    el.addEventListener('change', () => n++)
    el.focus()
    el.value = 'b'

    await settleEdits()
    await settleEdits()

    expect(n).toBe(1)
  })

  it('should run the edits waiting on a pause now', async () => {
    // Before: an edit waiting for its 400 ms pause was left out of the send or save.
    vi.useFakeTimers()
    const wrote: string[] = []
    const later = debounced((v: string) => wrote.push(v), 400)
    later('half a rule')

    const done = settleEdits()
    await vi.runAllTimersAsync()
    await done

    expect(wrote).toEqual(['half a rule'])
  })
})
