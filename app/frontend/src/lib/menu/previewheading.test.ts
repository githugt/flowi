import { describe, expect, it } from 'vitest'
import { fieldsHeading } from './previewheading'

describe('fieldsHeading', () => {
  // Before: a notebook's fields were headed "Request".
  it('Given each kind of result Then its fields are headed by what it is', () => {
    expect(fieldsHeading('notebook')).toBe('Notebook')
    expect(fieldsHeading('flow')).toBe('Steps')
    expect(fieldsHeading('request')).toBe('Request')
    expect(fieldsHeading('something new')).toBe('Details')
  })
})
