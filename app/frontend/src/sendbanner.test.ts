import { describe, expect, it } from 'vitest'
import response from './ResponsePane.svelte?raw'
import { bannerOver, showsPrevious } from './sendbanner'

const error = 'FLW-DATASET-002: the path is outside the workspace (pick a file inside it)'

describe('the banner over a send that did not go through', () => {
  // Before: it always said "Below is the previous response, from 10:42." even when the response below was the failed
  // send's own record, and dimmed it as an old one.
  it('should give the reason, code and hint and no line about a previous response when the response is the failed send own', () => {
    const banner = bannerOver(error, false, { at: '10:42:01', older: false, noReply: true })

    expect(banner).toEqual({ heading: 'This send did not go through.', error, note: '' })
  })

  it('should name the previous response only when an older one is shown', () => {
    const banner = bannerOver(error, false, { at: '10:42:01', older: true, noReply: false })

    expect(banner?.error).toBe(error)
    expect(banner?.note).toBe('Below is the previous response, from 10:42:01.')
  })

  it('should not call a response previous when it is an older one with nothing to show', () => {
    expect(showsPrevious({ at: '10:42:01', older: true, noReply: true })).toBe(false)
    expect(showsPrevious({ at: '10:42:01', older: true, noReply: false })).toBe(true)
    expect(showsPrevious({ at: '10:42:01', older: false, noReply: false })).toBe(false)
    expect(showsPrevious(null)).toBe(false)
  })

  it('should show nothing when the last send did not fail, or the card already says why and no older response is shown', () => {
    expect(bannerOver(undefined, false, { at: '10:42', older: true })).toBeNull()
    expect(bannerOver(error, true, { at: '10:42', older: false })).toBeNull()
  })

  it('should keep the line about the older response under the card', () => {
    const banner = bannerOver(error, true, { at: '10:42', older: true })

    expect(banner).toEqual({ heading: '', error: '', note: 'Below is the previous response, from 10:42.' })
  })
})

describe('a response that has no answer in it', () => {
  // Before: "error · 134 µs", "Timings total 0s" and empty Pretty/Tree/Text/Raw buttons under the reason.
  it('should leave out the result card, the notes, the body toolbar and the response actions', () => {
    expect(response).toContain("const noReply = $derived(!!r?.noReply)")
    expect(response).toContain("const showStrip = $derived(tab === 'received' && !!headline && !noReply)")
    expect(response).toContain('{#if showStrip && headline}')
    expect(response).toContain("{#if tab === 'received' && !noReply}\n      <div class=\"viewbar\">")
    expect(response).toContain("{#if tab === 'received' && !noReply}\n        <span class=\"grow\"></span>")
    expect(response).toContain('{#if r.diags.length && !noReply}')
    expect(response).toContain("{#if tab === 'received' && noReply}")
  })

  it('should dim a response only when it is a previous one that is shown', () => {
    expect(response).toContain('class:stale={previous}')
    expect(response).toContain('{#if banner.note}<p class="muted-note">{banner.note}</p>{/if}')
  })
})
