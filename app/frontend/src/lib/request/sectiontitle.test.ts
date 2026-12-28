import { describe, expect, it } from 'vitest'
import { headerWord, sectionTitle } from './sectiontitle'

describe('sectionTitle', () => {
  it('calls the headers of a gRPC request metadata', () => {
    // Before: Headers, with the HTTP hint.
    expect(sectionTitle('grpc', 'Headers')).toBe('Metadata')
    expect(sectionTitle('grpc', 'Message')).toBe('Body')
    expect(sectionTitle('grpc', 'Receive')).toBe('Stream')
  })
  it('leaves every other kind as it is', () => {
    expect(sectionTitle('http', 'Headers')).toBe('Headers')
    expect(sectionTitle('async', 'Message')).toBe('Message')
  })
})

describe('sectionTitle for the Assert section', () => {
  it('is Assertions for every kind', () => {
    // Before: the tab said Assert and its cards said checks: "check" meant five things in the window.
    expect(sectionTitle('http', 'Assert')).toBe('Assertions')
    expect(sectionTitle('grpc', 'Assert')).toBe('Assertions')
  })
})

describe('sectionTitle for the Code section', () => {
  it('is Snippet for every kind', () => {
    // Before: the tab said Code, which says little about what it is for.
    expect(sectionTitle('http', 'Code')).toBe('Snippet')
    expect(sectionTitle('grpc', 'Code')).toBe('Snippet')
  })
})

describe('headerWord', () => {
  it('is metadata for gRPC and header otherwise', () => {
    expect(headerWord('grpc')).toBe('metadata')
    expect(headerWord('http')).toBe('header')
  })
})
