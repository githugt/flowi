import { describe, expect, it } from 'vitest'
import { statusMeaning } from './statusmeaning'

describe('statusMeaning', () => {
  it('says what the common statuses mean', () => {
    expect(statusMeaning(201)).toBe('The server made the new resource.')
    expect(statusMeaning('404 Not Found')).toBe('Nothing is at this address.')
  })

  it('falls back to the class of the status for a code it has no sentence for', () => {
    expect(statusMeaning(299)).toBe('The request went through.')
    expect(statusMeaning(418)).toBe('The server turned the request down.')
    expect(statusMeaning(599)).toBe('The server failed to do what was asked.')
  })

  it('says nothing when there is no status', () => {
    expect(statusMeaning(undefined)).toBe('')
    expect(statusMeaning(0)).toBe('')
  })
})
