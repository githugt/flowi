import { describe, expect, it } from 'vitest'
import { ignoreChoices, ignoredText } from './problemignore'

const target = { collection: 'C1', name: 'Shop', file: 'requests/login.req.yaml', kind: 'request' as const }

describe('ignoreChoices', () => {
  it('should offer the file, then the host when the problem has one, then the whole collection', () => {
    const labels = ignoreChoices('FLW-LINT-005', { ...target, host: 'api.example.test' })

    expect(labels.map((c) => c.label)).toEqual([
      'Ignore FLW-LINT-005 in this request',
      'Ignore FLW-LINT-005 for api.example.test',
      'Ignore FLW-LINT-005 in all of Shop',
    ])
    expect(labels.map((c) => [c.file, c.host])).toEqual([[target.file, ''], ['', 'api.example.test'], ['', '']])
  })

  it('should leave the host out for a problem that is not about one, and name the kind of file', () => {
    const got = ignoreChoices('FLW-SPEC-005', { ...target, file: 'descriptions/a.openapi.yaml', kind: 'description' })

    expect(got.map((c) => c.label)).toEqual(['Ignore FLW-SPEC-005 in this description', 'Ignore FLW-SPEC-005 in all of Shop'])
  })
})

describe('ignoredText', () => {
  it('should say where an ignored problem is ignored', () => {
    expect(ignoredText({ code: 'FLW-A', file: '', host: '' })).toBe('FLW-A everywhere')
    expect(ignoredText({ code: 'FLW-A', file: 'requests/a.req.yaml', host: '' })).toBe('FLW-A in requests/a.req.yaml')
    expect(ignoredText({ code: 'FLW-A', file: '', host: 'h.test' })).toBe('FLW-A for h.test')
  })
})
