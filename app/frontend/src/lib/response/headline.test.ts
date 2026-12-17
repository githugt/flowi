import { describe, expect, it } from 'vitest'
import { checksFigure, headlineOf, extractedFigure, FACTS_HELP } from './headline'
import pane from '../../components/response/ResponsePane.svelte?raw'

describe('the response headline', () => {
  it('says the status in words beside the code', () => {
    // Before: "v1 · 200 · passed" was a line the size of the footer's text.
    expect(headlineOf('200', true, 'OK')).toEqual({ tone: 'ok', words: 'OK' })
    expect(headlineOf('404', false, 'Not Found')).toEqual({ tone: 'bad', words: 'Not Found' })
  })

  it('is red for a good status whose checks failed, and says why', () => {
    expect(headlineOf('200', false, 'OK')).toEqual({ tone: 'bad', words: 'check failed' })
  })

  it('writes the checks as words and says when there are none', () => {
    expect(checksFigure({ mark: '1/2', unrun: 0, tone: 'bad' })).toBe('1 of 2')
    expect(checksFigure({ mark: '', unrun: 0, tone: '' })).toBe('None')
  })

  it('does not write a check that waits for a send as one that failed to pass', () => {
    // Before: "0 of 1", for a check nothing had judged.
    expect(checksFigure({ mark: '0/1', unrun: 1, tone: '' })).toBe('1 not run')
  })

  it('names what was extracted, and first what was not found', () => {
    expect(extractedFigure([])).toBeNull()
    expect(extractedFigure([{ name: 'token', found: true }, { name: 'id', found: true }])).toEqual({ text: 'token +1', title: 'Extracted: token, id', lost: false })
    expect(extractedFigure([{ name: 'token', found: true }, { name: 'id', found: false }])).toEqual({ text: 'id not found', title: 'Extracted: token. Not found: id', lost: true })
  })

  it('stands above the header row, and its checks open the results', () => {
    // Before: a large coloured number, two boxed figures and four buttons in three styles; now one strip (a Status mark, time, size, ghost buttons).
    expect(pane.indexOf('class="strip"')).toBeGreaterThan(-1)
    expect(pane.indexOf('class="strip"')).toBeLessThan(pane.indexOf('<header'))
    // outside the strip that scrolls: in a short pane it pushed the headers out of sight
    expect(pane.indexOf('class="strip"')).toBeLessThan(pane.indexOf('<div class="chrome">'))
    // The status is a chip (a pill with its mark), and the strip is on every tab; a flat coloured word was tried and was too bland.
    expect(pane).toMatch(/<Status tone=\{headline\.tone\} large>/)
    expect(pane).toContain('const showStrip = $derived(!!headline && !noReply)')
    expect(pane).toContain('aria-label="Results: {chip.text}"')
    expect(pane).not.toContain('class="rchip')
  })
})

describe('the facts line', () => {
  it('explains its codes on hover, since the line has no room to', () => {
    expect(FACTS_HELP).toContain('br is Brotli')
    expect(FACTS_HELP).toContain('the size on the wire, then once unpacked')
  })
})
