import { describe, expect, it } from 'vitest'
import { footerLabel } from './footer'

describe('footerLabel', () => {
  it('shows a version and an overlay stack, both', () => {
    expect(footerLabel('2', 'vip+slow', 1)).toBe('Request ver. 2 + vip + slow')
  })
  it('shows just the version when there are several and no overlay is laid over', () => {
    expect(footerLabel('2', '', 3)).toBe('Request ver. 2')
  })
  it('shows nothing for a tab that has no version', () => {
    expect(footerLabel('', '', 0)).toBe('')
  })
  it('shows nothing for a request with only one version', () => {
    // Before: every request said "Request ver. 1".
    expect(footerLabel('1', '', 1)).toBe('')
  })
})
