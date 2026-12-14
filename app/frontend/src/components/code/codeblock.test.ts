// @vitest-environment happy-dom
import { cleanup, render } from '@testing-library/svelte'
import { afterEach, describe, expect, it } from 'vitest'
import Code from './Code.svelte'
import { HIGHLIGHT_LIMIT } from '$lib/code/highlight'

afterEach(cleanup)

const json = (bytes: number) => '[' + Array.from({ length: Math.ceil(bytes / 20) }, (_, i) => `{"id":${i},"a":"x"}`).join(',\n') + ']'

describe('Code', () => {
  // Before: a text over the limit was one uncoloured <pre> holding all of it; a smaller one a span for every run of tokens.
  it('colours a small text into a <pre>', () => {
    const { container } = render(Code, { text: '{"a": 1}', lang: 'json' })

    expect(container.querySelector('pre.code')).toBeTruthy()
    expect(container.querySelector('.cm-editor')).toBeNull()
    expect(container.querySelector('pre .tok-number')?.textContent).toBe('1')
  })

  it('shows a big text in a read-only CodeMirror view that draws only part of it', () => {
    const text = json(HIGHLIGHT_LIMIT * 5)

    const { container } = render(Code, { text, lang: 'json' })

    expect(container.querySelector('pre')).toBeNull()
    const editor = container.querySelector('.cm-editor')
    expect(editor).toBeTruthy()
    expect(editor?.querySelector('.cm-content')?.getAttribute('contenteditable')).toBe('false')
    const drawn = editor?.querySelectorAll('.cm-line').length ?? 0
    const lines = text.split('\n').length
    expect(drawn).toBeGreaterThan(0)
    expect(drawn).toBeLessThan(lines / 2)
  })

  it('keeps the text of a big body as it is', () => {
    const text = json(HIGHLIGHT_LIMIT * 2)

    const { container } = render(Code, { text })

    expect(container.querySelector('.cm-content')?.textContent?.startsWith('[{"id":0,"a":"x"},')).toBe(true)
  })
})
