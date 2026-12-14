import { describe, expect, it } from 'vitest'
import response from './ResponsePane.svelte?raw'
import editor from '../request/RequestEditor.svelte?raw'
import { sendBanner } from '$lib/response/whyfailed'

describe('a send that failed while an older response is shown', () => {
  it('should say so in a banner above the response and dim the old one', () => {
    // Before: the old response and its green pill stayed, and the reason was a small muted line that was not shown at
    // all when the old response had notes of its own.
    expect(response).toContain('class="refused" class:quiet={!banner.error}')
    expect(response).toContain("role={banner.error ? 'alert' : undefined}")
    expect(response).toContain('class:stale={previous}')
    expect(response).not.toContain('Notes from the send')
  })

  it('should date the response that is still shown', () => {
    expect(sendBanner('connection refused', false, '10:42')?.note).toBe('Below is the previous response, from 10:42.')
    expect(sendBanner('connection refused', false)?.note).toBe('Below is the previous response.')
  })
})

describe('the send banner and the "Why it failed" card', () => {
  // Before: the banner said "The last send failed." and the reason, and the card above the response said it again.
  it('should use plain wording, not "The last send failed.", when no card shows', () => {
    const banner = sendBanner('dial tcp: connection refused', false, '10:42')

    expect(banner?.heading).toBe('This send did not go through.')
    expect(banner?.error).toBe('dial tcp: connection refused')
    expect(response).not.toContain('The last send failed')
    expect(response).toContain('<strong>{SEND_FAILED}</strong>')
  })

  it('should drop the reason and the heading while the card shows, and keep the line about the older response', () => {
    const banner = sendBanner('dial tcp: connection refused', true, '10:42')

    expect(banner).toEqual({ heading: '', error: '', note: 'Below is the previous response, from 10:42.' })
  })

  it('should show no banner when the last send did not fail', () => {
    expect(sendBanner(undefined, false, '10:42')).toBeNull()
    expect(sendBanner('', true)).toBeNull()
  })

  it('should hand the card only to the received tab, and the banner the same fact for the others', () => {
    expect(response).toContain("bannerOver(view.sendError, tab === 'received' && !!r?.diagnosis, r)")
  })
})

describe('the keys that send and save in the request editor', () => {
  it('should write what is typed before they act, and not start a send while one runs', () => {
    // Before: Ctrl+Enter and Ctrl+S used the value Go had, and Enter in the address bar started a second send.
    expect(editor).toContain('await settleEdits()')
    expect(editor).toMatch(/if \(view\.sending \|\| pending \|\| settling\) return/)
  })
})
