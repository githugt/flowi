import { describe, expect, it } from 'vitest'
import request from '../RequestEditor.svelte?raw'

// Before: an extraction's regex was in the file but not in its row, and the path box always said $.path.to.value.
describe('the Extract rows', () => {
  it('Given a body or header source Then the row has a Regex box, and a cookie or status has none', () => {
    expect(request).toContain("{#if e.From === 'body' || e.From === 'header'}")
    expect(request).toContain('aria-label="Regex" placeholder="regex (optional)"')
  })
  it('Given an XML response Then the path box suggests an XML path', () => {
    expect(request).toContain("return bodyKind === 'xml' ? '/root/item/@id' : '$.path.to.value'")
    expect(request).toContain("selectorHint(e.From, view.response?.bodyKind ?? '')")
  })
})
