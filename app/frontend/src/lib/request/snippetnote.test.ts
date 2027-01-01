import { describe, expect, it } from 'vitest'
import { snippetCopied, showSnippetLabel } from './snippetnote'

describe('snippetCopied', () => {
  it('warns when real secrets are in the snippet', () => expect(snippetCopied(true, false)).toBe('the snippet, with your real secrets in it'))
  it('says secrets were left out when they were', () => expect(snippetCopied(false, true)).toBe('the snippet (secrets left out)'))
  it('says only what was copied when there is nothing to say about secrets', () => expect(snippetCopied(false, false)).toBe('the snippet'))
})

describe('showSnippetLabel', () => {
  it('names the format the Snippet tab shows', () => {
    // Before: the button copied the snippet as well as opening the tab, so a click on it put something on the clipboard unasked.
    expect(showSnippetLabel('curl')).toBe('Show the snippet (curl)')
  })
  it('falls back to a plain label when no format is known', () => expect(showSnippetLabel('')).toBe('Show the snippet'))
})
